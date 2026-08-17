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

// Sign-off results.
const (
	SignSigned   = "signed"
	SignRejected = "rejected"
)

// Subsidy account statuses.
const (
	SubsidyAccountActive = 1 // account usable for new orders
	SubsidyAccountFrozen = 2 // account frozen; new orders cannot use subsidy
)

// Subsidy transaction types.
const (
	TxnOpen    = "open"    // account opened with initial quota
	TxnAdjust  = "adjust"  // manual quota adjustment
	TxnFreeze  = "freeze"  // confirm order: reserve subsidy
	TxnRelease = "release" // cancel/reject: restore frozen subsidy
	TxnUse     = "use"     // sign-off: convert frozen to used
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
	UnitPrice  int        `json:"unit_price"` // price per portion in cents
	Dishes     []Dish     `json:"dishes,omitempty"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
}

type Order struct {
	ID               int64     `json:"id"`
	ElderID          int64     `json:"elder_id"`
	MenuID           int64     `json:"menu_id"`
	ServeDate        string    `json:"serve_date"`
	MealType         string    `json:"meal_type"`
	Portions         int       `json:"portions"`
	Status           string    `json:"status"`
	Note             string    `json:"note"`
	UnitPrice        int       `json:"unit_price"`         // snapshot of menu unit price in cents
	OriginalAmount   int       `json:"original_amount"`    // order original amount in cents
	SubsidyAmount    int       `json:"subsidy_amount"`     // subsidy deduction amount in cents
	PayableAmount    int       `json:"payable_amount"`     // payable amount in cents (original - subsidy)
	SubsidyAccountID int64     `json:"subsidy_account_id"` // subsidy account used, 0 if none
	SubsidyTxnID     int64     `json:"subsidy_txn_id"`     // freeze txn id, 0 if none
	CreatedBy        string    `json:"created_by"`
	UpdatedBy        string    `json:"updated_by"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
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

// ---------- subsidy module (iteration 3) ----------

// SubsidyRule configures, per community area and dietary tag, how many cents
// each portion is subsidized and the monthly cap per elder. All amounts in cents.
type SubsidyRule struct {
	ID                  int64     `json:"id"`
	Name                string    `json:"name"`
	CommunityArea       string    `json:"community_area"`        // empty matches all areas
	TagID               int64     `json:"tag_id"`                // 0 matches all tags / no-tag elders
	DeductionPerPortion int       `json:"deduction_per_portion"` // cents per portion
	MonthlyCap          int       `json:"monthly_cap"`           // monthly cap per elder in cents
	Status              int       `json:"status"`                // 1=enabled, 2=disabled
	CreatedBy           string    `json:"created_by"`
	UpdatedBy           string    `json:"updated_by"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// SubsidyAccount is an elder's monthly subsidy account. At most one active
// account exists per elder per month (enforced by uk_elder_month). The
// remaining spendable quota is total_amount - used_amount - frozen_amount.
type SubsidyAccount struct {
	ID           int64     `json:"id"`
	ElderID      int64     `json:"elder_id"`
	Month        string    `json:"month"`         // YYYY-MM
	TotalAmount  int       `json:"total_amount"`  // monthly quota in cents
	UsedAmount   int       `json:"used_amount"`   // signed-off consumption in cents
	FrozenAmount int       `json:"frozen_amount"` // reserved by confirmed orders in cents
	Status       int       `json:"status"`        // 1=active, 2=frozen
	CreatedBy    string    `json:"created_by"`
	UpdatedBy    string    `json:"updated_by"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	// Computed (not stored) fields for convenience in responses.
	ElderName     string `json:"elder_name,omitempty"`
	CommunityArea string `json:"community_area,omitempty"`
	Remaining     int    `json:"remaining,omitempty"`
}

// SubsidyTxn records a single quota change on an account (流水).
type SubsidyTxn struct {
	ID           int64     `json:"id"`
	AccountID    int64     `json:"account_id"`
	ElderID      int64     `json:"elder_id"`
	Month        string    `json:"month"`
	Type         string    `json:"type"`          // open|adjust|freeze|release|use
	Amount       int       `json:"amount"`        // cents, signed per type
	BalanceAfter int       `json:"balance_after"` // remaining quota snapshot after txn
	OrderID      int64     `json:"order_id,omitempty"`
	Note         string    `json:"note,omitempty"`
	Operator     string    `json:"operator"`
	CreatedAt    time.Time `json:"created_at"`

	// Computed (not stored) join field.
	ElderName string `json:"elder_name,omitempty"`
}

// SubsidyMonthlyUsage is the monthly subsidy usage rate across accounts.
type SubsidyMonthlyUsage struct {
	Month        string  `json:"month"`
	AccountCount int     `json:"account_count"`
	TotalQuota   int     `json:"total_quota"`  // sum of total_amount in cents
	TotalUsed    int     `json:"total_used"`   // sum of used_amount in cents
	TotalFrozen  int     `json:"total_frozen"` // sum of frozen_amount in cents
	UsageRate    float64 `json:"usage_rate"`   // total_used / total_quota
}

// SubsidyAdjustmentStat summarizes manual (abnormal) quota adjustments.
type SubsidyAdjustmentStat struct {
	Month           string `json:"month"`
	AdjustmentCount int    `json:"adjustment_count"` // all adjust txns
	ReductionCount  int    `json:"reduction_count"`  // adjust txns that decreased quota
	IncreaseCount   int    `json:"increase_count"`   // adjust txns that increased quota
	NetAmount       int    `json:"net_amount"`       // sum of adjust amounts in cents
}

// SubsidyTxnSummary is the monthly aggregation of transactions by type.
type SubsidyTxnSummary struct {
	Month string         `json:"month"`
	Items []TxnTypeCount `json:"items"`
}
type TxnTypeCount struct {
	Type   string `json:"type"`
	Count  int    `json:"count"`
	Amount int    `json:"amount"` // sum of signed amounts in cents
}
