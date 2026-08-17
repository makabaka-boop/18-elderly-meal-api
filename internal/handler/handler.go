package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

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

// ---------- delivery batches ----------

func (h *Handler) CreateBatch(w http.ResponseWriter, r *http.Request) {
	var b model.DeliveryBatch
	if !h.parseJSON(w, r, &b) {
		return
	}
	b.CreatedBy = middleware.Operator(r)
	b.UpdatedBy = b.CreatedBy
	res, err := h.svc.CreateBatch(r.Context(), &b)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) GetBatch(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.GetBatch(r.Context(), pathID(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, b)
}

func (h *Handler) ListBatches(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := h.page(r)
	f := store.BatchFilter{
		ServeDate:        q.Get("serve_date"),
		MealType:         q.Get("meal_type"),
		CommunityArea:    q.Get("community_area"),
		DeliveryPersonID: atoi64(q.Get("delivery_person_id")),
		Status:           q.Get("status"),
	}
	items, total, err := h.svc.ListBatches(r.Context(), f, page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

func (h *Handler) ListEligibleBatchTasks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, size := h.page(r)
	items, total, err := h.svc.ListEligibleBatchTasks(r.Context(), q.Get("serve_date"), q.Get("meal_type"), q.Get("community_area"), page, size)
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.Page(w, items, total, page, size)
}

func (h *Handler) AddBatchTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TaskID int64 `json:"task_id"`
	}
	if !h.parseJSON(w, r, &body) {
		return
	}
	b, err := h.svc.AddBatchTask(r.Context(), pathID(r), body.TaskID, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, b)
}

func (h *Handler) RemoveBatchTask(w http.ResponseWriter, r *http.Request) {
	taskID := atoi64(r.PathValue("task_id"))
	b, err := h.svc.RemoveBatchTask(r.Context(), pathID(r), taskID, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, b)
}

func (h *Handler) ReorderBatchTasks(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TaskIDs []int64 `json:"task_ids"`
	}
	if !h.parseJSON(w, r, &body) {
		return
	}
	b, err := h.svc.ReorderBatchTasks(r.Context(), pathID(r), body.TaskIDs, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, b)
}

func (h *Handler) SetBatchRouteNodes(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Nodes []model.RouteNode `json:"nodes"`
	}
	if !h.parseJSON(w, r, &body) {
		return
	}
	b, err := h.svc.SetBatchRouteNodes(r.Context(), pathID(r), body.Nodes, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, b)
}

func (h *Handler) AssignBatchPerson(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DeliveryPersonID int64 `json:"delivery_person_id"`
	}
	if !h.parseJSON(w, r, &body) {
		return
	}
	b, err := h.svc.AssignBatchPerson(r.Context(), pathID(r), body.DeliveryPersonID, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, b)
}

func (h *Handler) StartBatch(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.StartBatch(r.Context(), pathID(r), middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, b)
}

func (h *Handler) RegisterBatchTaskResult(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Result string `json:"result"`
		Note   string `json:"note"`
	}
	if !h.parseJSON(w, r, &body) {
		return
	}
	taskID := atoi64(r.PathValue("task_id"))
	b, err := h.svc.RegisterBatchTaskResult(r.Context(), pathID(r), taskID, body.Result, body.Note, middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, b)
}

func (h *Handler) EndBatch(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.EndBatch(r.Context(), pathID(r), middleware.Operator(r))
	if err != nil {
		response.Fail(w, err)
		return
	}
	response.OK(w, b)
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

func (h *Handler) StatsBatchArea(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("serve_date")
	res, err := h.svc.StatsBatchArea(r.Context(), date)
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
