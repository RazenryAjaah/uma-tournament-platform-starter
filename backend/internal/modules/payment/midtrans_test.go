package payment

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/razenry/uma-tournament-platform/internal/platform/config"
)

func TestVerifySignatureKeyUsesSignatureSecretAndSupportsRotation(t *testing.T) {
	cfg := config.MidtransConfig{
		Enabled:                    true,
		Env:                        "sandbox",
		ServerKey:                  "SB-Mid-server-NEVER-USE-FOR-SIG",
		ClientKey:                  "SB-Mid-client-TEST",
		SignatureSecretKey:         "sig-secret-new-2026",
		SignatureSecretKeyPrevious: "sig-secret-old-2026",
	}
	client := NewMidtransClient(cfg)

	orderID := "UMA-abc12345-1700000000"
	statusCode := "200"
	rawAmount := "50000.00" // raw Midtrans decimal string

	validNew := ComputeSignatureKey(orderID, statusCode, rawAmount, cfg.SignatureSecretKey)
	if !client.VerifySignatureKey(orderID, statusCode, rawAmount, validNew) {
		t.Fatal("expected valid signature with current Signature Secret Key to pass")
	}

	validPrev := ComputeSignatureKey(orderID, statusCode, rawAmount, cfg.SignatureSecretKeyPrevious)
	if !client.VerifySignatureKey(orderID, statusCode, rawAmount, validPrev) {
		t.Fatal("expected valid signature with previous rotation key to pass")
	}

	// Hashing with server key MUST fail!
	wrongServerKeySig := ComputeSignatureKey(orderID, statusCode, rawAmount, cfg.ServerKey)
	if client.VerifySignatureKey(orderID, statusCode, rawAmount, wrongServerKeySig) {
		t.Fatal("signature computed with server key MUST be rejected")
	}

	// Reformatting gross_amount from "50000.00" to "50000" MUST fail!
	if client.VerifySignatureKey(orderID, statusCode, "50000", validNew) {
		t.Fatal("reformatted gross_amount must not match raw signature")
	}
}

func TestMapMidtransStatusIsMonotonic(t *testing.T) {
	// Settlement -> approved
	next, attempt, ok := MapMidtransStatus("unpaid", "settlement", "accept")
	if !ok || next != "approved" || attempt != "paid" {
		t.Fatalf("expected approved/paid, got %s/%s/%v", next, attempt, ok)
	}

	// Late pending / expire / cancel MUST NOT downgrade an already approved payment!
	for _, late := range []string{"pending", "cancel", "expire", "deny"} {
		next, _, ok = MapMidtransStatus("approved", late, "")
		if ok || next != "approved" {
			t.Fatalf("late %s must NOT downgrade approved payment (got %s, ok=%v)", late, next, ok)
		}
	}

	// Approved -> refund IS allowed
	next, attempt, ok = MapMidtransStatus("approved", "refund", "")
	if !ok || next != "refunded" || attempt != "refunded" {
		t.Fatalf("expected approved -> refunded, got %s/%s/%v", next, attempt, ok)
	}

	// Capture + challenge stays under_review
	next, _, ok = MapMidtransStatus("unpaid", "capture", "challenge")
	if !ok || next != "under_review" {
		t.Fatalf("expected capture+challenge -> under_review, got %s", next)
	}
}

func TestCreateSnapTransactionAndStatus404Recovery(t *testing.T) {
	snapSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/snap/v1/transactions" {
			t.Fatalf("unexpected snap path: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") == "" {
			t.Fatal("missing Basic auth header")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"snap-tok-123","redirect_url":"https://app.sandbox.midtrans.com/snap/v4/redirection/snap-tok-123"}`))
	}))
	defer snapSrv.Close()

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"status_code":"404","status_message":"Transaction doesn't exist."}`))
	}))
	defer coreSrv.Close()

	client := NewMidtransClientWithEndpoints(config.MidtransConfig{
		Enabled:            true,
		Env:                "sandbox",
		ServerKey:          "SB-Mid-server-test",
		ClientKey:          "SB-Mid-client-test",
		SignatureSecretKey: "sig-test",
	}, snapSrv.URL, coreSrv.URL)

	res, err := client.CreateSnapTransaction(context.Background(), SnapCreateRequest{
		OrderID:       "UMA-001",
		GrossAmount:   50000,
		ItemID:        "REG-001",
		ItemName:      "Autumn Cup Registration",
		CustomerName:  "Special Week",
		CustomerEmail: "spe@example.test",
	})
	if err != nil || res.Token != "snap-tok-123" {
		t.Fatalf("unexpected snap create result: %+v, err=%v", res, err)
	}

	// 404 before customer picks a method must return found=false, err=nil!
	_, found, err := client.GetTransactionStatus(context.Background(), "UMA-001")
	if err != nil || found {
		t.Fatalf("expected found=false, err=nil on 404, got found=%v, err=%v", found, err)
	}
}
