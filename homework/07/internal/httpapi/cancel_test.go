package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestCancelOrder(t *testing.T) {
	handler := newHandler()
	for _, customer := range []string{"Alice", "Bob", "Charlie"} {
		body := `{"customer":"` + customer + `"}`
		w := request(handler, http.MethodPost, "/api/v1/orders", body, "application/json")
		if w.Code != http.StatusCreated {
			t.Fatalf("create: status=%d body=%s", w.Code, w.Body.String())
		}
	}
	body := `{"status":"cancelled"}`
	cancelled := request(handler, http.MethodPatch, "/api/v1/orders/2/status", body, "application/json")
	if cancelled.Code != http.StatusOK {
		t.Fatalf("cancel: status=%d body=%s", cancelled.Code, cancelled.Body.String())
	}
	var order OrderResponse
	if err := json.Unmarshal(cancelled.Body.Bytes(), &order); err != nil {
		t.Fatal(err)
	}
	if order.ID != 2 || order.Customer != "Bob" || order.Status != "cancelled" {
		t.Fatalf("unexpected order: %+v", order)
	}
	read := request(handler, http.MethodGet, "/api/v1/orders/2", "", "")
	if read.Code != http.StatusOK || read.Body.String() != cancelled.Body.String() {
		t.Fatalf("read: status=%d body=%s", read.Code, read.Body.String())
	}
	repeated := request(handler, http.MethodPatch, "/api/v1/orders/2/status", body, "application/json")
	if repeated.Code != http.StatusConflict {
		t.Fatalf("repeat: status=%d body=%s", repeated.Code, repeated.Body.String())
	}
	var conflict ErrorResponse
	if err := json.Unmarshal(repeated.Body.Bytes(), &conflict); err != nil {
		t.Fatal(err)
	}
	if conflict.Code != "ORDER_ALREADY_CANCELLED" {
		t.Errorf("code=%q want=ORDER_ALREADY_CANCELLED", conflict.Code)
	}
	tests := []struct {
		query string
		want  []int
	}{
		{"status=new", []int{1, 3}},
		{"status=cancelled", []int{2}},
		{"status=new&limit=1&offset=1", []int{3}},
		{"status=cancelled&offset=1", []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			w := request(handler, http.MethodGet, "/api/v1/orders?"+tt.query, "", "")
			if w.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}

			var orders []OrderResponse
			if err := json.Unmarshal(w.Body.Bytes(), &orders); err != nil {
				t.Fatal(err)
			}
			if len(orders) != len(tt.want) {
				t.Fatalf("len=%d want=%d body=%s", len(orders), len(tt.want), w.Body.String())
			}

			for i, order := range orders {
				if order.ID != tt.want[i] {
					t.Errorf("id[%d]=%d want=%d", i, order.ID, tt.want[i])
				}
			}

			if len(orders) == 0 && w.Body.String() != "[]\n" {
				t.Errorf("empty list=%q want=[]", w.Body.String())
			}
		})
	}
}

func TestCancelOrderErrors(t *testing.T) {
	handler := newHandler()
	created := request(handler, http.MethodPost, "/api/v1/orders", `{"customer":"Alice"}`, "application/json")
	if created.Code != http.StatusCreated {
		t.Fatalf("create: status=%d body=%s", created.Code, created.Body.String())
	}
	tests := []struct {
		name, path, body, contentType string
		status                        int
		code                          string
	}{
		{"invalid id", "/api/v1/orders/abc/status", `{"status":"cancelled"}`, "application/json", 400, "INVALID_ID"},
		{"zero id", "/api/v1/orders/0/status", `{"status":"cancelled"}`, "application/json", 400, "INVALID_ID"},
		{"missing order", "/api/v1/orders/99/status", `{"status":"cancelled"}`, "application/json", 404, "ORDER_NOT_FOUND"},
		{"empty body", "/api/v1/orders/1/status", "", "application/json", 400, "INVALID_JSON"},
		{"null body", "/api/v1/orders/1/status", `null`, "application/json", 400, "VALIDATION_ERROR"},
		{"empty object", "/api/v1/orders/1/status", `{}`, "application/json", 400, "VALIDATION_ERROR"},
		{"wrong status", "/api/v1/orders/1/status", `{"status":"new"}`, "application/json", 400, "VALIDATION_ERROR"},
		{"wrong type", "/api/v1/orders/1/status", `{"status":42}`, "application/json", 400, "INVALID_JSON"},
		{"invalid JSON", "/api/v1/orders/1/status", `{`, "application/json", 400, "INVALID_JSON"},
		{"unknown field", "/api/v1/orders/1/status", `{"status":"cancelled","reason":"test"}`, "application/json", 400, "INVALID_JSON"},
		{"second JSON", "/api/v1/orders/1/status", `{"status":"cancelled"} {}`, "application/json", 400, "INVALID_JSON"},
		{"wrong media type", "/api/v1/orders/1/status", `{"status":"cancelled"}`, "text/plain", 415, "UNSUPPORTED_MEDIA_TYPE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := request(handler, http.MethodPatch, tt.path, tt.body, tt.contentType)
			if w.Code != tt.status {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tt.status, w.Body.String())
			}

			var out ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			if out.Code != tt.code {
				t.Errorf("code=%q want=%q", out.Code, tt.code)
			}
		})
	}
	read := request(handler, http.MethodGet, "/api/v1/orders/1", "", "")
	var order OrderResponse
	if err := json.Unmarshal(read.Body.Bytes(), &order); err != nil {
		t.Fatal(err)
	}
	if read.Code != http.StatusOK || order.Status != "new" {
		t.Fatalf("order changed after invalid requests: %+v", order)
	}
}

func TestCancelOrderUnsupportedMethod(t *testing.T) {
	handler := newHandler()

	w := request(handler, http.MethodGet, "/api/v1/orders/1/status", "", "")

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d want=%d", w.Code, http.StatusMethodNotAllowed)
	}

	if got := w.Header().Get("Allow"); got != http.MethodPatch {
		t.Errorf("Allow=%q want=%q", got, http.MethodPatch)
	}

	var out ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}

	if out.Code != "METHOD_NOT_ALLOWED" {
		t.Errorf("code=%q want=METHOD_NOT_ALLOWED", out.Code)
	}
}
