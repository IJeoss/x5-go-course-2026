package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestOrdersRequireJWT(t *testing.T) {
	router := newTestRouter(t)

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, ordersPath},
		{http.MethodPost, ordersPath},
		{http.MethodGet, ordersPath + "/1"},
		{http.MethodPatch, ordersPath + "/1/status"},
		{http.MethodGet, ordersPath + "/1/history"},
	}

	for _, route := range routes {
		response := performRequest(router, route.method, route.path, "")
		require.Equal(t, http.StatusUnauthorized, response.Code)
		require.JSONEq(t, `{"error":"unauthorized","code":"UNAUTHORIZED"}`, response.Body.String())
	}
}

func TestOrdersRejectInvalidJWT(t *testing.T) {
	router := newTestRouter(t)

	expired := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   "student",
		Issuer:    "order-service",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
	})

	signed, err := expired.SignedString([]byte(testJWTSecret))
	require.NoError(t, err)

	headers := []string{
		"Basic invalid",
		"Bearer",
		"Bearer invalid",
		"Bearer " + signed,
	}

	for _, header := range headers {
		request := httptest.NewRequest(http.MethodGet, ordersPath, nil)
		request.Header.Set("Authorization", header)

		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)

		require.Equal(t, http.StatusUnauthorized, response.Code)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	router := newTestRouter(t)

	response := performRequest(router, http.MethodPost, "/api/v1/auth/login",
		`{"login":"student","password":"wrong"}`)

	require.Equal(t, http.StatusUnauthorized, response.Code)
	require.JSONEq(t, `{"error":"invalid credentials","code":"INVALID_CREDENTIALS"}`, response.Body.String())
}

func TestHealthWithoutJWT(t *testing.T) {
	router := newTestRouter(t)

	response := performRequest(router, http.MethodGet, "/health", "")
	require.Equal(t, http.StatusOK, response.Code)
}
