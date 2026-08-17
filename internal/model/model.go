package model

import "time"

// Status constants shared across entities.
const (
	StatusActive   = 1 // elder / delivery person enabled, menu enabled
	StatusDisabled = 2 // elder / delivery person disabled, menu disabled
)

// Order statuses.
const (
	OrderPending   = "pending"
	OrderConfirmed = "confirmed"
	OrderCancelled = "cancelled"
)

// Delivery task statuses.
const (
	TaskPending    = "pending_dispatch"
	TaskDispatched = "dispatched"
	TaskSigned     = "signed"
	TaskRejected   = "rejected"
	TaskCancelled  = "cancelled"
)

// Delivery batch statuses.
const (
	BatchDraft      = "draft"
	BatchDelivering = "delivering"
	BatchFinished   = "finished"
)

// Batch task detail statuses (per-task outcome within a batch).
const (
	BatchTaskPending     = "pending"
	BatchTaskSigned      = "signed"
	BatchTaskRejected    = "rejected"
	BatchTaskUnreachable = "unreachable"
)

// Sign-off results.
const (
	SignSigned   = "signed"
	SignRejected = "rejected"
)

// Meal types.
var MealTypes = []string{"breakfast", "lunch", "dinner"}

// Sign methods.
var SignMethods = []string{"face", "photo", "code", "signature"}

func IsValidMealType(s string) bool {
	for _, m := range MealTypes {
		if m == s {
			return true
		}
	}
	return false
}

func IsValidSignMethod(s string) bool {
	for _, m := range SignMethods {
		if m == s {
			return true
		}
	}
	return false
}

// Tag is a dietary tag (restriction for elders, allergy marker for dishes).
type Tag struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	CreatedAt  time.Time  `json:"created_at"`
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
}

type Elder struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Phone         string     `json:"phone"`
	Address       string     `json:"address"`
	CommunityArea string     `json:"community_area"`
	Status        int        `json:"status"`
	TagIDs        []int64    `json:"tag_ids,omitempty"`
	Tags          []Tag      `json:"tags,omitempty"`
	CreatedBy     string     `json:"created_by"`
	UpdatedBy     string     `json:"updated_by"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	ArchivedAt    *time.Time `json:"archived_at,omitempty"`
}

type Dish struct {
	ID          int64   `json:"id"`
	MenuID      int64   `json:"menu_id"`
	Name        string  `json:"name"`
	AllergyTags []int64 `json:"allergy_tags,omitempty"`
}

type Menu struct {
	ID         int64      `json:"id"`
	ServeDate  string     `json:"serve_date"`
	MealType   string     `json:"meal_type"`
	Status     int        `json:"status"`
	Dishes     []Dish     `json:"dishes,omitempty"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
}

type Order struct {
	ID        int64     `json:"id"`
	ElderID   int64     `json:"elder_id"`
	MenuID    int64     `json:"menu_id"`
	ServeDate string    `json:"serve_date"`
	MealType  string    `json:"meal_type"`
	Portions  int       `json:"portions"`
	Status    string    `json:"status"`
	Note      string    `json:"note"`
	CreatedBy string    `json:"created_by"`
	UpdatedBy string    `json:"updated_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// OrderDetail is an order joined with elder / task info for list queries.
type OrderDetail struct {
	Order
	ElderName        string `json:"elder_name"`
	CommunityArea    string `json:"community_area"`
	TaskID           int64  `json:"task_id,omitempty"`
	TaskStatus       string `json:"task_status,omitempty"`
	DeliveryPersonID int64  `json:"delivery_person_id,omitempty"`
}

type DeliveryPerson struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	Phone          string     `json:"phone"`
	CommunityArea  string     `json:"community_area"`
	Status         int        `json:"status"`
	MaxPerDelivery int        `json:"max_per_delivery"`
	CreatedBy      string     `json:"created_by"`
	UpdatedBy      string     `json:"updated_by"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	ArchivedAt     *time.Time `json:"archived_at,omitempty"`
}

type DeliveryTask struct {
	ID               int64     `json:"id"`
	OrderID          int64     `json:"order_id"`
	DeliveryPersonID int64     `json:"delivery_person_id,omitempty"`
	Status           string    `json:"status"`
	CreatedBy        string    `json:"created_by"`
	UpdatedBy        string    `json:"updated_by"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// DeliveryBatch groups confirmed delivery tasks for a serve date, meal type
// and community area so they can be dispatched and completed together.
type DeliveryBatch struct {
	ID               int64       `json:"id"`
	ServeDate        string      `json:"serve_date"`
	MealType         string      `json:"meal_type"`
	CommunityArea    string      `json:"community_area"`
	DeliveryPersonID int64       `json:"delivery_person_id,omitempty"`
	Status           string      `json:"status"`
	Tasks            []BatchTask `json:"tasks,omitempty"`
	Nodes            []RouteNode `json:"nodes,omitempty"`
	StartedAt        *time.Time  `json:"started_at,omitempty"`
	FinishedAt       *time.Time  `json:"finished_at,omitempty"`
	CreatedBy        string      `json:"created_by"`
	UpdatedBy        string      `json:"updated_by"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

// BatchTask is a delivery task attached to a batch with its delivery order and
// per-task outcome. Task embeds the underlying delivery task for convenience.
type BatchTask struct {
	ID        int64         `json:"id"`
	BatchID   int64         `json:"batch_id"`
	TaskID    int64         `json:"task_id"`
	Seq       int           `json:"seq"`
	Status    string        `json:"status"`
	Note      string        `json:"note"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
	Task      *DeliveryTask `json:"task,omitempty"`
}

// RouteNode is an ordered stop a delivery person follows within a batch.
type RouteNode struct {
	ID            int64     `json:"id"`
	BatchID       int64     `json:"batch_id"`
	Seq           int       `json:"seq"`
	Name          string    `json:"name"`
	Address       string    `json:"address"`
	CommunityArea string    `json:"community_area"`
	CreatedAt     time.Time `json:"created_at"`
}

type SignOff struct {
	ID           int64     `json:"id"`
	TaskID       int64     `json:"task_id"`
	SignTime     time.Time `json:"sign_time"`
	SignMethod   string    `json:"sign_method"`
	Result       string    `json:"result"`
	Note         string    `json:"note"`
	RejectReason string    `json:"reject_reason,omitempty"`
	Operator     string    `json:"operator"`
	CreatedAt    time.Time `json:"created_at"`
}

// Page is a generic paginated result wrapper.
type Page struct {
	Items    any   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// Stats result containers.
type TodayMeals struct {
	ServeDate string      `json:"serve_date"`
	Meals     []MealCount `json:"meals"`
	Total     int         `json:"total_portions"`
}
type MealCount struct {
	MealType string `json:"meal_type"`
	Portions int    `json:"portions"`
	Orders   int    `json:"orders"`
}

type DeliveryCompletion struct {
	Total      int     `json:"total"`
	Signed     int     `json:"signed"`
	Rejected   int     `json:"rejected"`
	InProgress int     `json:"in_progress"`
	Rate       float64 `json:"rate"`
}

type AreaSummary struct {
	CommunityArea string `json:"community_area"`
	Orders        int    `json:"orders"`
	Portions      int    `json:"portions"`
}

// BatchAreaStat is the per-community-area delivery performance summary:
// average delivery duration (minutes) and batch completion rate.
type BatchAreaStat struct {
	CommunityArea   string  `json:"community_area"`
	Batches         int     `json:"batches"`
	AvgDurationMin  float64 `json:"avg_duration_min"`
	FinishedBatches int     `json:"finished_batches"`
	CompletionRate  float64 `json:"completion_rate"`
}
