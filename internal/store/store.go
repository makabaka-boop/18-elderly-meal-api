package store

import (
	"context"
	"database/sql"
	"errors"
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
	var serveDate sql.NullTime
	err := q.QueryRowContext(ctx,
		`SELECT id, serve_date, meal_type, status, created_by, created_at, updated_at, archived_at FROM menus WHERE id=?`, id).
		Scan(&m.ID, &serveDate, &m.MealType, &m.Status, &m.CreatedBy, &m.CreatedAt, &m.UpdatedAt, &archived)
	if err != nil {
		return nil, err
	}
	m.ServeDate = dateStr(serveDate)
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
		var sd sql.NullTime
		if err := rows.Scan(&m.ID, &sd, &m.MealType, &m.Status, &m.CreatedBy, &m.CreatedAt, &m.UpdatedAt, &ar); err != nil {
			return nil, 0, err
		}
		m.ServeDate = dateStr(sd)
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
		`INSERT INTO delivery_persons (name, phone, community_area, status, max_per_delivery, created_by, updated_by) VALUES (?,?,?,?,?,?,?)`,
		p.Name, p.Phone, p.CommunityArea, p.Status, p.MaxPerDelivery, p.CreatedBy, p.UpdatedBy)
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
		`SELECT id, name, phone, community_area, status, max_per_delivery, created_by, updated_by, created_at, updated_at, archived_at FROM delivery_persons WHERE id=?`, id).
		Scan(&p.ID, &p.Name, &p.Phone, &p.CommunityArea, &p.Status, &p.MaxPerDelivery, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt, &archived)
	if err != nil {
		return nil, err
	}
	p.ArchivedAt = archivedTime(archived)
	return p, nil
}

func UpdateDeliveryPerson(ctx context.Context, q DBTX, p *model.DeliveryPerson) error {
	_, err := q.ExecContext(ctx,
		`UPDATE delivery_persons SET name=?, phone=?, community_area=?, status=?, max_per_delivery=?, updated_by=? WHERE id=? AND archived_at IS NULL`,
		p.Name, p.Phone, p.CommunityArea, p.Status, p.MaxPerDelivery, p.UpdatedBy, p.ID)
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
		`SELECT id, name, phone, community_area, status, max_per_delivery, created_by, updated_by, created_at, updated_at, archived_at FROM delivery_persons `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.DeliveryPerson{}
	for rows.Next() {
		var p model.DeliveryPerson
		var ar sql.NullTime
		if err := rows.Scan(&p.ID, &p.Name, &p.Phone, &p.CommunityArea, &p.Status, &p.MaxPerDelivery, &p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt, &ar); err != nil {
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
	var sd sql.NullTime
	err := q.QueryRowContext(ctx,
		`SELECT id, elder_id, menu_id, serve_date, meal_type, portions, status, note, created_by, updated_by, created_at, updated_at FROM orders WHERE id=?`, id).
		Scan(&o.ID, &o.ElderID, &o.MenuID, &sd, &o.MealType, &o.Portions, &o.Status, &o.Note, &o.CreatedBy, &o.UpdatedBy, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	o.ServeDate = dateStr(sd)
	return o, nil
}

// GetOrderForUpdate reads an order with a row lock for use inside a transaction.
func GetOrderForUpdate(ctx context.Context, q DBTX, id int64) (*model.Order, error) {
	o := &model.Order{}
	var sd sql.NullTime
	err := q.QueryRowContext(ctx,
		`SELECT id, elder_id, menu_id, serve_date, meal_type, portions, status, note, created_by, updated_by, created_at, updated_at FROM orders WHERE id=? FOR UPDATE`, id).
		Scan(&o.ID, &o.ElderID, &o.MenuID, &sd, &o.MealType, &o.Portions, &o.Status, &o.Note, &o.CreatedBy, &o.UpdatedBy, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return nil, err
	}
	o.ServeDate = dateStr(sd)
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
		var sd sql.NullTime
		if err := rows.Scan(&d.ID, &d.ElderID, &d.MenuID, &sd, &d.MealType, &d.Portions, &d.Status, &d.Note,
			&d.CreatedBy, &d.UpdatedBy, &d.CreatedAt, &d.UpdatedAt,
			&elderName, &area, &taskID, &taskStatus, &dpID); err != nil {
			return nil, 0, err
		}
		d.ServeDate = dateStr(sd)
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

// GetTaskForUpdate locks a delivery task so active-batch eligibility checks
// and membership insertion can be performed atomically across different
// batches.
func GetTaskForUpdate(ctx context.Context, q DBTX, id int64) (*model.DeliveryTask, error) {
	t := &model.DeliveryTask{}
	var dpID sql.NullInt64
	err := q.QueryRowContext(ctx,
		`SELECT id, order_id, delivery_person_id, status, created_by, updated_by, created_at, updated_at FROM delivery_tasks WHERE id=? FOR UPDATE`, id).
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

// ---------- delivery batches ----------

// CreateBatch inserts a delivery batch header and returns the new id.
func CreateBatch(ctx context.Context, q DBTX, b *model.DeliveryBatch) error {
	res, err := q.ExecContext(ctx,
		`INSERT INTO delivery_batches (serve_date, meal_type, community_area, delivery_person_id, status, created_by, updated_by) VALUES (?,?,?,?,?,?,?)`,
		b.ServeDate, b.MealType, b.CommunityArea, nullInt64(b.DeliveryPersonID), b.Status, b.CreatedBy, b.UpdatedBy)
	if err != nil {
		return err
	}
	b.ID, _ = res.LastInsertId()
	return nil
}

// GetBatch loads a batch header by id, with its tasks (ordered by seq) and
// route nodes (ordered by seq). The underlying delivery task is embedded on
// each batch task.
func GetBatch(ctx context.Context, q DBTX, id int64) (*model.DeliveryBatch, error) {
	b := &model.DeliveryBatch{}
	var dpID sql.NullInt64
	var startedAt, finishedAt sql.NullTime
	var sd sql.NullTime
	err := q.QueryRowContext(ctx,
		`SELECT id, serve_date, meal_type, community_area, delivery_person_id, status, started_at, finished_at, created_by, updated_by, created_at, updated_at
		 FROM delivery_batches WHERE id=?`, id).
		Scan(&b.ID, &sd, &b.MealType, &b.CommunityArea, &dpID, &b.Status, &startedAt, &finishedAt, &b.CreatedBy, &b.UpdatedBy, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		return nil, err
	}
	b.ServeDate = dateStr(sd)
	b.DeliveryPersonID = dpID.Int64
	b.StartedAt = archivedTime(startedAt)
	b.FinishedAt = archivedTime(finishedAt)
	b.Tasks, _ = batchTasks(ctx, q, b.ID)
	b.Nodes, _ = routeNodes(ctx, q, b.ID)
	return b, nil
}

// GetBatchForUpdate loads a batch header with a row lock for use in a tx.
func GetBatchForUpdate(ctx context.Context, q DBTX, id int64) (*model.DeliveryBatch, error) {
	b := &model.DeliveryBatch{}
	var dpID sql.NullInt64
	var startedAt, finishedAt sql.NullTime
	var sd sql.NullTime
	err := q.QueryRowContext(ctx,
		`SELECT id, serve_date, meal_type, community_area, delivery_person_id, status, started_at, finished_at, created_by, updated_by, created_at, updated_at
		 FROM delivery_batches WHERE id=? FOR UPDATE`, id).
		Scan(&b.ID, &sd, &b.MealType, &b.CommunityArea, &dpID, &b.Status, &startedAt, &finishedAt, &b.CreatedBy, &b.UpdatedBy, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		return nil, err
	}
	b.ServeDate = dateStr(sd)
	b.DeliveryPersonID = dpID.Int64
	b.StartedAt = archivedTime(startedAt)
	b.FinishedAt = archivedTime(finishedAt)
	return b, nil
}

type BatchFilter struct {
	ServeDate        string
	MealType         string
	CommunityArea    string
	DeliveryPersonID int64
	Status           string
}

// ListBatches lists batch headers with paging and filtering. Tasks and nodes
// are not loaded for the list view for brevity.
func ListBatches(ctx context.Context, q DBTX, f BatchFilter, page, size int) ([]model.DeliveryBatch, int64, error) {
	where := "WHERE 1=1"
	args := []any{}
	if f.ServeDate != "" {
		where += " AND serve_date=?"
		args = append(args, f.ServeDate)
	}
	if f.MealType != "" {
		where += " AND meal_type=?"
		args = append(args, f.MealType)
	}
	if f.CommunityArea != "" {
		where += " AND community_area=?"
		args = append(args, f.CommunityArea)
	}
	if f.DeliveryPersonID != 0 {
		where += " AND delivery_person_id=?"
		args = append(args, f.DeliveryPersonID)
	}
	if f.Status != "" {
		where += " AND status=?"
		args = append(args, f.Status)
	}
	var total int64
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM delivery_batches "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT id, serve_date, meal_type, community_area, delivery_person_id, status, started_at, finished_at, created_by, updated_by, created_at, updated_at
		 FROM delivery_batches `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []model.DeliveryBatch{}
	for rows.Next() {
		var b model.DeliveryBatch
		var dpID sql.NullInt64
		var startedAt, finishedAt sql.NullTime
		var sd sql.NullTime
		if err := rows.Scan(&b.ID, &sd, &b.MealType, &b.CommunityArea, &dpID, &b.Status, &startedAt, &finishedAt, &b.CreatedBy, &b.UpdatedBy, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, 0, err
		}
		b.ServeDate = dateStr(sd)
		b.DeliveryPersonID = dpID.Int64
		b.StartedAt = archivedTime(startedAt)
		b.FinishedAt = archivedTime(finishedAt)
		out = append(out, b)
	}
	return out, total, nil
}

// SetBatchStatus transitions a batch from one status to another. Returns
// ErrNoRow when the current status does not match.
func SetBatchStatus(ctx context.Context, q DBTX, id int64, from, to, operator string) error {
	var startedFin *string
	switch to {
	case model.BatchDelivering:
		expr := "NOW()"
		startedFin = &expr
	case model.BatchFinished:
		expr := "NOW()"
		startedFin = &expr
	}
	if startedFin != nil {
		col := "started_at"
		if to == model.BatchFinished {
			col = "finished_at"
		}
		res, err := q.ExecContext(ctx,
			`UPDATE delivery_batches SET status=?, `+col+`=NOW(), updated_by=? WHERE id=? AND status=?`,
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
	res, err := q.ExecContext(ctx,
		`UPDATE delivery_batches SET status=?, updated_by=? WHERE id=? AND status=?`,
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

// AssignBatchPerson sets the delivery person for a draft batch.
func AssignBatchPerson(ctx context.Context, q DBTX, id, personID int64, operator string) error {
	res, err := q.ExecContext(ctx,
		`UPDATE delivery_batches SET delivery_person_id=?, updated_by=? WHERE id=? AND status=?`,
		personID, operator, id, model.BatchDraft)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	return nil
}

// CountBatchTasks returns the number of task detail rows attached to a batch.
func CountBatchTasks(ctx context.Context, q DBTX, batchID int64) (int, error) {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM delivery_batch_tasks WHERE batch_id=?`, batchID).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// AddBatchTask attaches a confirmed delivery task to a draft batch at the next
// available sequence number.
func AddBatchTask(ctx context.Context, q DBTX, batchID, taskID int64, operator string) (int64, error) {
	var maxSeq sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT MAX(seq) FROM delivery_batch_tasks WHERE batch_id=?`, batchID).Scan(&maxSeq); err != nil {
		return 0, err
	}
	nextSeq := 1
	if maxSeq.Valid {
		nextSeq = int(maxSeq.Int64) + 1
	}
	res, err := q.ExecContext(ctx,
		`INSERT INTO delivery_batch_tasks (batch_id, task_id, seq, status) VALUES (?,?,?,?)`,
		batchID, taskID, nextSeq, model.BatchTaskPending)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// RemoveBatchTask removes a task from a draft batch and renumbers the
// remaining tasks so seq stays contiguous from 1.
func RemoveBatchTask(ctx context.Context, q DBTX, batchID, taskID int64) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM delivery_batch_tasks WHERE batch_id=? AND task_id=?`, batchID, taskID); err != nil {
		return err
	}
	return renumberBatchTasks(ctx, q, batchID)
}

// ReorderBatchTasks replaces the task ordering of a draft batch with the given
// ordered list of task ids (already present in the batch). Sequence numbers are
// rewritten contiguously starting at 1. To avoid transient collisions on the
// unique (batch_id, seq) index, rows are first shifted into a high temporary
// range, then assigned their final seq.
func ReorderBatchTasks(ctx context.Context, q DBTX, batchID int64, orderedTaskIDs []int64) error {
	if _, err := q.ExecContext(ctx,
		`UPDATE delivery_batch_tasks SET seq=seq+1000000 WHERE batch_id=?`, batchID); err != nil {
		return err
	}
	for i, tid := range orderedTaskIDs {
		if _, err := q.ExecContext(ctx,
			`UPDATE delivery_batch_tasks SET seq=? WHERE batch_id=? AND task_id=?`,
			i+1, batchID, tid); err != nil {
			return err
		}
	}
	return nil
}

// renumberBatchTasks rewrites seq to be contiguous from 1 ordered by current seq.
func renumberBatchTasks(ctx context.Context, q DBTX, batchID int64) error {
	rows, err := q.QueryContext(ctx,
		`SELECT id FROM delivery_batch_tasks WHERE batch_id=? ORDER BY seq ASC`, batchID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for i, id := range ids {
		if _, err := q.ExecContext(ctx, `UPDATE delivery_batch_tasks SET seq=? WHERE id=?`, i+1, id); err != nil {
			return err
		}
	}
	return nil
}

// SetRouteNodes replaces all route nodes of a draft batch with the given list.
// The caller must guarantee seq is contiguous from 1 and unique; this function
// persists them as given.
func SetRouteNodes(ctx context.Context, q DBTX, batchID int64, nodes []model.RouteNode) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM delivery_route_nodes WHERE batch_id=?`, batchID); err != nil {
		return err
	}
	for _, n := range nodes {
		if _, err := q.ExecContext(ctx,
			`INSERT INTO delivery_route_nodes (batch_id, seq, name, address, community_area) VALUES (?,?,?,?,?)`,
			batchID, n.Seq, n.Name, n.Address, n.CommunityArea); err != nil {
			return err
		}
	}
	return nil
}

// SetBatchTaskStatus transitions a batch task detail from one status to another.
func SetBatchTaskStatus(ctx context.Context, q DBTX, batchID, taskID int64, from, to, note, operator string) error {
	res, err := q.ExecContext(ctx,
		`UPDATE delivery_batch_tasks SET status=?, note=? WHERE batch_id=? AND task_id=? AND status=?`,
		to, note, batchID, taskID, from)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoRow
	}
	_ = operator
	return nil
}

// CountBatchTasksByStatus returns counts of batch tasks grouped by status for a
// batch, used to verify completion before ending a batch.
func CountBatchTasksByStatus(ctx context.Context, q DBTX, batchID int64) (map[string]int, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT status, COUNT(*) FROM delivery_batch_tasks WHERE batch_id=? GROUP BY status`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, nil
}

// EligibleBatchTask is a confirmed delivery task not yet attached to an active
// (draft or delivering) batch, joined with its elder for context.
type EligibleBatchTask struct {
	model.DeliveryTask
	ElderName     string `json:"elder_name"`
	CommunityArea string `json:"community_area"`
	Address       string `json:"address"`
}

// ListEligibleBatchTasks lists confirmed delivery tasks that are not attached
// to any active batch, optionally filtered by serve date, meal type and area.
func ListEligibleBatchTasks(ctx context.Context, q DBTX, serveDate, mealType, area string, page, size int) ([]EligibleBatchTask, int64, error) {
	where := "WHERE t.status=? AND NOT EXISTS (SELECT 1 FROM delivery_batch_tasks bt JOIN delivery_batches b ON b.id=bt.batch_id WHERE bt.task_id=t.id AND b.status IN (?,?))"
	args := []any{model.TaskPending, model.BatchDraft, model.BatchDelivering}
	if serveDate != "" {
		where += " AND o.serve_date=?"
		args = append(args, serveDate)
	}
	if mealType != "" {
		where += " AND o.meal_type=?"
		args = append(args, mealType)
	}
	if area != "" {
		where += " AND e.community_area=?"
		args = append(args, area)
	}
	var total int64
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM delivery_tasks t JOIN orders o ON o.id=t.order_id JOIN elders e ON e.id=o.elder_id `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	rows, err := q.QueryContext(ctx,
		`SELECT t.id, t.order_id, t.delivery_person_id, t.status, t.created_by, t.updated_by, t.created_at, t.updated_at,
		        e.name, e.community_area, e.address
		 FROM delivery_tasks t
		 JOIN orders o ON o.id=t.order_id
		 JOIN elders e ON e.id=o.elder_id
		 `+where+` ORDER BY t.id ASC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []EligibleBatchTask{}
	for rows.Next() {
		var et EligibleBatchTask
		var dpID sql.NullInt64
		if err := rows.Scan(&et.ID, &et.OrderID, &dpID, &et.Status, &et.CreatedBy, &et.UpdatedBy, &et.CreatedAt, &et.UpdatedAt,
			&et.ElderName, &et.CommunityArea, &et.Address); err != nil {
			return nil, 0, err
		}
		et.DeliveryPersonID = dpID.Int64
		out = append(out, et)
	}
	return out, total, nil
}

// TaskActiveBatch returns the id of the active (draft/delivering) batch a task
// is attached to, or 0 if none.
func TaskActiveBatch(ctx context.Context, q DBTX, taskID int64) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx,
		`SELECT bt.batch_id FROM delivery_batch_tasks bt
		 JOIN delivery_batches b ON b.id=bt.batch_id
		 WHERE bt.task_id=? AND b.status IN (?,?) LIMIT 1`,
		taskID, model.BatchDraft, model.BatchDelivering).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return id, err
}

// batchTasks loads the ordered task details of a batch with embedded tasks.
func batchTasks(ctx context.Context, q DBTX, batchID int64) ([]model.BatchTask, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT bt.id, bt.batch_id, bt.task_id, bt.seq, bt.status, bt.note, bt.created_at, bt.updated_at,
		        t.order_id, t.delivery_person_id, t.status, t.created_by, t.updated_by, t.created_at, t.updated_at
		 FROM delivery_batch_tasks bt
		 JOIN delivery_tasks t ON t.id=bt.task_id
		 WHERE bt.batch_id=? ORDER BY bt.seq ASC`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.BatchTask{}
	for rows.Next() {
		var bt model.BatchTask
		var dpID sql.NullInt64
		bt.Task = &model.DeliveryTask{}
		if err := rows.Scan(&bt.ID, &bt.BatchID, &bt.TaskID, &bt.Seq, &bt.Status, &bt.Note, &bt.CreatedAt, &bt.UpdatedAt,
			&bt.Task.OrderID, &dpID, &bt.Task.Status, &bt.Task.CreatedBy, &bt.Task.UpdatedBy, &bt.Task.CreatedAt, &bt.Task.UpdatedAt); err != nil {
			return nil, err
		}
		bt.Task.ID = bt.TaskID
		bt.Task.DeliveryPersonID = dpID.Int64
		out = append(out, bt)
	}
	return out, nil
}

// routeNodes loads the ordered route nodes of a batch.
func routeNodes(ctx context.Context, q DBTX, batchID int64) ([]model.RouteNode, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, batch_id, seq, name, address, community_area, created_at FROM delivery_route_nodes WHERE batch_id=? ORDER BY seq ASC`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.RouteNode{}
	for rows.Next() {
		var n model.RouteNode
		if err := rows.Scan(&n.ID, &n.BatchID, &n.Seq, &n.Name, &n.Address, &n.CommunityArea, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// nullInt64 returns a nullable int64 value for a 0 id.
func nullInt64(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

// ---------- batch stats ----------

// StatsBatchArea computes per-community-area average delivery duration (in
// minutes, over finished batches that have started_at and finished_at) and the
// batch completion rate (finished / total). Optionally filtered by serve date.
func StatsBatchArea(ctx context.Context, q DBTX, serveDate string) ([]model.BatchAreaStat, error) {
	args := []any{}
	where := "WHERE 1=1"
	if serveDate != "" {
		where += " AND serve_date=?"
		args = append(args, serveDate)
	}
	rows, err := q.QueryContext(ctx,
		`SELECT community_area,
		        COUNT(*) AS batches,
		        COALESCE(AVG(CASE WHEN finished_at IS NOT NULL AND started_at IS NOT NULL THEN TIMESTAMPDIFF(MINUTE, started_at, finished_at) END),0) AS avg_dur,
		        SUM(CASE WHEN status=? THEN 1 ELSE 0 END) AS finished
		 FROM delivery_batches `+where+` GROUP BY community_area ORDER BY community_area`,
		append([]any{model.BatchFinished}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.BatchAreaStat{}
	for rows.Next() {
		var s model.BatchAreaStat
		var batches, finished int
		var avgDur float64
		if err := rows.Scan(&s.CommunityArea, &batches, &avgDur, &finished); err != nil {
			return nil, err
		}
		s.Batches = batches
		s.FinishedBatches = finished
		s.AvgDurationMin = avgDur
		if batches > 0 {
			s.CompletionRate = float64(finished) / float64(batches)
		}
		out = append(out, s)
	}
	return out, nil
}

func archivedTime(n sql.NullTime) *time.Time {
	if n.Valid {
		return &n.Time
	}
	return nil
}

// dateStr formats a DATE/DATETIME column scanned as NullTime into "2006-01-02".
// Reading DATE columns into a string with parseTime=true yields an RFC3339
// value which strict-mode MySQL rejects on subsequent writes, so DATE columns
// are always scanned into NullTime and normalised here.
func dateStr(n sql.NullTime) string {
	if n.Valid {
		return n.Time.Format("2006-01-02")
	}
	return ""
}
