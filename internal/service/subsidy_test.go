package service_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"

	"elderly-meal-api/internal/model"
	"elderly-meal-api/internal/response"
	"elderly-meal-api/internal/service"
	"elderly-meal-api/internal/store"
)

// monthOf returns the YYYY-MM month for a YYYY-MM-DD date.
func monthOf(date string) string { return date[:7] }

// makeElder creates and returns an elder with the given area and tag ids.
func makeElder(t *testing.T, svc *service.Service, ctx context.Context, name, area string, tagIDs []int64) *model.Elder {
	t.Helper()
	phone := fmt.Sprintf("139%07d0", phoneSeq())
	e := &model.Elder{Name: name, Phone: phone, Address: "addr-" + name, CommunityArea: area, TagIDs: tagIDs}
	if err := svc.CreateElder(ctx, e); err != nil {
		t.Fatalf("create elder: %v", err)
	}
	return e
}

// phoneSeq returns a monotonic counter for unique phone numbers. Using a
// counter (not a random source) keeps tests deterministic.
var phoneCounter int64

func phoneSeq() int64 { return phoneCounterAdd() }

func phoneCounterAdd() int64 {
	// package-level var increment; tests run sequentially per function but the
	// concurrency test uses the same prefix only for elder creation, not orders.
	phoneCounter++
	return phoneCounter
}

// makeMenu creates an enabled menu for today with unit_price and a single dish.
func makeMenu(t *testing.T, svc *service.Service, ctx context.Context, meal string, unitPrice int) *model.Menu {
	t.Helper()
	m := &model.Menu{ServeDate: today(), MealType: meal, UnitPrice: unitPrice, Dishes: []model.Dish{{Name: "dish-" + meal}}}
	if err := svc.CreateMenu(ctx, m); err != nil {
		t.Fatalf("create menu: %v", err)
	}
	return m
}

// makeRule creates and returns an enabled subsidy rule.
func makeRule(t *testing.T, svc *service.Service, ctx context.Context, name, area string, tagID int64, perPortion, cap int) *model.SubsidyRule {
	t.Helper()
	r := &model.SubsidyRule{Name: name, CommunityArea: area, TagID: tagID, DeductionPerPortion: perPortion, MonthlyCap: cap}
	if err := svc.CreateSubsidyRule(ctx, r); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	return r
}

// openAccount opens a subsidy account for the given elder and month.
func openAccount(t *testing.T, svc *service.Service, ctx context.Context, elderID int64, month string, total int) *model.SubsidyAccount {
	t.Helper()
	a := &model.SubsidyAccount{ElderID: elderID, Month: month, TotalAmount: total}
	if err := svc.OpenSubsidyAccount(ctx, a); err != nil {
		t.Fatalf("open account: %v", err)
	}
	return a
}

// TestSubsidyRuleMatching verifies that confirm matches an enabled rule by the
// elder's area and tags, computes the deductible (capped by order amount and
// remaining quota), and that a disabled rule or no account yields no subsidy.
func TestSubsidyRuleMatching(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	seafood := &model.Tag{Name: "seafood", Kind: "allergy"}
	svc.CreateTag(ctx, seafood)

	// Two elders: one in 东片区 with the seafood tag, one in 西片区 with no tags.
	elderEast := makeElder(t, svc, ctx, "east", "东片区", []int64{seafood.ID})
	elderWest := makeElder(t, svc, ctx, "west", "西片区", nil)

	// Rule for 东片区 + seafood tag: 300/portion, cap 2000.
	makeRule(t, svc, ctx, "east-seafood", "东片区", seafood.ID, 300, 2000)
	// Rule for 西片区 all-tags (tag_id=0): 200/portion, cap 1000.
	ruleWest := makeRule(t, svc, ctx, "west-all", "西片区", 0, 200, 1000)

	menu := makeMenu(t, svc, ctx, "lunch", 1000) // 1000 cents/portion

	// East elder with a matching account.
	accEast := openAccount(t, svc, ctx, elderEast.ID, monthOf(today()), 2000)
	// West elder with a matching account.
	openAccount(t, svc, ctx, elderWest.ID, monthOf(today()), 1000)

	// East: 2 portions, original 2000, deduction 300*2=600 <= 2000 and <= remaining 2000.
	oEast := &model.Order{ElderID: elderEast.ID, MenuID: menu.ID, Portions: 2, CreatedBy: op}
	if err := svc.CreateOrder(ctx, oEast); err != nil {
		t.Fatalf("create order: %v", err)
	}
	confirmed, err := svc.ConfirmOrder(ctx, oEast.ID, op)
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if confirmed.SubsidyAmount != 600 {
		t.Fatalf("east subsidy = %d, want 600", confirmed.SubsidyAmount)
	}
	if confirmed.PayableAmount != 1400 {
		t.Fatalf("east payable = %d, want 1400", confirmed.PayableAmount)
	}
	if confirmed.SubsidyAccountID != accEast.ID {
		t.Fatalf("east account id mismatch")
	}

	// West: 3 portions, original 3000, deduction 200*3=600 <= 3000 and <= remaining 1000.
	oWest := &model.Order{ElderID: elderWest.ID, MenuID: menu.ID, Portions: 3, CreatedBy: op}
	svc.CreateOrder(ctx, oWest)
	confirmed, err = svc.ConfirmOrder(ctx, oWest.ID, op)
	if err != nil {
		t.Fatalf("confirm west: %v", err)
	}
	if confirmed.SubsidyAmount != 600 {
		t.Fatalf("west subsidy = %d, want 600", confirmed.SubsidyAmount)
	}

	// Disable the west rule; a new west order should get no subsidy.
	if err := svc.SetSubsidyRuleStatus(ctx, ruleWest.ID, model.StatusDisabled, op); err != nil {
		t.Fatalf("disable rule: %v", err)
	}
	oWest2 := &model.Order{ElderID: elderWest.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
	svc.CreateOrder(ctx, oWest2)
	confirmed, err = svc.ConfirmOrder(ctx, oWest2.ID, op)
	if err != nil {
		t.Fatalf("confirm west2: %v", err)
	}
	if confirmed.SubsidyAmount != 0 {
		t.Fatalf("disabled-rule subsidy = %d, want 0", confirmed.SubsidyAmount)
	}

	// Verify the freeze txn was written.
	txns, total, err := svc.ListSubsidyTxns(ctx, accEast.ID, 0, "", model.TxnFreeze, 1, 20)
	if err != nil {
		t.Fatalf("list txns: %v", err)
	}
	if total != 1 || txns[0].Amount != -600 {
		t.Fatalf("freeze txn = %v total %d, want one -600", txns, total)
	}
}

// TestSubsidyAmountCap verifies the deductible is capped by the order amount and
// the account remaining quota.
func TestSubsidyAmountCap(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := makeElder(t, svc, ctx, "cap", "南区", nil)
	// deduction 5000/portion but menu only 1000/portion and cap 3000.
	makeRule(t, svc, ctx, "south-all", "南区", 0, 5000, 3000)
	menu := makeMenu(t, svc, ctx, "dinner", 1000)
	// Account with only 1500 remaining quota.
	acc := openAccount(t, svc, ctx, elder.ID, monthOf(today()), 1500)

	// 1 portion: original 1000, deduction min(5000, 1000, 1500)=1000 (capped by order).
	o := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
	svc.CreateOrder(ctx, o)
	c, err := svc.ConfirmOrder(ctx, o.ID, op)
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if c.SubsidyAmount != 1000 {
		t.Fatalf("cap-by-order subsidy = %d, want 1000", c.SubsidyAmount)
	}
	if c.PayableAmount != 0 {
		t.Fatalf("payable = %d, want 0", c.PayableAmount)
	}

	// Second order: 1 portion, remaining is now 500; deduction min(5000,1000,500)=500.
	o2 := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
	svc.CreateOrder(ctx, o2)
	c2, err := svc.ConfirmOrder(ctx, o2.ID, op)
	if err != nil {
		t.Fatalf("confirm2: %v", err)
	}
	if c2.SubsidyAmount != 500 {
		t.Fatalf("cap-by-remaining subsidy = %d, want 500", c2.SubsidyAmount)
	}
	// Account frozen should equal 1000+500=1500 (full quota consumed).
	accAfter, _ := svc.GetSubsidyAccount(ctx, acc.ID)
	if accAfter.FrozenAmount != 1500 || accAfter.Remaining != 0 {
		t.Fatalf("account frozen=%d remaining=%d, want 1500/0", accAfter.FrozenAmount, accAfter.Remaining)
	}
}

// TestUniqueAccount verifies that opening a second account for the same elder
// and month is rejected.
func TestUniqueAccount(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()

	elder := makeElder(t, svc, ctx, "uniq", "北区", nil)
	m := monthOf(today())
	openAccount(t, svc, ctx, elder.ID, m, 1000)

	dup := &model.SubsidyAccount{ElderID: elder.ID, Month: m, TotalAmount: 500}
	err := svc.OpenSubsidyAccount(ctx, dup)
	if err == nil {
		t.Fatal("expected duplicate account error, got nil")
	}
	if be, ok := err.(*response.BizError); !ok || be.Code != response.CodeStateConflict {
		t.Fatalf("expected state conflict, got %v", err)
	}

	// A different month is allowed.
	if err := svc.OpenSubsidyAccount(ctx, &model.SubsidyAccount{ElderID: elder.ID, Month: "2099-01", TotalAmount: 500}); err != nil {
		t.Fatalf("open other month: %v", err)
	}
}

func TestOpenAccountRollsBackWhenOpenTxnFails(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	elder := makeElder(t, svc, ctx, "open-rollback", "北区", nil)
	month := monthOf(today())

	db, err := sql.Open("mysql", os.Getenv("TEST_DB_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DROP TRIGGER IF EXISTS fail_open_subsidy_txn`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER fail_open_subsidy_txn BEFORE INSERT ON subsidy_txns FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'injected open txn failure'`); err != nil {
		t.Fatal(err)
	}
	triggerPresent := true
	defer func() {
		if triggerPresent {
			_, _ = db.Exec(`DROP TRIGGER IF EXISTS fail_open_subsidy_txn`)
		}
	}()

	account := &model.SubsidyAccount{ElderID: elder.ID, Month: month, TotalAmount: 1000}
	if err := svc.OpenSubsidyAccount(ctx, account); err == nil {
		t.Fatal("expected injected open transaction failure")
	}
	if _, err := db.Exec(`DROP TRIGGER IF EXISTS fail_open_subsidy_txn`); err != nil {
		t.Fatal(err)
	}
	triggerPresent = false

	// The failed attempt must not leave an account behind, so retrying the same
	// elder and month succeeds instead of hitting the monthly unique key.
	retry := &model.SubsidyAccount{ElderID: elder.ID, Month: month, TotalAmount: 1000}
	if err := svc.OpenSubsidyAccount(ctx, retry); err != nil {
		t.Fatalf("retry after rolled-back open failed: %v", err)
	}
	_, total, err := svc.ListSubsidyTxns(ctx, retry.ID, 0, "", model.TxnOpen, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 {
		t.Fatalf("open transaction count = %d, want 1", total)
	}
}

// TestSubsidyFreezeReleaseWriteoff exercises the full lifecycle: confirm (freeze),
// cancel (release), and sign-off success (use) / reject (release).
func TestSubsidyFreezeReleaseWriteoff(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := makeElder(t, svc, ctx, "life", "中区", nil)
	makeRule(t, svc, ctx, "central-all", "中区", 0, 200, 5000)
	menu := makeMenu(t, svc, ctx, "lunch", 800)
	acc := openAccount(t, svc, ctx, elder.ID, monthOf(today()), 2000)
	person := &model.DeliveryPerson{Name: "骑手P", Phone: "13900000001", CommunityArea: "中区"}
	svc.CreateDeliveryPerson(ctx, person)

	// 1) Confirm -> cancel: subsidy frozen then released.
	o1 := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 2, CreatedBy: op} // orig 1600, ded 400
	svc.CreateOrder(ctx, o1)
	if _, err := svc.ConfirmOrder(ctx, o1.ID, op); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	accMid, _ := svc.GetSubsidyAccount(ctx, acc.ID)
	if accMid.FrozenAmount != 400 {
		t.Fatalf("frozen after confirm = %d, want 400", accMid.FrozenAmount)
	}
	if _, err := svc.CancelOrder(ctx, o1.ID, op); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	accAfterCancel, _ := svc.GetSubsidyAccount(ctx, acc.ID)
	if accAfterCancel.FrozenAmount != 0 || accAfterCancel.UsedAmount != 0 {
		t.Fatalf("after cancel frozen=%d used=%d, want 0/0", accAfterCancel.FrozenAmount, accAfterCancel.UsedAmount)
	}
	// Order subsidy cleared after cancel.
	o1DB, _ := svc.GetOrder(ctx, o1.ID)
	if o1DB.SubsidyAmount != 0 || o1DB.PayableAmount != 1600 {
		t.Fatalf("order after cancel subsidy=%d payable=%d, want 0/1600", o1DB.SubsidyAmount, o1DB.PayableAmount)
	}

	// 2) Confirm -> dispatch -> sign-off success: frozen -> used.
	o2 := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op} // orig 800, ded 200
	svc.CreateOrder(ctx, o2)
	svc.ConfirmOrder(ctx, o2.ID, op)
	task, _ := svc.GetTaskByOrder(ctx, o2.ID)
	svc.DispatchTask(ctx, task.ID, person.ID, op)
	if _, err := svc.SignOff(ctx, &model.SignOff{TaskID: task.ID, SignMethod: "face", Result: model.SignSigned}, op); err != nil {
		t.Fatalf("signoff: %v", err)
	}
	accAfterUse, _ := svc.GetSubsidyAccount(ctx, acc.ID)
	if accAfterUse.UsedAmount != 200 || accAfterUse.FrozenAmount != 0 {
		t.Fatalf("after sign used=%d frozen=%d, want 200/0", accAfterUse.UsedAmount, accAfterUse.FrozenAmount)
	}
	// Remaining unchanged by use (frozen converted to used).
	if accAfterUse.Remaining != 1800 {
		t.Fatalf("remaining after use = %d, want 1800", accAfterUse.Remaining)
	}
	o2DB, err := svc.GetOrder(ctx, o2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if o2DB.SubsidyAmount != 200 || o2DB.PayableAmount != 600 || o2DB.SubsidyAccountID != acc.ID {
		t.Fatalf("signed order lost subsidy history: subsidy=%d payable=%d account=%d", o2DB.SubsidyAmount, o2DB.PayableAmount, o2DB.SubsidyAccountID)
	}
	if o2DB.SubsidyTxnID != 0 {
		t.Fatalf("signed order still references freeze transaction %d", o2DB.SubsidyTxnID)
	}

	// 3) Confirm -> dispatch -> reject: frozen released, not counted as used.
	o3 := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 2, CreatedBy: op} // ded 400
	svc.CreateOrder(ctx, o3)
	svc.ConfirmOrder(ctx, o3.ID, op)
	task3, _ := svc.GetTaskByOrder(ctx, o3.ID)
	svc.DispatchTask(ctx, task3.ID, person.ID, op)
	if _, err := svc.SignOff(ctx, &model.SignOff{TaskID: task3.ID, SignMethod: "photo", Result: model.SignRejected, RejectReason: "not home"}, op); err != nil {
		t.Fatalf("reject: %v", err)
	}
	accAfterReject, _ := svc.GetSubsidyAccount(ctx, acc.ID)
	if accAfterReject.UsedAmount != 200 || accAfterReject.FrozenAmount != 0 {
		t.Fatalf("after reject used=%d frozen=%d, want 200/0", accAfterReject.UsedAmount, accAfterReject.FrozenAmount)
	}

	// Txn audit: open(1) + freeze(3) + release(2: cancel+reject) + use(1).
	_, openN, _ := svc.ListSubsidyTxns(ctx, acc.ID, 0, "", model.TxnOpen, 1, 50)
	_, freezeN, _ := svc.ListSubsidyTxns(ctx, acc.ID, 0, "", model.TxnFreeze, 1, 50)
	_, releaseN, _ := svc.ListSubsidyTxns(ctx, acc.ID, 0, "", model.TxnRelease, 1, 50)
	_, useN, _ := svc.ListSubsidyTxns(ctx, acc.ID, 0, "", model.TxnUse, 1, 50)
	if openN != 1 || freezeN != 3 || releaseN != 2 || useN != 1 {
		t.Fatalf("txn counts open=%d freeze=%d release=%d use=%d, want 1/3/2/1", openN, freezeN, releaseN, useN)
	}
}

// TestAccountFrozenBlocksSubsidy verifies that a frozen account cannot be used
// for new orders, while history is preserved.
func TestAccountFrozenBlocksSubsidy(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := makeElder(t, svc, ctx, "frz", "东区", nil)
	makeRule(t, svc, ctx, "east-all", "东区", 0, 200, 5000)
	menu := makeMenu(t, svc, ctx, "breakfast", 500)
	acc := openAccount(t, svc, ctx, elder.ID, monthOf(today()), 1000)

	// First order confirms with subsidy.
	o1 := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
	svc.CreateOrder(ctx, o1)
	c1, _ := svc.ConfirmOrder(ctx, o1.ID, op)
	if c1.SubsidyAmount != 200 {
		t.Fatalf("subsidy before freeze = %d, want 200", c1.SubsidyAmount)
	}

	// Freeze the account.
	if _, err := svc.SetSubsidyAccountStatus(ctx, acc.ID, model.SubsidyAccountFrozen, op); err != nil {
		t.Fatalf("freeze account: %v", err)
	}

	// Second order confirms WITHOUT subsidy (account frozen).
	o2 := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
	svc.CreateOrder(ctx, o2)
	c2, _ := svc.ConfirmOrder(ctx, o2.ID, op)
	if c2.SubsidyAmount != 0 {
		t.Fatalf("subsidy after freeze = %d, want 0", c2.SubsidyAmount)
	}

	// History (freeze txn from o1) is preserved.
	_, n, _ := svc.ListSubsidyTxns(ctx, acc.ID, 0, "", model.TxnFreeze, 1, 50)
	if n != 1 {
		t.Fatalf("history freeze txns = %d, want 1 (preserved)", n)
	}

	// Unfreezing allows subsidy again.
	svc.SetSubsidyAccountStatus(ctx, acc.ID, model.SubsidyAccountActive, op)
	o3 := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
	svc.CreateOrder(ctx, o3)
	c3, _ := svc.ConfirmOrder(ctx, o3.ID, op)
	if c3.SubsidyAmount != 200 {
		t.Fatalf("subsidy after unfreeze = %d, want 200", c3.SubsidyAmount)
	}
}

// TestSubsidyAdjustment verifies manual quota changes write adjust txns and that
// a decrease below used+frozen is refused.
func TestSubsidyAdjustment(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := makeElder(t, svc, ctx, "adj", "西区", nil)
	makeRule(t, svc, ctx, "west-all2", "西区", 0, 100, 5000)
	menu := makeMenu(t, svc, ctx, "lunch", 500)
	acc := openAccount(t, svc, ctx, elder.ID, monthOf(today()), 1000)
	person := &model.DeliveryPerson{Name: "骑手A", Phone: "13900000002", CommunityArea: "西区"}
	svc.CreateDeliveryPerson(ctx, person)

	// Increase quota by 500.
	if _, err := svc.AdjustSubsidyAccount(ctx, acc.ID, 500, "top up", op); err != nil {
		t.Fatalf("adjust up: %v", err)
	}
	accUp, _ := svc.GetSubsidyAccount(ctx, acc.ID)
	if accUp.TotalAmount != 1500 || accUp.Remaining != 1500 {
		t.Fatalf("after adjust up total=%d remaining=%d, want 1500/1500", accUp.TotalAmount, accUp.Remaining)
	}

	// Confirm+sign an order consuming 100 of used.
	o := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
	svc.CreateOrder(ctx, o)
	svc.ConfirmOrder(ctx, o.ID, op)
	task, _ := svc.GetTaskByOrder(ctx, o.ID)
	svc.DispatchTask(ctx, task.ID, person.ID, op)
	svc.SignOff(ctx, &model.SignOff{TaskID: task.ID, SignMethod: "code", Result: model.SignSigned}, op)
	// now: used=100, frozen=0, total=1500, remaining=1400

	// Decrease below used+frozen (1400) should be refused.
	if _, err := svc.AdjustSubsidyAccount(ctx, acc.ID, -1401, "too much", op); err == nil {
		t.Fatal("expected adjust below used+frozen to fail")
	}
	// Decrease to exactly used+frozen is allowed (remaining 0).
	if _, err := svc.AdjustSubsidyAccount(ctx, acc.ID, -1400, "drain", op); err != nil {
		t.Fatalf("adjust to zero: %v", err)
	}
	accDrain, _ := svc.GetSubsidyAccount(ctx, acc.ID)
	if accDrain.Remaining != 0 {
		t.Fatalf("after drain remaining = %d, want 0", accDrain.Remaining)
	}

	// Adjust txns count: top-up(+500) + drain(-1400) = 2 (the -1401 failed).
	_, n, _ := svc.ListSubsidyTxns(ctx, acc.ID, 0, "", model.TxnAdjust, 1, 50)
	if n != 2 {
		t.Fatalf("adjust txns = %d, want 2", n)
	}
}

// TestSubsidyConcurrency runs N concurrent confirms for the same account and
// verifies total frozen does not exceed the monthly quota and no order is
// double-frozen.
func TestSubsidyConcurrency(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := makeElder(t, svc, ctx, "conc", "北区", nil)
	// 150/portion, cap 5000. Account quota 1000 => at most 6 full deductions
	// (6*150=900), the 7th would exceed remaining.
	makeRule(t, svc, ctx, "north-all", "北区", 0, 150, 5000)
	menu := makeMenu(t, svc, ctx, "lunch", 300)
	openAccount(t, svc, ctx, elder.ID, monthOf(today()), 1000)

	const N = 12
	orders := make([]*model.Order, N)
	for i := 0; i < N; i++ {
		o := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
		if err := svc.CreateOrder(ctx, o); err != nil {
			t.Fatalf("create order %d: %v", i, err)
		}
		orders[i] = o
	}

	var wg sync.WaitGroup
	errs := make([]error, N)
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = svc.ConfirmOrder(ctx, orders[i].ID, op)
		}(i)
	}
	wg.Wait()

	// All confirms succeed (subsidy is best-effort: orders without remaining quota
	// still confirm with 0 subsidy).
	for i, err := range errs {
		if err != nil {
			t.Fatalf("confirm %d: %v", i, err)
		}
	}

	// Sum of frozen subsidy across all orders must not exceed the 1000 quota.
	totalFrozen := 0
	subsidized := 0
	for _, o := range orders {
		od, _ := svc.GetOrder(ctx, o.ID)
		if od.SubsidyAmount > 0 {
			totalFrozen += od.SubsidyAmount
			subsidized++
		}
	}
	if totalFrozen > 1000 {
		t.Fatalf("total frozen %d exceeds quota 1000", totalFrozen)
	}
	// 1000 / 150 = 6 full deductions (6*150=900), 7th would be 1000-900=100 < 150.
	if totalFrozen != 1000 {
		t.Fatalf("total frozen = %d, want exactly 1000 (quota fully used)", totalFrozen)
	}
	if subsidized != 7 {
		t.Fatalf("subsidized orders = %d, want 7", subsidized)
	}

	// No order was double-frozen (each has a distinct subsidy_txn_id or none).
	seen := map[int64]bool{}
	for _, o := range orders {
		od, _ := svc.GetOrder(ctx, o.ID)
		if od.SubsidyTxnID != 0 {
			if seen[od.SubsidyTxnID] {
				t.Fatalf("duplicate subsidy_txn_id %d", od.SubsidyTxnID)
			}
			seen[od.SubsidyTxnID] = true
		}
	}
}

// TestSubsidyStats verifies the monthly usage rate and adjustment statistics.
func TestSubsidyStats(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := makeElder(t, svc, ctx, "stat", "中区", nil)
	makeRule(t, svc, ctx, "central-all2", "中区", 0, 100, 5000)
	menu := makeMenu(t, svc, ctx, "lunch", 400)
	person := &model.DeliveryPerson{Name: "骑手S", Phone: "13900000003", CommunityArea: "中区"}
	svc.CreateDeliveryPerson(ctx, person)

	month := monthOf(today())
	acc := openAccount(t, svc, ctx, elder.ID, month, 1000) // total 1000
	// Manual adjustments: +200, -100 (net +100) -> total 1100.
	svc.AdjustSubsidyAccount(ctx, acc.ID, 200, "topup", op)
	svc.AdjustSubsidyAccount(ctx, acc.ID, -100, "trim", op)

	// Confirm+sign two orders: each ded 100 -> used 200.
	for i := 0; i < 2; i++ {
		o := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 1, CreatedBy: op}
		svc.CreateOrder(ctx, o)
		svc.ConfirmOrder(ctx, o.ID, op)
		task, _ := svc.GetTaskByOrder(ctx, o.ID)
		svc.DispatchTask(ctx, task.ID, person.ID, op)
		svc.SignOff(ctx, &model.SignOff{TaskID: task.ID, SignMethod: "face", Result: model.SignSigned}, op)
	}

	// Monthly usage: total_quota=1100, used=200, rate=200/1100.
	usage, err := svc.StatsSubsidyMonthlyUsage(ctx, month)
	if err != nil {
		t.Fatalf("monthly usage: %v", err)
	}
	if usage.TotalQuota != 1100 || usage.TotalUsed != 200 {
		t.Fatalf("usage total=%d used=%d, want 1100/200", usage.TotalQuota, usage.TotalUsed)
	}
	wantRate := float64(200) / float64(1100)
	if diff := usage.UsageRate - wantRate; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("usage rate = %v, want %v", usage.UsageRate, wantRate)
	}

	// Adjustment stat: 2 adjustments, 1 increase (+200), 1 reduction (-100), net +100.
	adj, err := svc.StatsSubsidyAdjustments(ctx, month)
	if err != nil {
		t.Fatalf("adjustments: %v", err)
	}
	if adj.AdjustmentCount != 2 || adj.IncreaseCount != 1 || adj.ReductionCount != 1 || adj.NetAmount != 100 {
		t.Fatalf("adjust stat = %+v, want count=2 inc=1 red=1 net=100", adj)
	}

	// Txn monthly summary lists all types present.
	summary, err := svc.SubsidyTxnMonthlySummary(ctx, 0, month)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	types := map[string]bool{}
	for _, it := range summary.Items {
		types[it.Type] = true
	}
	for _, want := range []string{model.TxnOpen, model.TxnAdjust, model.TxnFreeze, model.TxnUse} {
		if !types[want] {
			t.Fatalf("summary missing type %s: %+v", want, summary.Items)
		}
	}
}

// TestSubsidyNoFloats verifies all amount fields are integer cents (no float
// types on the order/account/rule/txn models).
func TestSubsidyNoFloats(t *testing.T) {
	// This is a compile-time guard: if any amount field became float, the
	// assignments below would fail to compile.
	var o model.Order
	o.UnitPrice = 1
	o.OriginalAmount = 1
	o.SubsidyAmount = 1
	o.PayableAmount = 1
	var m model.Menu
	m.UnitPrice = 1
	var r model.SubsidyRule
	r.DeductionPerPortion = 1
	r.MonthlyCap = 1
	var a model.SubsidyAccount
	a.TotalAmount = 1
	a.UsedAmount = 1
	a.FrozenAmount = 1
	var x model.SubsidyTxn
	x.Amount = 1
	x.BalanceAfter = 1
	_ = []int{o.UnitPrice, o.OriginalAmount, o.SubsidyAmount, o.PayableAmount, m.UnitPrice,
		r.DeductionPerPortion, r.MonthlyCap, a.TotalAmount, a.UsedAmount, a.FrozenAmount, x.Amount, x.BalanceAfter}
}

// TestSubsidyRuleOpenDerivesFromRule verifies that opening an account without
// total_amount derives the quota from the matched rule's monthly_cap.
func TestSubsidyRuleOpenDerivesFromRule(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()

	elder := makeElder(t, svc, ctx, "derive", "南区", nil)
	makeRule(t, svc, ctx, "south-all2", "南区", 0, 100, 2500)

	a := &model.SubsidyAccount{ElderID: elder.ID, Month: monthOf(today())} // no total_amount
	if err := svc.OpenSubsidyAccount(ctx, a); err != nil {
		t.Fatalf("open derived: %v", err)
	}
	if a.TotalAmount != 2500 {
		t.Fatalf("derived total = %d, want 2500 (rule cap)", a.TotalAmount)
	}
	// Open txn recorded with the derived amount.
	txns, _, _ := svc.ListSubsidyTxns(ctx, a.ID, 0, "", model.TxnOpen, 1, 5)
	if len(txns) != 1 || txns[0].Amount != 2500 {
		t.Fatalf("open txn = %+v, want amount 2500", txns)
	}
}

// TestSubsidyRuleValidation checks rule create/update validation.
func TestSubsidyRuleValidation(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()

	if err := svc.CreateSubsidyRule(ctx, &model.SubsidyRule{Name: "", DeductionPerPortion: 100, MonthlyCap: 1000}); err == nil {
		t.Fatal("expected empty name error")
	}
	if err := svc.CreateSubsidyRule(ctx, &model.SubsidyRule{Name: "r", DeductionPerPortion: 0, MonthlyCap: 1000}); err == nil {
		t.Fatal("expected zero deduction error")
	}
	if err := svc.CreateSubsidyRule(ctx, &model.SubsidyRule{Name: "r", DeductionPerPortion: 100, MonthlyCap: 0}); err == nil {
		t.Fatal("expected zero cap error")
	}
	r := &model.SubsidyRule{Name: "ok", CommunityArea: "X", DeductionPerPortion: 100, MonthlyCap: 1000}
	if err := svc.CreateSubsidyRule(ctx, r); err != nil {
		t.Fatalf("create valid: %v", err)
	}
	// Update with invalid values.
	if err := svc.UpdateSubsidyRule(ctx, &model.SubsidyRule{ID: r.ID, Name: "ok", DeductionPerPortion: -1, MonthlyCap: 1000}); err == nil {
		t.Fatal("expected negative deduction error")
	}
}

// TestSubsidyMenuDefaultPrice verifies old menus without unit_price default to 0
// and orders on them get no subsidy (free order), keeping backward compatibility.
func TestSubsidyMenuDefaultPrice(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := makeElder(t, svc, ctx, "def", "东区", nil)
	makeRule(t, svc, ctx, "east-all3", "东区", 0, 200, 5000)
	// Menu with zero unit price (old request default).
	menu := makeMenu(t, svc, ctx, "lunch", 0)
	openAccount(t, svc, ctx, elder.ID, monthOf(today()), 1000)

	o := &model.Order{ElderID: elder.ID, MenuID: menu.ID, Portions: 2, CreatedBy: op}
	if err := svc.CreateOrder(ctx, o); err != nil {
		t.Fatalf("create: %v", err)
	}
	if o.OriginalAmount != 0 || o.PayableAmount != 0 {
		t.Fatalf("zero-price order amounts = %d/%d, want 0/0", o.OriginalAmount, o.PayableAmount)
	}
	c, _ := svc.ConfirmOrder(ctx, o.ID, op)
	if c.SubsidyAmount != 0 {
		t.Fatalf("free-order subsidy = %d, want 0", c.SubsidyAmount)
	}
}

// TestSubsidyStoreErrQuotaInsufficient is a sanity check that the store-level
// freeze guard rejects over-quota freezes directly (used by concurrency safety).
func TestSubsidyStoreErrQuotaInsufficient(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()

	elder := makeElder(t, svc, ctx, "guard", "西区", nil)
	a := openAccount(t, svc, ctx, elder.ID, monthOf(today()), 300)

	db := svc.DB()
	// Freeze 200 ok.
	if err := store.FreezeSubsidy(ctx, db, a.ID, 200); err != nil {
		t.Fatalf("freeze 200: %v", err)
	}
	// Freeze 200 more would exceed remaining 100 -> ErrQuotaInsufficient.
	err := store.FreezeSubsidy(ctx, db, a.ID, 200)
	if err == nil || err != store.ErrQuotaInsufficient {
		t.Fatalf("freeze over-quota err = %v, want ErrQuotaInsufficient", err)
	}
	// Freeze 100 (exactly remaining) ok.
	if err := store.FreezeSubsidy(ctx, db, a.ID, 100); err != nil {
		t.Fatalf("freeze 100: %v", err)
	}
	_ = fmt.Sprintf("done")
}
