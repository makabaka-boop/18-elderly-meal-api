package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"elderly-meal-api/internal/model"
)

// ErrNoRow indicates a status-transition update affected no rows.
var ErrNoRow = errors.New("no rows affected")

// ErrQuotaInsufficient indicates a subsidy operation would exceed the remaining quota.
var ErrQuotaInsufficient = errors.New("subsidy quota insufficient")

// DBTX is implemented by both *sql.DB and *sql.Tx so methods can run in or out of a transaction.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store { return &Store{db: db} }

func (s *Store) DB() *sql.DB { return s.db }

// Begin starts a transaction.
func (s *Store) Begin(ctx context.Context) (*sql.Tx, error) {
	return s.db.BeginTx(ctx, nil)
}

// ---------- operation logs ----------

func LogOp(ctx context.Context, q DBTX, entityType string, entityID int64, action, operator, detail string) {
	_, _ = q.ExecContext(ctx,
		`INSERT INTO operation_logs (entity_type, entity_id, action, detail, operator) VALUES (?,?,?,?,?)`,
		entityType, entityID, action, detail, operator)
}

// ---------- dietary tags ----------

func CreateTag(ctx context.Context, q DBTX, t *model.Tag) error {
	res, err := q.ExecContext(ctx, `INSERT INTO dietary_tags (name, kind) VALUES (?,?)`, t.Name, t.Kind)
	if err != nil {
		return err
	}
	t.ID, _ = res.LastInsertId()
	return nil
}

func GetTag(ctx context.Context, q DBTX, id int64) (*model.Tag, error) {
	t := &model.Tag{}
	var archived sql.NullTime
	err := q.QueryRowContext(ctx,
		`SELECT id, name, kind, created_at, archived_at FROM dietary_tags WHERE id=?`, id).
		Scan(&t.ID, &t.Name, &t.Kind, &t.CreatedAt, &archived)
	if err != nil {
		return nil, err
	}
	t.ArchivedAt = archivedTime(archived)
	return t, nil
}

func UpdateTag(ctx context.Context, q DBTX, t *model.Tag) error {
	_, err := q.ExecContext(ctx, `UPDATE dietary_tags SET name=?, kind=? WHERE id=? AND archived_at IS NULL`, t.Name, t.Kind, t.ID)
	return err
}

func ArchiveTag(ctx context.Context, q DBTX, id int64) error {
	_, err := q.ExecContext(ctx, `UPDATE dietary_tags SET archived_at=NOW() WHERE id=? AND archived_at IS NULL`, id)
	return err
}

func ListTags(ctx context.Context, q DBTX, name string, page, size int) ([]model.Tag, int64, error) {
	where := "WHERE archived_at IS NULL"
	args := []any{}
	if name != "" {
		where += " AND name LIKE ?"
		args = append(args, "%"+name+"%")
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM dietary_tags "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		"SELECT id, name, kind, created_at, archived_at FROM dietary_tags "+where+" ORDER BY id DESC LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.Tag{}
	for rows.Next() {
		var t model.Tag
		var ar sql.NullTime
		if err := rows.Scan(&t.ID, &t.Name, &t.Kind, &t.CreatedAt, &ar); err != nil {
			return nil, 0, err
		}
		t.ArchivedAt = archivedTime(ar)
		out = append(out, t)
	}
	return out, total, nil
}

// ---------- elders ----------

func CreateElder(ctx context.Context, q DBTX, e *model.Elder) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO elders (name, phone, address, community_area, status, created_by, updated_by) VALUES (?,?,?,?,?,?,?)`,
		e.Name, e.Phone, e.Address, e.CommunityArea, e.Status, e.CreatedBy, e.UpdatedBy)
	if err != nil {
		return err
	}
	e.ID, _ = res.LastInsertId()
	return SetElderTags(ctx, q, e.ID, e.TagIDs)
}

func GetElder(ctx context.Context, q DBTX, id int64) (*model.Elder, error) {
	e := &model.Elder{}
	var archived sql.NullTime
	err := q.QueryRowContext(ctx,
		`SELECT id, name, phone, address, community_area, status, created_by, updated_by, created_at, updated_at, archived_at
		 FROM elders WHERE id=?`, id).
		Scan(&e.ID, &e.Name, &e.Phone, &e.Address, &e.CommunityArea, &e.Status, &e.CreatedBy, &e.UpdatedBy, &e.CreatedAt, &e.UpdatedAt, &archived)
	if err != nil {
		return nil, err
	}
	e.ArchivedAt = archivedTime(archived)
	e.Tags, _ = elderTags(ctx, q, id)
	for _, t := range e.Tags {
		e.TagIDs = append(e.TagIDs, t.ID)
	}
	return e, nil
}

func UpdateElder(ctx context.Context, q DBTX, e *model.Elder) error {
	_, err := q.ExecContext(ctx,
		`UPDATE elders SET name=?, phone=?, address=?, community_area=?, status=?, updated_by=? WHERE id=? AND archived_at IS NULL`,
		e.Name, e.Phone, e.Address, e.CommunityArea, e.Status, e.UpdatedBy, e.ID)
	if err != nil {
		return err
	}
	return SetElderTags(ctx, q, e.ID, e.TagIDs)
}

func ArchiveElder(ctx context.Context, q DBTX, id int64) error {
	_, err := q.ExecContext(ctx, `UPDATE elders SET archived_at=NOW(), status=? WHERE id=? AND archived_at IS NULL`, model.StatusDisabled, id)
	return err
}

func ListElders(ctx context.Context, q DBTX, name, area string, status, page, size int) ([]model.Elder, int64, error) {
	where := "WHERE archived_at IS NULL"
	args := []any{}
	if name != "" {
		where += " AND name LIKE ?"
		args = append(args, "%"+name+"%")
	}
	if area != "" {
		where += " AND community_area=?"
		args = append(args, area)
	}
	if status != 0 {
		where += " AND status=?"
		args = append(args, status)
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM elders "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT id, name, phone, address, community_area, status, created_by, updated_by, created_at, updated_at, archived_at
		 FROM elders `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.Elder{}
	for rows.Next() {
		var e model.Elder
		var ar sql.NullTime
		if err := rows.Scan(&e.ID, &e.Name, &e.Phone, &e.Address, &e.CommunityArea, &e.Status, &e.CreatedBy, &e.UpdatedBy, &e.CreatedAt, &e.UpdatedAt, &ar); err != nil {
			return nil, 0, err
		}
		e.ArchivedAt = archivedTime(ar)
		out = append(out, e)
	}
	return out, total, nil
}

func SetElderTags(ctx context.Context, q DBTX, elderID int64, tagIDs []int64) error {
	_, _ = q.ExecContext(ctx, `DELETE FROM elder_tags WHERE elder_id=?`, elderID)
	for _, tid := range tagIDs {
		if _, err := q.ExecContext(ctx, `INSERT IGNORE INTO elder_tags (elder_id, tag_id) VALUES (?,?)`, elderID, tid); err != nil {
			return err
		}
	}
	return nil
}

func elderTags(ctx context.Context, q DBTX, elderID int64) ([]model.Tag, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT t.id, t.name, t.kind, t.created_at FROM dietary_tags t
		 JOIN elder_tags et ON et.tag_id=t.id WHERE et.elder_id=?`, elderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Tag{}
	for rows.Next() {
		var t model.Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Kind, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// ---------- menus / dishes ----------

func CreateMenu(ctx context.Context, q DBTX, m *model.Menu) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO menus (serve_date, meal_type, status, unit_price, created_by) VALUES (?,?,?,?,?)`,
		m.ServeDate, m.MealType, m.Status, m.UnitPrice, m.CreatedBy)
	if err != nil {
		return err
	}
	m.ID, _ = res.LastInsertId()
	for _, d := range m.Dishes {
		dr, err := q.ExecContext(ctx, `INSERT INTO dishes (menu_id, name) VALUES (?,?)`, m.ID, d.Name)
		if err != nil {
			return err
		}
		d.ID, _ = dr.LastInsertId()
		d.MenuID = m.ID
		for _, tid := range d.AllergyTags {
			if _, err := q.ExecContext(ctx, `INSERT IGNORE INTO dish_tags (dish_id, tag_id) VALUES (?,?)`, d.ID, tid); err != nil {
				return err
			}
		}
	}
	return nil
}

func GetMenu(ctx context.Context, q DBTX, id int64) (*model.Menu, error) {
	m := &model.Menu{}
	var archived sql.NullTime
	var serveDate dateValue
	err := q.QueryRowContext(ctx,
		`SELECT id, serve_date, meal_type, status, unit_price, created_by, created_at, updated_at, archived_at FROM menus WHERE id=?`, id).
		Scan(&m.ID, &serveDate, &m.MealType, &m.Status, &m.UnitPrice, &m.CreatedBy, &m.CreatedAt, &m.UpdatedAt, &archived)
	if err != nil {
		return nil, err
	}
	m.ServeDate = serveDate.String()
	m.ArchivedAt = archivedTime(archived)
	m.Dishes, _ = menuDishes(ctx, q, m.ID)
	return m, nil
}

func UpdateMenu(ctx context.Context, q DBTX, m *model.Menu) error {
	_, err := q.ExecContext(ctx,
		`UPDATE menus SET serve_date=?, meal_type=?, status=?, unit_price=? WHERE id=? AND archived_at IS NULL`,
		m.ServeDate, m.MealType, m.Status, m.UnitPrice, m.ID)
	if err != nil {
		return err
	}
	// Replace dishes: delete old, insert new.
	if _, err := q.ExecContext(ctx, `DELETE FROM dishes WHERE menu_id=?`, m.ID); err != nil {
		return err
	}
	for _, d := range m.Dishes {
		dr, err := q.ExecContext(ctx, `INSERT INTO dishes (menu_id, name) VALUES (?,?)`, m.ID, d.Name)
		if err != nil {
			return err
		}
		d.ID, _ = dr.LastInsertId()
		d.MenuID = m.ID
		for _, tid := range d.AllergyTags {
			if _, err := q.ExecContext(ctx, `INSERT IGNORE INTO dish_tags (dish_id, tag_id) VALUES (?,?)`, d.ID, tid); err != nil {
				return err
			}
		}
	}
	return nil
}

func ArchiveMenu(ctx context.Context, q DBTX, id int64) error {
	_, err := q.ExecContext(ctx, `UPDATE menus SET archived_at=NOW(), status=? WHERE id=? AND archived_at IS NULL`, model.StatusDisabled, id)
	return err
}

func ListMenus(ctx context.Context, q DBTX, date, mealType string, status, page, size int) ([]model.Menu, int64, error) {
	where := "WHERE archived_at IS NULL"
	args := []any{}
	if date != "" {
		where += " AND serve_date=?"
		args = append(args, date)
	}
	if mealType != "" {
		where += " AND meal_type=?"
		args = append(args, mealType)
	}
	if status != 0 {
		where += " AND status=?"
		args = append(args, status)
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM menus "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT id, serve_date, meal_type, status, unit_price, created_by, created_at, updated_at, archived_at FROM menus `+where+` ORDER BY serve_date DESC, id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.Menu{}
	for rows.Next() {
		var m model.Menu
		var ar sql.NullTime
		var serveDate dateValue
		if err := rows.Scan(&m.ID, &serveDate, &m.MealType, &m.Status, &m.UnitPrice, &m.CreatedBy, &m.CreatedAt, &m.UpdatedAt, &ar); err != nil {
			return nil, 0, err
		}
		m.ServeDate = serveDate.String()
		m.ArchivedAt = archivedTime(ar)
		out = append(out, m)
	}
	return out, total, nil
}

func FindEnabledMenu(ctx context.Context, q DBTX, date, mealType string) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx,
		`SELECT id FROM menus WHERE serve_date=? AND meal_type=? AND status=? AND archived_at IS NULL`,
		date, mealType, model.StatusActive).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return id, err
}

func menuDishes(ctx context.Context, q DBTX, menuID int64) ([]model.Dish, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT d.id, d.menu_id, d.name, dt.tag_id FROM dishes d
		 LEFT JOIN dish_tags dt ON dt.dish_id=d.id WHERE d.menu_id=? ORDER BY d.id`, menuID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Dish{}
	idx := map[int64]int{}
	for rows.Next() {
		var dishID, menuID int64
		var name string
		var tagID sql.NullInt64
		if err := rows.Scan(&dishID, &menuID, &name, &tagID); err != nil {
			return nil, err
		}
		pos, ok := idx[dishID]
		if !ok {
			out = append(out, model.Dish{ID: dishID, MenuID: menuID, Name: name})
			pos = len(out) - 1
			idx[dishID] = pos
		}
		if tagID.Valid {
			out[pos].AllergyTags = append(out[pos].AllergyTags, tagID.Int64)
		}
	}
	return out, nil
}

// ---------- delivery persons ----------

func CreateDeliveryPerson(ctx context.Context, q DBTX, p *model.DeliveryPerson) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO delivery_persons (name, phone, community_area, status, created_by, updated_by) VALUES (?,?,?,?,?,?)`,
		p.Name, p.Phone, p.CommunityArea, p.Status, p.CreatedBy, p.UpdatedBy)
	if err != nil {
		return err
	}
	p.ID, _ = res.LastInsertId()
	return nil
}

func GetDeliveryPerson(ctx context.Context, q DBTX, id int64) (*model.DeliveryPerson, error) {
	p := &model.DeliveryPerson{}
	var archived sql.NullTime
	err := q.QueryRowContext(ctx,
		`SELECT id, name, phone, community_area, status, created_by, updated_by, created_at, updated_at, archived_at FROM delivery_persons WHERE id=?`, id).
		Scan(&p.ID, &p.Name, &p.Phone, &p.CommunityArea, &p.Status, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt, &archived)
	if err != nil {
		return nil, err
	}
	p.ArchivedAt = archivedTime(archived)
	return p, nil
}

func UpdateDeliveryPerson(ctx context.Context, q DBTX, p *model.DeliveryPerson) error {
	_, err := q.ExecContext(ctx,
		`UPDATE delivery_persons SET name=?, phone=?, community_area=?, status=?, updated_by=? WHERE id=? AND archived_at IS NULL`,
		p.Name, p.Phone, p.CommunityArea, p.Status, p.UpdatedBy, p.ID)
	return err
}

func ArchiveDeliveryPerson(ctx context.Context, q DBTX, id int64) error {
	_, err := q.ExecContext(ctx, `UPDATE delivery_persons SET archived_at=NOW(), status=? WHERE id=? AND archived_at IS NULL`, model.StatusDisabled, id)
	return err
}

func ListDeliveryPersons(ctx context.Context, q DBTX, name, area string, status, page, size int) ([]model.DeliveryPerson, int64, error) {
	where := "WHERE archived_at IS NULL"
	args := []any{}
	if name != "" {
		where += " AND name LIKE ?"
		args = append(args, "%"+name+"%")
	}
	if area != "" {
		where += " AND community_area=?"
		args = append(args, area)
	}
	if status != 0 {
		where += " AND status=?"
		args = append(args, status)
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM delivery_persons "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT id, name, phone, community_area, status, created_by, updated_by, created_at, updated_at, archived_at FROM delivery_persons `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.DeliveryPerson{}
	for rows.Next() {
		var p model.DeliveryPerson
		var ar sql.NullTime
		if err := rows.Scan(&p.ID, &p.Name, &p.Phone, &p.CommunityArea, &p.Status, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt, &ar); err != nil {
			return nil, 0, err
		}
		p.ArchivedAt = archivedTime(ar)
		out = append(out, p)
	}
	return out, total, nil
}

// ---------- orders ----------

func CreateOrder(ctx context.Context, q DBTX, o *model.Order) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO orders (elder_id, menu_id, serve_date, meal_type, portions, status, note,
			unit_price, original_amount, subsidy_amount, payable_amount, subsidy_account_id, subsidy_txn_id, created_by, updated_by)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		o.ElderID, o.MenuID, o.ServeDate, o.MealType, o.Portions, o.Status, o.Note,
		o.UnitPrice, o.OriginalAmount, o.SubsidyAmount, o.PayableAmount, o.SubsidyAccountID, o.SubsidyTxnID, o.CreatedBy, o.UpdatedBy)
	if err != nil {
		return err
	}
	o.ID, _ = res.LastInsertId()
	return nil
}

func GetOrder(ctx context.Context, q DBTX, id int64) (*model.Order, error) {
	o := &model.Order{}
	var serveDate dateValue
	err := q.QueryRowContext(ctx,
		`SELECT id, elder_id, menu_id, serve_date, meal_type, portions, status, note,
		        unit_price, original_amount, subsidy_amount, payable_amount, subsidy_account_id, subsidy_txn_id,
		        created_by, updated_by, created_at, updated_at FROM orders WHERE id=?`, id).
		Scan(&o.ID, &o.ElderID, &o.MenuID, &serveDate, &o.MealType, &o.Portions, &o.Status, &o.Note,
			&o.UnitPrice, &o.OriginalAmount, &o.SubsidyAmount, &o.PayableAmount, &o.SubsidyAccountID, &o.SubsidyTxnID,
			&o.CreatedBy, &o.UpdatedBy, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	o.ServeDate = serveDate.String()
	return o, nil
}

// GetOrderForUpdate reads an order with a row lock for use inside a transaction.
func GetOrderForUpdate(ctx context.Context, q DBTX, id int64) (*model.Order, error) {
	o := &model.Order{}
	var serveDate dateValue
	err := q.QueryRowContext(ctx,
		`SELECT id, elder_id, menu_id, serve_date, meal_type, portions, status, note,
		        unit_price, original_amount, subsidy_amount, payable_amount, subsidy_account_id, subsidy_txn_id,
		        created_by, updated_by, created_at, updated_at FROM orders WHERE id=? FOR UPDATE`, id).
		Scan(&o.ID, &o.ElderID, &o.MenuID, &serveDate, &o.MealType, &o.Portions, &o.Status, &o.Note,
			&o.UnitPrice, &o.OriginalAmount, &o.SubsidyAmount, &o.PayableAmount, &o.SubsidyAccountID, &o.SubsidyTxnID,
			&o.CreatedBy, &o.UpdatedBy, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	o.ServeDate = serveDate.String()
	return o, nil
}

func UpdateOrderFields(ctx context.Context, q DBTX, o *model.Order) error {
	_, err := q.ExecContext(ctx,
		`UPDATE orders SET portions=?, note=?, unit_price=?, original_amount=?, payable_amount=?, updated_by=? WHERE id=? AND status=?`,
		o.Portions, o.Note, o.UnitPrice, o.OriginalAmount, o.PayableAmount, o.UpdatedBy, o.ID, model.OrderPending)
	return err
}

// SetOrderSubsidy records the frozen subsidy on an order during confirm.
func SetOrderSubsidy(ctx context.Context, q DBTX, o *model.Order) error {
	_, err := q.ExecContext(ctx,
		`UPDATE orders SET subsidy_amount=?, payable_amount=?, subsidy_account_id=?, subsidy_txn_id=? WHERE id=?`,
		o.SubsidyAmount, o.PayableAmount, o.SubsidyAccountID, o.SubsidyTxnID, o.ID)
	return err
}

// ClearOrderSubsidy clears the freeze reference (used when subsidy is released
// after cancellation or rejection so the order no longer points at a frozen txn).
func ClearOrderSubsidy(ctx context.Context, q DBTX, orderID int64) error {
	_, err := q.ExecContext(ctx,
		`UPDATE orders SET subsidy_amount=0, payable_amount=original_amount, subsidy_account_id=0, subsidy_txn_id=0 WHERE id=?`,
		orderID)
	return err
}

// ClearOrderSubsidyFreezeRef removes only the temporary freeze transaction
// reference after successful write-off. The settled order's subsidy amount,
// payable amount, and account association remain as financial history.
func ClearOrderSubsidyFreezeRef(ctx context.Context, q DBTX, orderID int64) error {
	_, err := q.ExecContext(ctx, `UPDATE orders SET subsidy_txn_id=0 WHERE id=?`, orderID)
	return err
}

func SetOrderStatus(ctx context.Context, q DBTX, id int64, from, to, operator string) error {
	res, err := q.ExecContext(ctx, `UPDATE orders SET status=?, updated_by=? WHERE id=? AND status=?`, to, operator, id, from)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

type OrderFilter struct {
	ServeDate        string
	MealType         string
	CommunityArea    string
	DeliveryPersonID int64
	Status           string
}

func ListOrders(ctx context.Context, q DBTX, f OrderFilter, page, size int) ([]model.OrderDetail, int64, error) {
	where := "WHERE 1=1"
	args := []any{}
	if f.ServeDate != "" {
		where += " AND o.serve_date=?"
		args = append(args, f.ServeDate)
	}
	if f.MealType != "" {
		where += " AND o.meal_type=?"
		args = append(args, f.MealType)
	}
	if f.CommunityArea != "" {
		where += " AND e.community_area=?"
		args = append(args, f.CommunityArea)
	}
	if f.DeliveryPersonID != 0 {
		where += " AND t.delivery_person_id=?"
		args = append(args, f.DeliveryPersonID)
	}
	if f.Status != "" {
		where += " AND o.status=?"
		args = append(args, f.Status)
	}
	var total int64
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM orders o LEFT JOIN elders e ON e.id=o.elder_id LEFT JOIN delivery_tasks t ON t.order_id=o.id `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT o.id, o.elder_id, o.menu_id, o.serve_date, o.meal_type, o.portions, o.status, o.note,
		        o.unit_price, o.original_amount, o.subsidy_amount, o.payable_amount, o.subsidy_account_id, o.subsidy_txn_id,
		        o.created_by, o.updated_by, o.created_at, o.updated_at,
		        e.name, e.community_area, t.id, t.status, t.delivery_person_id
		 FROM orders o
		 LEFT JOIN elders e ON e.id=o.elder_id
		 LEFT JOIN delivery_tasks t ON t.order_id=o.id
		 `+where+` ORDER BY o.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.OrderDetail{}
	for rows.Next() {
		var d model.OrderDetail
		var elderName, area sql.NullString
		var taskID sql.NullInt64
		var taskStatus sql.NullString
		var dpID sql.NullInt64
		var serveDate dateValue
		if err := rows.Scan(&d.ID, &d.ElderID, &d.MenuID, &serveDate, &d.MealType, &d.Portions, &d.Status, &d.Note,
			&d.UnitPrice, &d.OriginalAmount, &d.SubsidyAmount, &d.PayableAmount, &d.SubsidyAccountID, &d.SubsidyTxnID,
			&d.CreatedBy, &d.UpdatedBy, &d.CreatedAt, &d.UpdatedAt,
			&elderName, &area, &taskID, &taskStatus, &dpID); err != nil {
			return nil, 0, err
		}
		d.ServeDate = serveDate.String()
		d.ElderName = elderName.String
		d.CommunityArea = area.String
		d.TaskID = taskID.Int64
		d.TaskStatus = taskStatus.String
		d.DeliveryPersonID = dpID.Int64
		out = append(out, d)
	}
	return out, total, nil
}

// ---------- delivery tasks ----------

func CreateTask(ctx context.Context, q DBTX, t *model.DeliveryTask) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO delivery_tasks (order_id, delivery_person_id, status, created_by, updated_by) VALUES (?,?,?,?,?)`,
		t.OrderID, t.DeliveryPersonID, t.Status, t.CreatedBy, t.UpdatedBy)
	if err != nil {
		return err
	}
	t.ID, _ = res.LastInsertId()
	return nil
}

func GetTask(ctx context.Context, q DBTX, id int64) (*model.DeliveryTask, error) {
	t := &model.DeliveryTask{}
	var dpID sql.NullInt64
	err := q.QueryRowContext(ctx,
		`SELECT id, order_id, delivery_person_id, status, created_by, updated_by, created_at, updated_at FROM delivery_tasks WHERE id=?`, id).
		Scan(&t.ID, &t.OrderID, &dpID, &t.Status, &t.CreatedBy, &t.UpdatedBy, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	t.DeliveryPersonID = dpID.Int64
	return t, nil
}

func GetTaskByOrder(ctx context.Context, q DBTX, orderID int64) (*model.DeliveryTask, error) {
	t := &model.DeliveryTask{}
	var dpID sql.NullInt64
	err := q.QueryRowContext(ctx,
		`SELECT id, order_id, delivery_person_id, status, created_by, updated_by, created_at, updated_at FROM delivery_tasks WHERE order_id=?`, orderID).
		Scan(&t.ID, &t.OrderID, &dpID, &t.Status, &t.CreatedBy, &t.UpdatedBy, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	t.DeliveryPersonID = dpID.Int64
	return t, nil
}

func DispatchTask(ctx context.Context, q DBTX, id, personID int64, operator string) error {
	res, err := q.ExecContext(ctx,
		`UPDATE delivery_tasks SET delivery_person_id=?, status=?, updated_by=? WHERE id=? AND status IN (?,?)`,
		personID, model.TaskDispatched, operator, id, model.TaskPending, model.TaskRejected)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

func SetTaskStatus(ctx context.Context, q DBTX, id int64, from, to, operator string) error {
	res, err := q.ExecContext(ctx, `UPDATE delivery_tasks SET status=?, updated_by=? WHERE id=? AND status=?`, to, operator, id, from)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

func CancelTask(ctx context.Context, q DBTX, orderID int64, operator string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE delivery_tasks SET status=?, updated_by=? WHERE order_id=? AND status=?`,
		model.TaskCancelled, operator, orderID, model.TaskPending)
	return err
}

func ListTasks(ctx context.Context, q DBTX, personID int64, status string, page, size int) ([]model.DeliveryTask, int64, error) {
	where := "WHERE 1=1"
	args := []any{}
	if personID != 0 {
		where += " AND delivery_person_id=?"
		args = append(args, personID)
	}
	if status != "" {
		where += " AND status=?"
		args = append(args, status)
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM delivery_tasks "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT id, order_id, delivery_person_id, status, created_by, updated_by, created_at, updated_at FROM delivery_tasks `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.DeliveryTask{}
	for rows.Next() {
		var t model.DeliveryTask
		var dpID sql.NullInt64
		if err := rows.Scan(&t.ID, &t.OrderID, &dpID, &t.Status, &t.CreatedBy, &t.UpdatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, 0, err
		}
		t.DeliveryPersonID = dpID.Int64
		out = append(out, t)
	}
	return out, total, nil
}

// ---------- sign-offs ----------

func CreateSignOff(ctx context.Context, q DBTX, s *model.SignOff) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO sign_offs (task_id, sign_time, sign_method, result, note, reject_reason, operator) VALUES (?,?,?,?,?,?,?)`,
		s.TaskID, s.SignTime, s.SignMethod, s.Result, s.Note, s.RejectReason, s.Operator)
	if err != nil {
		return err
	}
	s.ID, _ = res.LastInsertId()
	return nil
}

func GetSignOff(ctx context.Context, q DBTX, taskID int64) (*model.SignOff, error) {
	s := &model.SignOff{}
	err := q.QueryRowContext(ctx,
		`SELECT id, task_id, sign_time, sign_method, result, note, reject_reason, operator, created_at FROM sign_offs WHERE task_id=?`, taskID).
		Scan(&s.ID, &s.TaskID, &s.SignTime, &s.SignMethod, &s.Result, &s.Note, &s.RejectReason, &s.Operator, &s.CreatedAt)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// ---------- stats ----------

func StatsTodayMeals(ctx context.Context, q DBTX, date string) ([]model.MealCount, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT meal_type, COALESCE(SUM(portions),0), COUNT(*) FROM orders WHERE serve_date=? AND status!=? GROUP BY meal_type`,
		date, model.OrderCancelled)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.MealCount{}
	for rows.Next() {
		var m model.MealCount
		if err := rows.Scan(&m.MealType, &m.Portions, &m.Orders); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func StatsDeliveryCompletion(ctx context.Context, q DBTX) (model.DeliveryCompletion, error) {
	var c model.DeliveryCompletion
	rows, err := q.QueryContext(ctx,
		`SELECT status, COUNT(*) FROM delivery_tasks WHERE status NOT IN (?) GROUP BY status`,
		model.TaskCancelled)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return c, err
		}
		c.Total += n
		switch status {
		case model.TaskSigned:
			c.Signed += n
		case model.TaskRejected:
			c.Rejected += n
		default:
			c.InProgress += n
		}
	}
	if c.Total > 0 {
		c.Rate = float64(c.Signed) / float64(c.Total)
	}
	return c, nil
}

func StatsAreaSummary(ctx context.Context, q DBTX, date string) ([]model.AreaSummary, error) {
	args := []any{}
	where := "WHERE o.status!=?"
	args = append(args, model.OrderCancelled)
	if date != "" {
		where += " AND o.serve_date=?"
		args = append(args, date)
	}
	rows, err := q.QueryContext(ctx,
		`SELECT e.community_area, COUNT(*), COALESCE(SUM(o.portions),0) FROM orders o
		 JOIN elders e ON e.id=o.elder_id `+where+` GROUP BY e.community_area ORDER BY COUNT(*) DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.AreaSummary{}
	for rows.Next() {
		var a model.AreaSummary
		if err := rows.Scan(&a.CommunityArea, &a.Orders, &a.Portions); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func archivedTime(n sql.NullTime) *time.Time {
	if n.Valid {
		return &n.Time
	}
	return nil
}

// dateValue normalizes MySQL DATE values for DSNs with or without parseTime.
type dateValue string

func (d *dateValue) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*d = ""
	case time.Time:
		*d = dateValue(v.Format("2006-01-02"))
	case []byte:
		*d = dateValue(v)
	case string:
		*d = dateValue(v)
	default:
		return errors.New("unsupported MySQL DATE value")
	}
	return nil
}

func (d dateValue) String() string { return string(d) }

// ---------- subsidy rules ----------

func CreateSubsidyRule(ctx context.Context, q DBTX, r *model.SubsidyRule) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO subsidy_rules (name, community_area, tag_id, deduction_per_portion, monthly_cap, status, created_by, updated_by)
		 VALUES (?,?,?,?,?,?,?,?)`,
		r.Name, r.CommunityArea, r.TagID, r.DeductionPerPortion, r.MonthlyCap, r.Status, r.CreatedBy, r.UpdatedBy)
	if err != nil {
		return err
	}
	r.ID, _ = res.LastInsertId()
	return nil
}

func GetSubsidyRule(ctx context.Context, q DBTX, id int64) (*model.SubsidyRule, error) {
	r := &model.SubsidyRule{}
	err := q.QueryRowContext(ctx,
		`SELECT id, name, community_area, tag_id, deduction_per_portion, monthly_cap, status, created_by, updated_by, created_at, updated_at
		 FROM subsidy_rules WHERE id=?`, id).
		Scan(&r.ID, &r.Name, &r.CommunityArea, &r.TagID, &r.DeductionPerPortion, &r.MonthlyCap, &r.Status, &r.CreatedBy, &r.UpdatedBy, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return r, nil
}

func UpdateSubsidyRule(ctx context.Context, q DBTX, r *model.SubsidyRule) error {
	res, err := q.ExecContext(ctx,
		`UPDATE subsidy_rules SET name=?, community_area=?, tag_id=?, deduction_per_portion=?, monthly_cap=?, updated_by=? WHERE id=?`,
		r.Name, r.CommunityArea, r.TagID, r.DeductionPerPortion, r.MonthlyCap, r.UpdatedBy, r.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

func SetSubsidyRuleStatus(ctx context.Context, q DBTX, id int64, status int, operator string) error {
	res, err := q.ExecContext(ctx,
		`UPDATE subsidy_rules SET status=?, updated_by=? WHERE id=?`,
		status, operator, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

func ListSubsidyRules(ctx context.Context, q DBTX, area string, tagID int64, status, page, size int) ([]model.SubsidyRule, int64, error) {
	where := "WHERE 1=1"
	args := []any{}
	if area != "" {
		where += " AND community_area=?"
		args = append(args, area)
	}
	if tagID != 0 {
		where += " AND tag_id=?"
		args = append(args, tagID)
	}
	if status != 0 {
		where += " AND status=?"
		args = append(args, status)
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM subsidy_rules "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT id, name, community_area, tag_id, deduction_per_portion, monthly_cap, status, created_by, updated_by, created_at, updated_at
		 FROM subsidy_rules `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.SubsidyRule{}
	for rows.Next() {
		var r model.SubsidyRule
		if err := rows.Scan(&r.ID, &r.Name, &r.CommunityArea, &r.TagID, &r.DeductionPerPortion, &r.MonthlyCap, &r.Status, &r.CreatedBy, &r.UpdatedBy, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, nil
}

// MatchSubsidyRule finds the best enabled rule for an elder's area and tags.
// A rule matches if its community_area is empty (all areas) or equals the
// elder's area, AND its tag_id is 0 (all tags) or is one of the elder's tags.
// The best match is the rule with the highest deduction_per_portion (tiebreak
// highest monthly_cap), i.e. the most beneficial to the elder.
func MatchSubsidyRule(ctx context.Context, q DBTX, area string, tagIDs []int64) (*model.SubsidyRule, error) {
	args := []any{model.StatusActive, area}
	tagClause := " AND (tag_id=0"
	if len(tagIDs) > 0 {
		tagClause += " OR tag_id IN (?" + strings.Repeat(",?", len(tagIDs)-1) + ")"
		for _, id := range tagIDs {
			args = append(args, id)
		}
	}
	tagClause += ")"
	rows, err := q.QueryContext(ctx,
		`SELECT id, name, community_area, tag_id, deduction_per_portion, monthly_cap, status, created_by, updated_by, created_at, updated_at
		 FROM subsidy_rules
		 WHERE status=? AND (community_area='' OR community_area=?)`+tagClause+`
		 ORDER BY deduction_per_portion DESC, monthly_cap DESC, id ASC LIMIT 1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r model.SubsidyRule
		if err := rows.Scan(&r.ID, &r.Name, &r.CommunityArea, &r.TagID, &r.DeductionPerPortion, &r.MonthlyCap, &r.Status, &r.CreatedBy, &r.UpdatedBy, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		return &r, nil
	}
	return nil, nil
}

// ---------- subsidy accounts ----------

func CreateSubsidyAccount(ctx context.Context, q DBTX, a *model.SubsidyAccount) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO subsidy_accounts (elder_id, month, total_amount, used_amount, frozen_amount, status, created_by, updated_by)
		 VALUES (?,?,?,?,?,?,?,?)`,
		a.ElderID, a.Month, a.TotalAmount, a.UsedAmount, a.FrozenAmount, a.Status, a.CreatedBy, a.UpdatedBy)
	if err != nil {
		return err
	}
	a.ID, _ = res.LastInsertId()
	return nil
}

func GetSubsidyAccount(ctx context.Context, q DBTX, id int64) (*model.SubsidyAccount, error) {
	a := &model.SubsidyAccount{}
	err := q.QueryRowContext(ctx,
		`SELECT a.id, a.elder_id, a.month, a.total_amount, a.used_amount, a.frozen_amount, a.status,
		        a.created_by, a.updated_by, a.created_at, a.updated_at, e.name, e.community_area
		 FROM subsidy_accounts a
		 LEFT JOIN elders e ON e.id=a.elder_id
		 WHERE a.id=?`, id).
		Scan(&a.ID, &a.ElderID, &a.Month, &a.TotalAmount, &a.UsedAmount, &a.FrozenAmount, &a.Status,
			&a.CreatedBy, &a.UpdatedBy, &a.CreatedAt, &a.UpdatedAt, &a.ElderName, &a.CommunityArea)
	if err != nil {
		return nil, err
	}
	a.Remaining = a.TotalAmount - a.UsedAmount - a.FrozenAmount
	return a, nil
}

// GetSubsidyAccountByElderMonth returns the account for an elder in a month.
func GetSubsidyAccountByElderMonth(ctx context.Context, q DBTX, elderID int64, month string) (*model.SubsidyAccount, error) {
	a := &model.SubsidyAccount{}
	err := q.QueryRowContext(ctx,
		`SELECT id, elder_id, month, total_amount, used_amount, frozen_amount, status, created_by, updated_by, created_at, updated_at
		 FROM subsidy_accounts WHERE elder_id=? AND month=?`, elderID, month).
		Scan(&a.ID, &a.ElderID, &a.Month, &a.TotalAmount, &a.UsedAmount, &a.FrozenAmount, &a.Status, &a.CreatedBy, &a.UpdatedBy, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

// GetSubsidyAccountForUpdate reads an account with a row lock for use inside a
// transaction, serializing concurrent confirm/cancel/sign-off on the same account.
func GetSubsidyAccountForUpdate(ctx context.Context, q DBTX, id int64) (*model.SubsidyAccount, error) {
	a := &model.SubsidyAccount{}
	err := q.QueryRowContext(ctx,
		`SELECT id, elder_id, month, total_amount, used_amount, frozen_amount, status, created_by, updated_by, created_at, updated_at
		 FROM subsidy_accounts WHERE id=? FOR UPDATE`, id).
		Scan(&a.ID, &a.ElderID, &a.Month, &a.TotalAmount, &a.UsedAmount, &a.FrozenAmount, &a.Status, &a.CreatedBy, &a.UpdatedBy, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func UpdateSubsidyAccountStatus(ctx context.Context, q DBTX, id int64, status int, operator string) error {
	res, err := q.ExecContext(ctx,
		`UPDATE subsidy_accounts SET status=?, updated_by=? WHERE id=?`, status, operator, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

// AdjustSubsidyAccountQuota applies a signed delta to total_amount, refusing to
// reduce the quota below the currently used+frozen amount.
func AdjustSubsidyAccountQuota(ctx context.Context, q DBTX, id int64, delta int) error {
	res, err := q.ExecContext(ctx,
		`UPDATE subsidy_accounts SET total_amount=total_amount+? WHERE id=? AND total_amount+? >= used_amount+frozen_amount`,
		delta, id, delta)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrQuotaInsufficient
	}
	return nil
}

// FreezeSubsidy increases frozen_amount by amount, guarded so it cannot exceed
// the remaining quota (total - used - frozen). Returns ErrQuotaInsufficient if
// the guard fails (e.g. under concurrent confirms racing the row lock).
func FreezeSubsidy(ctx context.Context, q DBTX, id int64, amount int) error {
	res, err := q.ExecContext(ctx,
		`UPDATE subsidy_accounts SET frozen_amount=frozen_amount+? WHERE id=? AND frozen_amount+? <= total_amount-used_amount`,
		amount, id, amount)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrQuotaInsufficient
	}
	return nil
}

// ReleaseSubsidy decreases frozen_amount by amount (cancel/reject), bounded at 0.
func ReleaseSubsidy(ctx context.Context, q DBTX, id int64, amount int) error {
	res, err := q.ExecContext(ctx,
		`UPDATE subsidy_accounts SET frozen_amount=frozen_amount-? WHERE id=? AND frozen_amount >= ?`,
		amount, id, amount)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

// UseSubsidy converts frozen amount to used (sign-off): frozen decreases and
// used increases by the same amount, so remaining is unchanged.
func UseSubsidy(ctx context.Context, q DBTX, id int64, amount int) error {
	res, err := q.ExecContext(ctx,
		`UPDATE subsidy_accounts SET frozen_amount=frozen_amount-?, used_amount=used_amount+? WHERE id=? AND frozen_amount >= ?`,
		amount, amount, id, amount)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

func ListSubsidyAccounts(ctx context.Context, q DBTX, elderID int64, month string, status, page, size int) ([]model.SubsidyAccount, int64, error) {
	where := "WHERE 1=1"
	args := []any{}
	if elderID != 0 {
		where += " AND a.elder_id=?"
		args = append(args, elderID)
	}
	if month != "" {
		where += " AND a.month=?"
		args = append(args, month)
	}
	if status != 0 {
		where += " AND a.status=?"
		args = append(args, status)
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM subsidy_accounts a "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT a.id, a.elder_id, a.month, a.total_amount, a.used_amount, a.frozen_amount, a.status,
		        a.created_by, a.updated_by, a.created_at, a.updated_at, e.name, e.community_area
		 FROM subsidy_accounts a
		 LEFT JOIN elders e ON e.id=a.elder_id
		 `+where+` ORDER BY a.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.SubsidyAccount{}
	for rows.Next() {
		var a model.SubsidyAccount
		if err := rows.Scan(&a.ID, &a.ElderID, &a.Month, &a.TotalAmount, &a.UsedAmount, &a.FrozenAmount, &a.Status,
			&a.CreatedBy, &a.UpdatedBy, &a.CreatedAt, &a.UpdatedAt, &a.ElderName, &a.CommunityArea); err != nil {
			return nil, 0, err
		}
		a.Remaining = a.TotalAmount - a.UsedAmount - a.FrozenAmount
		out = append(out, a)
	}
	return out, total, nil
}

// ---------- subsidy transactions ----------

func CreateSubsidyTxn(ctx context.Context, q DBTX, t *model.SubsidyTxn) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO subsidy_txns (account_id, elder_id, month, type, amount, balance_after, order_id, note, operator)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		t.AccountID, t.ElderID, t.Month, t.Type, t.Amount, t.BalanceAfter, t.OrderID, t.Note, t.Operator)
	if err != nil {
		return err
	}
	t.ID, _ = res.LastInsertId()
	return nil
}

// AccountBalanceAfter reads the current remaining quota snapshot for a txn record.
func AccountBalanceAfter(ctx context.Context, q DBTX, id int64) (int, error) {
	var total, used, frozen int
	err := q.QueryRowContext(ctx,
		`SELECT total_amount, used_amount, frozen_amount FROM subsidy_accounts WHERE id=?`, id).
		Scan(&total, &used, &frozen)
	if err != nil {
		return 0, err
	}
	return total - used - frozen, nil
}

func ListSubsidyTxns(ctx context.Context, q DBTX, accountID, elderID int64, month, txnType string, page, size int) ([]model.SubsidyTxn, int64, error) {
	where := "WHERE 1=1"
	args := []any{}
	if accountID != 0 {
		where += " AND t.account_id=?"
		args = append(args, accountID)
	}
	if elderID != 0 {
		where += " AND t.elder_id=?"
		args = append(args, elderID)
	}
	if month != "" {
		where += " AND t.month=?"
		args = append(args, month)
	}
	if txnType != "" {
		where += " AND t.type=?"
		args = append(args, txnType)
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM subsidy_txns t "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT t.id, t.account_id, t.elder_id, t.month, t.type, t.amount, t.balance_after, t.order_id, t.note, t.operator, t.created_at, e.name
		 FROM subsidy_txns t
		 LEFT JOIN elders e ON e.id=t.elder_id
		 `+where+` ORDER BY t.id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.SubsidyTxn{}
	for rows.Next() {
		var x model.SubsidyTxn
		if err := rows.Scan(&x.ID, &x.AccountID, &x.ElderID, &x.Month, &x.Type, &x.Amount, &x.BalanceAfter, &x.OrderID, &x.Note, &x.Operator, &x.CreatedAt, &x.ElderName); err != nil {
			return nil, 0, err
		}
		out = append(out, x)
	}
	return out, total, nil
}

// SummarizeSubsidyTxns aggregates transactions by type for a month (and optional elder).
func SummarizeSubsidyTxns(ctx context.Context, q DBTX, elderID int64, month string) ([]model.TxnTypeCount, error) {
	args := []any{}
	where := "WHERE month=?"
	args = append(args, month)
	if elderID != 0 {
		where += " AND elder_id=?"
		args = append(args, elderID)
	}
	rows, err := q.QueryContext(ctx,
		`SELECT type, COUNT(*), COALESCE(SUM(amount),0) FROM subsidy_txns `+where+` GROUP BY type ORDER BY type`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.TxnTypeCount{}
	for rows.Next() {
		var c model.TxnTypeCount
		if err := rows.Scan(&c.Type, &c.Count, &c.Amount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// ---------- subsidy stats ----------

func StatsSubsidyMonthlyUsage(ctx context.Context, q DBTX, month string) (model.SubsidyMonthlyUsage, error) {
	var u model.SubsidyMonthlyUsage
	u.Month = month
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(total_amount),0), COALESCE(SUM(used_amount),0), COALESCE(SUM(frozen_amount),0)
		 FROM subsidy_accounts WHERE month=?`, month).
		Scan(&u.AccountCount, &u.TotalQuota, &u.TotalUsed, &u.TotalFrozen)
	if err != nil {
		return u, err
	}
	if u.TotalQuota > 0 {
		u.UsageRate = float64(u.TotalUsed) / float64(u.TotalQuota)
	}
	return u, nil
}

func StatsSubsidyAdjustments(ctx context.Context, q DBTX, month string) (model.SubsidyAdjustmentStat, error) {
	var s model.SubsidyAdjustmentStat
	s.Month = month
	rows, err := q.QueryContext(ctx,
		`SELECT amount FROM subsidy_txns WHERE type=? AND month=?`, model.TxnAdjust, month)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var amt int
		if err := rows.Scan(&amt); err != nil {
			return s, err
		}
		s.AdjustmentCount++
		if amt < 0 {
			s.ReductionCount++
		} else if amt > 0 {
			s.IncreaseCount++
		}
		s.NetAmount += amt
	}
	return s, nil
}
