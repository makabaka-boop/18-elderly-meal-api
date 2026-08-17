package model

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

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

// Meal plan statuses. Archival is tracked separately via ArchivedAt (soft delete),
// mirroring elders/menus. A plan only generates orders while Status == PlanActive.
const (
	PlanActive = "active"
	PlanPaused = "paused"
)

// Generation log results, surfaced per-item in the batch generation response.
const (
	GenSuccess = "success"
	GenSkipped = "skipped"
	GenFailed  = "failed"
)

// ISOWeekday returns the ISO 8601 day number (Mon=1 .. Sun=7) for a parsed date.
func ISOWeekday(dateStr string) (int, error) {
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return 0, err
	}
	w := int(t.Weekday())
	if w == 0 {
		w = 7 // Sunday: Go reports 0, ISO uses 7
	}
	return w, nil
}

// IsValidWeekday reports whether w is a valid ISO weekday (1=Mon .. 7=Sun).
func IsValidWeekday(w int) bool { return w >= 1 && w <= 7 }

// WeekdayMatches reports whether the ISO weekday of dateStr is present in weekdays.
func WeekdayMatches(dateStr string, weekdays []int) (bool, error) {
	w, err := ISOWeekday(dateStr)
	if err != nil {
		return false, err
	}
	for _, wd := range weekdays {
		if wd == w {
			return true, nil
		}
	}
	return false, nil
}

// ValidateWeekdays returns an error if weekdays is empty, out of range, or contains
// duplicates.
func ValidateWeekdays(weekdays []int) error {
	if len(weekdays) == 0 {
		return fmt.Errorf("at least one weekday is required")
	}
	seen := make(map[int]bool, len(weekdays))
	for _, w := range weekdays {
		if !IsValidWeekday(w) {
			return fmt.Errorf("weekday must be between 1 and 7")
		}
		if seen[w] {
			return fmt.Errorf("duplicate weekday %d", w)
		}
		seen[w] = true
	}
	return nil
}

// ParseWeekdays parses a comma-separated ISO weekday list (as stored in the DB)
// into an int slice.
func ParseWeekdays(s string) []int {
	out := []int{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			continue
		}
		if IsValidWeekday(n) {
			out = append(out, n)
		}
	}
	return out
}

// JoinWeekdays serializes an ISO weekday slice into the comma-separated DB form.
func JoinWeekdays(weekdays []int) string {
	parts := make([]string, 0, len(weekdays))
	for _, w := range weekdays {
		parts = append(parts, strconv.Itoa(w))
	}
	return strings.Join(parts, ",")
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
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Phone         string     `json:"phone"`
	CommunityArea string     `json:"community_area"`
	Status        int        `json:"status"`
	CreatedBy     string     `json:"created_by"`
	UpdatedBy     string     `json:"updated_by"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	ArchivedAt    *time.Time `json:"archived_at,omitempty"`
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

// ---------- recurring meal plans (iteration 1) ----------

// Plan is a recurring meal plan for an elder: it defines on which weekdays, over
// which date range, and for which meals orders should be auto-generated.
type Plan struct {
	ID            int64      `json:"id"`
	ElderID       int64      `json:"elder_id"`
	EffectiveDate string     `json:"effective_date"`
	EndDate       string     `json:"end_date"`
	Weekdays      []int      `json:"weekdays"` // ISO weekdays: 1=Mon .. 7=Sun
	Meals         []PlanMeal `json:"meals"`
	DefaultNote   string     `json:"default_note"`
	Status        string     `json:"status"` // active | paused
	CreatedBy     string     `json:"created_by"`
	UpdatedBy     string     `json:"updated_by"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	ArchivedAt    *time.Time `json:"archived_at,omitempty"`
}

// PlanMeal is one meal slot within a plan: a meal type, a portion count and an
// optional per-meal note overriding the plan default note.
type PlanMeal struct {
	ID        int64     `json:"id,omitempty"`
	PlanID    int64     `json:"plan_id,omitempty"`
	MealType  string    `json:"meal_type"`
	Portions  int       `json:"portions"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at,omitempty"`
}

// GenerationLog records the outcome of one (plan, serve_date, meal_type)
// generation attempt. The unique key on those three columns makes generation
// idempotent: a success row means the order already exists.
type GenerationLog struct {
	ID        int64     `json:"id"`
	BatchID   string    `json:"batch_id"`
	PlanID    int64     `json:"plan_id"`
	ServeDate string    `json:"serve_date"`
	MealType  string    `json:"meal_type"`
	Result    string    `json:"result"` // success | skipped | failed
	Reason    string    `json:"reason"`
	OrderID   int64     `json:"order_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// GenItemDetail is the per-item result in a batch generation response.
type GenItemDetail struct {
	PlanID   int64  `json:"plan_id"`
	ElderID  int64  `json:"elder_id"`
	MealType string `json:"meal_type"`
	Result   string `json:"result"`
	Reason   string `json:"reason"`
	OrderID  int64  `json:"order_id,omitempty"`
}

// GenResult is the response of a batch generation call.
type GenResult struct {
	ServeDate string          `json:"serve_date"`
	Total     int             `json:"total"`
	Success   int             `json:"success"`
	Skipped   int             `json:"skipped"`
	Failed    int             `json:"failed"`
	Items     []GenItemDetail `json:"items"`
}

// PlanStats summarizes active plans and the meals expected over the next 7 days.
type PlanStats struct {
	ActivePlans int              `json:"active_plans"`
	FutureMeals []FutureDayMeals `json:"future_meals"`
}

// FutureDayMeals is one day's expected portions broken down by meal type.
type FutureDayMeals struct {
	Date  string           `json:"date"`
	Meals []FutureMealPort `json:"meals"`
	Total int              `json:"total_portions"`
}

// FutureMealPort is a per-meal-type portion estimate for a future day.
type FutureMealPort struct {
	MealType string `json:"meal_type"`
	Portions int    `json:"portions"`
}
