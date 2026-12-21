package handler_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"golang.org/x/crypto/bcrypt"

	"github.com/stretchr/testify/require"
)

const (
	ordersPath    = "/api/v1/orders"
	testJWTSecret = "0123456789abcdef0123456789abcdef"
)

func newTestRouter(t *testing.T) http.Handler {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repository := memory.NewOrderRepository()

	tokens, err := auth.NewTokenManager(testJWTSecret, time.Minute)
	require.NoError(t, err)

	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	require.NoError(t, err)

	authenticator, err := auth.NewAuthenticator("student", string(hash), tokens)
	require.NoError(t, err)

	return handler.NewRouter(
		service.NewOrderService(repository),
		logger,
		authenticator,
		tokens,
	)
}

func newAuthorizedTestRouter(t *testing.T) http.Handler {
	t.Helper()

	router := newTestRouter(t)

	response := performRequest(router, http.MethodPost, "/api/v1/auth/login",
		`{"login":"student","password":"test-password"}`)

	require.Equal(t, http.StatusOK, response.Code)

	var session auth.Session
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &session))
	require.NotEmpty(t, session.AccessToken)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+session.AccessToken)
		router.ServeHTTP(w, r)
	})
}

func performRequest(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	return recorder
}

func TestOrderLifecycle(t *testing.T) {
	router := newAuthorizedTestRouter(t)

	response := performRequest(router, http.MethodGet, "/health", "")
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"status":"ok"}`, response.Body.String())

	response = performRequest(router, http.MethodGet, ordersPath, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `[]`, response.Body.String())

	response = performRequest(router, http.MethodPost, ordersPath, `{"items":[{"name":"Book","quantity":2,"price":150}]}`)
	require.Equal(t, http.StatusCreated, response.Code)

	var created order.Order
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &created))
	require.Positive(t, created.ID)
	require.Equal(t, int64(300), created.TotalPrice)
	require.Equal(t, order.StatusNew, created.Status)

	location := ordersPath + "/" + strconv.FormatInt(created.ID, 10)
	require.Equal(t, location, response.Header().Get("Location"))

	response = performRequest(router, http.MethodGet, location, "")
	require.Equal(t, http.StatusOK, response.Code)

	var found order.Order
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &found))
	require.Equal(t, created, found)

	response = performRequest(router, http.MethodGet, ordersPath, "")
	require.Equal(t, http.StatusOK, response.Code)

	var orders []order.Order
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &orders))
	require.Equal(t, []order.Order{created}, orders)

	for _, status := range []order.Status{order.StatusProcessing, order.StatusCompleted} {
		body, err := json.Marshal(order.UpdateStatusInput{Status: status})
		require.NoError(t, err)

		response = performRequest(router, http.MethodPatch, location+"/status", string(body))
		require.Equal(t, http.StatusOK, response.Code)

		var updated order.Order
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &updated))
		require.Equal(t, status, updated.Status)
	}

	response = performRequest(router, http.MethodGet, location+"/history", "")
	require.Equal(t, http.StatusOK, response.Code)

	var history []order.StatusChange
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &history))

	require.Len(t, history, 3)
	require.Equal(t, order.StatusNew, history[0].Status)
	require.Equal(t, order.StatusProcessing, history[1].Status)
	require.Equal(t, order.StatusCompleted, history[2].Status)
}

func TestOrderAPIErrors(t *testing.T) {
	router := newAuthorizedTestRouter(t)

	response := performRequest(router, http.MethodPost, ordersPath,
		`{"items":[{"name":"Book","quantity":1,"price":100}]}`)
	require.Equal(t, http.StatusCreated, response.Code)

	location := response.Header().Get("Location")

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{name: "invalid json", method: http.MethodPost, path: ordersPath, body: `{`, wantStatus: http.StatusBadRequest, wantCode: "INVALID_JSON"},
		{name: "unknown field", method: http.MethodPost, path: ordersPath, body: `{"items":[],"extra":1}`, wantStatus: http.StatusBadRequest, wantCode: "INVALID_JSON"},
		{name: "multiple json objects", method: http.MethodPost, path: ordersPath, body: `{} {}`, wantStatus: http.StatusBadRequest, wantCode: "INVALID_JSON"},
		{name: "empty order", method: http.MethodPost, path: ordersPath, body: `{"items":[]}`, wantStatus: http.StatusBadRequest, wantCode: "INVALID_ORDER"},
		{name: "invalid id", method: http.MethodGet, path: ordersPath + "/0", wantStatus: http.StatusBadRequest, wantCode: "INVALID_ID"},
		{name: "missing order", method: http.MethodGet, path: ordersPath + "/999", wantStatus: http.StatusNotFound, wantCode: "ORDER_NOT_FOUND"},
		{name: "invalid status", method: http.MethodPatch, path: location + "/status", body: `{"status":"unknown"}`, wantStatus: http.StatusBadRequest, wantCode: "INVALID_STATUS"},
		{name: "invalid transition", method: http.MethodPatch, path: location + "/status", body: `{"status":"completed"}`, wantStatus: http.StatusConflict, wantCode: "INVALID_STATUS_TRANSITION"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := performRequest(router, tt.method, tt.path, tt.body)
			require.Equal(t, tt.wantStatus, response.Code)

			var body struct {
				Error string `json:"error"`
				Code  string `json:"code"`
			}

			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
			require.Equal(t, tt.wantCode, body.Code)
			require.NotEmpty(t, body.Error)
		})
	}
}
