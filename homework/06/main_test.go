package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
)

// До реализации health этот тест должен быть красным.
func TestHealth(t *testing.T) {
	h := newRouter(NewStore())
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type=%q", rec.Header().Get("Content-Type"))
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" {
		t.Fatalf("status in body=%q", body.Status)
	}
}

// Добавьте проверки успешного создания и ошибочного входа.
func TestCreateThenGetOrder(t *testing.T) {
	router := newRouter(NewStore())
	req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{"customer":"Анна"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, want 201", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("POST Content-Type = %q, want application/json", got)
	}
	var created Order
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID <= 0 || created.Customer != "Анна" || created.Status != "new" {
		t.Fatalf("unexpected order: %+v", created)
	}
	location := rec.Header().Get("Location")
	wantLocation := "/orders/" + strconv.Itoa(created.ID)

	if location != wantLocation {
		t.Fatalf("Location = %q, want %q", location, wantLocation)
	}
	req = httptest.NewRequest(http.MethodGet, location, nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Fatal("GET returned wrong Content-Type")
	}
	var fetched Order
	if err := json.Unmarshal(rec.Body.Bytes(), &fetched); err != nil {
		t.Fatal(err)
	}

	if fetched != created {
		t.Fatalf("GET returned %+v, want %+v", fetched, created)
	}
}

func TestCreateOrderInvalid(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{{"empty_body", ""},
		{"broken_json", `{"customer":`},
		{"wrong_type", `{"customer":123}`},
		{"blank_name", `{"customer":"   "}`},
		{"missing_customer", `{}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := NewStore()
			router := newRouter(store)

			req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}

			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}

			var response struct {
				Error string `json:"error"`
			}

			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatalf("invalid JSON response: %v", err)
			}

			if response.Error == "" {
				t.Error("empty error message")
			}

			order := store.Create("control")
			if order.ID != 1 {
				t.Errorf("first order ID = %d, want 1", order.ID)
			}
		})
	}
}

func TestGetOrderInvalid(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		wantStatus int
	}{{"not_a_number", "lol", http.StatusBadRequest},
		{"zero", "0", http.StatusBadRequest},
		{"negative", "-42", http.StatusBadRequest},
		{"overflow", "999999999999999999999999", http.StatusBadRequest},
		{"not_found", "777", http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := newRouter(NewStore())

			req := httptest.NewRequest(http.MethodGet, "/orders/"+tt.id, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}

			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q", got)
			}

			var body struct {
				Error string `json:"error"`
			}

			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("invalid JSON response: %v", err)
			}

			if body.Error == "" {
				t.Error("error message is empty")
			}
		})
	}
}

func TestRecovery(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	panicHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("test") })
	handler := middleware.RequestID(accessLog(logger)(recovery(panicHandler)))
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}

	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}

	var body struct {
		Error string `json:"error"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error != "internal server error" {
		t.Errorf("error = %q", body.Error)
	}

	var entry struct {
		Status    int    `json:"status"`
		RequestID string `json:"request_id"`
	}

	if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Status != http.StatusInternalServerError {
		t.Errorf("logged status = %d, want 500", entry.Status)
	}

	id := rec.Header().Get("X-Request-ID")
	if id == "" || entry.RequestID != id {
		t.Errorf("request ID mismatch: header=%q, log=%q", id, entry.RequestID)
	}
}

func TestCreateOrderJSONRules(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		contentType string
		wantStatus  int
	}{
		{"wrong_content_type", `{"customer":"Анна"}`, "text/plain", http.StatusUnsupportedMediaType},
		{"missing_content_type", `{"customer":"Анна"}`, "", http.StatusUnsupportedMediaType},
		{"unknown_field", `{"customer":"Анна","status":"paid"}`, "application/json", http.StatusBadRequest},
		{"second_json", `{"customer":"Анна"}{"customer":"Борис"}`, "application/json", http.StatusBadRequest},
		{"large_body", `{"customer":"` + strings.Repeat("a", 1100) + `"}`, "application/json", http.StatusRequestEntityTooLarge},
		{"large_trailing_spaces", `{"customer":"Анна"}` + strings.Repeat(" ", 1100), "application/json", http.StatusRequestEntityTooLarge},
		{"json_with_charset", `{"customer":"Анна"}`, "application/json; charset=utf-8", http.StatusCreated},
		{"trailing_spaces", `{"customer":"Анна"}   `, "application/json", http.StatusCreated},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := NewStore()
			router := newRouter(store)

			req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(tt.body))
			if tt.contentType != "" {
				req.Header.Set("Content-Type", tt.contentType)
			}

			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q", got)
			}
			var response struct {
				Customer string `json:"customer"`
				Error    string `json:"error"`
			}

			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if tt.wantStatus == http.StatusCreated {
				if response.Customer != "Анна" {
					t.Errorf("customer = %q", response.Customer)
				}
				return
			}

			if response.Error == "" {
				t.Error("empty error message")
			}

			if order := store.Create("control"); order.ID != 1 {
				t.Errorf("first order ID = %d, want 1", order.ID)
			}
		})
	}
}
