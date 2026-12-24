#!/usr/bin/env bash
set -euo pipefail

# Production / Staging smoke check for OWI — Uma Tournament Platform.
# Usage:
#   ./scripts/smoke-check.sh https://api.owi.yourdomain.com https://owi.yourdomain.com

API_BASE_URL="${1:-http://localhost:8080}"
WEB_BASE_URL="${2:-http://localhost:3000}"

API_BASE_URL="${API_BASE_URL%/}"
WEB_BASE_URL="${WEB_BASE_URL%/}"

pass() { printf '[PASS] %s\n' "$1"; }
fail() { printf '[FAIL] %s\n' "$1" >&2; exit 1; }

check_status() {
  local expected="$1"
  local method="$2"
  local url="$3"
  local label="$4"
  local extra_args=("${@:5}")
  local code
  code="$(curl -sS -o /tmp/owi_smoke_body.txt -w '%{http_code}' -X "$method" "${extra_args[@]}" "$url")"
  if [[ "$code" != "$expected" ]]; then
    fail "$label (expected HTTP $expected, got HTTP $code)"
  fi
  pass "$label (HTTP $code)"
}

echo "Running OWI smoke checks against:"
echo "  API: $API_BASE_URL"
echo "  WEB: $WEB_BASE_URL"

check_status 200 GET "$API_BASE_URL/health" "API /health"
check_status 200 GET "$API_BASE_URL/healthz" "API /healthz"
check_status 200 GET "$API_BASE_URL/ready" "API /ready (PostgreSQL + Redis)"
grep -q '"status":"ready"' /tmp/owi_smoke_body.txt || fail "API /ready did not report status=ready"
check_status 200 GET "$API_BASE_URL/readyz" "API /readyz"

check_status 200 GET "$WEB_BASE_URL/api/health" "Web /api/health"
check_status 200 GET "$WEB_BASE_URL/" "Web / (SSR discovery)"
check_status 200 GET "$WEB_BASE_URL/auth/login" "Web /auth/login"
check_status 200 GET "$WEB_BASE_URL/app" "Web /app"
check_status 200 GET "$WEB_BASE_URL/organizations" "Web /organizations"

check_status 200 GET "$API_BASE_URL/api/v1/auth/session" "API /api/v1/auth/session"
check_status 401 GET "$API_BASE_URL/api/v1/auth/me" "API /api/v1/auth/me rejects unauthenticated"
check_status 200 GET "$API_BASE_URL/api/v1/public/tournaments" "API /api/v1/public/tournaments"
check_status 200 GET "$API_BASE_URL/api/v1/public/payments/config" "API /api/v1/public/payments/config"
check_status 200 GET "$API_BASE_URL/api/v1/public/discord/status" "API /api/v1/public/discord/status"
check_status 200 GET "$API_BASE_URL/api/v1/auth/discord/config" "API /api/v1/auth/discord/config"
check_status 401 POST "$API_BASE_URL/api/v1/webhooks/midtrans" "API Midtrans webhook rejects forged signature" \
  -H "Content-Type: application/json" \
  -d '{"order_id":"FAKE-001","status_code":"200","gross_amount":"10000.00","signature_key":"forged","transaction_status":"settlement"}'

rm -f /tmp/owi_smoke_body.txt
echo "All OWI production smoke checks passed."
