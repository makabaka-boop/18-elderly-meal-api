package router

import (
	"net/http"

	"elderly-meal-api/internal/handler"
	"elderly-meal-api/internal/middleware"
)

// New builds the HTTP router for all API routes.
func New(h *handler.Handler) http.Handler {
	mux := http.NewServeMux()

	// health checks (no API prefix)
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("GET /ready", h.HealthReady)

	// dietary tags
	mux.HandleFunc("POST /api/v1/tags", h.CreateTag)
	mux.HandleFunc("GET /api/v1/tags", h.ListTags)
	mux.HandleFunc("GET /api/v1/tags/{id}", h.GetTag)
	mux.HandleFunc("PUT /api/v1/tags/{id}", h.UpdateTag)
	mux.HandleFunc("DELETE /api/v1/tags/{id}", h.ArchiveTag)

	// elders
	mux.HandleFunc("POST /api/v1/elders", h.CreateElder)
	mux.HandleFunc("GET /api/v1/elders", h.ListElders)
	mux.HandleFunc("GET /api/v1/elders/{id}", h.GetElder)
	mux.HandleFunc("PUT /api/v1/elders/{id}", h.UpdateElder)
	mux.HandleFunc("DELETE /api/v1/elders/{id}", h.ArchiveElder)

	// menus
	mux.HandleFunc("POST /api/v1/menus", h.CreateMenu)
	mux.HandleFunc("GET /api/v1/menus", h.ListMenus)
	mux.HandleFunc("GET /api/v1/menus/{id}", h.GetMenu)
	mux.HandleFunc("PUT /api/v1/menus/{id}", h.UpdateMenu)
	mux.HandleFunc("DELETE /api/v1/menus/{id}", h.ArchiveMenu)

	// delivery persons
	mux.HandleFunc("POST /api/v1/delivery-persons", h.CreateDeliveryPerson)
	mux.HandleFunc("GET /api/v1/delivery-persons", h.ListDeliveryPersons)
	mux.HandleFunc("GET /api/v1/delivery-persons/{id}", h.GetDeliveryPerson)
	mux.HandleFunc("PUT /api/v1/delivery-persons/{id}", h.UpdateDeliveryPerson)
	mux.HandleFunc("DELETE /api/v1/delivery-persons/{id}", h.ArchiveDeliveryPerson)

	// orders
	mux.HandleFunc("POST /api/v1/orders", h.CreateOrder)
	mux.HandleFunc("GET /api/v1/orders", h.ListOrders)
	mux.HandleFunc("GET /api/v1/orders/{id}", h.GetOrder)
	mux.HandleFunc("PUT /api/v1/orders/{id}", h.UpdateOrder)
	mux.HandleFunc("POST /api/v1/orders/{id}/confirm", h.ConfirmOrder)
	mux.HandleFunc("POST /api/v1/orders/{id}/cancel", h.CancelOrder)

	// delivery tasks & sign-offs
	mux.HandleFunc("GET /api/v1/tasks", h.ListTasks)
	mux.HandleFunc("GET /api/v1/tasks/{id}", h.GetTask)
	mux.HandleFunc("POST /api/v1/tasks/{id}/dispatch", h.DispatchTask)
	mux.HandleFunc("POST /api/v1/tasks/{id}/sign-off", h.SignOffTask)
	mux.HandleFunc("GET /api/v1/tasks/{id}/sign-off", h.GetSignOff)

	// delivery batches
	mux.HandleFunc("POST /api/v1/batches", h.CreateBatch)
	mux.HandleFunc("GET /api/v1/batches", h.ListBatches)
	mux.HandleFunc("GET /api/v1/batches/{id}", h.GetBatch)
	mux.HandleFunc("GET /api/v1/batches/eligible-tasks", h.ListEligibleBatchTasks)
	mux.HandleFunc("POST /api/v1/batches/{id}/tasks", h.AddBatchTask)
	mux.HandleFunc("DELETE /api/v1/batches/{id}/tasks/{task_id}", h.RemoveBatchTask)
	mux.HandleFunc("PUT /api/v1/batches/{id}/tasks/order", h.ReorderBatchTasks)
	mux.HandleFunc("PUT /api/v1/batches/{id}/route-nodes", h.SetBatchRouteNodes)
	mux.HandleFunc("POST /api/v1/batches/{id}/assign", h.AssignBatchPerson)
	mux.HandleFunc("POST /api/v1/batches/{id}/start", h.StartBatch)
	mux.HandleFunc("POST /api/v1/batches/{id}/tasks/{task_id}/result", h.RegisterBatchTaskResult)
	mux.HandleFunc("POST /api/v1/batches/{id}/end", h.EndBatch)

	// stats
	mux.HandleFunc("GET /api/v1/stats/today-meals", h.StatsTodayMeals)
	mux.HandleFunc("GET /api/v1/stats/pending-tasks", h.StatsPendingTasks)
	mux.HandleFunc("GET /api/v1/stats/delivery-completion", h.StatsDeliveryCompletion)
	mux.HandleFunc("GET /api/v1/stats/area-summary", h.StatsAreaSummary)
	mux.HandleFunc("GET /api/v1/stats/batch-area", h.StatsBatchArea)

	return middleware.Recover(middleware.CORS(middleware.Logger(mux)))
}
