package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParsePagination(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tournaments", nil)
		p, err := ParsePagination(req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.Page != 1 || p.PerPage != 20 || p.Offset != 0 {
			t.Fatalf("unexpected defaults: %+v", p)
		}
	})

	t.Run("custom values", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tournaments?page=3&per_page=25", nil)
		p, err := ParsePagination(req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.Page != 3 || p.PerPage != 25 || p.Offset != 50 {
			t.Fatalf("unexpected pagination: %+v", p)
		}
	})

	t.Run("rejects out of range per_page", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tournaments?per_page=500", nil)
		if _, err := ParsePagination(req); err == nil {
			t.Fatal("expected error for per_page > 100")
		}
	})
}

func TestWriteListAndValidationErrorEnvelopes(t *testing.T) {
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/list" {
			WriteList(w, r, http.StatusOK, []string{"a", "b"}, PaginationParams{Page: 2, PerPage: 2}, 5)
			return
		}
		WriteValidationError(w, r, []FieldError{{Field: "email", Message: "is required"}})
	}))

	t.Run("list envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/list", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var env struct {
			Data       []string   `json:"data"`
			Pagination Pagination `json:"pagination"`
			Meta       Meta       `json:"meta"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal list envelope: %v", err)
		}
		if env.Pagination.TotalPages != 3 || env.Meta.RequestID == "" {
			t.Fatalf("unexpected list envelope: %+v", env)
		}
	})

	t.Run("validation error envelope", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/validate", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d", rec.Code)
		}
		var env validationErrorEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal validation envelope: %v", err)
		}
		if env.Error.Code != "validation_error" || len(env.Error.Details) != 1 || env.Error.Details[0].Field != "email" {
			t.Fatalf("unexpected validation envelope: %+v", env)
		}
	})
}

func TestDecodeJSONStrictness(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}

	t.Run("rejects unknown field", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"cup","extra":true}`))
		rec := httptest.NewRecorder()
		var dst payload
		if err := DecodeJSON(rec, req, &dst, 1024); err == nil {
			t.Fatal("expected unknown field error")
		}
	})

	t.Run("rejects trailing JSON object", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"cup"}{"name":"two"}`))
		rec := httptest.NewRecorder()
		var dst payload
		if err := DecodeJSON(rec, req, &dst, 1024); err == nil {
			t.Fatal("expected trailing data error")
		}
	})
}
