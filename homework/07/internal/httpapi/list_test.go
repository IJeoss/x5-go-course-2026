package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestListOrders(t *testing.T) {
	handler := newHandler()
	empty := request(handler, http.MethodGet, "/api/v1/orders", "", "")
	if empty.Code != http.StatusOK || strings.TrimSpace(empty.Body.String()) != "[]" {
		t.Fatalf("empty list: status=%d body=%s", empty.Code, empty.Body.String())
	}
	for _, customer := range []string{"Alice", "Bob", "Charlie"} {
		body := `{"customer":"` + customer + `"}`
		w := request(handler, http.MethodPost, "/api/v1/orders", body, "application/json")
		if w.Code != http.StatusCreated {
			t.Fatalf("create: status=%d body=%s", w.Code, w.Body.String())
		}
	}
	tests := []struct {
		name string
		path string
		want []int
	}{
		{name: "default", path: "/api/v1/orders", want: []int{1, 2, 3}},
		{name: "second page", path: "/api/v1/orders?limit=1&offset=1", want: []int{2}},
		{name: "last page", path: "/api/v1/orders?limit=2&offset=2", want: []int{3}},
		{name: "large offset", path: "/api/v1/orders?offset=999999999", want: []int{}},
		{name: "maximum int offset", path: "/api/v1/orders?offset=" + strconv.Itoa(int(^uint(0)>>1)), want: []int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := request(handler, http.MethodGet, tt.path, "", "")
			if w.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			var got []OrderResponse
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("len=%d want=%d body=%s", len(got), len(tt.want), w.Body.String())
			}
			for i, order := range got {
				if order.ID != tt.want[i] {
					t.Errorf("id[%d]=%d want=%d", i, order.ID, tt.want[i])
				}
			}
			if len(got) == 0 && strings.TrimSpace(w.Body.String()) != "[]" {
				t.Errorf("empty page=%s, want []", w.Body.String())
			}
		})
	}
}

func TestListInvalidQuery(t *testing.T) {
	handler := newHandler()

	queries := []string{
		"limit=", "limit=0", "limit=101", "limit=-1", "limit=+1",
		"limit=1.5", "limit=999999999999999999999",
		"limit=1&limit=2",
		"offset=", "offset=-1", "offset=+1", "offset=abc",
		"offset=999999999999999999999", "offset=1&offset=2",
		"status=", "status=done", "status=NEW",
		"status=new&status=cancelled",
		"sort=id", "limit=%",
	}
	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			w := request(handler, http.MethodGet, "/api/v1/orders?"+query, "", "")
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			var out ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			if out.Code != "INVALID_QUERY" {
				t.Errorf("code=%q want=INVALID_QUERY", out.Code)
			}
		})
	}
}

func TestListStatusFilter(t *testing.T) {
	handler := newHandler()
	for _, customer := range []string{"Alice", "Bob", "Charlie"} {
		body := `{"customer":"` + customer + `"}`
		w := request(handler, http.MethodPost, "/api/v1/orders", body, "application/json")
		if w.Code != http.StatusCreated {
			t.Fatalf("create: status=%d body=%s", w.Code, w.Body.String())
		}
	}
	tests := []struct {
		name   string
		query  string
		wantID []int
	}{
		{"new", "status=new", []int{1, 2, 3}},
		{"cancelled", "status=cancelled", []int{}},
		{"pagination", "status=new&limit=1&offset=1", []int{2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := request(handler, http.MethodGet, "/api/v1/orders?"+tt.query, "", "")
			if w.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			var orders []OrderResponse
			if err := json.Unmarshal(w.Body.Bytes(), &orders); err != nil {
				t.Fatal(err)
			}
			if len(orders) != len(tt.wantID) {
				t.Fatalf("len=%d want=%d", len(orders), len(tt.wantID))
			}
			for i, order := range orders {
				if order.ID != tt.wantID[i] || order.Status != "new" {
					t.Errorf("unexpected order: %+v", order)
				}
			}
			if len(orders) == 0 && strings.TrimSpace(w.Body.String()) != "[]" {
				t.Errorf("body=%s want=[]", w.Body.String())
			}
		})
	}
}
