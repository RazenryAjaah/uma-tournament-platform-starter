package payment

import (
	"bytes"
	"context"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/platform/config"
)

var (
	ErrGatewayNotConfigured = errors.New("Midtrans payment gateway is not enabled; set MIDTRANS_ENABLED=true and merchant keys in .env")
	ErrInvalidSignature     = errors.New("invalid Midtrans notification signature_key")
	ErrPaymentNotFound      = errors.New("payment record not found")
	ErrForbidden            = errors.New("insufficient permissions for payment operation")
	ErrInvalidState         = errors.New("invalid payment state for this operation")
	ErrRefundNotSupported   = errors.New("payment method does not support online Midtrans refund; process manual refund instead")
	ErrRefundExceedsAmount  = errors.New("requested refund exceeds remaining refundable balance")
	ErrProviderUnavailable  = errors.New("Midtrans provider request failed")
)

// MidtransClient encapsulates server-side Midtrans Snap (app.*) and Core API (api.*) calls.
// Strictly separates Snap host family from Core API host family per Midtrans playbook.
type MidtransClient struct {
	cfg         config.MidtransConfig
	snapBaseURL string
	coreBaseURL string
	httpClient  *http.Client
}

// NewMidtransClient creates a MidtransClient wired to sandbox or production endpoints.
func NewMidtransClient(cfg config.MidtransConfig) *MidtransClient {
	snapBase := "https://app.sandbox.midtrans.com"
	coreBase := "https://api.sandbox.midtrans.com"
	if strings.EqualFold(cfg.Env, "production") {
		snapBase = "https://app.midtrans.com"
		coreBase = "https://api.midtrans.com"
	}
	return &MidtransClient{
		cfg:         cfg,
		snapBaseURL: snapBase,
		coreBaseURL: coreBase,
		httpClient:  &http.Client{Timeout: 15 * time.Second},
	}
}

// NewMidtransClientWithEndpoints creates a MidtransClient pointing to custom test server URLs.
func NewMidtransClientWithEndpoints(cfg config.MidtransConfig, snapBaseURL, coreBaseURL string) *MidtransClient {
	c := NewMidtransClient(cfg)
	if snapBaseURL != "" {
		c.snapBaseURL = strings.TrimRight(snapBaseURL, "/")
	}
	if coreBaseURL != "" {
		c.coreBaseURL = strings.TrimRight(coreBaseURL, "/")
	}
	return c
}

func (c *MidtransClient) Enabled() bool {
	return c.cfg.Enabled && c.cfg.ServerKey != "" && c.cfg.ClientKey != "" && c.cfg.SignatureSecretKey != ""
}

func (c *MidtransClient) PublicConfig() map[string]any {
	snapJS := "https://app.sandbox.midtrans.com/snap/snap.js"
	if strings.EqualFold(c.cfg.Env, "production") {
		snapJS = "https://app.midtrans.com/snap/snap.js"
	}
	return map[string]any{
		"midtrans_enabled": c.Enabled(),
		"midtrans_env":     c.cfg.Env,
		"snap_js_url":      snapJS,
		"client_key":       c.cfg.ClientKey,
	}
}

// ComputeSignatureKey computes SHA512(order_id + status_code + raw_gross_amount + signature_secret_key).
// Never reformat gross_amount before hashing!
func ComputeSignatureKey(orderID, statusCode, rawGrossAmount, signatureSecretKey string) string {
	sum := sha512.Sum512([]byte(orderID + statusCode + rawGrossAmount + signatureSecretKey))
	return hex.EncodeToString(sum[:])
}

// VerifySignatureKey verifies Midtrans webhook signature_key using MIDTRANS_SIGNATURE_SECRET_KEY
// (and optional previous rotation key) in constant time. Never uses server key.
func (c *MidtransClient) VerifySignatureKey(orderID, statusCode, rawGrossAmount, providedSignature string) bool {
	provided := strings.ToLower(strings.TrimSpace(providedSignature))
	if provided == "" || c.cfg.SignatureSecretKey == "" {
		return false
	}
	expected := ComputeSignatureKey(orderID, statusCode, rawGrossAmount, c.cfg.SignatureSecretKey)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) == 1 {
		return true
	}
	if c.cfg.SignatureSecretKeyPrevious != "" {
		prevExpected := ComputeSignatureKey(orderID, statusCode, rawGrossAmount, c.cfg.SignatureSecretKeyPrevious)
		if subtle.ConstantTimeCompare([]byte(prevExpected), []byte(provided)) == 1 {
			return true
		}
	}
	return false
}

// MapMidtransStatus maps Midtrans transaction_status + fraud_status to local payments.status
// and payment_attempts.status while enforcing monotonic transitions (never downgrading paid/refunded).
func MapMidtransStatus(currentLocalStatus, txStatus, fraudStatus string) (nextLocal string, attemptStatus string, shouldUpdate bool) {
	tx := strings.ToLower(strings.TrimSpace(txStatus))
	fraud := strings.ToLower(strings.TrimSpace(fraudStatus))

	// Determine target local state from Midtrans status.
	var targetLocal, targetAttempt string
	switch tx {
	case "settlement":
		targetLocal, targetAttempt = "approved", "paid"
	case "capture":
		if fraud == "" || fraud == "accept" {
			targetLocal, targetAttempt = "approved", "paid"
		} else if fraud == "challenge" {
			targetLocal, targetAttempt = "under_review", "awaiting_payment"
		} else {
			targetLocal, targetAttempt = "rejected", "failed"
		}
	case "pending":
		targetLocal, targetAttempt = "under_review", "awaiting_payment"
	case "deny", "failure":
		targetLocal, targetAttempt = "rejected", "failed"
	case "cancel":
		targetLocal, targetAttempt = "rejected", "cancelled"
	case "expire":
		targetLocal, targetAttempt = "rejected", "expired"
	case "refund", "partial_refund":
		targetLocal, targetAttempt = "refunded", "refunded"
	default:
		return currentLocalStatus, "", false
	}

	// Monotonic guard: once refunded, never move back.
	if currentLocalStatus == "refunded" {
		return currentLocalStatus, targetAttempt, false
	}
	// Once approved (paid), ONLY a valid refund transition may mutate local status!
	// Late pending/deny/cancel/expire notifications are safely ignored.
	if currentLocalStatus == "approved" && targetLocal != "refunded" {
		return currentLocalStatus, targetAttempt, false
	}
	return targetLocal, targetAttempt, true
}

// IsOnlineRefundableMethod returns true for Midtrans methods that support the /v2/{id}/refund API.
// Bank transfer (VA) and OTC (Alfamart/Indomaret) require manual merchant refund.
func IsOnlineRefundableMethod(paymentType string) bool {
	switch strings.ToLower(strings.TrimSpace(paymentType)) {
	case "credit_card", "gopay", "shopeepay", "dana", "ovo", "qris", "kredivo", "akulaku":
		return true
	default:
		return false
	}
}

type SnapCreateRequest struct {
	OrderID        string
	GrossAmount    int64
	ItemID         string
	ItemName       string
	CustomerName   string
	CustomerEmail  string
	ExpiryMinutes  int
	FinishCallback string
	CustomField1   string
	CustomField2   string
}

type SnapCreateResponse struct {
	Token       string `json:"token"`
	RedirectURL string `json:"redirect_url"`
}

// CreateSnapTransaction calls POST {snapBaseURL}/snap/v1/transactions with Basic Auth (serverKey + ":").
func (c *MidtransClient) CreateSnapTransaction(ctx context.Context, req SnapCreateRequest) (SnapCreateResponse, error) {
	if !c.Enabled() {
		return SnapCreateResponse{}, ErrGatewayNotConfigured
	}
	expMin := req.ExpiryMinutes
	if expMin < 15 {
		expMin = 120
	}
	wib := time.FixedZone("WIB", 7*3600)
	startTime := time.Now().In(wib).Format("2006-01-02 15:04:05 +0700")

	itemName := strings.TrimSpace(req.ItemName)
	if len(itemName) > 50 {
		itemName = itemName[:50]
	}
	if itemName == "" {
		itemName = "Tournament Registration"
	}

	payload := map[string]any{
		"transaction_details": map[string]any{
			"order_id":     req.OrderID,
			"gross_amount": req.GrossAmount, // integer IDR required by Snap API
		},
		"item_details": []map[string]any{
			{
				"id":       req.ItemID,
				"price":    req.GrossAmount,
				"quantity": 1,
				"name":     itemName,
			},
		},
		"customer_details": map[string]any{
			"first_name": req.CustomerName,
			"email":      req.CustomerEmail,
		},
		"credit_card": map[string]any{
			"secure": true,
		},
		"expiry": map[string]any{
			"start_time": startTime,
			"duration":   expMin,
			"unit":       "minutes",
		},
		"page_expiry": map[string]any{
			"duration": expMin,
			"unit":     "minutes",
		},
		"custom_field1": req.CustomField1,
		"custom_field2": req.CustomField2,
	}
	if req.FinishCallback != "" {
		payload["callbacks"] = map[string]string{"finish": req.FinishCallback}
	} else if c.cfg.FinishURL != "" {
		payload["callbacks"] = map[string]string{"finish": c.cfg.FinishURL}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return SnapCreateResponse{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.snapBaseURL+"/snap/v1/transactions", bytes.NewReader(bodyBytes))
	if err != nil {
		return SnapCreateResponse{}, err
	}
	c.setAuthHeaders(httpReq)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return SnapCreateResponse{}, fmt.Errorf("%w: %v", ErrProviderUnavailable, err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SnapCreateResponse{}, fmt.Errorf("%w: snap HTTP %d", ErrProviderUnavailable, resp.StatusCode)
	}

	var out SnapCreateResponse
	if err := json.Unmarshal(respBody, &out); err != nil || out.Token == "" {
		return SnapCreateResponse{}, fmt.Errorf("%w: invalid snap response", ErrProviderUnavailable)
	}
	return out, nil
}

type CoreStatusResponse struct {
	StatusCode        string `json:"status_code"`
	OrderID           string `json:"order_id"`
	TransactionID     string `json:"transaction_id"`
	TransactionStatus string `json:"transaction_status"`
	FraudStatus       string `json:"fraud_status"`
	PaymentType       string `json:"payment_type"`
	GrossAmount       string `json:"gross_amount"`
	SignatureKey      string `json:"signature_key"`
}

// GetTransactionStatus queries Core API GET {coreBaseURL}/v2/{order_id}/status.
// Returns (resp, found=false, nil) when Midtrans returns 404 (customer has not selected a method yet).
func (c *MidtransClient) GetTransactionStatus(ctx context.Context, orderID string) (CoreStatusResponse, bool, error) {
	if !c.Enabled() {
		return CoreStatusResponse{}, false, ErrGatewayNotConfigured
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.coreBaseURL+"/v2/"+orderID+"/status", nil)
	if err != nil {
		return CoreStatusResponse{}, false, err
	}
	c.setAuthHeaders(httpReq)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return CoreStatusResponse{}, false, fmt.Errorf("%w: %v", ErrProviderUnavailable, err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusNotFound {
		return CoreStatusResponse{}, false, nil
	}
	var out CoreStatusResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return CoreStatusResponse{}, false, fmt.Errorf("%w: decode status", ErrProviderUnavailable)
	}
	if out.StatusCode == "404" {
		return CoreStatusResponse{}, false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CoreStatusResponse{}, false, fmt.Errorf("%w: core status HTTP %d", ErrProviderUnavailable, resp.StatusCode)
	}
	return out, true, nil
}

type CoreRefundResponse struct {
	StatusCode        string `json:"status_code"`
	TransactionID     string `json:"transaction_id"`
	OrderID           string `json:"order_id"`
	TransactionStatus string `json:"transaction_status"`
	RefundAmount      string `json:"refund_amount"`
	RefundKey         string `json:"refund_key"`
}

// RefundTransaction calls Core API POST {coreBaseURL}/v2/{id}/refund with deterministic refund_key.
func (c *MidtransClient) RefundTransaction(ctx context.Context, orderOrTxID, refundKey string, amount int64, fullOnly bool, reason string) (CoreRefundResponse, error) {
	if !c.Enabled() {
		return CoreRefundResponse{}, ErrGatewayNotConfigured
	}
	payload := map[string]any{
		"refund_key": refundKey,
		"reason":     reason,
	}
	if !fullOnly && amount > 0 {
		payload["amount"] = amount
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return CoreRefundResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.coreBaseURL+"/v2/"+orderOrTxID+"/refund", bytes.NewReader(bodyBytes))
	if err != nil {
		return CoreRefundResponse{}, err
	}
	c.setAuthHeaders(httpReq)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return CoreRefundResponse{}, fmt.Errorf("%w: %v", ErrProviderUnavailable, err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var out CoreRefundResponse
	_ = json.Unmarshal(respBody, &out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || (out.StatusCode != "" && out.StatusCode != "200" && out.StatusCode != "201") {
		return CoreRefundResponse{}, fmt.Errorf("%w: midtrans refund rejected (HTTP %d, code %s)", ErrProviderUnavailable, resp.StatusCode, out.StatusCode)
	}
	return out, nil
}

func (c *MidtransClient) setAuthHeaders(req *http.Request) {
	creds := base64.StdEncoding.EncodeToString([]byte(c.cfg.ServerKey + ":"))
	req.Header.Set("Authorization", "Basic "+creds)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
}
