package service

import (
	"context"
	"database/sql"
	"errors"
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

// DB exposes the underlying database for store-level tests.
func (s *Service) DB() *sql.DB { return s.db }

func todayStr() string { return time.Now().Format("2006-01-02") }

// monthStr returns the current month as YYYY-MM.
func monthStr() string { return time.Now().Format("2006-01") }

// orderMonth extracts the YYYY-MM month from a YYYY-MM-DD serve date.
func orderMonth(serveDate string) string {
	if len(serveDate) >= 7 {
		return serveDate[:7]
	}
	return monthStr()
}

// validMonth reports whether s is a YYYY-MM string.
func validMonth(s string) bool {
	if len(s) != 7 || s[4] != '-' {
		return false
	}
	for i, c := range s {
		switch {
		case i == 4:
		case c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return true
}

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
	if m.UnitPrice < 0 {
		return response.ErrInvalidParam("unit_price must not be negative")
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
	if m.UnitPrice < 0 {
		return response.ErrInvalidParam("unit_price must not be negative")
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
	o.UnitPrice = menu.UnitPrice
	o.OriginalAmount = menu.UnitPrice * o.Portions
	o.PayableAmount = o.OriginalAmount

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
	// Pending orders have no subsidy yet: recompute amounts from the menu price snapshot.
	o.UnitPrice = existing.UnitPrice
	o.OriginalAmount = existing.UnitPrice * o.Portions
	o.PayableAmount = o.OriginalAmount
	if err := store.UpdateOrderFields(ctx, s.db, o); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	return nil
}

func (s *Service) ListOrders(ctx context.Context, f store.OrderFilter, page, size int) ([]model.OrderDetail, int64, error) {
	return store.ListOrders(ctx, s.db, f, page, size)
}

// ConfirmOrder transitions an order from pending to confirmed and creates a
// delivery task in a single transaction. When the elder has an active subsidy
// account and a matching enabled rule, the subsidy is computed (capped by the
// order amount and the account remaining quota), frozen on the account, and a
// freeze transaction is written — all within the same transaction.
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

	// Apply subsidy: match an enabled rule by the elder's area and tags, then
	// freeze the deductible amount on the account (capped by order amount and
	// remaining quota). Failures here are non-fatal: the order still confirms
	// without subsidy (account frozen, no account, no rule, or zero amount).
	if subsidyErr := s.applySubsidyFreeze(ctx, tx, o, operator); subsidyErr != nil {
		return nil, subsidyErr
	}

	task := &model.DeliveryTask{OrderID: o.ID, Status: model.TaskPending, CreatedBy: operator, UpdatedBy: operator}
	if err := store.CreateTask(ctx, tx, task); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	if err := store.SetOrderStatus(ctx, tx, id, model.OrderPending, model.OrderConfirmed, operator); err != nil {
		return nil, response.ErrState("order state changed, please retry")
	}
	store.LogOp(ctx, tx, "order", id, "confirm", operator, fmt.Sprintf("task:%d subsidy:%d", task.ID, o.SubsidyAmount))
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	o.Status = model.OrderConfirmed
	o.UpdatedBy = operator
	return o, nil
}

// applySubsidyFreeze matches a rule and freezes the deductible amount on the
// elder's account for the order's month. It mutates o (amounts and subsidy
// references) and persists the freeze. If no subsidy applies, o is left with a
// zero subsidy and payable = original. Only DB errors abort the transaction;
// "no rule / no account / frozen account / zero amount" are treated as no subsidy.
func (s *Service) applySubsidyFreeze(ctx context.Context, tx store.DBTX, o *model.Order, operator string) error {
	o.SubsidyAmount = 0
	o.PayableAmount = o.OriginalAmount
	o.SubsidyAccountID = 0
	o.SubsidyTxnID = 0
	if o.OriginalAmount <= 0 {
		return nil // free order, nothing to subsidize
	}
	elder, err := store.GetElder(ctx, tx, o.ElderID)
	if err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	rule, err := store.MatchSubsidyRule(ctx, tx, elder.CommunityArea, elder.TagIDs)
	if err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	if rule == nil {
		return nil // no enabled rule matches
	}
	month := orderMonth(o.ServeDate)
	acc, err := store.GetSubsidyAccountByElderMonth(ctx, tx, elder.ID, month)
	if err != nil || acc.Status != model.SubsidyAccountActive {
		return nil // no account or account frozen: subsidy unavailable, order still confirms
	}
	// Lock the account row to serialize concurrent confirms on the same account.
	acc, err = store.GetSubsidyAccountForUpdate(ctx, tx, acc.ID)
	if err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	remaining := acc.TotalAmount - acc.UsedAmount - acc.FrozenAmount
	deductible := rule.DeductionPerPortion * o.Portions
	if deductible > o.OriginalAmount {
		deductible = o.OriginalAmount
	}
	if deductible > remaining {
		deductible = remaining
	}
	if deductible <= 0 {
		return nil
	}
	if err := store.FreezeSubsidy(ctx, tx, acc.ID, deductible); err != nil {
		if errors.Is(err, store.ErrQuotaInsufficient) {
			// Raced past the remaining quota under concurrency: confirm without subsidy.
			return nil
		}
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	bal, _ := store.AccountBalanceAfter(ctx, tx, acc.ID)
	txn := &model.SubsidyTxn{
		AccountID: acc.ID, ElderID: acc.ID, Month: month, Type: model.TxnFreeze,
		Amount: -deductible, BalanceAfter: bal, OrderID: o.ID,
		Note: fmt.Sprintf("freeze for order %d", o.ID), Operator: operator,
	}
	txn.ElderID = elder.ID
	if err := store.CreateSubsidyTxn(ctx, tx, txn); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	o.SubsidyAmount = deductible
	o.PayableAmount = o.OriginalAmount - deductible
	o.SubsidyAccountID = acc.ID
	o.SubsidyTxnID = txn.ID
	if err := store.SetOrderSubsidy(ctx, tx, o); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	return nil
}

// releaseSubsidy releases the frozen subsidy on a confirmed order back to the
// account and writes a release transaction. Used by cancel and reject.
func (s *Service) releaseSubsidy(ctx context.Context, tx store.DBTX, o *model.Order, operator, note string) error {
	if o.SubsidyAccountID == 0 || o.SubsidyAmount <= 0 {
		return nil
	}
	acc, err := store.GetSubsidyAccountForUpdate(ctx, tx, o.SubsidyAccountID)
	if err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	if err := store.ReleaseSubsidy(ctx, tx, acc.ID, o.SubsidyAmount); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	bal, _ := store.AccountBalanceAfter(ctx, tx, acc.ID)
	txn := &model.SubsidyTxn{
		AccountID: acc.ID, ElderID: acc.ElderID, Month: acc.Month, Type: model.TxnRelease,
		Amount: o.SubsidyAmount, BalanceAfter: bal, OrderID: o.ID, Note: note, Operator: operator,
	}
	if err := store.CreateSubsidyTxn(ctx, tx, txn); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	if err := store.ClearOrderSubsidy(ctx, tx, o.ID); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	o.SubsidyAmount = 0
	o.PayableAmount = o.OriginalAmount
	o.SubsidyAccountID = 0
	o.SubsidyTxnID = 0
	return nil
}

// CancelOrder cancels a pending or confirmed order. If a delivery task exists
// and is still pending dispatch, it is cancelled too. Frozen subsidy on a
// confirmed order is released with a release transaction. All within a transaction.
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
		// Release any frozen subsidy for this confirmed order.
		if err := s.releaseSubsidy(ctx, tx, o, operator, fmt.Sprintf("release on cancel order %d", o.ID)); err != nil {
			return nil, err
		}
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
// On a successful sign-off, any frozen subsidy on the order is converted to used
// (use transaction); on a rejection, the frozen subsidy is released (release
// transaction) and does not count as used. All within the same transaction.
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
	// Settle the subsidy on the order: use (signed) or release (rejected).
	task, _ := store.GetTask(ctx, tx, sign.TaskID)
	if task != nil {
		o, err := store.GetOrderForUpdate(ctx, tx, task.OrderID)
		if err == nil && o.SubsidyAccountID != 0 && o.SubsidyAmount > 0 {
			if sign.Result == model.SignSigned {
				if err := s.useSubsidy(ctx, tx, o, operator); err != nil {
					return nil, err
				}
			} else {
				if err := s.releaseSubsidy(ctx, tx, o, operator, fmt.Sprintf("release on reject order %d", o.ID)); err != nil {
					return nil, err
				}
			}
		}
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

// useSubsidy converts the order's frozen subsidy into used amount on the account
// and writes a use transaction. Remaining quota is unchanged.
func (s *Service) useSubsidy(ctx context.Context, tx store.DBTX, o *model.Order, operator string) error {
	acc, err := store.GetSubsidyAccountForUpdate(ctx, tx, o.SubsidyAccountID)
	if err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	if err := store.UseSubsidy(ctx, tx, acc.ID, o.SubsidyAmount); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	bal, _ := store.AccountBalanceAfter(ctx, tx, acc.ID)
	txn := &model.SubsidyTxn{
		AccountID: acc.ID, ElderID: acc.ElderID, Month: acc.Month, Type: model.TxnUse,
		Amount: o.SubsidyAmount, BalanceAfter: bal, OrderID: o.ID,
		Note: fmt.Sprintf("use for order %d", o.ID), Operator: operator,
	}
	if err := store.CreateSubsidyTxn(ctx, tx, txn); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	if err := store.ClearOrderSubsidyFreezeRef(ctx, tx, o.ID); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	o.SubsidyTxnID = 0
	return nil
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

// ---------- subsidy rules ----------

func (s *Service) CreateSubsidyRule(ctx context.Context, r *model.SubsidyRule) error {
	if err := validateSubsidyRule(r); err != nil {
		return err
	}
	if r.Status == 0 {
		r.Status = model.StatusActive
	}
	if err := store.CreateSubsidyRule(ctx, s.db, r); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, s.db, "subsidy_rule", r.ID, "create", r.CreatedBy, r.Name)
	return nil
}

func (s *Service) GetSubsidyRule(ctx context.Context, id int64) (*model.SubsidyRule, error) {
	r, err := store.GetSubsidyRule(ctx, s.db, id)
	if err != nil {
		return nil, response.ErrNotFound("subsidy rule not found")
	}
	return r, nil
}

func (s *Service) UpdateSubsidyRule(ctx context.Context, r *model.SubsidyRule) error {
	if err := validateSubsidyRule(r); err != nil {
		return err
	}
	if err := store.UpdateSubsidyRule(ctx, s.db, r); err != nil {
		return response.ErrNotFound("subsidy rule not found")
	}
	store.LogOp(ctx, s.db, "subsidy_rule", r.ID, "update", r.UpdatedBy, r.Name)
	return nil
}

// SetSubsidyRuleStatus enables (status=1) or disables (status=2) a rule.
func (s *Service) SetSubsidyRuleStatus(ctx context.Context, id int64, status int, operator string) error {
	if status != model.StatusActive && status != model.StatusDisabled {
		return response.ErrInvalidParam("status must be 1 (enabled) or 2 (disabled)")
	}
	if err := store.SetSubsidyRuleStatus(ctx, s.db, id, status, operator); err != nil {
		return response.ErrNotFound("subsidy rule not found")
	}
	store.LogOp(ctx, s.db, "subsidy_rule", id, "toggle", operator, fmt.Sprintf("status=%d", status))
	return nil
}

func (s *Service) ListSubsidyRules(ctx context.Context, area string, tagID int64, status, page, size int) ([]model.SubsidyRule, int64, error) {
	return store.ListSubsidyRules(ctx, s.db, area, tagID, status, page, size)
}

func validateSubsidyRule(r *model.SubsidyRule) error {
	if strings.TrimSpace(r.Name) == "" {
		return response.ErrInvalidParam("rule name is required")
	}
	if r.DeductionPerPortion <= 0 {
		return response.ErrInvalidParam("deduction_per_portion must be positive")
	}
	if r.MonthlyCap <= 0 {
		return response.ErrInvalidParam("monthly_cap must be positive")
	}
	return nil
}

// ---------- subsidy accounts ----------

// OpenSubsidyAccount opens a monthly subsidy account for an elder. At most one
// account exists per elder per month (uk_elder_month). If total_amount is not
// supplied, it is derived from the best matching enabled rule's monthly_cap.
func (s *Service) OpenSubsidyAccount(ctx context.Context, a *model.SubsidyAccount) error {
	if a.ElderID == 0 {
		return response.ErrInvalidParam("elder_id is required")
	}
	elder, err := store.GetElder(ctx, s.db, a.ElderID)
	if err != nil {
		return response.ErrNotFound("elder not found")
	}
	if a.Month == "" {
		a.Month = monthStr()
	}
	if !validMonth(a.Month) {
		return response.ErrInvalidParam("month must be YYYY-MM")
	}
	if a.Status == 0 {
		a.Status = model.SubsidyAccountActive
	}
	if a.TotalAmount <= 0 {
		// Derive the monthly quota from the best matching enabled rule.
		rule, err := store.MatchSubsidyRule(ctx, s.db, elder.CommunityArea, elder.TagIDs)
		if err != nil {
			return response.NewBizError(response.CodeDBError, err.Error())
		}
		if rule == nil {
			return response.ErrInvalidParam("total_amount is required when no matching enabled rule exists")
		}
		a.TotalAmount = rule.MonthlyCap
	}
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()

	if err := store.CreateSubsidyAccount(ctx, tx, a); err != nil {
		// Duplicate (elder_id, month) -> unique constraint violation.
		if isDupKey(err) {
			return response.NewBizError(response.CodeStateConflict, "an account already exists for this elder and month")
		}
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	bal := a.TotalAmount // remaining at open = total
	txn := &model.SubsidyTxn{
		AccountID: a.ID, ElderID: a.ElderID, Month: a.Month, Type: model.TxnOpen,
		Amount: a.TotalAmount, BalanceAfter: bal, Note: "account opened", Operator: a.CreatedBy,
	}
	if err := store.CreateSubsidyTxn(ctx, tx, txn); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, tx, "subsidy_account", a.ID, "open", a.CreatedBy, a.Month)
	if err := tx.Commit(); err != nil {
		return response.NewBizError(response.CodeDBError, err.Error())
	}
	return nil
}

func (s *Service) GetSubsidyAccount(ctx context.Context, id int64) (*model.SubsidyAccount, error) {
	a, err := store.GetSubsidyAccount(ctx, s.db, id)
	if err != nil {
		return nil, response.ErrNotFound("subsidy account not found")
	}
	return a, nil
}

// AdjustSubsidyAccount applies a signed quota change and writes an adjust txn.
// A decrease is refused if it would drop the quota below used+frozen.
func (s *Service) AdjustSubsidyAccount(ctx context.Context, id int64, delta int, note, operator string) (*model.SubsidyAccount, error) {
	if delta == 0 {
		return nil, response.ErrInvalidParam("delta must be non-zero")
	}
	tx, err := s.store.Begin(ctx)
	if err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	defer tx.Rollback()

	acc, err := store.GetSubsidyAccountForUpdate(ctx, tx, id)
	if err != nil {
		return nil, response.ErrNotFound("subsidy account not found")
	}
	if err := store.AdjustSubsidyAccountQuota(ctx, tx, id, delta); err != nil {
		if errors.Is(err, store.ErrQuotaInsufficient) {
			return nil, response.NewBizError(response.CodeStateConflict, "quota cannot be reduced below used+frozen amount")
		}
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	bal, _ := store.AccountBalanceAfter(ctx, tx, id)
	if note == "" {
		note = fmt.Sprintf("manual adjust %+d", delta)
	}
	txn := &model.SubsidyTxn{
		AccountID: id, ElderID: acc.ElderID, Month: acc.Month, Type: model.TxnAdjust,
		Amount: delta, BalanceAfter: bal, Note: note, Operator: operator,
	}
	if err := store.CreateSubsidyTxn(ctx, tx, txn); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	if err := tx.Commit(); err != nil {
		return nil, response.NewBizError(response.CodeDBError, err.Error())
	}
	store.LogOp(ctx, s.db, "subsidy_account", id, "adjust", operator, fmt.Sprintf("%+d", delta))
	updated, _ := store.GetSubsidyAccount(ctx, s.db, id)
	return updated, nil
}

// SetSubsidyAccountStatus freezes (status=2) or unfreezes (status=1) an account.
// A frozen account blocks new orders from using subsidy but preserves history.
func (s *Service) SetSubsidyAccountStatus(ctx context.Context, id int64, status int, operator string) (*model.SubsidyAccount, error) {
	if status != model.SubsidyAccountActive && status != model.SubsidyAccountFrozen {
		return nil, response.ErrInvalidParam("status must be 1 (active) or 2 (frozen)")
	}
	if err := store.UpdateSubsidyAccountStatus(ctx, s.db, id, status, operator); err != nil {
		return nil, response.ErrNotFound("subsidy account not found")
	}
	action := "freeze"
	if status == model.SubsidyAccountActive {
		action = "unfreeze"
	}
	store.LogOp(ctx, s.db, "subsidy_account", id, action, operator, "")
	updated, _ := store.GetSubsidyAccount(ctx, s.db, id)
	return updated, nil
}

func (s *Service) ListSubsidyAccounts(ctx context.Context, elderID int64, month string, status, page, size int) ([]model.SubsidyAccount, int64, error) {
	return store.ListSubsidyAccounts(ctx, s.db, elderID, month, status, page, size)
}

// ---------- subsidy transactions ----------

func (s *Service) ListSubsidyTxns(ctx context.Context, accountID, elderID int64, month, txnType string, page, size int) ([]model.SubsidyTxn, int64, error) {
	return store.ListSubsidyTxns(ctx, s.db, accountID, elderID, month, txnType, page, size)
}

// SubsidyTxnMonthlySummary aggregates transactions by type for a month.
func (s *Service) SubsidyTxnMonthlySummary(ctx context.Context, elderID int64, month string) (model.SubsidyTxnSummary, error) {
	if !validMonth(month) {
		return model.SubsidyTxnSummary{}, response.ErrInvalidParam("month must be YYYY-MM")
	}
	items, err := store.SummarizeSubsidyTxns(ctx, s.db, elderID, month)
	if err != nil {
		return model.SubsidyTxnSummary{}, response.NewBizError(response.CodeDBError, err.Error())
	}
	return model.SubsidyTxnSummary{Month: month, Items: items}, nil
}

// ---------- subsidy stats ----------

func (s *Service) StatsSubsidyMonthlyUsage(ctx context.Context, month string) (model.SubsidyMonthlyUsage, error) {
	if month == "" {
		month = monthStr()
	}
	if !validMonth(month) {
		return model.SubsidyMonthlyUsage{}, response.ErrInvalidParam("month must be YYYY-MM")
	}
	u, err := store.StatsSubsidyMonthlyUsage(ctx, s.db, month)
	if err != nil {
		return model.SubsidyMonthlyUsage{}, response.NewBizError(response.CodeDBError, err.Error())
	}
	return u, nil
}

func (s *Service) StatsSubsidyAdjustments(ctx context.Context, month string) (model.SubsidyAdjustmentStat, error) {
	if month == "" {
		month = monthStr()
	}
	if !validMonth(month) {
		return model.SubsidyAdjustmentStat{}, response.ErrInvalidParam("month must be YYYY-MM")
	}
	st, err := store.StatsSubsidyAdjustments(ctx, s.db, month)
	if err != nil {
		return model.SubsidyAdjustmentStat{}, response.NewBizError(response.CodeDBError, err.Error())
	}
	return st, nil
}

// isDupKey reports whether err is a MySQL duplicate-key (1062) error.
func isDupKey(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "Error 1062")
}
