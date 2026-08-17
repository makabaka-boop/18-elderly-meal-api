package service

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"elderly-meal-api/internal/model"
	"elderly-meal-api/internal/response"
	"elderly-meal-api/internal/store"
)

type Service struct {
	store *store.Store
	db    *sql.DB
}

func New(st *store.Store) *Service { return &Service{store: st, db: st.DB()} }

func (s *Service) PingDB(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func todayStr() string { return time.Now().Format("2006-01-02") }

// ---------- dietary tags ----------

func (s *Service) CreateTag(ctx context.Context, t *model.Tag) error {
	t.Kind = normKind(t.Kind)
	if t.Name == "" {
		return response.ErrInvalidParam("tag name is required")
	}
	return store.CreateTag(ctx, s.db, t)
}

func (s *Service) GetTag(ctx context.Context, id int64) (*model.Tag, error) {
	t, err := store.GetTag(ctx, s.db, id)
	if err != nil {
		return nil, response.ErrNotFound("tag not found")
	}
	return t, nil
}

func (s *Service) UpdateTag(ctx context.Context, t *model.Tag) error {
	t.Kind = normKind(t.Kind)
	if t.Name == "" {
		return response.ErrInvalidParam("tag name is required")
	}
	if err := store.UpdateTag(ctx, s.db, t); err != nil {
		return response.ErrNotFound("tag not found")
	}
	return nil
}

func (s *Service) ArchiveTag(ctx context.Context, id int64) error {
	if err := store.ArchiveTag(ctx, s.db, id); err != nil {
		return response.ErrNotFound("tag not found")
	}
	return nil
}

func (s *Service) ListTags(ctx context.Context, name string, page, size int) ([]model.Tag, int64, error) {
	return store.ListTags(ctx, s.db, name, page, size)
}

func normKind(k string) string {
	if k != "allergy" {
		return "restriction"
	}
	return "allergy"
}

// ---------- elders ----------

func (s *Service) CreateElder(ctx context.Context, e *model.Elder) error {
	if err := validateElder(e); err != nil {
		return err
	}
	if e.Status == 0 {
		e.Status = model.StatusActive
	}
	return store.CreateElder(ctx, s.db, e)
}

func (s *Service) GetElder(ctx context.Context, id int64) (*model.Elder, error) {
	e, err := store.GetElder(ctx, s.db, id)
	if err != nil {
		return nil, response.ErrNotFound("elder not found")
	}
	return e, nil
}

func (s *Service) UpdateElder(ctx context.Context, e *model.Elder) error {
	if err := validateElder(e); err != nil {
		return err
	}
	if err := store.UpdateElder(ctx, s.db, e); err != nil {
		return response.ErrNotFound("elder not found")
	}
	store.LogOp(ctx, s.db, "elder", e.ID, "update", e.UpdatedBy, "")
	return nil
}

func (s *Service) ArchiveElder(ctx context.Context, id int64, operator string) error {
	if err := store.ArchiveElder(ctx, s.db, id); err != nil {
		return response.ErrNotFound("elder not found")
	}
	store.LogOp(ctx, s.db, "elder", id, "archive", operator, "")
	return nil
}

func (s *Service) ListElders(ctx context.Context, name, area string, status, page, size int) ([]model.Elder, int64, error) {
	return store.ListElders(ctx, s.db, name, area, status, page, size)
}

func validateElder(e *model.Elder) error {
	if strings.TrimSpace(e.Name) == "" {
		return response.ErrInvalidParam("name is required")
	}
	if !validPhone(e.Phone) {
		return response.ErrInvalidParam("phone is invalid")
	}
	if strings.TrimSpace(e.Address) == "" {
		return response.ErrInvalidParam("address is required")
	}
	if strings.TrimSpace(e.CommunityArea) == "" {
		return response.ErrInvalidParam("community_area is required")
	}
	return nil
}

// validPhone accepts digit strings of length 6 to 20, optionally prefixed with +.
func validPhone(p string) bool {
	p = strings.TrimSpace(p)
	if p == "" {
		return false
	}
	digits := 0
	for i, r := range p {
		switch {
		case r == '+' && i == 0:
		case r >= '0' && r <= '9':
			digits++
		default:
			return false
		}
	}
	return digits >= 6 && digits <= 20
}

// ---------- menus ----------

func (s *Service) CreateMenu(ctx context.Context, m *model.Menu) error {
	if err := validateMenu(m); err != nil {
		return err
	}
	if m.Status == 0 {
		m.Status = model.StatusActive
	}
	if m.Status == model.StatusActive {
		if id, _ := store.FindEnabledMenu(ctx, s.db, m.ServeDate, m.MealType); id != 0 {
			return response.NewBizError(response.CodeStateConflict, "an enabled menu already exists for this date and meal type")
		}
	}
	if err := store.CreateMenu(ctx, s.db, m); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, s.db, "menu", m.ID, "create", m.CreatedBy, m.MealType)
	return nil
}

func (s *Service) GetMenu(ctx context.Context, id int64) (*model.Menu, error) {
	m, err := store.GetMenu(ctx, s.db, id)
	if err != nil {
		return nil, response.ErrNotFound("menu not found")
	}
	return m, nil
}

func (s *Service) UpdateMenu(ctx context.Context, m *model.Menu) error {
	if err := validateMenu(m); err != nil {
		return err
	}
	if m.Status == model.StatusActive {
		if id, _ := store.FindEnabledMenu(ctx, s.db, m.ServeDate, m.MealType); id != 0 && id != m.ID {
			return response.NewBizError(response.CodeStateConflict, "an enabled menu already exists for this date and meal type")
		}
	}
	if err := store.UpdateMenu(ctx, s.db, m); err != nil {
		return response.ErrNotFound("menu not found")
	}
	return nil
}

func (s *Service) ArchiveMenu(ctx context.Context, id int64, operator string) error {
	if err := store.ArchiveMenu(ctx, s.db, id); err != nil {
		return response.ErrNotFound("menu not found")
	}
	store.LogOp(ctx, s.db, "menu", id, "archive", operator, "")
	return nil
}

func (s *Service) ListMenus(ctx context.Context, date, mealType string, status, page, size int) ([]model.Menu, int64, error) {
	return store.ListMenus(ctx, s.db, date, mealType, status, page, size)
}

func validateMenu(m *model.Menu) error {
	if !model.IsValidMealType(m.MealType) {
		return response.ErrInvalidParam("meal_type must be breakfast, lunch or dinner")
	}
	d, err := time.Parse("2006-01-02", m.ServeDate)
	if err != nil {
		return response.ErrInvalidParam("serve_date must be YYYY-MM-DD")
	}
	today, _ := time.Parse("2006-01-02", todayStr())
	if d.Before(today) {
		return response.ErrInvalidParam("serve_date must not be earlier than today")
	}
	if len(m.Dishes) == 0 {
		return response.ErrInvalidParam("menu must contain at least one dish")
	}
	for _, dish := range m.Dishes {
		if strings.TrimSpace(dish.Name) == "" {
			return response.ErrInvalidParam("dish name is required")
		}
	}
	return nil
}

// ---------- delivery persons ----------

func (s *Service) CreateDeliveryPerson(ctx context.Context, p *model.DeliveryPerson) error {
	if err := validatePerson(p); err != nil {
		return err
	}
	if p.Status == 0 {
		p.Status = model.StatusActive
	}
	return store.CreateDeliveryPerson(ctx, s.db, p)
}

func (s *Service) GetDeliveryPerson(ctx context.Context, id int64) (*model.DeliveryPerson, error) {
	p, err := store.GetDeliveryPerson(ctx, s.db, id)
	if err != nil {
		return nil, response.ErrNotFound("delivery person not found")
	}
	return p, nil
}

func (s *Service) UpdateDeliveryPerson(ctx context.Context, p *model.DeliveryPerson) error {
	if err := validatePerson(p); err != nil {
		return err
	}
	if err := store.UpdateDeliveryPerson(ctx, s.db, p); err != nil {
		return response.ErrNotFound("delivery person not found")
	}
	return nil
}

func (s *Service) ArchiveDeliveryPerson(ctx context.Context, id int64, operator string) error {
	if err := store.ArchiveDeliveryPerson(ctx, s.db, id); err != nil {
		return response.ErrNotFound("delivery person not found")
	}
	store.LogOp(ctx, s.db, "delivery_person", id, "archive", operator, "")
	return nil
}

func (s *Service) ListDeliveryPersons(ctx context.Context, name, area string, status, page, size int) ([]model.DeliveryPerson, int64, error) {
	return store.ListDeliveryPersons(ctx, s.db, name, area, status, page, size)
}

func validatePerson(p *model.DeliveryPerson) error {
	if strings.TrimSpace(p.Name) == "" {
		return response.ErrInvalidParam("name is required")
	}
	if !validPhone(p.Phone) {
		return response.ErrInvalidParam("phone is invalid")
	}
	if strings.TrimSpace(p.CommunityArea) == "" {
		return response.ErrInvalidParam("community_area is required")
	}
	return nil
}

// ---------- orders ----------

func (s *Service) CreateOrder(ctx context.Context, o *model.Order) error {
	if o.Portions < 1 || o.Portions > 10 {
		return response.NewBizError(response.CodePortionInvalid, "portions must be between 1 and 10")
	}
	elder, err := store.GetElder(ctx, s.db, o.ElderID)
	if err != nil {
		return response.ErrNotFound("elder not found")
	}
	if elder.Status != model.StatusActive {
		return response.NewBizError(response.CodeStateConflict, "archived or disabled elder cannot place orders")
	}
	menu, err := store.GetMenu(ctx, s.db, o.MenuID)
	if err != nil {
		return response.ErrNotFound("menu not found")
	}
	if menu.Status != model.StatusActive {
		return response.NewBizError(response.CodeMenuNotAvail, "menu is not enabled")
	}
	o.ServeDate = menu.ServeDate
	o.MealType = menu.MealType
	o.Status = model.OrderPending

	if conflicts := ConflictNames(elder.Tags, menu.Dishes); len(conflicts) > 0 {
		return response.NewBizError(response.CodeDietConflict,
			"dietary conflict: "+strings.Join(conflicts, ", "))
	}

	if err := store.CreateOrder(ctx, s.db, o); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, s.db, "order", o.ID, "create", o.CreatedBy,
		fmt.Sprintf("%s %s x%d", o.ServeDate, o.MealType, o.Portions))
	return nil
}

func (s *Service) GetOrder(ctx context.Context, id int64) (*model.Order, error) {
	o, err := store.GetOrder(ctx, s.db, id)
	if err != nil {
		return nil, response.ErrNotFound("order not found")
	}
	return o, nil
}

func (s *Service) UpdateOrder(ctx context.Context, o *model.Order) error {
	if o.Portions < 1 || o.Portions > 10 {
		return response.NewBizError(response.CodePortionInvalid, "portions must be between 1 and 10")
	}
	existing, err := store.GetOrder(ctx, s.db, o.ID)
	if err != nil {
		return response.ErrNotFound("order not found")
	}
	if existing.Status != model.OrderPending {
		return response.ErrState("only pending orders can be updated")
	}
	if err := store.UpdateOrderFields(ctx, s.db, o); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	return nil
}

func (s *Service) ListOrders(ctx context.Context, f store.OrderFilter, page, size int) ([]model.OrderDetail, int64, error) {
	return store.ListOrders(ctx, s.db, f, page, size)
}

// ConfirmOrder transitions an order from pending to confirmed and creates a
// delivery task in a single transaction.
func (s *Service) ConfirmOrder(ctx context.Context, id int64, operator string) (*model.Order, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()

	o, err := store.GetOrderForUpdate(ctx, tx, id)
	if err != nil {
		return nil, response.ErrNotFound("order not found")
	}
	if o.Status != model.OrderPending {
		return nil, response.ErrState("only pending orders can be confirmed")
	}
	task := &model.DeliveryTask{OrderID: o.ID, Status: model.TaskPending, CreatedBy: operator, UpdatedBy: operator}
	if err := store.CreateTask(ctx, tx, task); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	if err := store.SetOrderStatus(ctx, tx, id, model.OrderPending, model.OrderConfirmed, operator); err != nil {
		return nil, response.ErrState("order state changed, please retry")
	}
	store.LogOp(ctx, tx, "order", id, "confirm", operator, fmt.Sprintf("task:%d", task.ID))
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	o.Status = model.OrderConfirmed
	o.UpdatedBy = operator
	return o, nil
}

// CancelOrder cancels a pending or confirmed order. If a delivery task exists
// and is still pending dispatch, it is cancelled too. All within a transaction.
func (s *Service) CancelOrder(ctx context.Context, id int64, operator string) (*model.Order, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()

	o, err := store.GetOrderForUpdate(ctx, tx, id)
	if err != nil {
		return nil, response.ErrNotFound("order not found")
	}
	if o.Status == model.OrderCancelled {
		return nil, response.ErrState("order is already cancelled")
	}
	if o.Status == model.OrderConfirmed {
		t, err := store.GetTaskByOrder(ctx, tx, id)
		if err == nil && t.Status != model.TaskPending {
			return nil, response.ErrState("delivery already in progress, cannot cancel")
		}
		store.CancelTask(ctx, tx, id, operator)
	}
	if err := store.SetOrderStatus(ctx, tx, id, o.Status, model.OrderCancelled, operator); err != nil {
		return nil, response.ErrState("order state changed, please retry")
	}
	store.LogOp(ctx, tx, "order", id, "cancel", operator, "")
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	o.Status = model.OrderCancelled
	o.UpdatedBy = operator
	return o, nil
}

// ---------- delivery tasks ----------

func (s *Service) GetTask(ctx context.Context, id int64) (*model.DeliveryTask, error) {
	t, err := store.GetTask(ctx, s.db, id)
	if err != nil {
		return nil, response.ErrNotFound("task not found")
	}
	return t, nil
}

func (s *Service) GetTaskByOrder(ctx context.Context, orderID int64) (*model.DeliveryTask, error) {
	t, err := store.GetTaskByOrder(ctx, s.db, orderID)
	if err != nil {
		return nil, response.ErrNotFound("task not found")
	}
	return t, nil
}

func (s *Service) ListTasks(ctx context.Context, personID int64, status string, page, size int) ([]model.DeliveryTask, int64, error) {
	return store.ListTasks(ctx, s.db, personID, status, page, size)
}

// DispatchTask assigns a task to an enabled delivery person.
func (s *Service) DispatchTask(ctx context.Context, id, personID int64, operator string) (*model.DeliveryTask, error) {
	p, err := store.GetDeliveryPerson(ctx, s.db, personID)
	if err != nil || p.Status != model.StatusActive {
		return nil, response.NewBizError(response.CodeStateConflict, "delivery person is not enabled")
	}
	if err := store.DispatchTask(ctx, s.db, id, personID, operator); err != nil {
		return nil, response.ErrState("task cannot be dispatched (already signed, cancelled, or not found)")
	}
	store.LogOp(ctx, s.db, "task", id, "dispatch", operator, fmt.Sprintf("person:%d", personID))
	t, _ := store.GetTask(ctx, s.db, id)
	return t, nil
}

// SignOff records a sign-off or rejection for a dispatched task within a transaction.
func (s *Service) SignOff(ctx context.Context, sign *model.SignOff, operator string) (*model.SignOff, error) {
	if !model.IsValidSignMethod(sign.SignMethod) {
		return nil, response.ErrInvalidParam("sign_method must be face, photo, code or signature")
	}
	if sign.Result != model.SignSigned && sign.Result != model.SignRejected {
		return nil, response.ErrInvalidParam("result must be signed or rejected")
	}
	if sign.Result == model.SignRejected && strings.TrimSpace(sign.RejectReason) == "" {
		return nil, response.ErrInvalidParam("reject_reason is required for rejection")
	}
	if sign.SignTime.IsZero() {
		sign.SignTime = time.Now()
	}
	sign.Operator = operator

	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()

	taskStatus := model.TaskSigned
	if sign.Result == model.SignRejected {
		taskStatus = model.TaskRejected
	}
	if err := store.SetTaskStatus(ctx, tx, sign.TaskID, model.TaskDispatched, taskStatus, operator); err != nil {
		return nil, response.ErrState("task is not in dispatched state or has already been processed")
	}
	if err := store.CreateSignOff(ctx, tx, sign); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, tx, "task", sign.TaskID, "sign_off", operator, sign.Result)
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return sign, nil
}

func (s *Service) GetSignOff(ctx context.Context, taskID int64) (*model.SignOff, error) {
	so, err := store.GetSignOff(ctx, s.db, taskID)
	if err != nil {
		return nil, response.ErrNotFound("sign-off record not found")
	}
	return so, nil
}

// ---------- stats ----------

func (s *Service) StatsTodayMeals(ctx context.Context) (model.TodayMeals, error) {
	date := todayStr()
	meals, err := store.StatsTodayMeals(ctx, s.db, date)
	if err != nil {
		return model.TodayMeals{}, response.NewBizError(response.CodeDBError, err.Error())
	}
	total := 0
	for _, m := range meals {
		total += m.Portions
	}
	return model.TodayMeals{ServeDate: date, Meals: meals, Total: total}, nil
}

func (s *Service) StatsPendingTasks(ctx context.Context, page, size int) ([]model.DeliveryTask, int64, error) {
	return store.ListTasks(ctx, s.db, 0, model.TaskPending, page, size)
}

func (s *Service) StatsDeliveryCompletion(ctx context.Context) (model.DeliveryCompletion, error) {
	c, err := store.StatsDeliveryCompletion(ctx, s.db)
	if err != nil {
		return model.DeliveryCompletion{}, response.NewBizError(response.CodeDBError, err.Error())
	}
	return c, nil
}

func (s *Service) StatsAreaSummary(ctx context.Context, date string) ([]model.AreaSummary, error) {
	if date == "" {
		date = todayStr()
	}
	a, err := store.StatsAreaSummary(ctx, s.db, date)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return a, nil
}

// ConflictNames returns human-readable descriptions of elder restriction tags
// that also appear as an allergen in any dish of the menu.
func ConflictNames(elderTags []model.Tag, dishes []model.Dish) []string {
	seen := map[int64]bool{}
	var out []string
	for _, t := range elderTags {
		for _, d := range dishes {
			for _, dt := range d.AllergyTags {
				if dt == t.ID && !seen[t.ID] {
					seen[t.ID] = true
					out = append(out, t.Name+":"+d.Name)
				}
			}
		}
	}
	return out
}

// ---------- recurring meal plans (iteration 1) ----------

// CreatePlan validates and creates a plan together with its meals in one transaction.
func (s *Service) CreatePlan(ctx context.Context, p *model.Plan) error {
	if err := validatePlan(ctx, s.db, p, true); err != nil {
		return err
	}
	p.Status = model.PlanActive

	tx, err := s.store.Begin(ctx)
	if err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()
	if err := store.CreatePlan(ctx, tx, p); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, tx, "meal_plan", p.ID, "create", p.CreatedBy,
		fmt.Sprintf("%s..%s %s", p.EffectiveDate, p.EndDate, model.JoinWeekdays(p.Weekdays)))
	if err := tx.Commit(); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	return nil
}

func (s *Service) GetPlan(ctx context.Context, id int64) (*model.Plan, error) {
	p, err := store.GetPlan(ctx, s.db, id)
	if err != nil {
		return nil, response.ErrNotFound("meal plan not found")
	}
	return p, nil
}

// UpdatePlan modifies a non-archived plan's fields and meals in one transaction.
func (s *Service) UpdatePlan(ctx context.Context, p *model.Plan) error {
	if err := validatePlan(ctx, s.db, p, false); err != nil {
		return err
	}
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()
	if err := store.UpdatePlan(ctx, tx, p); err != nil {
		if err == store.ErrNoRow {
			return response.ErrNotFound("meal plan not found")
		}
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, tx, "meal_plan", p.ID, "update", p.UpdatedBy, "")
	if err := tx.Commit(); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	return nil
}

// PausePlan transitions an active plan to paused. Paused plans do not generate.
func (s *Service) PausePlan(ctx context.Context, id int64, operator string) error {
	if err := store.SetPlanStatus(ctx, s.db, id, model.PlanActive, model.PlanPaused, operator); err != nil {
		return response.ErrState("plan is not active or is already archived")
	}
	store.LogOp(ctx, s.db, "meal_plan", id, "pause", operator, "")
	return nil
}

// ResumePlan transitions a paused plan back to active. It does not backfill orders
// for the paused period: generation only ever processes the caller-supplied date.
func (s *Service) ResumePlan(ctx context.Context, id int64, operator string) error {
	if err := store.SetPlanStatus(ctx, s.db, id, model.PlanPaused, model.PlanActive, operator); err != nil {
		return response.ErrState("plan is not paused or is already archived")
	}
	store.LogOp(ctx, s.db, "meal_plan", id, "resume", operator, "")
	return nil
}

func (s *Service) ArchivePlan(ctx context.Context, id int64, operator string) error {
	if err := store.ArchivePlan(ctx, s.db, id, operator); err != nil {
		return response.ErrNotFound("meal plan not found")
	}
	store.LogOp(ctx, s.db, "meal_plan", id, "archive", operator, "")
	return nil
}

func (s *Service) ListPlans(ctx context.Context, f store.PlanFilter, page, size int) ([]model.Plan, int64, error) {
	return store.ListPlans(ctx, s.db, f, page, size)
}

// validatePlan checks all plan invariants. When requireFutureStart is true (on
// create) the effective date must not be in the past.
func validatePlan(ctx context.Context, q store.DBTX, p *model.Plan, requireFutureStart bool) error {
	// elder must exist and be enabled
	elder, err := store.GetElder(ctx, q, p.ElderID)
	if err != nil {
		return response.ErrNotFound("elder not found")
	}
	if elder.Status != model.StatusActive {
		return response.NewBizError(response.CodeStateConflict, "archived or disabled elder cannot have meal plans")
	}

	eff, err := parseDate(p.EffectiveDate)
	if err != nil {
		return response.ErrInvalidParam("effective_date must be YYYY-MM-DD")
	}
	end, err := parseDate(p.EndDate)
	if err != nil {
		return response.ErrInvalidParam("end_date must be YYYY-MM-DD")
	}
	if end.Before(eff) {
		return response.ErrInvalidParam("end_date must not be earlier than effective_date")
	}
	today, _ := parseDate(todayStr())
	if requireFutureStart && eff.Before(today) {
		return response.ErrInvalidParam("effective_date must not be earlier than today")
	}
	if end.Before(today) {
		return response.ErrInvalidParam("end_date must not be earlier than today")
	}
	if err := model.ValidateWeekdays(p.Weekdays); err != nil {
		return response.ErrInvalidParam(err.Error())
	}
	if len(p.Meals) == 0 {
		return response.ErrInvalidParam("plan must contain at least one meal")
	}
	seen := map[string]bool{}
	for _, m := range p.Meals {
		if !model.IsValidMealType(m.MealType) {
			return response.ErrInvalidParam("meal_type must be breakfast, lunch or dinner")
		}
		if m.Portions < 1 || m.Portions > 10 {
			return response.NewBizError(response.CodePortionInvalid, "portions must be between 1 and 10")
		}
		if seen[m.MealType] {
			return response.ErrInvalidParam("duplicate meal_type " + m.MealType)
		}
		seen[m.MealType] = true
	}
	return nil
}

func parseDate(s string) (time.Time, error) {
	return time.Parse("2006-01-02", s)
}

// GenerateForDate batch-generates orders for the given date across all active
// plans whose weekday rule matches that date. Each (plan, date, meal) is processed
// in its own transaction so that an order and its generation log commit together
// and one item's failure cannot roll back another's. Generation is idempotent: a
// prior success log means the order already exists and the item is skipped.
func (s *Service) GenerateForDate(ctx context.Context, serveDate, operator string) (model.GenResult, error) {
	if serveDate == "" {
		serveDate = todayStr()
	}
	if _, err := parseDate(serveDate); err != nil {
		return model.GenResult{}, response.ErrInvalidParam("serve_date must be YYYY-MM-DD")
	}
	today, _ := parseDate(todayStr())
	sd, _ := parseDate(serveDate)
	if sd.Before(today) {
		return model.GenResult{}, response.ErrInvalidParam("serve_date must not be earlier than today")
	}

	result := model.GenResult{ServeDate: serveDate, Items: []model.GenItemDetail{}}
	batchID := strconv.FormatInt(time.Now().UnixNano(), 36)

	plans, err := store.ListActivePlansForDate(ctx, s.db, serveDate)
	if err != nil {
		return result, response.NewBizError(response.CodeDBError, err.Error())
	}

	for _, plan := range plans {
		match, err := model.WeekdayMatches(serveDate, plan.Weekdays)
		if err != nil || !match {
			continue
		}
		meals, err := store.PlanMealsForIDs(ctx, s.db, []int64{plan.ID})
		if err != nil {
			return result, response.NewBizError(response.CodeDBError, err.Error())
		}
		for _, meal := range meals[plan.ID] {
			result.Total++
			item := s.generateOne(ctx, plan, meal, serveDate, batchID, operator)
			switch item.Result {
			case model.GenSuccess:
				result.Success++
			case model.GenSkipped:
				result.Skipped++
			case model.GenFailed:
				result.Failed++
			}
			result.Items = append(result.Items, item)
		}
	}
	return result, nil
}

// generateOne processes a single (plan, meal, date) inside its own transaction.
func (s *Service) generateOne(ctx context.Context, plan model.Plan, meal model.PlanMeal, serveDate, batchID, operator string) model.GenItemDetail {
	item := model.GenItemDetail{PlanID: plan.ID, ElderID: plan.ElderID, MealType: meal.MealType}

	tx, err := s.store.Begin(ctx)
	if err != nil {
		item.Result = model.GenFailed
		item.Reason = err.Error()
		return item
	}
	defer tx.Rollback()

	// Serialize generation with pause/archive/update and use the current plan
	// data instead of the snapshots loaded before this transaction began.
	current, err := store.GetPlanForUpdate(ctx, tx, plan.ID)
	if err == sql.ErrNoRows {
		item.Result = model.GenSkipped
		item.Reason = "plan is no longer available"
		return item
	}
	if err != nil {
		item.Result = model.GenFailed
		item.Reason = err.Error()
		return item
	}
	match, err := model.WeekdayMatches(serveDate, current.Weekdays)
	if err != nil || current.Status != model.PlanActive || current.ArchivedAt != nil ||
		serveDate < current.EffectiveDate || serveDate > current.EndDate || !match {
		item.Result = model.GenSkipped
		item.Reason = "plan is no longer active for this date"
		return item
	}
	currentMeal, ok := findPlanMeal(current.Meals, meal.MealType)
	if !ok {
		item.Result = model.GenSkipped
		item.Reason = "meal is no longer in the plan"
		return item
	}
	plan = *current
	meal = currentMeal
	item.ElderID = plan.ElderID

	// idempotency: a prior success log means the order already exists
	existing, err := store.GetGenLog(ctx, tx, plan.ID, serveDate, meal.MealType)
	if err != nil {
		item.Result = model.GenFailed
		item.Reason = err.Error()
		return item
	}
	if existing != nil && existing.Result == model.GenSuccess {
		item.Result = model.GenSkipped
		item.Reason = "already generated"
		item.OrderID = existing.OrderID
		return item
	}
	// clear a prior skipped/failed attempt before recording this run's outcome
	if existing != nil {
		if err := store.DeleteGenLog(ctx, tx, plan.ID, serveDate, meal.MealType); err != nil {
			item.Result = model.GenFailed
			item.Reason = err.Error()
			return item
		}
	}

	// re-check against the enabled menu for this date and meal
	menuID, err := store.FindEnabledMenu(ctx, tx, serveDate, meal.MealType)
	if err != nil {
		item.Result = model.GenFailed
		item.Reason = err.Error()
		return item
	}
	if menuID == 0 {
		if err := writeGenLog(ctx, tx, batchID, plan.ID, serveDate, meal.MealType, model.GenSkipped, "menu not enabled for this date and meal", 0); err != nil {
			item.Result = model.GenFailed
			item.Reason = err.Error()
			return item
		}
		if err := tx.Commit(); err != nil {
			item.Result = model.GenFailed
			item.Reason = err.Error()
			return item
		}
		item.Result = model.GenSkipped
		item.Reason = "menu not enabled for this date and meal"
		return item
	}

	elder, err := store.GetElder(ctx, tx, plan.ElderID)
	if err != nil {
		if err := writeGenLog(ctx, tx, batchID, plan.ID, serveDate, meal.MealType, model.GenSkipped, "elder not found", 0); err == nil {
			tx.Commit()
		}
		item.Result = model.GenSkipped
		item.Reason = "elder not found"
		return item
	}
	if elder.Status != model.StatusActive {
		if err := writeGenLog(ctx, tx, batchID, plan.ID, serveDate, meal.MealType, model.GenSkipped, "elder is disabled", 0); err == nil {
			tx.Commit()
		}
		item.Result = model.GenSkipped
		item.Reason = "elder is disabled"
		return item
	}

	menu, err := store.GetMenu(ctx, tx, menuID)
	if err != nil {
		item.Result = model.GenFailed
		item.Reason = err.Error()
		return item
	}
	if conflicts := ConflictNames(elder.Tags, menu.Dishes); len(conflicts) > 0 {
		reason := "dietary conflict: " + strings.Join(conflicts, ", ")
		if err := writeGenLog(ctx, tx, batchID, plan.ID, serveDate, meal.MealType, model.GenSkipped, reason, 0); err == nil {
			tx.Commit()
		}
		item.Result = model.GenSkipped
		item.Reason = reason
		return item
	}

	note := meal.Note
	if strings.TrimSpace(note) == "" {
		note = plan.DefaultNote
	}
	order := &model.Order{
		ElderID:   plan.ElderID,
		MenuID:    menuID,
		ServeDate: serveDate,
		MealType:  meal.MealType,
		Portions:  meal.Portions,
		Status:    model.OrderPending,
		Note:      note,
		CreatedBy: operator,
		UpdatedBy: operator,
	}
	if err := store.CreateOrder(ctx, tx, order); err != nil {
		item.Result = model.GenFailed
		item.Reason = err.Error()
		return item
	}
	if err := writeGenLog(ctx, tx, batchID, plan.ID, serveDate, meal.MealType, model.GenSuccess, "", order.ID); err != nil {
		item.Result = model.GenFailed
		item.Reason = err.Error()
		return item
	}
	store.LogOp(ctx, tx, "order", order.ID, "generate", operator,
		fmt.Sprintf("plan:%d %s %s x%d", plan.ID, serveDate, meal.MealType, meal.Portions))
	if err := tx.Commit(); err != nil {
		item.Result = model.GenFailed
		item.Reason = err.Error()
		return item
	}
	item.Result = model.GenSuccess
	item.OrderID = order.ID
	return item
}

func findPlanMeal(meals []model.PlanMeal, mealType string) (model.PlanMeal, bool) {
	for _, meal := range meals {
		if meal.MealType == mealType {
			return meal, true
		}
	}
	return model.PlanMeal{}, false
}

func writeGenLog(ctx context.Context, q store.DBTX, batchID string, planID int64, serveDate, mealType, result, reason string, orderID int64) error {
	return store.CreateGenLog(ctx, q, &model.GenerationLog{
		BatchID:   batchID,
		PlanID:    planID,
		ServeDate: serveDate,
		MealType:  mealType,
		Result:    result,
		Reason:    reason,
		OrderID:   orderID,
	})
}

// StatsMealPlans reports the number of active plans and the estimated portions per
// meal type for each of the next seven days.
func (s *Service) StatsMealPlans(ctx context.Context) (model.PlanStats, error) {
	today := todayStr()
	active, err := store.CountActivePlans(ctx, s.db, today)
	if err != nil {
		return model.PlanStats{}, response.NewBizError(response.CodeDBError, err.Error())
	}

	start, _ := parseDate(today)
	end := start.AddDate(0, 0, 6)
	plans, err := store.ListActivePlansInRange(ctx, s.db, today, end.Format("2006-01-02"))
	if err != nil {
		return model.PlanStats{}, response.NewBizError(response.CodeDBError, err.Error())
	}
	planIDs := make([]int64, 0, len(plans))
	for _, p := range plans {
		planIDs = append(planIDs, p.ID)
	}
	mealsByPlan, err := store.PlanMealsForIDs(ctx, s.db, planIDs)
	if err != nil {
		return model.PlanStats{}, response.NewBizError(response.CodeDBError, err.Error())
	}

	future := make([]model.FutureDayMeals, 0, 7)
	for i := 0; i < 7; i++ {
		day := start.AddDate(0, 0, i)
		dayStr := day.Format("2006-01-02")
		fdm := model.FutureDayMeals{Date: dayStr, Meals: []model.FutureMealPort{}}
		byMeal := map[string]int{}
		for _, p := range plans {
			covers, _ := model.WeekdayMatches(dayStr, p.Weekdays)
			if !covers {
				continue
			}
			if dayStr < p.EffectiveDate || dayStr > p.EndDate {
				continue
			}
			for _, m := range mealsByPlan[p.ID] {
				byMeal[m.MealType] += m.Portions
			}
		}
		total := 0
		for _, mt := range model.MealTypes {
			if byMeal[mt] > 0 {
				fdm.Meals = append(fdm.Meals, model.FutureMealPort{MealType: mt, Portions: byMeal[mt]})
				total += byMeal[mt]
			}
		}
		fdm.Total = total
		future = append(future, fdm)
	}
	return model.PlanStats{ActivePlans: int(active), FutureMeals: future}, nil
}
