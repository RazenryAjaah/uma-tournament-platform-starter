# REST API Conventions & Contract

All business API endpoints are mounted under `/api/v1/...`. Operational probes (`/health`, `/ready`) remain at root.

## 1. Content Type & Headers

- Requests with bodies must send `Content-Type: application/json`.
- Responses return `Content-Type: application/json; charset=utf-8`.
- Every response includes `X-Request-ID` (propagated if valid inbound header, otherwise generated server-side).
- Retryable write endpoints (payment submission, result submission, scoring calculation) accept `Idempotency-Key` (max 128 printable ASCII chars).

## 2. Success Envelopes

### Single Resource
```json
{
  "data": {
    "id": "01942b8e-...",
    "name": "Autumn Champions Cup"
  },
  "meta": {
    "request_id": "5f0be1465b44ee6937a6e0245fb1f181"
  }
}
```

### Paginated Collection
Query parameters:
- `page` (default `1`, min `1`)
- `per_page` (default `20`, min `1`, max `100`)
- `sort` (allowlisted per endpoint, e.g., `created_at:desc`)
- Resource-specific filters (e.g., `status=open`)

```json
{
  "data": [],
  "pagination": {
    "page": 1,
    "per_page": 20,
    "total": 0,
    "total_pages": 0
  },
  "meta": {
    "request_id": "5f0be1465b44ee6937a6e0245fb1f181"
  }
}
```

## 3. Error Envelope

All `4xx` and `5xx` errors return a uniform JSON envelope without leaking internal SQL, stack traces, or credentials:

```json
{
  "error": {
    "code": "validation_error",
    "message": "request validation failed",
    "request_id": "5f0be1465b44ee6937a6e0245fb1f181",
    "details": [
      {
        "field": "email",
        "message": "must be a valid email address"
      }
    ]
  }
}
```

### Standard Error Codes

| HTTP Status | `error.code` | Meaning |
| --- | --- | --- |
| `400` | `bad_request` | Malformed JSON, invalid path/query param |
| `401` | `unauthorized` | Missing, expired, or invalid session/credentials |
| `403` | `forbidden` | Authenticated but lacks required scoped permission |
| `404` | `not_found` | Resource not found or not visible within actor scope |
| `409` | `conflict` | Unique constraint conflict, invalid state transition, or idempotency mismatch |
| `422` | `validation_error` | Domain or field validation failure (includes `details`) |
| `429` | `rate_limited` | Request rate limit exceeded |
| `500` | `internal_error` | Unexpected server failure (details logged server-side with `request_id`) |
| `503` | `service_unavailable` | Dependency unavailable (e.g. readiness probe failure) |

## 4. OpenAPI Documentation

As `/api/v1` endpoints are introduced starting in Phase 3, `docs/api/openapi.yaml` will be maintained alongside handler contracts so frontend types and future desktop/mobile clients stay synchronized.
