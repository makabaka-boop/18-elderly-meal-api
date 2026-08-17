package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"elderly-meal-api/internal/model"
	"elderly-meal-api/internal/response"
	"elderly-meal-api/internal/store"
)

// planToday returns today's date string.
func planToday() string { return time.Now().Format("2006-01-02") }

// planDate returns the date offset by n days from today.
func planDate(n int) string { return time.Now().AddDate(0, 0, n).Format("2006-01-02") }

func TestPlanValidation(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "周爷爷", Phone: "13700137001", Address: "和平路1号", CommunityArea: "南片区"}
	if err := svc.CreateElder(ctx, elder); err != nil {
		t.Fatal(err)
	}

	// disabled elder cannot have plans
	elder2 := &model.Elder{Name: "吴奶奶", Phone: "13700137002", Address: "和平路2号", CommunityArea: "南片区"}
	svc.CreateElder(ctx, elder2)
	elder2.Status = model.StatusDisabled
	elder2.UpdatedBy = op
	svc.UpdateElder(ctx, elder2)

	// date range: end before effective
	if err := svc.CreatePlan(ctx, &model.Plan{
		ElderID: elder.ID, EffectiveDate: planToday(), EndDate: planDate(-1),
		Weekdays: []int{1}, Meals: []model.PlanMeal{{MealType: "lunch", Portions: 1}},
		CreatedBy: op,
	}); err == nil {
		t.Fatal("expected end<effective to be rejected")
	}
	// effective in the past
	if err := svc.CreatePlan(ctx, &model.Plan{
		ElderID: elder.ID, EffectiveDate: planDate(-1), EndDate: planDate(1),
		Weekdays: []int{1}, Meals: []model.PlanMeal{{MealType: "lunch", Portions: 1}},
		CreatedBy: op,
	}); err == nil {
		t.Fatal("expected past effective_date to be rejected")
	}
	// empty weekdays
	if err := svc.CreatePlan(ctx, &model.Plan{
		ElderID: elder.ID, EffectiveDate: planToday(), EndDate: planDate(7),
		Weekdays: []int{}, Meals: []model.PlanMeal{{MealType: "lunch", Portions: 1}},
		CreatedBy: op,
	}); err == nil {
		t.Fatal("expected empty weekdays to be rejected")
	}
	// no meals
	if err := svc.CreatePlan(ctx, &model.Plan{
		ElderID: elder.ID, EffectiveDate: planToday(), EndDate: planDate(7),
		Weekdays: []int{1}, Meals: []model.PlanMeal{},
		CreatedBy: op,
	}); err == nil {
		t.Fatal("expected missing meals to be rejected")
	}
	// bad meal type
	if err := svc.CreatePlan(ctx, &model.Plan{
		ElderID: elder.ID, EffectiveDate: planToday(), EndDate: planDate(7),
		Weekdays: []int{1}, Meals: []model.PlanMeal{{MealType: "snack", Portions: 1}},
		CreatedBy: op,
	}); err == nil {
		t.Fatal("expected invalid meal type to be rejected")
	}
	// portions out of range
	if err := svc.CreatePlan(ctx, &model.Plan{
		ElderID: elder.ID, EffectiveDate: planToday(), EndDate: planDate(7),
		Weekdays: []int{1}, Meals: []model.PlanMeal{{MealType: "lunch", Portions: 0}},
		CreatedBy: op,
	}); err == nil {
		t.Fatal("expected portions 0 to be rejected")
	}
	if err := svc.CreatePlan(ctx, &model.Plan{
		ElderID: elder.ID, EffectiveDate: planToday(), EndDate: planDate(7),
		Weekdays: []int{1}, Meals: []model.PlanMeal{{MealType: "lunch", Portions: 11}},
		CreatedBy: op,
	}); err == nil {
		t.Fatal("expected portions 11 to be rejected")
	}
	// duplicate meal type
	if err := svc.CreatePlan(ctx, &model.Plan{
		ElderID: elder.ID, EffectiveDate: planToday(), EndDate: planDate(7),
		Weekdays: []int{1},
		Meals: []model.PlanMeal{
			{MealType: "lunch", Portions: 1},
			{MealType: "lunch", Portions: 2},
		},
		CreatedBy: op,
	}); err == nil {
		t.Fatal("expected duplicate meal type to be rejected")
	}
	// disabled elder
	if err := svc.CreatePlan(ctx, &model.Plan{
		ElderID: elder2.ID, EffectiveDate: planToday(), EndDate: planDate(7),
		Weekdays: []int{1}, Meals: []model.PlanMeal{{MealType: "lunch", Portions: 1}},
		CreatedBy: op,
	}); err == nil {
		t.Fatal("expected disabled elder to be rejected")
	}
	// elder not found
	if err := svc.CreatePlan(ctx, &model.Plan{
		ElderID: 99999, EffectiveDate: planToday(), EndDate: planDate(7),
		Weekdays: []int{1}, Meals: []model.PlanMeal{{MealType: "lunch", Portions: 1}},
		CreatedBy: op,
	}); err == nil {
		t.Fatal("expected missing elder to be rejected")
	}
}

// TestPlanLifecycle exercises create -> update -> pause -> resume -> archive and
// the paginated list query.
func TestPlanLifecycle(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "孙奶奶", Phone: "13700137010", Address: "光明路3号", CommunityArea: "东片区"}
	if err := svc.CreateElder(ctx, elder); err != nil {
		t.Fatal(err)
	}

	plan := &model.Plan{
		ElderID:       elder.ID,
		EffectiveDate: planToday(),
		EndDate:       planDate(14),
		Weekdays:      []int{1, 3, 5}, // Mon, Wed, Fri
		Meals: []model.PlanMeal{
			{MealType: "breakfast", Portions: 1, Note: "清淡"},
			{MealType: "lunch", Portions: 2},
		},
		DefaultNote: "少盐",
		CreatedBy:   op,
	}
	if err := svc.CreatePlan(ctx, plan); err != nil {
		t.Fatalf("create plan: %v", err)
	}
	if plan.ID == 0 {
		t.Fatal("plan id not set")
	}
	if plan.Status != model.PlanActive {
		t.Fatalf("expected active status, got %s", plan.Status)
	}

	// get back
	got, err := svc.GetPlan(ctx, plan.ID)
	if err != nil {
		t.Fatalf("get plan: %v", err)
	}
	if len(got.Meals) != 2 {
		t.Fatalf("expected 2 meals, got %d", len(got.Meals))
	}
	if len(got.Weekdays) != 3 || got.Weekdays[0] != 1 || got.Weekdays[2] != 5 {
		t.Fatalf("weekdays round-trip failed: %v", got.Weekdays)
	}

	// update: change weekdays and meals
	got.Weekdays = []int{2, 4} // Tue, Thu
	got.Meals = []model.PlanMeal{{MealType: "dinner", Portions: 3, Note: "加汤"}}
	got.DefaultNote = "少油"
	got.UpdatedBy = op
	if err := svc.UpdatePlan(ctx, got); err != nil {
		t.Fatalf("update plan: %v", err)
	}
	again, _ := svc.GetPlan(ctx, plan.ID)
	if len(again.Meals) != 1 || again.Meals[0].MealType != "dinner" {
		t.Fatalf("update did not replace meals: %+v", again.Meals)
	}
	if again.DefaultNote != "少油" {
		t.Fatalf("default note not updated: %s", again.DefaultNote)
	}
	if len(again.Weekdays) != 2 || again.Weekdays[0] != 2 {
		t.Fatalf("weekdays not updated: %v", again.Weekdays)
	}

	// pause then resume
	if err := svc.PausePlan(ctx, plan.ID, op); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if err := svc.PausePlan(ctx, plan.ID, op); err == nil {
		t.Fatal("double pause should fail")
	}
	if err := svc.ResumePlan(ctx, plan.ID, op); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if err := svc.ResumePlan(ctx, plan.ID, op); err == nil {
		t.Fatal("double resume should fail")
	}

	// list by status
	items, total, err := svc.ListPlans(ctx, store.PlanFilter{Status: model.PlanActive}, 1, 20)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("expected 1 active plan, got %d / %d", len(items), total)
	}
	// list by elder
	_, total2, _ := svc.ListPlans(ctx, store.PlanFilter{ElderID: elder.ID}, 1, 20)
	if total2 != 1 {
		t.Fatalf("expected 1 plan for elder, got %d", total2)
	}

	// archive
	if err := svc.ArchivePlan(ctx, plan.ID, op); err != nil {
		t.Fatalf("archive: %v", err)
	}
	// archived plan not in default list
	_, total3, _ := svc.ListPlans(ctx, store.PlanFilter{}, 1, 20)
	if total3 != 0 {
		t.Fatalf("expected 0 plans after archive, got %d", total3)
	}
}

func TestUpdateMissingOrArchivedPlanRejected(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "林奶奶", Phone: "13700137011", Address: "光明路4号", CommunityArea: "东片区"}
	if err := svc.CreateElder(ctx, elder); err != nil {
		t.Fatal(err)
	}
	iso, _ := model.ISOWeekday(planToday())
	update := &model.Plan{
		ID:            99999,
		ElderID:       elder.ID,
		EffectiveDate: planToday(),
		EndDate:       planDate(7),
		Weekdays:      []int{iso},
		Meals:         []model.PlanMeal{{MealType: "lunch", Portions: 1}},
		UpdatedBy:     op,
	}
	if err := svc.UpdatePlan(ctx, update); err == nil {
		t.Fatal("updating a missing plan should fail")
	} else if be, ok := err.(*response.BizError); !ok || be.Code != response.CodeNotFound {
		t.Fatalf("expected not found for missing plan, got %v", err)
	}

	update.ID = 0
	update.CreatedBy = op
	if err := svc.CreatePlan(ctx, update); err != nil {
		t.Fatal(err)
	}
	// Changing only meals is valid even when MySQL reports zero changed rows
	// for the meal_plans UPDATE itself.
	update.Meals = []model.PlanMeal{{MealType: "dinner", Portions: 2}}
	if err := svc.UpdatePlan(ctx, update); err != nil {
		t.Fatalf("meal-only update failed: %v", err)
	}
	if err := svc.ArchivePlan(ctx, update.ID, op); err != nil {
		t.Fatal(err)
	}
	update.Meals = []model.PlanMeal{{MealType: "breakfast", Portions: 3}}
	if err := svc.UpdatePlan(ctx, update); err == nil {
		t.Fatal("updating an archived plan should fail")
	} else if be, ok := err.(*response.BizError); !ok || be.Code != response.CodeNotFound {
		t.Fatalf("expected not found for archived plan, got %v", err)
	}
	got, err := svc.GetPlan(ctx, update.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Meals) != 1 || got.Meals[0].MealType != "dinner" {
		t.Fatalf("archived plan meals were unexpectedly replaced: %+v", got.Meals)
	}
}

// TestGenerateSuccessAndIdempotent creates a plan, publishes a matching menu, and
// generates orders for the date. A second generation must be idempotent.
func TestGenerateSuccessAndIdempotent(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "钱奶奶", Phone: "13700137020", Address: "幸福路5号", CommunityArea: "东片区"}
	if err := svc.CreateElder(ctx, elder); err != nil {
		t.Fatal(err)
	}

	// pick today's ISO weekday so the plan matches today
	iso, _ := model.ISOWeekday(planToday())
	plan := &model.Plan{
		ElderID:       elder.ID,
		EffectiveDate: planToday(),
		EndDate:       planDate(7),
		Weekdays:      []int{iso},
		Meals: []model.PlanMeal{
			{MealType: "breakfast", Portions: 1},
			{MealType: "lunch", Portions: 2},
		},
		DefaultNote: "少盐",
		CreatedBy:   op,
	}
	if err := svc.CreatePlan(ctx, plan); err != nil {
		t.Fatalf("create plan: %v", err)
	}

	// publish enabled menus for today's meals
	morning := &model.Menu{ServeDate: planToday(), MealType: "breakfast", Dishes: []model.Dish{{Name: "小米粥"}}}
	noon := &model.Menu{ServeDate: planToday(), MealType: "lunch", Dishes: []model.Dish{{Name: "红烧肉"}}}
	if err := svc.CreateMenu(ctx, morning); err != nil {
		t.Fatal(err)
	}
	if err := svc.CreateMenu(ctx, noon); err != nil {
		t.Fatal(err)
	}

	// generate for today
	res, err := svc.GenerateForDate(ctx, planToday(), op)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if res.Success != 2 {
		t.Fatalf("expected 2 success, got %+v", res)
	}
	if res.Total != 2 {
		t.Fatalf("expected total 2, got %d", res.Total)
	}
	// verify orders created
	orders, _, _ := svc.ListOrders(ctx, store.OrderFilter{ServeDate: planToday()}, 1, 50)
	if len(orders) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(orders))
	}
	// default note applied where meal had none
	for _, o := range orders {
		if o.Note != "少盐" {
			t.Fatalf("expected default note '少盐', got %q for %s", o.Note, o.MealType)
		}
	}

	// second generation is idempotent -> all skipped
	res2, _ := svc.GenerateForDate(ctx, planToday(), op)
	if res2.Success != 0 || res2.Skipped != 2 {
		t.Fatalf("expected 0 success 2 skipped on re-run, got %+v", res2)
	}
	// no duplicate orders created
	orders2, _, _ := svc.ListOrders(ctx, store.OrderFilter{ServeDate: planToday()}, 1, 50)
	if len(orders2) != 2 {
		t.Fatalf("expected still 2 orders after re-run, got %d", len(orders2))
	}
}

// TestGenerateSkippedMenuMissing checks that a plan with no enabled menu for the
// date+meal is skipped, and that publishing the menu later lets a retry succeed.
func TestGenerateSkippedMenuMissing(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "冯奶奶", Phone: "13700137030", Address: "和平路9号", CommunityArea: "西片区"}
	svc.CreateElder(ctx, elder)

	iso, _ := model.ISOWeekday(planToday())
	plan := &model.Plan{
		ElderID:       elder.ID,
		EffectiveDate: planToday(),
		EndDate:       planDate(7),
		Weekdays:      []int{iso},
		Meals:         []model.PlanMeal{{MealType: "dinner", Portions: 1}},
		CreatedBy:     op,
	}
	if err := svc.CreatePlan(ctx, plan); err != nil {
		t.Fatal(err)
	}

	// no dinner menu published yet -> skipped
	res, _ := svc.GenerateForDate(ctx, planToday(), op)
	if res.Skipped != 1 || res.Success != 0 {
		t.Fatalf("expected 1 skipped 0 success, got %+v", res)
	}
	if !strings.Contains(res.Items[0].Reason, "menu") {
		t.Fatalf("expected menu reason, got %q", res.Items[0].Reason)
	}

	// publish menu now and retry
	menu := &model.Menu{ServeDate: planToday(), MealType: "dinner", Dishes: []model.Dish{{Name: "面条"}}}
	if err := svc.CreateMenu(ctx, menu); err != nil {
		t.Fatal(err)
	}
	res2, _ := svc.GenerateForDate(ctx, planToday(), op)
	if res2.Success != 1 {
		t.Fatalf("expected 1 success on retry, got %+v", res2)
	}

	// third run is idempotent
	res3, _ := svc.GenerateForDate(ctx, planToday(), op)
	if res3.Success != 0 || res3.Skipped != 1 {
		t.Fatalf("expected idempotent skip on third run, got %+v", res3)
	}
}

// TestGenerateDietConflict checks that an elder's restriction tag colliding with
// the day's menu dishes skips that meal.
func TestGenerateDietConflict(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	seafood := &model.Tag{Name: "seafood", Kind: "allergy"}
	if err := svc.CreateTag(ctx, seafood); err != nil {
		t.Fatal(err)
	}
	elder := &model.Elder{
		Name: "蒋奶奶", Phone: "13700137040", Address: "光明路11号",
		CommunityArea: "南片区", TagIDs: []int64{seafood.ID},
	}
	if err := svc.CreateElder(ctx, elder); err != nil {
		t.Fatal(err)
	}

	iso, _ := model.ISOWeekday(planToday())
	plan := &model.Plan{
		ElderID:       elder.ID,
		EffectiveDate: planToday(),
		EndDate:       planDate(7),
		Weekdays:      []int{iso},
		Meals: []model.PlanMeal{
			{MealType: "lunch", Portions: 1},
		},
		CreatedBy: op,
	}
	if err := svc.CreatePlan(ctx, plan); err != nil {
		t.Fatal(err)
	}

	// a menu with a seafood dish -> dietary conflict, skipped
	menu := &model.Menu{
		ServeDate: planToday(), MealType: "lunch",
		Dishes: []model.Dish{{Name: "红烧鱼", AllergyTags: []int64{seafood.ID}}},
	}
	if err := svc.CreateMenu(ctx, menu); err != nil {
		t.Fatal(err)
	}
	res, _ := svc.GenerateForDate(ctx, planToday(), op)
	if res.Skipped != 1 || res.Success != 0 {
		t.Fatalf("expected 1 skipped (conflict), got %+v", res)
	}
	if !strings.Contains(res.Items[0].Reason, "dietary conflict") {
		t.Fatalf("expected dietary conflict reason, got %q", res.Items[0].Reason)
	}

	// no order created
	orders, _, _ := svc.ListOrders(ctx, store.OrderFilter{ServeDate: planToday()}, 1, 50)
	if len(orders) != 0 {
		t.Fatalf("expected 0 orders, got %d", len(orders))
	}
}

// TestGeneratePausedNotGenerated ensures paused plans do not generate orders and
// that resuming does not backfill past (already-passed) dates.
func TestGeneratePausedNotGenerated(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "沈奶奶", Phone: "13700137050", Address: "和平路15号", CommunityArea: "西片区"}
	svc.CreateElder(ctx, elder)

	iso, _ := model.ISOWeekday(planToday())
	plan := &model.Plan{
		ElderID:       elder.ID,
		EffectiveDate: planToday(),
		EndDate:       planDate(7),
		Weekdays:      []int{iso},
		Meals:         []model.PlanMeal{{MealType: "lunch", Portions: 1}},
		CreatedBy:     op,
	}
	svc.CreatePlan(ctx, plan)
	menu := &model.Menu{ServeDate: planToday(), MealType: "lunch", Dishes: []model.Dish{{Name: "米饭"}}}
	svc.CreateMenu(ctx, menu)

	// pause before generating
	if err := svc.PausePlan(ctx, plan.ID, op); err != nil {
		t.Fatal(err)
	}
	res, _ := svc.GenerateForDate(ctx, planToday(), op)
	if res.Total != 0 {
		t.Fatalf("paused plan should not generate, got %+v", res)
	}
	orders, _, _ := svc.ListOrders(ctx, store.OrderFilter{ServeDate: planToday()}, 1, 50)
	if len(orders) != 0 {
		t.Fatalf("expected 0 orders for paused plan, got %d", len(orders))
	}

	// resume and generate today -> succeeds (resume does not backfill, but today
	// is the same day so it generates normally)
	if err := svc.ResumePlan(ctx, plan.ID, op); err != nil {
		t.Fatal(err)
	}
	res2, _ := svc.GenerateForDate(ctx, planToday(), op)
	if res2.Success != 1 {
		t.Fatalf("expected 1 success after resume, got %+v", res2)
	}
}

// TestGenerateWeekdayMismatch checks that a plan whose weekday rule does not
// match the target date produces no items.
func TestGenerateWeekdayMismatch(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "韩奶奶", Phone: "13700137060", Address: "光明路20号", CommunityArea: "北片区"}
	svc.CreateElder(ctx, elder)

	iso, _ := model.ISOWeekday(planToday())
	nonMatch := iso%7 + 1 // a weekday guaranteed not equal to today
	if nonMatch == iso {
		nonMatch = iso%7 + 2
	}
	plan := &model.Plan{
		ElderID:       elder.ID,
		EffectiveDate: planToday(),
		EndDate:       planDate(7),
		Weekdays:      []int{nonMatch},
		Meals:         []model.PlanMeal{{MealType: "lunch", Portions: 1}},
		CreatedBy:     op,
	}
	svc.CreatePlan(ctx, plan)
	menu := &model.Menu{ServeDate: planToday(), MealType: "lunch", Dishes: []model.Dish{{Name: "米饭"}}}
	svc.CreateMenu(ctx, menu)

	res, _ := svc.GenerateForDate(ctx, planToday(), op)
	if res.Total != 0 {
		t.Fatalf("weekday mismatch should generate nothing, got %+v", res)
	}
}

// TestGenerateOutOfRange checks plans outside their date range are not processed.
func TestGenerateOutOfRange(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "杨奶奶", Phone: "13700137070", Address: "光明路25号", CommunityArea: "北片区"}
	svc.CreateElder(ctx, elder)

	iso, _ := model.ISOWeekday(planToday())
	// plan starts tomorrow, so today is out of range
	plan := &model.Plan{
		ElderID:       elder.ID,
		EffectiveDate: planDate(1),
		EndDate:       planDate(7),
		Weekdays:      []int{iso},
		Meals:         []model.PlanMeal{{MealType: "lunch", Portions: 1}},
		CreatedBy:     op,
	}
	svc.CreatePlan(ctx, plan)
	menu := &model.Menu{ServeDate: planToday(), MealType: "lunch", Dishes: []model.Dish{{Name: "米饭"}}}
	svc.CreateMenu(ctx, menu)

	res, _ := svc.GenerateForDate(ctx, planToday(), op)
	if res.Total != 0 {
		t.Fatalf("out-of-range plan should generate nothing, got %+v", res)
	}
}

// TestGeneratePastDateRejected ensures the caller cannot backfill past dates.
func TestGeneratePastDateRejected(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	_, err := svc.GenerateForDate(ctx, planDate(-1), "tester")
	if err == nil {
		t.Fatal("expected past date to be rejected")
	}
	if be, ok := err.(*response.BizError); !ok || be.Code != response.CodeInvalidParam {
		t.Fatalf("expected invalid param error, got %v", err)
	}
}

// TestStatsMealPlans checks active-plan count and the 7-day future meals estimate.
func TestStatsMealPlans(t *testing.T) {
	svc := setupService(t)
	ctx := context.Background()
	op := "tester"

	elder := &model.Elder{Name: "朱奶奶", Phone: "13700137080", Address: "光明路30号", CommunityArea: "北片区"}
	svc.CreateElder(ctx, elder)

	iso, _ := model.ISOWeekday(planToday())
	plan := &model.Plan{
		ElderID:       elder.ID,
		EffectiveDate: planToday(),
		EndDate:       planDate(6),
		Weekdays:      []int{iso},
		Meals: []model.PlanMeal{
			{MealType: "breakfast", Portions: 1},
			{MealType: "lunch", Portions: 2},
		},
		CreatedBy: op,
	}
	if err := svc.CreatePlan(ctx, plan); err != nil {
		t.Fatal(err)
	}

	stats, err := svc.StatsMealPlans(ctx)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.ActivePlans != 1 {
		t.Fatalf("expected 1 active plan, got %d", stats.ActivePlans)
	}
	if len(stats.FutureMeals) != 7 {
		t.Fatalf("expected 7 future days, got %d", len(stats.FutureMeals))
	}
	// today and the matching weekday 7 days out should both have meals
	if stats.FutureMeals[0].Total != 3 {
		t.Fatalf("expected 3 portions today, got %d", stats.FutureMeals[0].Total)
	}
	if stats.FutureMeals[0].Meals[0].MealType != "breakfast" {
		t.Fatalf("expected breakfast first, got %s", stats.FutureMeals[0].Meals[0].MealType)
	}

	// pause -> no longer counts as active
	svc.PausePlan(ctx, plan.ID, op)
	stats2, _ := svc.StatsMealPlans(ctx)
	if stats2.ActivePlans != 0 {
		t.Fatalf("expected 0 active after pause, got %d", stats2.ActivePlans)
	}
	for _, d := range stats2.FutureMeals {
		if d.Total != 0 {
			t.Fatalf("expected 0 portions after pause on %s, got %d", d.Date, d.Total)
		}
	}
}
