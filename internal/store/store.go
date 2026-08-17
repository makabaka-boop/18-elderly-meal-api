package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"elderly-meal-api/internal/model"
)

// ErrNoRow indicates a status-transition update affected no rows.
var ErrNoRow = errors.New("no rows affected")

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
		`INSERT INTO menus (serve_date, meal_type, status, created_by) VALUES (?,?,?,?)`,
		m.ServeDate, m.MealType, m.Status, m.CreatedBy)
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
	var serveDate dateStr
	err := q.QueryRowContext(ctx,
		`SELECT id, serve_date, meal_type, status, created_by, created_at, updated_at, archived_at FROM menus WHERE id=?`, id).
		Scan(&m.ID, &serveDate, &m.MealType, &m.Status, &m.CreatedBy, &m.CreatedAt, &m.UpdatedAt, &archived)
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
		`UPDATE menus SET serve_date=?, meal_type=?, status=? WHERE id=? AND archived_at IS NULL`,
		m.ServeDate, m.MealType, m.Status, m.ID)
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
		`SELECT id, serve_date, meal_type, status, created_by, created_at, updated_at, archived_at FROM menus `+where+` ORDER BY serve_date DESC, id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.Menu{}
	for rows.Next() {
		var m model.Menu
		var ar sql.NullTime
		var serveDate dateStr
		if err := rows.Scan(&m.ID, &serveDate, &m.MealType, &m.Status, &m.CreatedBy, &m.CreatedAt, &m.UpdatedAt, &ar); err != nil {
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
		`INSERT INTO orders (elder_id, menu_id, serve_date, meal_type, portions, status, note, created_by, updated_by) VALUES (?,?,?,?,?,?,?,?,?)`,
		o.ElderID, o.MenuID, o.ServeDate, o.MealType, o.Portions, o.Status, o.Note, o.CreatedBy, o.UpdatedBy)
	if err != nil {
		return err
	}
	o.ID, _ = res.LastInsertId()
	return nil
}

func GetOrder(ctx context.Context, q DBTX, id int64) (*model.Order, error) {
	o := &model.Order{}
	var serveDate dateStr
	err := q.QueryRowContext(ctx,
		`SELECT id, elder_id, menu_id, serve_date, meal_type, portions, status, note, created_by, updated_by, created_at, updated_at FROM orders WHERE id=?`, id).
		Scan(&o.ID, &o.ElderID, &o.MenuID, &serveDate, &o.MealType, &o.Portions, &o.Status, &o.Note, &o.CreatedBy, &o.UpdatedBy, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	o.ServeDate = serveDate.String()
	return o, nil
}

// GetOrderForUpdate reads an order with a row lock for use inside a transaction.
func GetOrderForUpdate(ctx context.Context, q DBTX, id int64) (*model.Order, error) {
	o := &model.Order{}
	var serveDate dateStr
	err := q.QueryRowContext(ctx,
		`SELECT id, elder_id, menu_id, serve_date, meal_type, portions, status, note, created_by, updated_by, created_at, updated_at FROM orders WHERE id=? FOR UPDATE`, id).
		Scan(&o.ID, &o.ElderID, &o.MenuID, &serveDate, &o.MealType, &o.Portions, &o.Status, &o.Note, &o.CreatedBy, &o.UpdatedBy, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	o.ServeDate = serveDate.String()
	return o, nil
}

func UpdateOrderFields(ctx context.Context, q DBTX, o *model.Order) error {
	_, err := q.ExecContext(ctx,
		`UPDATE orders SET portions=?, note=?, updated_by=? WHERE id=? AND status=?`,
		o.Portions, o.Note, o.UpdatedBy, o.ID, model.OrderPending)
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
		var serveDate dateStr
		if err := rows.Scan(&d.ID, &d.ElderID, &d.MenuID, &serveDate, &d.MealType, &d.Portions, &d.Status, &d.Note,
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

// dateStr scans a DATE column value into a clean "YYYY-MM-DD" string.
//
// With parseTime=true the go-sql-driver returns DATE columns as time.Time, and
// database/sql formats time.Time -> *string as RFC3339 ("2026-08-17T00:00:00+08:00"),
// which MySQL strict mode then rejects when round-tripped back into a DATE column.
// Scanning through dateStr normalizes to the plain date form regardless of how the
// driver delivered the value.
type dateStr struct {
	v   string
	set bool
}

func (d *dateStr) Scan(value any) error {
	if value == nil {
		d.set = false
		return nil
	}
	switch t := value.(type) {
	case time.Time:
		d.v = t.Format("2006-01-02")
	case []byte:
		d.v = string(t)
	case string:
		d.v = t
	default:
		return fmt.Errorf("dateStr: unsupported column type %T", value)
	}
	d.set = true
	return nil
}

func (d *dateStr) String() string {
	if d.set {
		return d.v
	}
	return ""
}

// ---------- meal plans ----------

func CreatePlan(ctx context.Context, q DBTX, p *model.Plan) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO meal_plans (elder_id, effective_date, end_date, weekdays, default_note, status, created_by, updated_by) VALUES (?,?,?,?,?,?,?,?)`,
		p.ElderID, p.EffectiveDate, p.EndDate, model.JoinWeekdays(p.Weekdays), p.DefaultNote, p.Status, p.CreatedBy, p.UpdatedBy)
	if err != nil {
		return err
	}
	p.ID, _ = res.LastInsertId()
	return replacePlanMeals(ctx, q, p.ID, p.Meals)
}

func GetPlan(ctx context.Context, q DBTX, id int64) (*model.Plan, error) {
	p := &model.Plan{}
	var archived sql.NullTime
	var eff, end, weekdays dateStr
	err := q.QueryRowContext(ctx,
		`SELECT id, elder_id, effective_date, end_date, weekdays, default_note, status, created_by, updated_by, created_at, updated_at, archived_at
		 FROM meal_plans WHERE id=?`, id).
		Scan(&p.ID, &p.ElderID, &eff, &end, &weekdays, &p.DefaultNote, &p.Status, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt, &archived)
	if err != nil {
		return nil, err
	}
	p.EffectiveDate = eff.String()
	p.EndDate = end.String()
	p.Weekdays = model.ParseWeekdays(weekdays.String())
	p.ArchivedAt = archivedTime(archived)
	p.Meals, _ = planMeals(ctx, q, p.ID)
	return p, nil
}

// GetPlanForUpdate reads a plan and its current meals while locking the plan
// row. Status changes and plan edits must wait until the surrounding
// transaction finishes.
func GetPlanForUpdate(ctx context.Context, q DBTX, id int64) (*model.Plan, error) {
	p := &model.Plan{}
	var archived sql.NullTime
	var eff, end, weekdays dateStr
	err := q.QueryRowContext(ctx,
		`SELECT id, elder_id, effective_date, end_date, weekdays, default_note, status, created_by, updated_by, created_at, updated_at, archived_at
		 FROM meal_plans WHERE id=? FOR UPDATE`, id).
		Scan(&p.ID, &p.ElderID, &eff, &end, &weekdays, &p.DefaultNote, &p.Status, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt, &archived)
	if err != nil {
		return nil, err
	}
	p.EffectiveDate = eff.String()
	p.EndDate = end.String()
	p.Weekdays = model.ParseWeekdays(weekdays.String())
	p.ArchivedAt = archivedTime(archived)
	p.Meals, err = planMeals(ctx, q, p.ID)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func UpdatePlan(ctx context.Context, q DBTX, p *model.Plan) error {
	res, err := q.ExecContext(ctx,
		`UPDATE meal_plans SET elder_id=?, effective_date=?, end_date=?, weekdays=?, default_note=?, updated_by=? WHERE id=? AND archived_at IS NULL`,
		p.ElderID, p.EffectiveDate, p.EndDate, model.JoinWeekdays(p.Weekdays), p.DefaultNote, p.UpdatedBy, p.ID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		// MySQL reports zero affected rows when all assigned values are
		// unchanged. Distinguish that valid case from a missing/archived plan
		// before replacing its meals.
		var exists bool
		if err := q.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM meal_plans WHERE id=? AND archived_at IS NULL)`, p.ID).
			Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNoRow
		}
	}
	return replacePlanMeals(ctx, q, p.ID, p.Meals)
}

// SetPlanStatus transitions a plan's status with a guard on the expected prior
// status. Returns ErrNoRow if the row is not in the expected state (or not found).
func SetPlanStatus(ctx context.Context, q DBTX, id int64, from, to, operator string) error {
	res, err := q.ExecContext(ctx,
		`UPDATE meal_plans SET status=?, updated_by=? WHERE id=? AND status=? AND archived_at IS NULL`,
		to, operator, id, from)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

func ArchivePlan(ctx context.Context, q DBTX, id int64, operator string) error {
	res, err := q.ExecContext(ctx, `UPDATE meal_plans SET archived_at=NOW(), updated_by=? WHERE id=? AND archived_at IS NULL`, operator, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

type PlanFilter struct {
	ElderID int64
	Status  string
}

func ListPlans(ctx context.Context, q DBTX, f PlanFilter, page, size int) ([]model.Plan, int64, error) {
	where := "WHERE archived_at IS NULL"
	args := []any{}
	if f.ElderID != 0 {
		where += " AND elder_id=?"
		args = append(args, f.ElderID)
	}
	if f.Status != "" {
		where += " AND status=?"
		args = append(args, f.Status)
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM meal_plans "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT id, elder_id, effective_date, end_date, weekdays, default_note, status, created_by, updated_by, created_at, updated_at, archived_at
		 FROM meal_plans `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.Plan{}
	for rows.Next() {
		var p model.Plan
		var ar sql.NullTime
		var eff, end, weekdays dateStr
		if err := rows.Scan(&p.ID, &p.ElderID, &eff, &end, &weekdays, &p.DefaultNote, &p.Status, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt, &ar); err != nil {
			return nil, 0, err
		}
		p.EffectiveDate = eff.String()
		p.EndDate = end.String()
		p.Weekdays = model.ParseWeekdays(weekdays.String())
		p.ArchivedAt = archivedTime(ar)
		out = append(out, p)
	}
	return out, total, nil
}

// ListActivePlansForDate returns active, non-archived plans whose date range
// covers the given date. Weekday matching is left to the caller.
func ListActivePlansForDate(ctx context.Context, q DBTX, date string) ([]model.Plan, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, elder_id, effective_date, end_date, weekdays, default_note, status, created_by, updated_by, created_at, updated_at, archived_at
		 FROM meal_plans
		 WHERE status=? AND archived_at IS NULL AND effective_date <= ? AND end_date >= ?`,
		model.PlanActive, date, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Plan{}
	for rows.Next() {
		var p model.Plan
		var ar sql.NullTime
		var eff, end, weekdays dateStr
		if err := rows.Scan(&p.ID, &p.ElderID, &eff, &end, &weekdays, &p.DefaultNote, &p.Status, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt, &ar); err != nil {
			return nil, err
		}
		p.EffectiveDate = eff.String()
		p.EndDate = end.String()
		p.Weekdays = model.ParseWeekdays(weekdays.String())
		out = append(out, p)
	}
	return out, nil
}

// ListActivePlansInRange returns active, non-archived plans overlapping [start, end].
func ListActivePlansInRange(ctx context.Context, q DBTX, start, end string) ([]model.Plan, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, elder_id, effective_date, end_date, weekdays, default_note, status, created_by, updated_by, created_at, updated_at, archived_at
		 FROM meal_plans
		 WHERE status=? AND archived_at IS NULL AND end_date >= ? AND effective_date <= ?`,
		model.PlanActive, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Plan{}
	for rows.Next() {
		var p model.Plan
		var ar sql.NullTime
		var eff, end2, weekdays dateStr
		if err := rows.Scan(&p.ID, &p.ElderID, &eff, &end2, &weekdays, &p.DefaultNote, &p.Status, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt, &ar); err != nil {
			return nil, err
		}
		p.EffectiveDate = eff.String()
		p.EndDate = end2.String()
		p.Weekdays = model.ParseWeekdays(weekdays.String())
		out = append(out, p)
	}
	return out, nil
}

func planMeals(ctx context.Context, q DBTX, planID int64) ([]model.PlanMeal, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, plan_id, meal_type, portions, note, created_at FROM plan_meals WHERE plan_id=? ORDER BY id`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PlanMeal{}
	for rows.Next() {
		var m model.PlanMeal
		if err := rows.Scan(&m.ID, &m.PlanID, &m.MealType, &m.Portions, &m.Note, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// PlanMealsForIDs returns meals for a set of plan IDs in one query, keyed by plan ID.
func PlanMealsForIDs(ctx context.Context, q DBTX, planIDs []int64) (map[int64][]model.PlanMeal, error) {
	out := map[int64][]model.PlanMeal{}
	if len(planIDs) == 0 {
		return out, nil
	}
	placeholders := strings.Repeat("?,", len(planIDs))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, 0, len(planIDs))
	for _, id := range planIDs {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx,
		`SELECT id, plan_id, meal_type, portions, note, created_at FROM plan_meals WHERE plan_id IN (`+placeholders+`) ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m model.PlanMeal
		if err := rows.Scan(&m.ID, &m.PlanID, &m.MealType, &m.Portions, &m.Note, &m.CreatedAt); err != nil {
			return nil, err
		}
		out[m.PlanID] = append(out[m.PlanID], m)
	}
	return out, nil
}

func replacePlanMeals(ctx context.Context, q DBTX, planID int64, meals []model.PlanMeal) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM plan_meals WHERE plan_id=?`, planID); err != nil {
		return err
	}
	for _, m := range meals {
		res, err := q.ExecContext(ctx,
			`INSERT INTO plan_meals (plan_id, meal_type, portions, note) VALUES (?,?,?,?)`,
			planID, m.MealType, m.Portions, m.Note)
		if err != nil {
			return err
		}
		m.ID, _ = res.LastInsertId()
		m.PlanID = planID
	}
	return nil
}

// ---------- generation logs ----------

// GetGenLog returns the existing generation log for (plan, date, meal), or
// (nil, nil) when none exists.
func GetGenLog(ctx context.Context, q DBTX, planID int64, serveDate, mealType string) (*model.GenerationLog, error) {
	g := &model.GenerationLog{}
	var orderID sql.NullInt64
	var sd dateStr
	err := q.QueryRowContext(ctx,
		`SELECT id, batch_id, plan_id, serve_date, meal_type, result, reason, order_id, created_at
		 FROM generation_logs WHERE plan_id=? AND serve_date=? AND meal_type=?`,
		planID, serveDate, mealType).
		Scan(&g.ID, &g.BatchID, &g.PlanID, &sd, &g.MealType, &g.Result, &g.Reason, &orderID, &g.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	g.ServeDate = sd.String()
	g.OrderID = orderID.Int64
	return g, nil
}

// DeleteGenLog removes the log row for (plan, date, meal). Used to clear a prior
// skipped/failed attempt before recording a retry's outcome.
func DeleteGenLog(ctx context.Context, q DBTX, planID int64, serveDate, mealType string) error {
	_, err := q.ExecContext(ctx,
		`DELETE FROM generation_logs WHERE plan_id=? AND serve_date=? AND meal_type=?`,
		planID, serveDate, mealType)
	return err
}

func CreateGenLog(ctx context.Context, q DBTX, g *model.GenerationLog) error {
	var orderID any
	if g.OrderID != 0 {
		orderID = g.OrderID
	}
	res, err := q.ExecContext(ctx,
		`INSERT INTO generation_logs (batch_id, plan_id, serve_date, meal_type, result, reason, order_id) VALUES (?,?,?,?,?,?,?)`,
		g.BatchID, g.PlanID, g.ServeDate, g.MealType, g.Result, g.Reason, orderID)
	if err != nil {
		return err
	}
	g.ID, _ = res.LastInsertId()
	return nil
}

// ---------- plan stats ----------

// CountActivePlans returns the number of active, non-archived plans that have not
// yet ended on or after the given date.
func CountActivePlans(ctx context.Context, q DBTX, date string) (int64, error) {
	var n int64
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM meal_plans WHERE status=? AND archived_at IS NULL AND end_date >= ?`,
		model.PlanActive, date).Scan(&n)
	return n, err
}
