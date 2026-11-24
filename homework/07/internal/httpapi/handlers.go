package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"example.com/lesson9practice/internal/model"
	"example.com/lesson9practice/internal/repository"
	"example.com/lesson9practice/internal/service"
)

type Orders interface {
	Create(string) (model.Order, error)
	ByID(int) (model.Order, error)
	List(int, int, string) ([]model.Order, error)
	Cancel(int) (model.Order, error)
}
type API struct {
	orders Orders
	logger *slog.Logger
}

func New(orders Orders, logger *slog.Logger) *API { return &API{orders: orders, logger: logger} }

// status godoc
// @Summary Проверить состояние сервиса
// @Tags status
// @Produce json
// @Success 200 {object} StatusResponse
// @Router /status [get]
func (a *API) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, StatusResponse{Status: "ok"})
}

// createOrder godoc
// @Summary Создать заказ
// @Tags orders
// @Accept json
// @Produce json
// @Param order body CreateOrderRequest true "Данные заказа"
// @Success 201 {object} OrderResponse
// @Header 201 {string} Location "Адрес созданного заказа"
// @Failure 400 {object} ErrorResponse
// @Failure 413 {object} ErrorResponse
// @Failure 415 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /orders [post]
func (a *API) createOrder(w http.ResponseWriter, r *http.Request) {
	// Указатель позволяет отличить null от объекта. Теги DTO сами не валидируют запрос.
	var in *CreateOrderRequest
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, err.status, err.message, err.code)
		return
	}
	if in == nil {
		writeError(w, 400, "body must be a JSON object", "INVALID_JSON")
		return
	}
	order, err := a.orders.Create(in.Customer)
	if errors.Is(err, service.ErrEmptyCustomer) {
		writeError(w, 400, "customer is required", "VALIDATION_ERROR")
		return
	}
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/orders/"+strconv.Itoa(order.ID))
	writeJSON(w, 201, orderResponse(order))
}

// getOrder godoc
// @Summary Получить заказ по ID
// @Tags orders
// @Produce json
// @Param id path int true "ID заказа" minimum(1)
// @Success 200 {object} OrderResponse
// @Failure 400 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /orders/{id} [get]
func (a *API) getOrder(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeError(w, 400, "id must be a positive integer", "INVALID_ID")
		return
	}
	order, err := a.orders.ByID(id)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, 404, "order not found", "ORDER_NOT_FOUND")
		return
	}
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	writeJSON(w, 200, orderResponse(order))
}

func (a *API) internalError(w http.ResponseWriter, r *http.Request, err error) {
	a.logger.ErrorContext(r.Context(), "order operation failed", "error", err)
	writeError(w, 500, "internal server error", "INTERNAL_ERROR")
}

// listOrders godoc
// @Summary Получить список заказов
// @Description Возвращает страницу заказов в порядке возрастания ID
// @Description При наличии status сначала отбираются заказы с указанным статусом, затем применяется пагинация
// @Description Если подходящих заказов нет, API возвращает пустой JSON-массив со статусом 200
// @Tags orders
// @Produce json
// @Param limit query int false "Размер страницы" default(20) minimum(1) maximum(100)
// @Param offset query int false "Смещение" default(0) minimum(0)
// @Param status query string false "Статус заказа" Enums(new,cancelled)
// @Success 200 {array} OrderResponse
// @Failure 400 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /orders [get]
func (a *API) listOrders(w http.ResponseWriter, r *http.Request) {
	limit, offset, status, ok := parsePagination(r.URL.RawQuery)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid query parameters", "INVALID_QUERY")
		return
	}
	orders, err := a.orders.List(limit, offset, status)
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	response := make([]OrderResponse, 0, len(orders))
	for _, order := range orders {
		response = append(response, orderResponse(order))
	}
	writeJSON(w, http.StatusOK, response)
}

// cancelOrder godoc
// @Summary Отменить заказ
// @Description Изменяет состояние заказа с new на cancelled
// @Description Операция не допускает повторного перехода: для уже отмененного заказа возвращается 409
// @Description Проверка текущего состояния и его изменение выполняются атомарно
// @Tags orders
// @Accept json
// @Produce json
// @Param id path int true "ID заказа" minimum(1)
// @Param order body CancelOrderRequest true "Новый статус"
// @Success 200 {object} OrderResponse
// @Failure 400 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 409 {object} ErrorResponse
// @Failure 413 {object} ErrorResponse
// @Failure 415 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /orders/{id}/status [patch]
func (a *API) cancelOrder(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id must be a positive integer", "INVALID_ID")
		return
	}
	var in *CancelOrderRequest
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, err.status, err.message, err.code)
		return
	}
	if in == nil || in.Status != "cancelled" {
		writeError(w, http.StatusBadRequest, "status must be cancelled", "VALIDATION_ERROR")
		return
	}
	order, err := a.orders.Cancel(id)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "order not found", "ORDER_NOT_FOUND")
		return
	}
	if errors.Is(err, repository.ErrAlreadyCancelled) {
		writeError(w, http.StatusConflict, "order already cancelled", "ORDER_ALREADY_CANCELLED")
		return
	}
	if err != nil {
		a.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orderResponse(order))
}
