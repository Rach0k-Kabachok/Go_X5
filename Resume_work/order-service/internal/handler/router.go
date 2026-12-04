package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	_ "example.com/order-service/docs"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/order"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

type OrderService interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type Handler struct {
	service OrderService
	logger  *slog.Logger
}

type Options struct {
	Auth *auth.Auth
	Shop *Shop
}

func NewRouter(service OrderService, logger *slog.Logger, options ...Options) http.Handler {
	var opts Options
	if len(options) > 0 {
		opts = options[0]
	}
	h := &Handler{service: service, logger: logger}
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(requestLoggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))

	router.Get("/health", h.health)
	router.Get("/swagger/*", httpSwagger.Handler(httpSwagger.URL("/swagger/doc.json")))
	if opts.Auth != nil {
		router.Post("/auth/token", opts.Auth.Token)
	}
	router.Group(func(protected chi.Router) {
		if opts.Auth != nil {
			protected.Use(opts.Auth.Middleware)
		}
		if opts.Shop != nil {
			opts.Shop.routes(protected)
		}
		protected.Route("/api/v1/orders", func(r chi.Router) {
			r.Post("/", h.create)
			r.Get("/", h.list)
			r.Get("/{id}", h.getByID)
			r.Patch("/{id}/status", h.updateStatus)
			r.Get("/{id}/history", h.history)
		})
	})
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "route not found", "NOT_FOUND")
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", "METHOD_NOT_ALLOWED")
	})

	return router
}

// health godoc
// @Summary Проверка доступности сервиса
// @Tags health
// @Produce json
// @Success 200 {object} healthResponse
// @Failure 500 {object} errorResponse
// @Router /health [get]
func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

// create godoc
// @Security BearerAuth
// @Failure 401 {object} errorResponse
// @Failure 403 {object} errorResponse
// @Summary Создать заказ
// @Description Хотя бы одна позиция; название не состоит из пробелов, quantity и price положительны. Стоимость в минимальных денежных единицах должна помещаться в int64. Начальный статус new.
// @Tags orders
// @Accept json
// @Produce json
// @Param order body order.CreateOrderInput true "Позиции заказа; тело до 1 МиБ, без неизвестных полей"
// @Success 201 {object} order.Order
// @Header 201 {string} Location "URL созданного заказа"
// @Failure 400 {object} errorResponse "Некорректный JSON или позиции заказа"
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input order.CreateOrderInput
	if !decodeJSON(w, r, &input) {
		return
	}
	value, err := h.service.Create(r.Context(), input)
	if err == nil {
		w.Header().Set("Location", fmt.Sprintf("/api/v1/orders/%d", value.ID))
	}
	h.respond(w, r, http.StatusCreated, value, err)
}

// list godoc
// @Security BearerAuth
// @Failure 401 {object} errorResponse
// @Summary Список заказов в порядке создания
// @Tags orders
// @Produce json
// @Success 200 {array} order.Order
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	values, err := h.service.List(r.Context())
	h.respond(w, r, http.StatusOK, values, err)
}

// getByID godoc
// @Security BearerAuth
// @Failure 401 {object} errorResponse
// @Summary Получить заказ
// @Tags orders
// @Produce json
// @Param id path int64 true "Положительный идентификатор заказа" minimum(1)
// @Success 200 {object} order.Order
// @Failure 400 {object} errorResponse "Некорректный идентификатор"
// @Failure 404 {object} errorResponse "Заказ не найден"
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders/{id} [get]
func (h *Handler) getByID(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	value, err := h.service.GetByID(r.Context(), id)
	h.respond(w, r, http.StatusOK, value, err)
}

// updateStatus godoc
// @Security BearerAuth
// @Failure 401 {object} errorResponse
// @Failure 403 {object} errorResponse
// @Summary Изменить статус заказа
// @Description Разрешены new → processing/cancelled и processing → completed/cancelled. completed и cancelled — конечные; повтор текущего статуса запрещён.
// @Tags orders
// @Accept json
// @Produce json
// @Param id path int64 true "Положительный идентификатор заказа" minimum(1)
// @Param status body order.UpdateStatusInput true "Новый статус; тело до 1 МиБ, без неизвестных полей"
// @Success 200 {object} order.Order
// @Failure 400 {object} errorResponse "Некорректные JSON, идентификатор или статус"
// @Failure 404 {object} errorResponse "Заказ не найден"
// @Failure 409 {object} errorResponse "Переход статуса запрещён"
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders/{id}/status [patch]
func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var input order.UpdateStatusInput
	if !decodeJSON(w, r, &input) {
		return
	}
	value, err := h.service.UpdateStatus(r.Context(), id, input.Status)
	h.respond(w, r, http.StatusOK, value, err)
}

// history godoc
// @Security BearerAuth
// @Failure 401 {object} errorResponse
// @Summary История статусов от ранних изменений к поздним
// @Description Включает начальный статус new; время в UTC, формат RFC3339.
// @Tags orders
// @Produce json
// @Param id path int64 true "Положительный идентификатор заказа" minimum(1)
// @Success 200 {array} order.StatusChange
// @Failure 400 {object} errorResponse "Некорректный идентификатор"
// @Failure 404 {object} errorResponse "Заказ не найден"
// @Failure 500 {object} errorResponse
// @Router /api/v1/orders/{id}/history [get]
func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	values, err := h.service.History(r.Context(), id)
	h.respond(w, r, http.StatusOK, values, err)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, value any, err error) {
	if err == nil {
		writeJSON(w, status, value)
		return
	}
	switch {
	case errors.Is(err, order.ErrInvalidOrder):
		writeError(w, http.StatusBadRequest, "items must have a name, positive quantity and price; total must fit int64", "INVALID_ORDER")
	case errors.Is(err, order.ErrInvalidStatus):
		writeError(w, http.StatusBadRequest, "unknown order status", "INVALID_STATUS")
	case errors.Is(err, order.ErrOrderNotFound):
		writeError(w, http.StatusNotFound, "order not found", "ORDER_NOT_FOUND")
	case errors.Is(err, order.ErrInvalidStatusTransition):
		writeError(w, http.StatusConflict, "status transition is not allowed", "INVALID_STATUS_TRANSITION")
	default:
		h.logger.Error("request failed", slog.String("error", err.Error()), slog.String("request_id", middleware.GetReqID(r.Context())))
		writeError(w, http.StatusInternalServerError, "internal server error", "INTERNAL_ERROR")
	}
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "order id must be a positive int64", "INVALID_ID")
		return 0, false
	}
	return id, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request body (maximum 1 MiB)", "INVALID_JSON")
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request body must contain a single JSON object", "INVALID_JSON")
		return false
	}
	return true
}

type healthResponse struct {
	Status string `json:"status" example:"ok"`
}

type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func writeError(w http.ResponseWriter, status int, message, code string) {
	writeJSON(w, status, errorResponse{Error: message, Code: code})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
