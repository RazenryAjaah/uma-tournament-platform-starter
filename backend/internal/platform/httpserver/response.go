package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

const (
	defaultPage    = 1
	defaultPerPage = 20
	maxPerPage     = 100
)

// Meta attaches response-level metadata such as request correlation IDs.
type Meta struct {
	RequestID string `json:"request_id,omitempty"`
}

// Pagination describes page-based collection pagination metadata.
type Pagination struct {
	Page       int   `json:"page"`
	PerPage    int   `json:"per_page"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

// PaginationParams holds validated query pagination parameters.
type PaginationParams struct {
	Page    int
	PerPage int
	Offset  int
}

// FieldError describes a single validation failure for a request field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type dataEnvelope struct {
	Data any  `json:"data"`
	Meta Meta `json:"meta"`
}

type listEnvelope struct {
	Data       any        `json:"data"`
	Pagination Pagination `json:"pagination"`
	Meta       Meta       `json:"meta"`
}

type validationErrorEnvelope struct {
	Error validationErrorBody `json:"error"`
}

type validationErrorBody struct {
	Code      string       `json:"code"`
	Message   string       `json:"message"`
	RequestID string       `json:"request_id,omitempty"`
	Details   []FieldError `json:"details,omitempty"`
}

// WriteData writes a standard single-resource JSON envelope.
func WriteData(w http.ResponseWriter, r *http.Request, status int, data any) {
	WriteJSON(w, status, dataEnvelope{
		Data: data,
		Meta: Meta{RequestID: RequestIDFromContext(r.Context())},
	})
}

// WriteList writes a standard paginated collection JSON envelope.
func WriteList(w http.ResponseWriter, r *http.Request, status int, data any, params PaginationParams, total int64) {
	totalPages := 0
	if total > 0 && params.PerPage > 0 {
		totalPages = int((total + int64(params.PerPage) - 1) / int64(params.PerPage))
	}

	WriteJSON(w, status, listEnvelope{
		Data: data,
		Pagination: Pagination{
			Page:       params.Page,
			PerPage:    params.PerPage,
			Total:      total,
			TotalPages: totalPages,
		},
		Meta: Meta{RequestID: RequestIDFromContext(r.Context())},
	})
}

// WriteValidationError writes a 422 validation error envelope with field-level details.
func WriteValidationError(w http.ResponseWriter, r *http.Request, details []FieldError) {
	WriteJSON(w, http.StatusUnprocessableEntity, validationErrorEnvelope{
		Error: validationErrorBody{
			Code:      "validation_error",
			Message:   "request validation failed",
			RequestID: RequestIDFromContext(r.Context()),
			Details:   details,
		},
	})
}

// ParsePagination parses and bounds `page` and `per_page` query parameters.
func ParsePagination(r *http.Request) (PaginationParams, error) {
	q := r.URL.Query()
	page := defaultPage
	perPage := defaultPerPage

	if raw := q.Get("page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			return PaginationParams{}, errors.New("page must be an integer >= 1")
		}
		page = parsed
	}

	if raw := q.Get("per_page"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxPerPage {
			return PaginationParams{}, fmt.Errorf("per_page must be an integer between 1 and %d", maxPerPage)
		}
		perPage = parsed
	}

	return PaginationParams{
		Page:    page,
		PerPage: perPage,
		Offset:  (page - 1) * perPage,
	}, nil
}

// DecodeJSON decodes a bounded JSON request body strictly (disallowing unknown fields and trailing data).
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = 1 << 20 // 1 MiB default limit
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode json body: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}
