package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"elderly-meal-api/internal/middleware"
	"elderly-meal-api/internal/model"
	"elderly-meal-api/internal/response"
	"elderly-meal-api/internal/service"
	"elderly-meal-api/internal/store"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) parseJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.FailRaw(w, response.CodeInvalidParam, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func (h *Handler) page(r *http.Request) (int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 20
	}
	return page, size
}

func atoi64(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func pathID(r *http.Request) int64 { return atoi64(r.PathValue("id")) }

// ---------- tags ----------

func (h *Handler) CreateTag(w http.ResponseWriter, r *http.Request) {
	var t model.Tag
	if !h.parseJSON(w, r, &t) {
		return
	}
	if err := h.svc.CreateTag(r.Context(), &t); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, t)
}

func (h *Handler) GetTag(w http.ResponseWriter, r *http.Request) {
	t, err := h.svc.GetTag(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, t)
}

func (h *Handler) UpdateTag(w http.ResponseWriter, r *http.Request) {
	var t model.Tag
	if !h.parseJSON(w, r, &t) {
		return
	}
	t.ID = pathID(r)
	if err := h.svc.UpdateTag(r.Context(), &t); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, t)
}

func (h *Handler) ArchiveTag(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.ArchiveTag(r.Context(), pathID(r)); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "archived"})
}

func (h *Handler) ListTags(w http.ResponseWriter, r *http.Request) {
	page, size := h.page(r)
	items, total, err := h.svc.ListTags(r.Context(), r.URL.Query().Get("name"), page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

// ---------- elders ----------

func (h *Handler) CreateElder(w http.ResponseWriter, r *http.Request) {
	var e model.Elder
	if !h.parseJSON(w, r, &e) {
		return
	}
	e.CreatedBy = middleware.Operator(r)
	e.UpdatedBy = e.CreatedBy
	if err := h.svc.CreateElder(r.Context(), &e); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, e)
}

func (h *Handler) GetElder(w http.ResponseWriter, r *http.Request) {
	e, err := h.svc.GetElder(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, e)
}

func (h *Handler) UpdateElder(w http.ResponseWriter, r *http.Request) {
	var e model.Elder
	if !h.parseJSON(w, r, &e) {
		return
	}
	e.ID = pathID(r)
	e.UpdatedBy = middleware.Operator(r)
	if err := h.svc.UpdateElder(r.Context(), &e); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, e)
}

func (h *Handler) ArchiveElder(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.ArchiveElder(r.Context(), pathID(r), middleware.Operator(r)); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "archived"})
}

func (h *Handler) ListElders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := h.page(r)
	items, total, err := h.svc.ListElders(r.Context(), q.Get("name"), q.Get("community_area"), atoi(q.Get("status")), page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

// ---------- menus ----------

func (h *Handler) CreateMenu(w http.ResponseWriter, r *http.Request) {
	var m model.Menu
	if !h.parseJSON(w, r, &m) {
		return
	}
	m.CreatedBy = middleware.Operator(r)
	if err := h.svc.CreateMenu(r.Context(), &m); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, m)
}

func (h *Handler) GetMenu(w http.ResponseWriter, r *http.Request) {
	m, err := h.svc.GetMenu(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, m)
}

func (h *Handler) UpdateMenu(w http.ResponseWriter, r *http.Request) {
	var m model.Menu
	if !h.parseJSON(w, r, &m) {
		return
	}
	m.ID = pathID(r)
	if err := h.svc.UpdateMenu(r.Context(), &m); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, m)
}

func (h *Handler) ArchiveMenu(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.ArchiveMenu(r.Context(), pathID(r), middleware.Operator(r)); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "archived"})
}

func (h *Handler) ListMenus(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := h.page(r)
	items, total, err := h.svc.ListMenus(r.Context(), q.Get("serve_date"), q.Get("meal_type"), atoi(q.Get("status")), page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

// ---------- delivery persons ----------

func (h *Handler) CreateDeliveryPerson(w http.ResponseWriter, r *http.Request) {
	var p model.DeliveryPerson
	if !h.parseJSON(w, r, &p) {
		return
	}
	p.CreatedBy = middleware.Operator(r)
	p.UpdatedBy = p.CreatedBy
	if err := h.svc.CreateDeliveryPerson(r.Context(), &p); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, p)
}

func (h *Handler) GetDeliveryPerson(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.GetDeliveryPerson(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, p)
}

func (h *Handler) UpdateDeliveryPerson(w http.ResponseWriter, r *http.Request) {
	var p model.DeliveryPerson
	if !h.parseJSON(w, r, &p) {
		return
	}
	p.ID = pathID(r)
	p.UpdatedBy = middleware.Operator(r)
	if err := h.svc.UpdateDeliveryPerson(r.Context(), &p); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, p)
}

func (h *Handler) ArchiveDeliveryPerson(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.ArchiveDeliveryPerson(r.Context(), pathID(r), middleware.Operator(r)); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "archived"})
}

func (h *Handler) ListDeliveryPersons(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := h.page(r)
	items, total, err := h.svc.ListDeliveryPersons(r.Context(), q.Get("name"), q.Get("community_area"), atoi(q.Get("status")), page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

// ---------- orders ----------

func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var o model.Order
	if !h.parseJSON(w, r, &o) {
		return
	}
	o.CreatedBy = middleware.Operator(r)
	o.UpdatedBy = o.CreatedBy
	if err := h.svc.CreateOrder(r.Context(), &o); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, o)
}

func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	o, err := h.svc.GetOrder(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, o)
}

func (h *Handler) UpdateOrder(w http.ResponseWriter, r *http.Request) {
	var o model.Order
	if !h.parseJSON(w, r, &o) {
		return
	}
	o.ID = pathID(r)
	o.UpdatedBy = middleware.Operator(r)
	if err := h.svc.UpdateOrder(r.Context(), &o); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, o)
}

func (h *Handler) ConfirmOrder(w http.ResponseWriter, r *http.Request) {
	o, err := h.svc.ConfirmOrder(r.Context(), pathID(r), middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, o)
}

func (h *Handler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	o, err := h.svc.CancelOrder(r.Context(), pathID(r), middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, o)
}

func (h *Handler) ListOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := h.page(r)
	f := store.OrderFilter{
		ServeDate:        q.Get("serve_date"),
		MealType:         q.Get("meal_type"),
		CommunityArea:    q.Get("community_area"),
		DeliveryPersonID: atoi64(q.Get("delivery_person_id")),
		Status:           q.Get("status"),
	}
	items, total, err := h.svc.ListOrders(r.Context(), f, page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

// ---------- delivery tasks ----------

func (h *Handler) GetTask(w http.ResponseWriter, r *http.Request) {
	t, err := h.svc.GetTask(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, t)
}

func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := h.page(r)
	items, total, err := h.svc.ListTasks(r.Context(), atoi64(q.Get("delivery_person_id")), q.Get("status"), page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

func (h *Handler) DispatchTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeliveryPersonID int64 `json:"delivery_person_id"`
	}
	if !h.parseJSON(w, r, &body) {
		return
	}
	t, err := h.svc.DispatchTask(r.Context(), pathID(r), body.DeliveryPersonID, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, t)
}

func (h *Handler) SignOffTask(w http.ResponseWriter, r *http.Request) {
	var s model.SignOff
	if !h.parseJSON(w, r, &s) {
		return
	}
	s.TaskID = pathID(r)
	res, err := h.svc.SignOff(r.Context(), &s, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) GetSignOff(w http.ResponseWriter, r *http.Request) {
	so, err := h.svc.GetSignOff(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, so)
}

// ---------- stats ----------

func (h *Handler) StatsTodayMeals(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.StatsTodayMeals(r.Context())
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) StatsPendingTasks(w http.ResponseWriter, r *http.Request) {
	page, size := h.page(r)
	items, total, err := h.svc.StatsPendingTasks(r.Context(), page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

func (h *Handler) StatsDeliveryCompletion(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.StatsDeliveryCompletion(r.Context())
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) StatsAreaSummary(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("serve_date")
	res, err := h.svc.StatsAreaSummary(r.Context(), date)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, res)
}

// ---------- subsidy rules ----------

func (h *Handler) CreateSubsidyRule(w http.ResponseWriter, r *http.Request) {
	var rule model.SubsidyRule
	if !h.parseJSON(w, r, &rule) {
		return
	}
	rule.CreatedBy = middleware.Operator(r)
	rule.UpdatedBy = rule.CreatedBy
	if err := h.svc.CreateSubsidyRule(r.Context(), &rule); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, rule)
}

func (h *Handler) GetSubsidyRule(w http.ResponseWriter, r *http.Request) {
	rule, err := h.svc.GetSubsidyRule(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, rule)
}

func (h *Handler) UpdateSubsidyRule(w http.ResponseWriter, r *http.Request) {
	var rule model.SubsidyRule
	if !h.parseJSON(w, r, &rule) {
		return
	}
	rule.ID = pathID(r)
	rule.UpdatedBy = middleware.Operator(r)
	if err := h.svc.UpdateSubsidyRule(r.Context(), &rule); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, rule)
}

func (h *Handler) ToggleSubsidyRule(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Status int `json:"status"`
	}
	if !h.parseJSON(w, r, &body) {
		return
	}
	rule, err := h.svc.GetSubsidyRule(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	status := body.Status
	if status == 0 {
		// Toggle: flip the current status.
		if rule.Status == model.StatusActive {
			status = model.StatusDisabled
		} else {
			status = model.StatusActive
		}
	}
	if err := h.svc.SetSubsidyRuleStatus(r.Context(), pathID(r), status, middleware.Operator(r)); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, map[string]int{"status": status})
}

func (h *Handler) ListSubsidyRules(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := h.page(r)
	items, total, err := h.svc.ListSubsidyRules(r.Context(), q.Get("community_area"), atoi64(q.Get("tag_id")), atoi(q.Get("status")), page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

// ---------- subsidy accounts ----------

func (h *Handler) OpenSubsidyAccount(w http.ResponseWriter, r *http.Request) {
	var acc model.SubsidyAccount
	if !h.parseJSON(w, r, &acc) {
		return
	}
	acc.CreatedBy = middleware.Operator(r)
	acc.UpdatedBy = acc.CreatedBy
	if err := h.svc.OpenSubsidyAccount(r.Context(), &acc); err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, acc)
}

func (h *Handler) GetSubsidyAccount(w http.ResponseWriter, r *http.Request) {
	acc, err := h.svc.GetSubsidyAccount(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, acc)
}

func (h *Handler) ListSubsidyAccounts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := h.page(r)
	items, total, err := h.svc.ListSubsidyAccounts(r.Context(), atoi64(q.Get("elder_id")), q.Get("month"), atoi(q.Get("status")), page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

func (h *Handler) AdjustSubsidyAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Delta int    `json:"delta"`
		Note  string `json:"note"`
	}
	if !h.parseJSON(w, r, &body) {
		return
	}
	acc, err := h.svc.AdjustSubsidyAccount(r.Context(), pathID(r), body.Delta, body.Note, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, acc)
}

func (h *Handler) FreezeSubsidyAccount(w http.ResponseWriter, r *http.Request) {
	acc, err := h.svc.SetSubsidyAccountStatus(r.Context(), pathID(r), model.SubsidyAccountFrozen, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, acc)
}

func (h *Handler) UnfreezeSubsidyAccount(w http.ResponseWriter, r *http.Request) {
	acc, err := h.svc.SetSubsidyAccountStatus(r.Context(), pathID(r), model.SubsidyAccountActive, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, acc)
}

// ---------- subsidy transactions ----------

func (h *Handler) ListSubsidyTxns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := h.page(r)
	items, total, err := h.svc.ListSubsidyTxns(r.Context(), atoi64(q.Get("account_id")), atoi64(q.Get("elder_id")), q.Get("month"), q.Get("type"), page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

func (h *Handler) SubsidyTxnMonthlySummary(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	res, err := h.svc.SubsidyTxnMonthlySummary(r.Context(), atoi64(r.URL.Query().Get("elder_id")), month)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, res)
}

// ---------- subsidy stats ----------

func (h *Handler) StatsSubsidyMonthlyUsage(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	res, err := h.svc.StatsSubsidyMonthlyUsage(r.Context(), month)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) StatsSubsidyAdjustments(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	res, err := h.svc.StatsSubsidyAdjustments(r.Context(), month)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, res)
}

// ---------- health ----------

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	response.OK(w, map[string]string{"status": "ok"})
}

func (h *Handler) HealthReady(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.PingDB(r.Context()); err != nil {
		response.FailRaw(w, response.CodeDBError, "database not reachable")
		return
	}
	response.OK(w, map[string]string{"status": "ready"})
}
