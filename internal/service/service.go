package service

import (
	"context"
	"database/sql"
	"fmt"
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

// defaultMaxPerDelivery is the single-delivery capacity assigned when a
// delivery person is created without an explicit max_per_delivery.
const defaultMaxPerDelivery = 10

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
	if p.MaxPerDelivery == 0 {
		p.MaxPerDelivery = defaultMaxPerDelivery
	}
	if p.MaxPerDelivery < 1 {
		return response.ErrInvalidParam("max_per_delivery must be at least 1")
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
	if p.MaxPerDelivery < 1 {
		return response.ErrInvalidParam("max_per_delivery must be at least 1")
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

// ---------- delivery batches ----------

// CreateBatch creates a draft delivery batch for a serve date, meal type and
// community area. An optional delivery person may be assigned at creation time.
func (s *Service) CreateBatch(ctx context.Context, b *model.DeliveryBatch) (*model.DeliveryBatch, error) {
	if !model.IsValidMealType(b.MealType) {
		return nil, response.ErrInvalidParam("meal_type must be breakfast, lunch or dinner")
	}
	if _, err := time.Parse("2006-01-02", b.ServeDate); err != nil {
		return nil, response.ErrInvalidParam("serve_date must be YYYY-MM-DD")
	}
	if strings.TrimSpace(b.CommunityArea) == "" {
		return nil, response.ErrInvalidParam("community_area is required")
	}
	if b.DeliveryPersonID != 0 {
		p, err := store.GetDeliveryPerson(ctx, s.db, b.DeliveryPersonID)
		if err != nil || p.Status != model.StatusActive {
			return nil, response.NewBizError(response.CodeStateConflict, "delivery person is not enabled")
		}
	}
	b.Status = model.BatchDraft
	if err := store.CreateBatch(ctx, s.db, b); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, s.db, "batch", b.ID, "create", b.CreatedBy,
		fmt.Sprintf("%s %s %s", b.ServeDate, b.MealType, b.CommunityArea))
	return b, nil
}

func (s *Service) GetBatch(ctx context.Context, id int64) (*model.DeliveryBatch, error) {
	b, err := store.GetBatch(ctx, s.db, id)
	if err != nil {
		return nil, response.ErrNotFound("batch not found")
	}
	return b, nil
}

func (s *Service) ListBatches(ctx context.Context, f store.BatchFilter, page, size int) ([]model.DeliveryBatch, int64, error) {
	return store.ListBatches(ctx, s.db, f, page, size)
}

// ListEligibleBatchTasks lists confirmed delivery tasks that are not yet
// attached to any active batch, optionally filtered by serve date, meal type
// and area.
func (s *Service) ListEligibleBatchTasks(ctx context.Context, serveDate, mealType, area string, page, size int) ([]store.EligibleBatchTask, int64, error) {
	return store.ListEligibleBatchTasks(ctx, s.db, serveDate, mealType, area, page, size)
}

// AddBatchTask attaches a confirmed, un-batched delivery task to a draft batch.
// The total number of tasks must not exceed the assigned delivery person's
// single-delivery capacity.
func (s *Service) AddBatchTask(ctx context.Context, batchID, taskID int64, operator string) (*model.DeliveryBatch, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()

	b, err := store.GetBatchForUpdate(ctx, tx, batchID)
	if err != nil {
		return nil, response.ErrNotFound("batch not found")
	}
	if b.Status != model.BatchDraft {
		return nil, response.ErrState("tasks can only be added to a draft batch")
	}

	// Lock the task before checking active membership. Additions to different
	// batches otherwise lock different batch rows and can both pass the
	// check-before-insert sequence.
	task, err := store.GetTaskForUpdate(ctx, tx, taskID)
	if err != nil {
		return nil, response.ErrNotFound("task not found")
	}
	if task.Status != model.TaskPending {
		return nil, response.NewBizError(response.CodeStateConflict, "task is not a confirmed pending-dispatch task")
	}
	order, err := store.GetOrder(ctx, tx, task.OrderID)
	if err != nil {
		return nil, response.ErrNotFound("task order not found")
	}
	if order.ServeDate != b.ServeDate {
		return nil, response.NewBizError(response.CodeStateConflict, "task serve date does not match batch")
	}
	if order.MealType != b.MealType {
		return nil, response.NewBizError(response.CodeStateConflict, "task meal type does not match batch")
	}
	elder, err := store.GetElder(ctx, tx, order.ElderID)
	if err != nil {
		return nil, response.ErrNotFound("task elder not found")
	}
	if elder.CommunityArea != b.CommunityArea {
		return nil, response.NewBizError(response.CodeStateConflict, "task community area does not match batch")
	}
	// Must not already belong to an active batch.
	active, err := store.TaskActiveBatch(ctx, tx, taskID)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	if active != 0 {
		return nil, response.NewBizError(response.CodeStateConflict, "task already belongs to an active batch")
	}

	// Capacity check against the assigned delivery person, if any.
	if b.DeliveryPersonID != 0 {
		person, err := store.GetDeliveryPerson(ctx, tx, b.DeliveryPersonID)
		if err != nil || person.Status != model.StatusActive {
			return nil, response.NewBizError(response.CodeStateConflict, "delivery person is not enabled")
		}
		count, err := store.CountBatchTasks(ctx, tx, batchID)
		if err != nil {
			return nil, response.NewBizError(response.CodeDBError, err.Error())
		}
		if count+1 > person.MaxPerDelivery {
			return nil, response.NewBizError(response.CodeStateConflict,
				fmt.Sprintf("batch task count %d would exceed delivery capacity %d", count+1, person.MaxPerDelivery))
		}
	}

	if _, err := store.AddBatchTask(ctx, tx, batchID, taskID, operator); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, tx, "batch", batchID, "add_task", operator, fmt.Sprintf("task:%d", taskID))
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return store.GetBatch(ctx, s.db, batchID)
}

// RemoveBatchTask removes a task from a draft batch and renumbers the rest.
func (s *Service) RemoveBatchTask(ctx context.Context, batchID, taskID int64, operator string) (*model.DeliveryBatch, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()
	b, err := store.GetBatchForUpdate(ctx, tx, batchID)
	if err != nil {
		return nil, response.ErrNotFound("batch not found")
	}
	if b.Status != model.BatchDraft {
		return nil, response.ErrState("tasks can only be removed from a draft batch")
	}
	if err := store.RemoveBatchTask(ctx, tx, batchID, taskID); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, tx, "batch", batchID, "remove_task", operator, fmt.Sprintf("task:%d", taskID))
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return store.GetBatch(ctx, s.db, batchID)
}

// ReorderBatchTasks rewrites the delivery order of a draft batch's tasks.
// orderedTaskIDs must contain exactly the current task ids (no more, no less).
func (s *Service) ReorderBatchTasks(ctx context.Context, batchID int64, orderedTaskIDs []int64, operator string) (*model.DeliveryBatch, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()
	b, err := store.GetBatchForUpdate(ctx, tx, batchID)
	if err != nil {
		return nil, response.ErrNotFound("batch not found")
	}
	if b.Status != model.BatchDraft {
		return nil, response.ErrState("tasks can only be reordered in a draft batch")
	}
	// Validate the reordered set matches the current set exactly. GetBatchForUpdate
	// does not load tasks, so query the task ids directly.
	currentIDs, err := storeBatchTaskIDs(ctx, tx, batchID)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	current := map[int64]bool{}
	for _, tid := range currentIDs {
		current[tid] = true
	}
	if len(orderedTaskIDs) != len(current) {
		return nil, response.ErrInvalidParam("ordered task list must contain exactly the batch's current tasks")
	}
	seen := map[int64]bool{}
	for _, tid := range orderedTaskIDs {
		if !current[tid] {
			return nil, response.ErrInvalidParam(fmt.Sprintf("task %d is not part of this batch", tid))
		}
		if seen[tid] {
			return nil, response.ErrInvalidParam("ordered task list contains duplicates")
		}
		seen[tid] = true
	}
	if err := store.ReorderBatchTasks(ctx, tx, batchID, orderedTaskIDs); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, tx, "batch", batchID, "reorder", operator, "")
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return store.GetBatch(ctx, s.db, batchID)
}

// storeBatchTaskIDs returns the ordered task ids of a batch.
func storeBatchTaskIDs(ctx context.Context, q store.DBTX, batchID int64) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT task_id FROM delivery_batch_tasks WHERE batch_id=? ORDER BY seq ASC`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// SetBatchRouteNodes replaces the route nodes of a draft batch. Sequence
// numbers must be contiguous starting at 1 and unique.
func (s *Service) SetBatchRouteNodes(ctx context.Context, batchID int64, nodes []model.RouteNode, operator string) (*model.DeliveryBatch, error) {
	if err := validateRouteNodes(nodes); err != nil {
		return nil, err
	}
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()
	b, err := store.GetBatchForUpdate(ctx, tx, batchID)
	if err != nil {
		return nil, response.ErrNotFound("batch not found")
	}
	if b.Status != model.BatchDraft {
		return nil, response.ErrState("route nodes can only be set on a draft batch")
	}
	if err := store.SetRouteNodes(ctx, tx, batchID, nodes); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, tx, "batch", batchID, "set_route", operator, fmt.Sprintf("%d nodes", len(nodes)))
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return store.GetBatch(ctx, s.db, batchID)
}

// validateRouteNodes ensures seq is contiguous from 1, unique, and each node
// has a name.
func validateRouteNodes(nodes []model.RouteNode) error {
	if len(nodes) == 0 {
		return response.ErrInvalidParam("at least one route node is required")
	}
	seen := map[int]bool{}
	for i, n := range nodes {
		if n.Seq != i+1 {
			return response.ErrInvalidParam("route node seq must be contiguous starting at 1")
		}
		if seen[n.Seq] {
			return response.ErrInvalidParam("route node seq must be unique")
		}
		seen[n.Seq] = true
		if strings.TrimSpace(n.Name) == "" {
			return response.ErrInvalidParam("route node name is required")
		}
	}
	return nil
}

// AssignBatchPerson assigns an enabled delivery person to a draft batch. The
// current task count must not exceed the person's single-delivery capacity.
func (s *Service) AssignBatchPerson(ctx context.Context, batchID, personID int64, operator string) (*model.DeliveryBatch, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()
	b, err := store.GetBatchForUpdate(ctx, tx, batchID)
	if err != nil {
		return nil, response.ErrNotFound("batch not found")
	}
	if b.Status != model.BatchDraft {
		return nil, response.ErrState("delivery person can only be assigned to a draft batch")
	}
	person, err := store.GetDeliveryPerson(ctx, tx, personID)
	if err != nil || person.Status != model.StatusActive {
		return nil, response.NewBizError(response.CodeStateConflict, "delivery person is not enabled")
	}
	count, err := store.CountBatchTasks(ctx, tx, batchID)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	if count > person.MaxPerDelivery {
		return nil, response.NewBizError(response.CodeStateConflict,
			fmt.Sprintf("batch task count %d exceeds delivery capacity %d", count, person.MaxPerDelivery))
	}
	if err := store.AssignBatchPerson(ctx, tx, batchID, personID, operator); err != nil {
		return nil, response.ErrState("batch is not in draft state")
	}
	store.LogOp(ctx, tx, "batch", batchID, "assign_person", operator, fmt.Sprintf("person:%d", personID))
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return store.GetBatch(ctx, s.db, batchID)
}

// StartBatch transitions a batch from draft to delivering. Within the same
// transaction every pending batch task's underlying delivery task is dispatched
// to the batch's delivery person. Requires an assigned, enabled person and at
// least one task.
func (s *Service) StartBatch(ctx context.Context, id int64, operator string) (*model.DeliveryBatch, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()

	b, err := store.GetBatchForUpdate(ctx, tx, id)
	if err != nil {
		return nil, response.ErrNotFound("batch not found")
	}
	if b.Status != model.BatchDraft {
		return nil, response.ErrState("only a draft batch can be started")
	}
	if b.DeliveryPersonID == 0 {
		return nil, response.ErrState("batch has no assigned delivery person")
	}
	person, err := store.GetDeliveryPerson(ctx, tx, b.DeliveryPersonID)
	if err != nil || person.Status != model.StatusActive {
		return nil, response.NewBizError(response.CodeStateConflict, "delivery person is not enabled")
	}
	tasks, _ := storeBatchTaskIDs(ctx, tx, id)
	if len(tasks) == 0 {
		return nil, response.ErrState("batch has no tasks")
	}
	// Dispatch every underlying task to the batch person within the tx.
	for _, tid := range tasks {
		if err := store.DispatchTask(ctx, tx, tid, b.DeliveryPersonID, operator); err != nil {
			return nil, response.ErrState("one or more tasks are not in a dispatchable state")
		}
	}
	if err := store.SetBatchStatus(ctx, tx, id, model.BatchDraft, model.BatchDelivering, operator); err != nil {
		return nil, response.ErrState("batch is not in draft state")
	}
	store.LogOp(ctx, tx, "batch", id, "start", operator, "")
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return store.GetBatch(ctx, s.db, id)
}

// RegisterBatchTaskResult records a sign-off or exception (rejected /
// unreachable) for a single batch task while delivering. The batch task detail
// and the underlying delivery task are updated in the same transaction.
func (s *Service) RegisterBatchTaskResult(ctx context.Context, batchID, taskID int64, result, note string, operator string) (*model.DeliveryBatch, error) {
	if result != model.BatchTaskSigned && result != model.BatchTaskRejected && result != model.BatchTaskUnreachable {
		return nil, response.ErrInvalidParam("result must be signed, rejected or unreachable")
	}
	if (result == model.BatchTaskRejected || result == model.BatchTaskUnreachable) && strings.TrimSpace(note) == "" {
		return nil, response.ErrInvalidParam("note is required for rejection or unreachable result")
	}

	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()

	b, err := store.GetBatchForUpdate(ctx, tx, batchID)
	if err != nil {
		return nil, response.ErrNotFound("batch not found")
	}
	if b.Status != model.BatchDelivering {
		return nil, response.ErrState("results can only be registered for a delivering batch")
	}

	// Map the batch task result onto the underlying delivery task status and
	// synchronise both within the transaction.
	var taskTo string
	switch result {
	case model.BatchTaskSigned:
		taskTo = model.TaskSigned
	case model.BatchTaskRejected:
		taskTo = model.TaskRejected
	case model.BatchTaskUnreachable:
		// Unreachable is an exception: keep the underlying task as rejected so
		// it is terminal and counted, but the batch task keeps its own status.
		taskTo = model.TaskRejected
	}
	if err := store.SetBatchTaskStatus(ctx, tx, batchID, taskID, model.BatchTaskPending, result, note, operator); err != nil {
		return nil, response.ErrState("batch task is not pending or does not belong to this batch")
	}
	if err := store.SetTaskStatus(ctx, tx, taskID, model.TaskDispatched, taskTo, operator); err != nil {
		return nil, response.ErrState("delivery task is not in dispatched state or has already been processed")
	}
	store.LogOp(ctx, tx, "batch", batchID, "task_result", operator, fmt.Sprintf("task:%d %s", taskID, result))
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return store.GetBatch(ctx, s.db, batchID)
}

// EndBatch finishes a delivering batch. Every batch task must be terminal
// (signed, rejected or unreachable); otherwise the batch cannot be ended.
func (s *Service) EndBatch(ctx context.Context, id int64, operator string) (*model.DeliveryBatch, error) {
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()

	b, err := store.GetBatchForUpdate(ctx, tx, id)
	if err != nil {
		return nil, response.ErrNotFound("batch not found")
	}
	if b.Status != model.BatchDelivering {
		return nil, response.ErrState("only a delivering batch can be ended")
	}
	counts, err := store.CountBatchTasksByStatus(ctx, tx, id)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	if counts[model.BatchTaskPending] > 0 {
		return nil, response.ErrState("batch still has pending tasks; complete or register an exception for each first")
	}
	if err := store.SetBatchStatus(ctx, tx, id, model.BatchDelivering, model.BatchFinished, operator); err != nil {
		return nil, response.ErrState("batch is not in delivering state")
	}
	store.LogOp(ctx, tx, "batch", id, "end", operator, "")
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return store.GetBatch(ctx, s.db, id)
}

// StatsBatchArea returns per-community-area average delivery duration and batch
// completion rate.
func (s *Service) StatsBatchArea(ctx context.Context, serveDate string) ([]model.BatchAreaStat, error) {
	out, err := store.StatsBatchArea(ctx, s.db, serveDate)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	return out, nil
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
