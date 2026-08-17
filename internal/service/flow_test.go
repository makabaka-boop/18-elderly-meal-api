package service_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"elderly-meal-api/internal/migrate"
	"elderly-meal-api/internal/model"
	"elderly-meal-api/internal/response"
	"elderly-meal-api/internal/service"
	"elderly-meal-api/internal/store"
)

var tableNames = []string{
	"delivery_route_nodes", "delivery_batch_tasks", "delivery_batches",
	"sign_offs", "delivery_tasks", "orders", "dish_tags", "dishes",
	"menus", "elder_tags", "elders", "delivery_persons", "dietary_tags", "operation_logs",
}

func setupService(t *testing.T) *service.Service {
	t.Helper()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN not set; skipping DB flow test")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Skipf("db not reachable: %v", err)
	}
	if err := migrate.Run(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, tbl := range tableNames {
		if _, err := db.ExecContext(ctx, "TRUNCATE TABLE "+tbl); err != nil {
			// fall back to delete if truncate is blocked
			if _, err := db.ExecContext(ctx, "DELETE FROM "+tbl); err != nil {
				t.Fatalf("clear %s: %v", tbl, err)
			}
		}
	}
	return service.New(store.New(db))
}

func today() string { return time.Now().Format("2006-01-02") }

// TestOrderFlow exercises the full create -> confirm -> dispatch -> sign-off
// lifecycle plus validation rules and state-transition guards.
func TestOrderFlow(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	// tags: seafood as an allergy marker on dishes
	seafood := &model.Tag{Name: "seafood", Kind: "allergy"}
	if err := svc.CreateTag(ctx, seafood); err != nil {
		t.Fatalf("create tag: %v", err)
	}

	// elder with a seafood restriction
	elder := &model.Elder{Name: "张奶奶", Phone: "13800138000", Address: "幸福路1号", CommunityArea: "东片区", TagIDs: []int64{seafood.ID}}
	if err := svc.CreateElder(ctx, elder); err != nil {
		t.Fatalf("create elder: %v", err)
	}

	// menu with a seafood dish -> ordering should be blocked by dietary conflict
	menuBad := &model.Menu{ServeDate: today(), MealType: "lunch", Dishes: []model.Dish{{Name: "红烧鱼", AllergyTags: []int64{seafood.ID}}}}
	if err := svc.CreateMenu(ctx, menuBad); err != nil {
		t.Fatalf("create menu: %v", err)
	}
	err := svc.CreateOrder(ctx, &model.Order{ElderID: elder.ID, MenuID: menuBad.ID, Portions: 1, CreatedBy: op})
	if err == nil {
		t.Fatal("expected dietary conflict error, got nil")
	}
	if be, ok := err.(*response.BizError); !ok || be.Code != response.CodeDietConflict {
		t.Fatalf("expected diet conflict code, got %v", err)
	}

	// menu with a safe dish -> ordering should succeed
	menu := &model.Menu{ServeDate: today(), MealType: "dinner", Dishes: []model.Dish{{Name: "青菜豆腐", AllergyTags: []int64{}}}}
	if err := svc.CreateMenu(ctx, menu); err != nil {
		t.Fatalf("create menu: %v", err)
	}

	// portion validation
	// portion validation
	for _, p := range []int{0, 11} {
		if err := svc.CreateOrder(ctx, &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: p, CreatedBy: op}); err == nil {
			t.Fatalf("expected portion error for %d", p)
		}
	}

	order := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 2, CreatedBy: op, Note: "少盐"}
	if err := svc.CreateOrder(ctx, order); err != nil {
		t.Fatalf("create order: %v", err)
	}

	// confirm creates a task
	confirmed, err := svc.ConfirmOrder(ctx, order.ID, op)
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if confirmed.Status != model.OrderConfirmed {
		t.Fatalf("expected confirmed status, got %s", confirmed.Status)
	}
	task, err := svc.GetTaskByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if task.Status != model.TaskPending {
		t.Fatalf("expected pending task, got %s", task.Status)
	}

	// re-confirm is rejected
	if _, err := svc.ConfirmOrder(ctx, order.ID, op); err == nil {
		t.Fatal("expected re-confirm to fail")
	}

	// delivery person + dispatch
	person := &model.DeliveryPerson{Name: "李骑手", Phone: "13900139000", CommunityArea: "东片区"}
	if err := svc.CreateDeliveryPerson(ctx, person); err != nil {
		t.Fatalf("create person: %v", err)
	}
	if _, err := svc.DispatchTask(ctx, task.ID, person.ID, op); err != nil {
		t.Fatalf("dispatch: %v", err)
	}

	// sign off successfully
	so := &model.SignOff{TaskID: task.ID, SignMethod: "face", Result: model.SignSigned, Note: "本人签收"}
	if _, err := svc.SignOff(ctx, so, op); err != nil {
		t.Fatalf("sign off: %v", err)
	}
	// duplicate sign-off is blocked
	if _, err := svc.SignOff(ctx, &model.SignOff{TaskID: task.ID, SignMethod: "face", Result: model.SignSigned}, op); err == nil {
		t.Fatal("expected duplicate sign-off to fail")
	}
}

// TestRejectFlow verifies that a rejection requires a reason and a rejected task
// can be re-dispatched.
func TestRejectFlow(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "王爷爷", Phone: "13700137000", Address: "和平路2号", CommunityArea: "西片区"}
	if err := svc.CreateElder(ctx, elder); err != nil {
		t.Fatal(err)
	}
	menu := &model.Menu{ServeDate: today(), MealType: "lunch", Dishes: []model.Dish{{Name: "排骨汤"}}}
	if err := svc.CreateMenu(ctx, menu); err != nil {
		t.Fatal(err)
	}
	order := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
	if err := svc.CreateOrder(ctx, order); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ConfirmOrder(ctx, order.ID, op); err != nil {
		t.Fatal(err)
	}
	task, _ := svc.GetTaskByOrder(ctx, order.ID)
	person := &model.DeliveryPerson{Name: "赵骑手", Phone: "13600136000", CommunityArea: "西片区"}
	svc.CreateDeliveryPerson(ctx, person)
	if _, err := svc.DispatchTask(ctx, task.ID, person.ID, op); err != nil {
		t.Fatal(err)
	}

	// reject without reason -> error
	if _, err := svc.SignOff(ctx, &model.SignOff{TaskID: task.ID, SignMethod: "photo", Result: model.SignRejected}, op); err == nil {
		t.Fatal("expected reject without reason to fail")
	}
	// reject with reason -> rejected
	if _, err := svc.SignOff(ctx, &model.SignOff{TaskID: task.ID, SignMethod: "photo", Result: model.SignRejected, RejectReason: "elder not home"}, op); err != nil {
		t.Fatalf("reject: %v", err)
	}
	// re-dispatch the rejected task
	person2 := &model.DeliveryPerson{Name: "孙骑手", Phone: "13500135000", CommunityArea: "西片区"}
	svc.CreateDeliveryPerson(ctx, person2)
	if _, err := svc.DispatchTask(ctx, task.ID, person2.ID, op); err != nil {
		t.Fatalf("redispatch: %v", err)
	}
}

// TestCancelAndDisabled checks cancel transitions and that disabled elders
// cannot place orders.
func TestCancelAndDisabled(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "刘奶奶", Phone: "13400134000", Address: "光明路3号", CommunityArea: "南片区"}
	if err := svc.CreateElder(ctx, elder); err != nil {
		t.Fatal(err)
	}
	menu := &model.Menu{ServeDate: today(), MealType: "breakfast", Dishes: []model.Dish{{Name: "小米粥"}}}
	if err := svc.CreateMenu(ctx, menu); err != nil {
		t.Fatal(err)
	}

	// cancel a pending order
	order := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
	if err := svc.CreateOrder(ctx, order); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CancelOrder(ctx, order.ID, op); err != nil {
		t.Fatalf("cancel pending: %v", err)
	}

	// cancel already cancelled
	if _, err := svc.CancelOrder(ctx, order.ID, op); err == nil {
		t.Fatal("expected double cancel to fail")
	}

	// disable elder, then ordering must fail
	elder.Status = model.StatusDisabled
	elder.UpdatedBy = op
	if err := svc.UpdateElder(ctx, elder); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateOrder(ctx, &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}); err == nil {
		t.Fatal("expected disabled elder to be blocked from ordering")
	}

	// stats smoke test
	if _, err := svc.StatsTodayMeals(ctx); err != nil {
		t.Fatalf("stats today meals: %v", err)
	}
	if _, err := svc.StatsDeliveryCompletion(ctx); err != nil {
		t.Fatalf("stats completion: %v", err)
	}
	if _, err := svc.StatsAreaSummary(ctx, today()); err != nil {
		t.Fatalf("stats area: %v", err)
	}
}

// TestMenuRules checks date and uniqueness validation for menus.
func TestMenuRules(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()

	// past date rejected
	past := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	if err := svc.CreateMenu(ctx, &model.Menu{ServeDate: past, MealType: "lunch", Dishes: []model.Dish{{Name: "x"}}}); err == nil {
		t.Fatal("expected past date to be rejected")
	}
	// invalid meal type
	if err := svc.CreateMenu(ctx, &model.Menu{ServeDate: today(), MealType: "snack", Dishes: []model.Dish{{Name: "x"}}}); err == nil {
		t.Fatal("expected invalid meal type to be rejected")
	}
	// duplicate enabled menu for same date+meal
	m1 := &model.Menu{ServeDate: today(), MealType: "lunch", Dishes: []model.Dish{{Name: "米饭"}}}
	if err := svc.CreateMenu(ctx, m1); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateMenu(ctx, &model.Menu{ServeDate: today(), MealType: "lunch", Dishes: []model.Dish{{Name: "面条"}}}); err == nil {
		t.Fatal("expected duplicate enabled menu to be rejected")
	}
}
