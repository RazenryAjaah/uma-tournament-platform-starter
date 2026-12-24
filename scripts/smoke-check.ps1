param(
  [string]$ApiBaseUrl = "http://localhost:8080",
  [string]$WebBaseUrl = "http://localhost:3000"
)

$ErrorActionPreference = "Stop"

function Assert-Condition {
  param(
    [bool]$Condition,
    [string]$Message
  )
  if (-not $Condition) {
    Write-Error "SMOKE CHECK FAILED: $Message"
    exit 1
  }
  Write-Host "[PASS] $Message"
}

Write-Host "Running OWI - Uma Tournament Platform smoke checks..."

# 1. API /health
$healthResp = Invoke-WebRequest -Uri "$ApiBaseUrl/health" -Method GET -UseBasicParsing
Assert-Condition ($healthResp.StatusCode -eq 200) "GET /health returned HTTP 200"
Assert-Condition (-not [string]::IsNullOrWhiteSpace($healthResp.Headers["X-Request-ID"])) "GET /health returned X-Request-ID header"
Assert-Condition ($healthResp.Headers["X-Content-Type-Options"] -eq "nosniff") "GET /health returned X-Content-Type-Options: nosniff"
$healthJson = $healthResp.Content | ConvertFrom-Json
Assert-Condition ($healthJson.status -eq "ok" -and $healthJson.service -eq "uma-tournament-api") "GET /health payload valid"

# 2. API /ready
$readyResp = Invoke-WebRequest -Uri "$ApiBaseUrl/ready" -Method GET -UseBasicParsing
Assert-Condition ($readyResp.StatusCode -eq 200) "GET /ready returned HTTP 200"
$readyJson = $readyResp.Content | ConvertFrom-Json
Assert-Condition ($readyJson.status -eq "ready") "GET /ready reports status=ready"
Assert-Condition ($readyJson.checks.postgres -eq "ok") "GET /ready reports postgres=ok"
Assert-Condition ($readyJson.checks.redis -eq "ok") "GET /ready reports redis=ok"

# 3. Web /api/health
$webHealthResp = Invoke-WebRequest -Uri "$WebBaseUrl/api/health" -Method GET -UseBasicParsing
Assert-Condition ($webHealthResp.StatusCode -eq 200) "GET /api/health returned HTTP 200"
$webHealthJson = $webHealthResp.Content | ConvertFrom-Json
Assert-Condition ($webHealthJson.status -eq "ok" -and $webHealthJson.service -eq "uma-tournament-web") "GET /api/health payload valid"

# 4. Web home page (live SSR discovery powered by Go backend)
$homeResp = Invoke-WebRequest -Uri "$WebBaseUrl/" -Method GET -UseBasicParsing
Assert-Condition ($homeResp.StatusCode -eq 200) "GET / returned HTTP 200"
Assert-Condition ($homeResp.Content -match "OWI Uma Musume") "GET / renders OWI Uma Musume tournament registration hero"
Assert-Condition ($homeResp.Content -match "Lihat Turnamen") "GET / renders tournament discovery call-to-action"

# 5. Auth (single-page login + register redirect), Player & Organization routes + API boundaries
foreach ($route in @("/auth/login", "/auth/register", "/app", "/organizations")) {
  $r = Invoke-WebRequest -Uri "$WebBaseUrl$route" -Method GET -UseBasicParsing
  Assert-Condition ($r.StatusCode -eq 200) "GET $route returned HTTP 200"
}

$healthz = Invoke-WebRequest -Uri "$ApiBaseUrl/healthz" -Method GET -UseBasicParsing
Assert-Condition ($healthz.StatusCode -eq 200) "GET /healthz returned HTTP 200"
$readyz = Invoke-WebRequest -Uri "$ApiBaseUrl/readyz" -Method GET -UseBasicParsing
Assert-Condition ($readyz.StatusCode -eq 200) "GET /readyz returned HTTP 200"

$sessionResp = Invoke-WebRequest -Uri "$ApiBaseUrl/api/v1/auth/session" -Method GET -UseBasicParsing
Assert-Condition ($sessionResp.StatusCode -eq 200) "GET /api/v1/auth/session returned HTTP 200 (no noisy 401)"
$publicTourns = Invoke-WebRequest -Uri "$ApiBaseUrl/api/v1/public/tournaments" -Method GET -UseBasicParsing
Assert-Condition ($publicTourns.StatusCode -eq 200) "GET /api/v1/public/tournaments returned HTTP 200"
$umapyoiResp = Invoke-WebRequest -Uri "$ApiBaseUrl/api/v1/public/umapyoi/characters" -Method GET -UseBasicParsing
Assert-Condition ($umapyoiResp.StatusCode -eq 200) "GET /api/v1/public/umapyoi/characters returned HTTP 200"
$umapyoiJson = $umapyoiResp.Content | ConvertFrom-Json
$umaTotal = $umapyoiJson.data.total
$umaSource = $umapyoiJson.data.source
Assert-Condition ($umaTotal -ge 16) "GET /api/v1/public/umapyoi/characters returned Umamusume catalog ($umaTotal chars from $umaSource)"

$meStatus = 0
try {
  Invoke-WebRequest -Uri "$ApiBaseUrl/api/v1/auth/me" -Method GET -UseBasicParsing | Out-Null
} catch {
  $meStatus = [int]$_.Exception.Response.StatusCode
}
Assert-Condition ($meStatus -eq 401) "GET /api/v1/auth/me rejects unauthenticated request with HTTP 401"

$payCfgResp = Invoke-WebRequest -Uri "$ApiBaseUrl/api/v1/public/payments/config" -Method GET -UseBasicParsing
Assert-Condition ($payCfgResp.StatusCode -eq 200) "GET /api/v1/public/payments/config returned HTTP 200"

$whStatus = 0
try {
  Invoke-WebRequest -Uri "$ApiBaseUrl/api/v1/webhooks/midtrans" -Method POST -ContentType "application/json" -Body '{"order_id":"FAKE-001","status_code":"200","gross_amount":"10000.00","signature_key":"forged","transaction_status":"settlement"}' -UseBasicParsing | Out-Null
} catch {
  $whStatus = [int]$_.Exception.Response.StatusCode
}
Assert-Condition ($whStatus -eq 401) "POST /api/v1/webhooks/midtrans rejects forged signature with HTTP 401"

$dcBotResp = Invoke-WebRequest -Uri "$ApiBaseUrl/api/v1/public/discord/status" -Method GET -UseBasicParsing
Assert-Condition ($dcBotResp.StatusCode -eq 200) "GET /api/v1/public/discord/status returned HTTP 200"

$dcOAuthResp = Invoke-WebRequest -Uri "$ApiBaseUrl/api/v1/auth/discord/config" -Method GET -UseBasicParsing
Assert-Condition ($dcOAuthResp.StatusCode -eq 200) "GET /api/v1/auth/discord/config returned HTTP 200"

Write-Host "All OWI MVP, RBAC, Midtrans gateway, Discord bot/OAuth, and infrastructure smoke checks passed."
