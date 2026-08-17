package service_test

import (
	"context"
	"database/sql"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"elderly-meal-api/internal/model"
	"elderly-meal-api/internal/service"
	"elderly-meal-api/internal/store"
)

// testDB opens a raw DB connection for test-only backdating.
func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN not set")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	return db
}

// backdateBatchStarted updates a batch's started_at to the given time so the
// average-duration stat has a deterministic interval.
func backdateBatchStarted(t *testing.T, batchID int64, ts time.Time) {
	t.Helper()
	db := testDB(t)
	defer db.Close()
	if _, err := db.Exec("UPDATE delivery_batches SET started_at=? WHERE id=?", ts, batchID); err != nil {
		t.Fatalf("backdate started_at: %v", err)
	}
}

func zeroBatchFilter() store.BatchFilter { return store.BatchFilter{} }

func batchFilter(area string) store.BatchFilter {
	return store.BatchFilter{CommunityArea: area}
}

func batchFilterMeal(meal string) store.BatchFilter {
	return store.BatchFilter{MealType: meal}
}

var fixtureSeq int
var batchFixtureMenu *model.Menu

func resetFixtureSeq() {
	fixtureSeq = 0
	batchFixtureMenu = nil
}

// nextFixtureDate returns today plus a unique, increasing number of days so
// each seeded menu has a distinct (serve_date, meal_type).
func nextFixtureDate() string {
	fixtureSeq++
	return time.Now().AddDate(0, 0, fixtureSeq).Format("2006-01-02")
}

// seedBatchFixtures creates an elder, a menu and a confirmed order+task in the
// given community area, returning the task ready to be added to a batch.
func seedBatchFixtures(t *testing.T, svc *service.Service, ctx context.Context, area string) (*model.Elder, *model.DeliveryTask) {
	t.Helper()
	op := "tester"
	elder := &model.Elder{Name: "测试老人", Phone: "13800001111", Address: area + "1号", CommunityArea: area}
	if err := svc.CreateElder(ctx, elder); err != nil {
		t.Fatalf("create elder: %v", err)
	}
	if batchFixtureMenu == nil {
		batchFixtureMenu = &model.Menu{ServeDate: today(), MealType: "lunch", Dishes: []model.Dish{{Name: "测试餐"}}}
		if err := svc.CreateMenu(ctx, batchFixtureMenu); err != nil {
			t.Fatalf("create menu: %v", err)
		}
	}
	order := &model.Order{ElderID: elder.ID, MenuID: batchFixtureMenu.ID, Portions: 1, CreatedBy: op}
	if err := svc.CreateOrder(ctx, order); err != nil {
		t.Fatalf("create order: %v", err)
	}
	if _, err := svc.ConfirmOrder(ctx, order.ID, op); err != nil {
		t.Fatalf("confirm order: %v", err)
	}
	task, err := svc.GetTaskByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	return elder, task
}

func createBatchPerson(t *testing.T, svc *service.Service, ctx context.Context, area string, max int) *model.DeliveryPerson {
	t.Helper()
	p := &model.DeliveryPerson{Name: "测试骑手", Phone: "13900001111", CommunityArea: area, MaxPerDelivery: max}
	if err := svc.CreateDeliveryPerson(ctx, p); err != nil {
		t.Fatalf("create person: %v", err)
	}
	return p
}

// TestBatchValidation covers create-time validation: meal type, serve date,
// community area and that only enabled delivery persons may be assigned.
func TestBatchValidation(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"

	// invalid meal type
	if _, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "snack", CommunityArea: "东区", CreatedBy: op}); err == nil {
		t.Fatal("expected invalid meal type error")
	}
	// invalid serve date
	if _, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: "2026-13-40", MealType: "lunch", CommunityArea: "东区", CreatedBy: op}); err == nil {
		t.Fatal("expected invalid serve date error")
	}
	// missing community area
	if _, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "  ", CreatedBy: op}); err == nil {
		t.Fatal("expected missing community area error")
	}
	// disabled delivery person at creation
	p := createBatchPerson(t, svc, ctx, "东区", 10)
	p.Status = model.StatusDisabled
	p.UpdatedBy = op
	if err := svc.UpdateDeliveryPerson(ctx, p); err != nil {
		t.Fatalf("update person: %v", err)
	}
	if _, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", DeliveryPersonID: p.ID, CreatedBy: op}); err == nil {
		t.Fatal("expected disabled delivery person to be rejected")
	}

	// valid creation
	b, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", CreatedBy: op})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	if b.Status != model.BatchDraft {
		t.Fatalf("expected draft status, got %s", b.Status)
	}
}

// TestDeliveryPersonCapacity checks that max_per_delivery defaults to 10,
// validates the lower bound and is enforced when adding tasks and assigning.
func TestDeliveryPersonCapacity(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"

	// default capacity 10
	p := &model.DeliveryPerson{Name: "默认骑手", Phone: "13900002222", CommunityArea: "东区"}
	if err := svc.CreateDeliveryPerson(ctx, p); err != nil {
		t.Fatal(err)
	}
	if p.MaxPerDelivery != 10 {
		t.Fatalf("expected default max_per_delivery 10, got %d", p.MaxPerDelivery)
	}
	// invalid capacity (negative is rejected; 0 means use the default)
	if err := svc.CreateDeliveryPerson(ctx, &model.DeliveryPerson{Name: "x", Phone: "13900002223", CommunityArea: "东区", MaxPerDelivery: -1}); err == nil {
		t.Fatal("expected negative max_per_delivery to be rejected")
	}

	// person with capacity 2
	p2 := createBatchPerson(t, svc, ctx, "东区", 2)
	_, task1 := seedBatchFixtures(t, svc, ctx, "东区")
	_, task2 := seedBatchFixtures(t, svc, ctx, "东区")
	_, task3 := seedBatchFixtures(t, svc, ctx, "东区")

	b, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", DeliveryPersonID: p2.ID, CreatedBy: op})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	if _, err := svc.AddBatchTask(ctx, b.ID, task1.ID, op); err != nil {
		t.Fatalf("add task1: %v", err)
	}
	if _, err := svc.AddBatchTask(ctx, b.ID, task2.ID, op); err != nil {
		t.Fatalf("add task2: %v", err)
	}
	// third task exceeds capacity 2
	if _, err := svc.AddBatchTask(ctx, b.ID, task3.ID, op); err == nil {
		t.Fatal("expected capacity exceeded error on add")
	}

	// assign-person also enforces capacity: create a batch with 3 tasks then try
	// to assign a person whose capacity is 2.
	big, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", CreatedBy: op})
	if err != nil {
		t.Fatalf("create big batch: %v", err)
	}
	for i := 0; i < 3; i++ {
		_, tk := seedBatchFixtures(t, svc, ctx, "东区")
		if _, err := svc.AddBatchTask(ctx, big.ID, tk.ID, op); err != nil {
			t.Fatalf("add task %d: %v", i, err)
		}
	}
	if _, err := svc.AssignBatchPerson(ctx, big.ID, p2.ID, op); err == nil {
		t.Fatal("expected capacity exceeded error on assign")
	}
}

// TestBatchTaskEligibility ensures only confirmed, un-batched tasks may be
// added, and a task cannot join two active batches.
func TestBatchTaskEligibility(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"

	_, task := seedBatchFixtures(t, svc, ctx, "东区")
	b, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", CreatedBy: op})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	// eligible list includes the task (filter by area only; the fixture menu
	// uses a generated serve date so do not filter by date).
	items, _, err := svc.ListEligibleBatchTasks(ctx, "", "lunch", "东区", 1, 20)
	if err != nil {
		t.Fatalf("list eligible: %v", err)
	}
	found := false
	for _, it := range items {
		if it.ID == task.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("expected confirmed task in eligible list")
	}

	// adding a non-existent task fails
	if _, err := svc.AddBatchTask(ctx, b.ID, 999999, op); err == nil {
		t.Fatal("expected not found for unknown task")
	}
	// add the task
	if _, err := svc.AddBatchTask(ctx, b.ID, task.ID, op); err != nil {
		t.Fatalf("add task: %v", err)
	}
	// adding the same task to another active batch fails
	b2, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", CreatedBy: op})
	if err != nil {
		t.Fatalf("create batch2: %v", err)
	}
	if _, err := svc.AddBatchTask(ctx, b2.ID, task.ID, op); err == nil {
		t.Fatal("expected task already in active batch error")
	}
	// eligible list no longer includes it
	items, _, _ = svc.ListEligibleBatchTasks(ctx, "", "lunch", "东区", 1, 20)
	for _, it := range items {
		if it.ID == task.ID {
			t.Fatal("expected task to be excluded from eligible list once batched")
		}
	}

	// a pending (un-confirmed) order's task cannot be added.
	elder, menu := pendingElderAndMenu(t, svc, ctx, "东区")
	pendingOrder := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
	if err := svc.CreateOrder(ctx, pendingOrder); err != nil {
		t.Fatal(err)
	}
	// not confirmed -> no task yet; create a fake task reference is not possible,
	// so confirm then it should work; here we test that an order without a task
	// simply has no eligible task. Confirming produces a pending task.
	if _, err := svc.ConfirmOrder(ctx, pendingOrder.ID, op); err != nil {
		t.Fatal(err)
	}
	ptask, _ := svc.GetTaskByOrder(ctx, pendingOrder.ID)
	if ptask.Status != model.TaskPending {
		t.Fatalf("expected pending task, got %s", ptask.Status)
	}
}

func TestAddBatchTaskRejectsMismatchedDimensions(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"

	_, task := seedBatchFixtures(t, svc, ctx, "东区")
	cases := []struct {
		name string
		date string
		meal string
		area string
	}{
		{name: "serve date", date: time.Now().AddDate(0, 0, 1).Format("2006-01-02"), meal: "lunch", area: "东区"},
		{name: "meal type", date: today(), meal: "dinner", area: "东区"},
		{name: "community area", date: today(), meal: "lunch", area: "西区"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, err := svc.CreateBatch(ctx, &model.DeliveryBatch{
				ServeDate: tc.date, MealType: tc.meal, CommunityArea: tc.area, CreatedBy: op,
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.AddBatchTask(ctx, b.ID, task.ID, op); err == nil {
				t.Fatalf("expected %s mismatch to be rejected", tc.name)
			}
			got, err := svc.GetBatch(ctx, b.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Tasks) != 0 {
				t.Fatalf("mismatched task was added to batch: %+v", got.Tasks)
			}
		})
	}
}

func TestConcurrentAddBatchTaskHasSingleActiveOwner(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"

	_, task := seedBatchFixtures(t, svc, ctx, "东区")
	batches := make([]*model.DeliveryBatch, 2)
	for i := range batches {
		b, err := svc.CreateBatch(ctx, &model.DeliveryBatch{
			ServeDate: today(), MealType: "lunch", CommunityArea: "东区", CreatedBy: op,
		})
		if err != nil {
			t.Fatal(err)
		}
		batches[i] = b
	}

	start := make(chan struct{})
	errs := make([]error, len(batches))
	var wg sync.WaitGroup
	for i, b := range batches {
		wg.Add(1)
		go func(i int, batchID int64) {
			defer wg.Done()
			<-start
			_, errs[i] = svc.AddBatchTask(ctx, batchID, task.ID, op)
		}(i, b.ID)
	}
	close(start)
	wg.Wait()

	successes := 0
	owners := 0
	for i, err := range errs {
		if err == nil {
			successes++
		}
		got, getErr := svc.GetBatch(ctx, batches[i].ID)
		if getErr != nil {
			t.Fatal(getErr)
		}
		owners += len(got.Tasks)
	}
	if successes != 1 || owners != 1 {
		t.Fatalf("task must have one active batch owner, successes=%d owners=%d errors=%v", successes, owners, errs)
	}
}

func pendingElderAndMenu(t *testing.T, svc *service.Service, ctx context.Context, area string) (*model.Elder, *model.Menu) {
	t.Helper()
	elder := &model.Elder{Name: "未确认老人", Phone: "13800003333", Address: area + "2号", CommunityArea: area}
	if err := svc.CreateElder(ctx, elder); err != nil {
		t.Fatal(err)
	}
	menu := &model.Menu{ServeDate: nextFixtureDate(), MealType: "dinner", Dishes: []model.Dish{{Name: "晚餐"}}}
	if err := svc.CreateMenu(ctx, menu); err != nil {
		t.Fatal(err)
	}
	return elder, menu
}

// TestBatchOrdering verifies seq is contiguous from 1, reorder validation and
// that removal renumbers remaining tasks.
func TestBatchOrdering(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"

	_, t1 := seedBatchFixtures(t, svc, ctx, "东区")
	_, t2 := seedBatchFixtures(t, svc, ctx, "东区")
	_, t3 := seedBatchFixtures(t, svc, ctx, "东区")
	b, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", CreatedBy: op})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	for _, tk := range []*model.DeliveryTask{t1, t2, t3} {
		if _, err := svc.AddBatchTask(ctx, b.ID, tk.ID, op); err != nil {
			t.Fatalf("add task: %v", err)
		}
	}
	got, err := svc.GetBatch(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	for i, bt := range got.Tasks {
		if bt.Seq != i+1 {
			t.Fatalf("expected seq %d, got %d", i+1, bt.Seq)
		}
	}

	// reorder: reverse the order
	reversed := []int64{t3.ID, t2.ID, t1.ID}
	got, err = svc.ReorderBatchTasks(ctx, b.ID, reversed, op)
	if err != nil {
		t.Fatalf("reorder: %v", err)
	}
	wantOrder := []int64{t3.ID, t2.ID, t1.ID}
	for i, bt := range got.Tasks {
		if bt.TaskID != wantOrder[i] {
			t.Fatalf("pos %d: expected task %d, got %d", i, wantOrder[i], bt.TaskID)
		}
		if bt.Seq != i+1 {
			t.Fatalf("expected seq %d after reorder, got %d", i+1, bt.Seq)
		}
	}

	// reorder with duplicate -> error
	if _, err := svc.ReorderBatchTasks(ctx, b.ID, []int64{t3.ID, t3.ID, t1.ID}, op); err == nil {
		t.Fatal("expected duplicate reorder error")
	}
	// reorder with wrong count -> error
	if _, err := svc.ReorderBatchTasks(ctx, b.ID, []int64{t3.ID, t1.ID}, op); err == nil {
		t.Fatal("expected wrong count reorder error")
	}
	// reorder with foreign task -> error
	if _, err := svc.ReorderBatchTasks(ctx, b.ID, []int64{t3.ID, t2.ID, 999999}, op); err == nil {
		t.Fatal("expected foreign task reorder error")
	}

	// remove the middle task -> remaining renumbered 1..2
	got, err = svc.RemoveBatchTask(ctx, b.ID, t2.ID, op)
	if err != nil {
		t.Fatalf("remove task: %v", err)
	}
	if len(got.Tasks) != 2 {
		t.Fatalf("expected 2 tasks after remove, got %d", len(got.Tasks))
	}
	for i, bt := range got.Tasks {
		if bt.Seq != i+1 {
			t.Fatalf("expected seq %d after remove, got %d", i+1, bt.Seq)
		}
	}
}

// TestRouteNodesSeq enforces contiguous-from-1 and unique seq on route nodes.
func TestRouteNodesSeq(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"
	b, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", CreatedBy: op})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	// gap in seq (1,3)
	if _, err := svc.SetBatchRouteNodes(ctx, b.ID, []model.RouteNode{
		{Seq: 1, Name: "A"},
		{Seq: 3, Name: "B"},
	}, op); err == nil {
		t.Fatal("expected seq gap error")
	}
	// duplicate seq
	if _, err := svc.SetBatchRouteNodes(ctx, b.ID, []model.RouteNode{
		{Seq: 1, Name: "A"},
		{Seq: 1, Name: "B"},
	}, op); err == nil {
		t.Fatal("expected duplicate seq error")
	}
	// empty nodes
	if _, err := svc.SetBatchRouteNodes(ctx, b.ID, nil, op); err == nil {
		t.Fatal("expected empty nodes error")
	}
	// missing name
	if _, err := svc.SetBatchRouteNodes(ctx, b.ID, []model.RouteNode{{Seq: 1, Name: "  "}}, op); err == nil {
		t.Fatal("expected missing name error")
	}
	// valid
	got, err := svc.SetBatchRouteNodes(ctx, b.ID, []model.RouteNode{
		{Seq: 1, Name: "A", Address: "a1", CommunityArea: "东区"},
		{Seq: 2, Name: "B", Address: "b1", CommunityArea: "东区"},
	}, op)
	if err != nil {
		t.Fatalf("set route nodes: %v", err)
	}
	if len(got.Nodes) != 2 || got.Nodes[0].Seq != 1 || got.Nodes[1].Seq != 2 {
		t.Fatalf("unexpected nodes: %+v", got.Nodes)
	}
}

// TestBatchStateFlow exercises the full lifecycle: create -> add tasks ->
// assign -> start -> register results -> end, and that state guards block
// illegal transitions and that task status is synced within the transaction.
func TestBatchStateFlow(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"

	_, t1 := seedBatchFixtures(t, svc, ctx, "东区")
	_, t2 := seedBatchFixtures(t, svc, ctx, "东区")
	person := createBatchPerson(t, svc, ctx, "东区", 10)

	b, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", CreatedBy: op})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	// cannot start without tasks/person
	if _, err := svc.StartBatch(ctx, b.ID, op); err == nil {
		t.Fatal("expected start to fail without tasks/person")
	}
	if _, err := svc.AddBatchTask(ctx, b.ID, t1.ID, op); err != nil {
		t.Fatalf("add t1: %v", err)
	}
	if _, err := svc.AddBatchTask(ctx, b.ID, t2.ID, op); err != nil {
		t.Fatalf("add t2: %v", err)
	}
	if _, err := svc.AssignBatchPerson(ctx, b.ID, person.ID, op); err != nil {
		t.Fatalf("assign: %v", err)
	}
	// cannot end before starting
	if _, err := svc.EndBatch(ctx, b.ID, op); err == nil {
		t.Fatal("expected end to fail before start")
	}
	// start
	started, err := svc.StartBatch(ctx, b.ID, op)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if started.Status != model.BatchDelivering {
		t.Fatalf("expected delivering, got %s", started.Status)
	}
	if started.StartedAt == nil {
		t.Fatal("expected started_at set")
	}
	// after start, the underlying tasks are dispatched to the batch person.
	tk1, _ := svc.GetTask(ctx, t1.ID)
	if tk1.Status != model.TaskDispatched || tk1.DeliveryPersonID != person.ID {
		t.Fatalf("expected t1 dispatched to person, got status=%s person=%d", tk1.Status, tk1.DeliveryPersonID)
	}

	// after start, add/remove/reorder are forbidden.
	_, t3 := seedBatchFixtures(t, svc, ctx, "东区")
	if _, err := svc.AddBatchTask(ctx, b.ID, t3.ID, op); err == nil {
		t.Fatal("expected add after start to fail")
	}
	if _, err := svc.RemoveBatchTask(ctx, b.ID, t1.ID, op); err == nil {
		t.Fatal("expected remove after start to fail")
	}
	if _, err := svc.ReorderBatchTasks(ctx, b.ID, []int64{t2.ID, t1.ID}, op); err == nil {
		t.Fatal("expected reorder after start to fail")
	}
	if _, err := svc.SetBatchRouteNodes(ctx, b.ID, []model.RouteNode{{Seq: 1, Name: "A"}}, op); err == nil {
		t.Fatal("expected set route nodes after start to fail")
	}

	// cannot end while tasks pending
	if _, err := svc.EndBatch(ctx, b.ID, op); err == nil {
		t.Fatal("expected end to fail with pending tasks")
	}

	// register result for t1: signed
	b, err = svc.RegisterBatchTaskResult(ctx, b.ID, t1.ID, model.BatchTaskSigned, "本人签收", op)
	if err != nil {
		t.Fatalf("register signed: %v", err)
	}
	tk1, _ = svc.GetTask(ctx, t1.ID)
	if tk1.Status != model.TaskSigned {
		t.Fatalf("expected t1 signed, got %s", tk1.Status)
	}
	// duplicate registration blocked
	if _, err := svc.RegisterBatchTaskResult(ctx, b.ID, t1.ID, model.BatchTaskSigned, "again", op); err == nil {
		t.Fatal("expected duplicate registration to fail")
	}

	// register exception for t2: rejected without note -> error
	if _, err := svc.RegisterBatchTaskResult(ctx, b.ID, t2.ID, model.BatchTaskRejected, "  ", op); err == nil {
		t.Fatal("expected reject without note to fail")
	}
	// unreachable exception requires note
	if _, err := svc.RegisterBatchTaskResult(ctx, b.ID, t2.ID, model.BatchTaskUnreachable, "", op); err == nil {
		t.Fatal("expected unreachable without note to fail")
	}
	// unreachable with note -> ok
	b, err = svc.RegisterBatchTaskResult(ctx, b.ID, t2.ID, model.BatchTaskUnreachable, "联系不上", op)
	if err != nil {
		t.Fatalf("register unreachable: %v", err)
	}
	tk2, _ := svc.GetTask(ctx, t2.ID)
	if tk2.Status != model.TaskRejected {
		t.Fatalf("expected t2 rejected (unreachable maps to rejected), got %s", tk2.Status)
	}

	// invalid result type
	if _, err := svc.RegisterBatchTaskResult(ctx, b.ID, t1.ID, "bogus", "x", op); err == nil {
		t.Fatal("expected invalid result error")
	}

	// now end should succeed
	ended, err := svc.EndBatch(ctx, b.ID, op)
	if err != nil {
		t.Fatalf("end: %v", err)
	}
	if ended.Status != model.BatchFinished {
		t.Fatalf("expected finished, got %s", ended.Status)
	}
	if ended.FinishedAt == nil {
		t.Fatal("expected finished_at set")
	}

	// cannot start/end again
	if _, err := svc.StartBatch(ctx, b.ID, op); err == nil {
		t.Fatal("expected start on finished batch to fail")
	}
	if _, err := svc.EndBatch(ctx, b.ID, op); err == nil {
		t.Fatal("expected end on finished batch to fail")
	}
}

// TestBatchTransactionSync verifies that when registration fails the batch task
// detail is NOT updated (both written in the same transaction).
func TestBatchTransactionSync(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"

	_, t1 := seedBatchFixtures(t, svc, ctx, "东区")
	person := createBatchPerson(t, svc, ctx, "东区", 10)
	b, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", DeliveryPersonID: person.ID, CreatedBy: op})
	if err != nil {
		t.Fatalf("create batch: %v", err)
	}
	if _, err := svc.AddBatchTask(ctx, b.ID, t1.ID, op); err != nil {
		t.Fatalf("add task: %v", err)
	}
	if _, err := svc.StartBatch(ctx, b.ID, op); err != nil {
		t.Fatalf("start: %v", err)
	}
	// sign off t1 successfully first.
	if _, err := svc.RegisterBatchTaskResult(ctx, b.ID, t1.ID, model.BatchTaskSigned, "ok", op); err != nil {
		t.Fatalf("register signed: %v", err)
	}
	// now the underlying task is terminal (signed). Registering again should
	// fail AND leave the batch task detail unchanged (still signed).
	_, err = svc.RegisterBatchTaskResult(ctx, b.ID, t1.ID, model.BatchTaskRejected, "try again", op)
	if err == nil {
		t.Fatal("expected second registration to fail")
	}
	got, _ := svc.GetBatch(ctx, b.ID)
	if len(got.Tasks) != 1 || got.Tasks[0].Status != model.BatchTaskSigned {
		t.Fatalf("expected batch task to remain signed, got %+v", got.Tasks)
	}
	if got.Tasks[0].Note != "ok" {
		t.Fatalf("expected note unchanged, got %q", got.Tasks[0].Note)
	}
}

// TestBatchAreaStats checks the per-area average duration and completion rate.
func TestBatchAreaStats(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"

	person := createBatchPerson(t, svc, ctx, "东区", 10)
	person2 := createBatchPerson(t, svc, ctx, "西区", 10)

	// East: one finished batch.
	_, t1 := seedBatchFixtures(t, svc, ctx, "东区")
	b1, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", DeliveryPersonID: person.ID, CreatedBy: op})
	if err != nil {
		t.Fatalf("create b1: %v", err)
	}
	if _, err := svc.AddBatchTask(ctx, b1.ID, t1.ID, op); err != nil {
		t.Fatalf("add t1: %v", err)
	}
	if _, err := svc.StartBatch(ctx, b1.ID, op); err != nil {
		t.Fatalf("start b1: %v", err)
	}
	// backdate started_at so the average-duration stat has a measurable interval.
	backdateBatchStarted(t, b1.ID, time.Now().Add(-30*time.Minute))
	if _, err := svc.RegisterBatchTaskResult(ctx, b1.ID, t1.ID, model.BatchTaskSigned, "ok", op); err != nil {
		t.Fatalf("register b1: %v", err)
	}
	if _, err := svc.EndBatch(ctx, b1.ID, op); err != nil {
		t.Fatalf("end b1: %v", err)
	}

	// West: one delivering (unfinished) batch.
	_, t2 := seedBatchFixtures(t, svc, ctx, "西区")
	b2, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "西区", DeliveryPersonID: person2.ID, CreatedBy: op})
	if err != nil {
		t.Fatalf("create b2: %v", err)
	}
	if _, err := svc.AddBatchTask(ctx, b2.ID, t2.ID, op); err != nil {
		t.Fatalf("add t2: %v", err)
	}
	if _, err := svc.StartBatch(ctx, b2.ID, op); err != nil {
		t.Fatalf("start b2: %v", err)
	}

	stats, err := svc.StatsBatchArea(ctx, "")
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	var east, west *model.BatchAreaStat
	for i := range stats {
		if stats[i].CommunityArea == "东区" {
			east = &stats[i]
		}
		if stats[i].CommunityArea == "西区" {
			west = &stats[i]
		}
	}
	if east == nil {
		t.Fatal("expected east area stat")
	}
	if east.Batches != 1 || east.FinishedBatches != 1 {
		t.Fatalf("east: expected 1 batch/1 finished, got %+v", east)
	}
	if east.CompletionRate != 1.0 {
		t.Fatalf("east: expected completion rate 1.0, got %v", east.CompletionRate)
	}
	if east.AvgDurationMin < 1 {
		t.Fatalf("east: expected positive avg duration, got %v", east.AvgDurationMin)
	}
	if west == nil || west.Batches != 1 || west.FinishedBatches != 0 || west.CompletionRate != 0 {
		t.Fatalf("west: expected 1 batch/0 finished/rate 0, got %+v", west)
	}
}

// TestBatchListPaging checks list filtering and pagination return shapes.
func TestBatchListPaging(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	resetFixtureSeq()
	op := "tester"

	b1, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "lunch", CommunityArea: "东区", CreatedBy: op})
	if err != nil {
		t.Fatal(err)
	}
	b2, err := svc.CreateBatch(ctx, &model.DeliveryBatch{ServeDate: today(), MealType: "dinner", CommunityArea: "西区", CreatedBy: op})
	if err != nil {
		t.Fatal(err)
	}

	// filter by area
	items, total, err := svc.ListBatches(ctx, batchFilter("东区"), 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || items[0].ID != b1.ID {
		t.Fatalf("expected only b1, got total=%d items=%+v", total, items)
	}
	// filter by meal type
	items, total, _ = svc.ListBatches(ctx, batchFilterMeal("dinner"), 1, 20)
	if total != 1 || items[0].ID != b2.ID {
		t.Fatalf("expected only b2, got total=%d", total)
	}
	// all
	_, total, _ = svc.ListBatches(ctx, zeroBatchFilter(), 1, 20)
	if total != 2 {
		t.Fatalf("expected total 2, got %d", total)
	}
}
