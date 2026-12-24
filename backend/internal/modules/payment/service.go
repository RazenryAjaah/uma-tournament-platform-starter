package payment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Service orchestrates Midtrans Snap checkout, webhook verification, server status sync, and idempotent refunds.
type Service struct {
	pool     *pgxpool.Pool
	midtrans *MidtransClient
	logger   *slog.Logger
}

func NewService(pool *pgxpool.Pool, midtrans *MidtransClient, logger *slog.Logger) *Service {
	return &Service{pool: pool, midtrans: midtrans, logger: logger}
}

func (s *Service) PublicConfig() map[string]any {
	return s.midtrans.PublicConfig()
}

type CheckoutResult struct {
	PaymentID       string    `json:"payment_id"`
	ProviderOrderID string    `json:"provider_order_id"`
	Amount          int64     `json:"amount"`
	Currency        string    `json:"currency"`
	SnapToken       string    `json:"snap_token"`
	SnapRedirectURL string    `json:"snap_redirect_url"`
	ClientKey       string    `json:"client_key"`
	SnapJSURL       string    `json:"snap_js_url"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// CreateMidtransCheckout transitions payment to creating_payment BEFORE calling Snap API,
// persists Snap token/order_id/attempt, and returns checkout coordinates for popup or redirect.
func (s *Service) CreateMidtransCheckout(
	ctx context.Context,
	actor identity.Principal,
	registrationID, requestID string,
	ip *netip.Addr,
) (CheckoutResult, error) {
	if !uuidPattern.MatchString(registrationID) {
		return CheckoutResult{}, ErrPaymentNotFound
	}
	if !s.midtrans.Enabled() {
		return CheckoutResult{}, ErrGatewayNotConfigured
	}

	// Step 1: Lock payment, validate ownership/state, reuse active token OR commit creating_payment BEFORE calling provider.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CheckoutResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var payID, orgID, tournID, userID, currency, status, existingToken, existingRedirect, tournTitle, entryName, userEmail string
	var existingOrderID *string
	var existingExpires *time.Time
	var amount int64

	err = tx.QueryRow(
		ctx,
		`SELECT p.id::text, p.organization_id::text, p.tournament_id::text, p.user_id::text,
		        p.amount, p.currency, p.status, p.provider_order_id, p.snap_token,
		        p.snap_redirect_url, p.expires_at, t.title, reg.entry_display_name, u.email
		   FROM payments p
		   JOIN registrations reg ON reg.id = p.registration_id
		   JOIN tournaments t ON t.id = p.tournament_id
		   JOIN users u ON u.id = p.user_id
		  WHERE p.registration_id = $1
		  FOR UPDATE OF p`,
		registrationID,
	).Scan(
		&payID, &orgID, &tournID, &userID, &amount, &currency, &status,
		&existingOrderID, &existingToken, &existingRedirect, &existingExpires,
		&tournTitle, &entryName, &userEmail,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return CheckoutResult{}, ErrPaymentNotFound
	}
	if err != nil {
		return CheckoutResult{}, err
	}
	if userID != actor.User.ID {
		return CheckoutResult{}, ErrForbidden
	}
	if status == "approved" || status == "refunded" {
		return CheckoutResult{}, fmt.Errorf("%w: payment is already %s", ErrInvalidState, status)
	}

	pubCfg := s.midtrans.PublicConfig()
	// Reuse existing valid Snap token if payment hasn't failed/expired yet.
	if existingOrderID != nil && existingToken != "" && existingExpires != nil && time.Until(*existingExpires) > 5*time.Minute && status != "rejected" {
		_ = tx.Commit(ctx)
		return CheckoutResult{
			PaymentID:       payID,
			ProviderOrderID: *existingOrderID,
			Amount:          amount,
			Currency:        currency,
			SnapToken:       existingToken,
			SnapRedirectURL: existingRedirect,
			ClientKey:       pubCfg["client_key"].(string),
			SnapJSURL:       pubCfg["snap_js_url"].(string),
			ExpiresAt:       *existingExpires,
		}, nil
	}

	// Generate fresh unique order_id for this attempt and commit creating_payment state first!
	shortID := strings.ReplaceAll(registrationID, "-", "")
	if len(shortID) > 10 {
		shortID = shortID[:10]
	}
	orderID := fmt.Sprintf("UMA-%s-%d", shortID, time.Now().UTC().Unix())
	expiresAt := time.Now().UTC().Add(2 * time.Hour)

	if _, err := tx.Exec(
		ctx,
		`UPDATE payments
		    SET provider = 'midtrans_snap',
		        provider_order_id = $2,
		        provider_status = 'creating_payment',
		        expires_at = $3,
		        updated_at = NOW()
		  WHERE id = $1`,
		payID, orderID, expiresAt,
	); err != nil {
		return CheckoutResult{}, err
	}
	if _, err := tx.Exec(
		ctx,
		`INSERT INTO payment_attempts (payment_id, provider, provider_order_id, amount, currency, status, expires_at)
		 VALUES ($1, 'midtrans_snap', $2, $3, $4, 'creating_payment', $5)`,
		payID, orderID, amount, currency, expiresAt,
	); err != nil {
		return CheckoutResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CheckoutResult{}, err
	}

	// Step 2: Call Midtrans Snap API server-side.
	snapRes, err := s.midtrans.CreateSnapTransaction(ctx, SnapCreateRequest{
		OrderID:       orderID,
		GrossAmount:   amount,
		ItemID:        "REG-" + shortID,
		ItemName:      tournTitle,
		CustomerName:  entryName,
		CustomerEmail: userEmail,
		ExpiryMinutes: 120,
		CustomField1:  tournID,
		CustomField2:  registrationID,
	})
	if err != nil {
		_, _ = s.pool.Exec(ctx, `UPDATE payments SET provider_status = 'create_failed', updated_at = NOW() WHERE id = $1`, payID)
		_, _ = s.pool.Exec(ctx, `UPDATE payment_attempts SET status = 'failed', updated_at = NOW() WHERE provider_order_id = $1`, orderID)
		return CheckoutResult{}, err
	}

	// Step 3: Persist Snap token & transition attempt to awaiting_payment.
	tx2, err := s.pool.Begin(ctx)
	if err != nil {
		return CheckoutResult{}, err
	}
	defer func() { _ = tx2.Rollback(ctx) }()

	if _, err := tx2.Exec(
		ctx,
		`UPDATE payments
		    SET provider_status = 'pending',
		        snap_token = $2,
		        snap_redirect_url = $3,
		        proof_reference = $4,
		        submitted_at = COALESCE(submitted_at, NOW()),
		        updated_at = NOW()
		  WHERE id = $1`,
		payID, snapRes.Token, snapRes.RedirectURL, "midtrans:"+orderID,
	); err != nil {
		return CheckoutResult{}, err
	}
	if _, err := tx2.Exec(
		ctx,
		`UPDATE payment_attempts
		    SET status = 'awaiting_payment', snap_token = $2, snap_redirect_url = $3, updated_at = NOW()
		  WHERE provider_order_id = $1`,
		orderID, snapRes.Token, snapRes.RedirectURL,
	); err != nil {
		return CheckoutResult{}, err
	}
	if err := audit.Append(ctx, tx2, audit.Entry{
		ActorUserID:    &actor.User.ID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournID,
		Action:         "payment.midtrans_checkout_created",
		ResourceType:   "payment",
		ResourceID:     payID,
		AfterState:     map[string]any{"provider_order_id": orderID, "amount": amount},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return CheckoutResult{}, err
	}
	if err := tx2.Commit(ctx); err != nil {
		return CheckoutResult{}, err
	}

	s.logger.Info("midtrans snap checkout created",
		"order_id", orderID,
		"payment_id", payID,
		"amount", amount,
		"request_id", requestID,
	)

	return CheckoutResult{
		PaymentID:       payID,
		ProviderOrderID: orderID,
		Amount:          amount,
		Currency:        currency,
		SnapToken:       snapRes.Token,
		SnapRedirectURL: snapRes.RedirectURL,
		ClientKey:       pubCfg["client_key"].(string),
		SnapJSURL:       pubCfg["snap_js_url"].(string),
		ExpiresAt:       expiresAt,
	}, nil
}

type MidtransRefundItem struct {
	RefundKey       string `json:"refund_key"`
	RefundAmount    string `json:"refund_amount"`
	BankConfirmedAt string `json:"bank_confirmed_at"`
}

type MidtransWebhookPayload struct {
	OrderID           string               `json:"order_id"`
	StatusCode        string               `json:"status_code"`
	GrossAmount       string               `json:"gross_amount"`
	SignatureKey      string               `json:"signature_key"`
	TransactionID     string               `json:"transaction_id"`
	TransactionStatus string               `json:"transaction_status"`
	FraudStatus       string               `json:"fraud_status"`
	PaymentType       string               `json:"payment_type"`
	Refunds           []MidtransRefundItem `json:"refunds"`
}

// HandleWebhook verifies signature_key (with Signature Secret Key!), deduplicates idempotently,
// and monotonically updates local payment + refund records.
func (s *Service) HandleWebhook(ctx context.Context, payload MidtransWebhookPayload, requestID string) error {
	if !s.midtrans.VerifySignatureKey(payload.OrderID, payload.StatusCode, payload.GrossAmount, payload.SignatureKey) {
		s.logger.Warn("midtrans webhook signature rejected", "order_id", payload.OrderID, "request_id", requestID)
		return ErrInvalidSignature
	}

	sigHash := sha256Hex(payload.SignatureKey)
	return s.applyProviderStatus(ctx, payload, sigHash, "webhook", requestID)
}

// SyncRegistrationPayment queries Midtrans Core API GET /v2/{order_id}/status server-side.
func (s *Service) SyncRegistrationPayment(
	ctx context.Context,
	actor identity.Principal,
	registrationID, requestID string,
) (map[string]any, error) {
	if !uuidPattern.MatchString(registrationID) {
		return nil, ErrPaymentNotFound
	}
	var payID, orgID, tournID, userID, status string
	var orderID *string
	err := s.pool.QueryRow(
		ctx,
		`SELECT id::text, organization_id::text, tournament_id::text, user_id::text, status, provider_order_id
		   FROM payments WHERE registration_id = $1`,
		registrationID,
	).Scan(&payID, &orgID, &tournID, &userID, &status, &orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPaymentNotFound
	}
	if err != nil {
		return nil, err
	}
	if userID != actor.User.ID && !actor.CanInTournament(orgID, tournID, identity.PermFinanceVerify) {
		return nil, ErrForbidden
	}
	if orderID == nil || *orderID == "" {
		return map[string]any{"status": status, "provider_status": "not_initiated"}, nil
	}

	st, found, err := s.midtrans.GetTransactionStatus(ctx, *orderID)
	if err != nil {
		return nil, err
	}
	if !found {
		return map[string]any{"status": status, "provider_status": "not_attempted_yet", "order_id": *orderID}, nil
	}

	if err := s.applyProviderStatus(ctx, MidtransWebhookPayload{
		OrderID:           st.OrderID,
		StatusCode:        st.StatusCode,
		GrossAmount:       st.GrossAmount,
		SignatureKey:      st.SignatureKey,
		TransactionID:     st.TransactionID,
		TransactionStatus: st.TransactionStatus,
		FraudStatus:       st.FraudStatus,
		PaymentType:       st.PaymentType,
	}, sha256Hex("sync:"+st.OrderID+":"+st.TransactionStatus), "status_sync", requestID); err != nil {
		return nil, err
	}

	var updatedStatus, updatedProvStatus string
	_ = s.pool.QueryRow(ctx, `SELECT status, provider_status FROM payments WHERE id = $1`, payID).Scan(&updatedStatus, &updatedProvStatus)
	return map[string]any{
		"status":          updatedStatus,
		"provider_status": updatedProvStatus,
		"payment_type":    st.PaymentType,
		"order_id":        *orderID,
	}, nil
}

// RefundPayment issues an idempotent refund (online via Midtrans Core API for refundable methods, or manual).
func (s *Service) RefundPayment(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, paymentID string,
	amount int64,
	reason, requestID string,
	ip *netip.Addr,
) (map[string]any, error) {
	if !uuidPattern.MatchString(orgID) || !uuidPattern.MatchString(tournamentID) || !uuidPattern.MatchString(paymentID) {
		return nil, ErrPaymentNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermFinanceVerify) {
		return nil, ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if len(reason) < 3 {
		reason = "Finance refund processed"
	}

	// Row-level lock prevents double refunds across concurrent tabs.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status, provider, payType, provTxID, userID string
	var orderID *string
	var grossAmount, refundedAmount int64
	err = tx.QueryRow(
		ctx,
		`SELECT status, provider, provider_order_id, provider_transaction_id, provider_payment_type,
		        amount, refunded_amount, user_id::text
		   FROM payments
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3
		  FOR UPDATE`,
		paymentID, orgID, tournamentID,
	).Scan(&status, &provider, &orderID, &provTxID, &payType, &grossAmount, &refundedAmount, &userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrPaymentNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "approved" && status != "refunded" {
		return nil, fmt.Errorf("%w: only approved/settled payments can be refunded (current: %s)", ErrInvalidState, status)
	}

	remaining := grossAmount - refundedAmount
	if amount <= 0 {
		amount = remaining
	}
	if amount <= 0 || amount > remaining {
		return nil, ErrRefundExceedsAmount
	}

	var attemptCount int
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM payment_refunds WHERE payment_id = $1`, paymentID).Scan(&attemptCount)
	safeID := strings.ReplaceAll(paymentID, "-", "")
	if len(safeID) > 12 {
		safeID = safeID[:12]
	}
	refundKey := fmt.Sprintf("ref_%s_%d", safeID, attemptCount+1)

	if provider == "midtrans_snap" && orderID != nil && *orderID != "" {
		if !IsOnlineRefundableMethod(payType) {
			return nil, fmt.Errorf("%w (%s)", ErrRefundNotSupported, payType)
		}
		// Persist refund attempt before calling Midtrans so retries stay deterministic.
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO payment_refunds (payment_id, refund_key, amount, reason, status, initiated_by)
			 VALUES ($1, $2, $3, $4, 'requested', $5)`,
			paymentID, refundKey, amount, reason, actor.User.ID,
		); err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}

		// ShopeePay & OVO support full refund only; GoPay static QRIS uses transaction_id when available.
		fullOnly := strings.EqualFold(payType, "shopeepay") || strings.EqualFold(payType, "ovo")
		targetRef := *orderID
		if strings.EqualFold(payType, "qris") && provTxID != "" {
			targetRef = provTxID
		}
		refRes, refErr := s.midtrans.RefundTransaction(ctx, targetRef, refundKey, amount, fullOnly, reason)
		if refErr != nil {
			_, _ = s.pool.Exec(ctx, `UPDATE payment_refunds SET status = 'failed', updated_at = NOW() WHERE refund_key = $1`, refundKey)
			return nil, refErr
		}

		tx2, err := s.pool.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx2.Rollback(ctx) }()
		_, _ = tx2.Exec(
			ctx,
			`UPDATE payment_refunds SET provider_reference = $2, updated_at = NOW() WHERE refund_key = $1`,
			refundKey, refRes.TransactionID,
		)
		_, _ = tx2.Exec(
			ctx,
			`UPDATE payments
			    SET refunded_amount = refunded_amount + $2,
			        status = 'refunded',
			        provider_status = $3,
			        verification_reason = $4,
			        verified_by = $5,
			        verified_at = NOW(),
			        updated_at = NOW()
			  WHERE id = $1`,
			paymentID, amount, refRes.TransactionStatus, reason, actor.User.ID,
		)
		_, _ = tx2.Exec(
			ctx,
			`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
			 VALUES ($1, $2, 'payment', 'Refund Initiated', $3, '/app')`,
			userID, tournamentID, fmt.Sprintf("Finance initiated a refund of IDR %d (%s).", amount, reason),
		)
		_ = audit.Append(ctx, tx2, audit.Entry{
			ActorUserID:    &actor.User.ID,
			ScopeType:      string(identity.ScopeTournament),
			OrganizationID: &orgID,
			TournamentID:   &tournamentID,
			Action:         "payment.midtrans_refund_requested",
			ResourceType:   "payment",
			ResourceID:     paymentID,
			Reason:         reason,
			AfterState:     map[string]any{"refund_key": refundKey, "amount": amount, "provider_status": refRes.TransactionStatus},
			RequestID:      requestID,
			IPAddress:      ip,
		})
		if err := tx2.Commit(ctx); err != nil {
			return nil, err
		}
		return map[string]any{
			"refund_key":      refundKey,
			"amount":          amount,
			"status":          "refunded",
			"provider_status": refRes.TransactionStatus,
		}, nil
	}

	// Manual payment refund (local ledger + audit + notification)
	if _, err := tx.Exec(
		ctx,
		`INSERT INTO payment_refunds (payment_id, refund_key, amount, reason, status, bank_confirmed_at, initiated_by)
		 VALUES ($1, $2, $3, $4, 'confirmed', NOW(), $5)`,
		paymentID, refundKey, amount, reason, actor.User.ID,
	); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(
		ctx,
		`UPDATE payments
		    SET refunded_amount = refunded_amount + $2,
		        status = 'refunded',
		        verification_reason = $3,
		        verified_by = $4,
		        verified_at = NOW(),
		        updated_at = NOW()
		  WHERE id = $1`,
		paymentID, amount, reason, actor.User.ID,
	); err != nil {
		return nil, err
	}
	_, _ = tx.Exec(
		ctx,
		`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
		 VALUES ($1, $2, 'payment', 'Manual Refund Recorded', $3, '/app')`,
		userID, tournamentID, fmt.Sprintf("Finance recorded a manual refund of IDR %d (%s).", amount, reason),
	)
	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actor.User.ID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "payment.manual_refund_recorded",
		ResourceType:   "payment",
		ResourceID:     paymentID,
		Reason:         reason,
		AfterState:     map[string]any{"refund_key": refundKey, "amount": amount},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return map[string]any{"refund_key": refundKey, "amount": amount, "status": "refunded", "provider": "manual"}, nil
}

func (s *Service) applyProviderStatus(
	ctx context.Context,
	payload MidtransWebhookPayload,
	sigHash, source, requestID string,
) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Idempotent deduplication ledger.
	tag, err := tx.Exec(
		ctx,
		`INSERT INTO payment_webhook_events (
			provider, provider_order_id, provider_transaction_id, transaction_status,
			fraud_status, payment_type, status_code, gross_amount, signature_hash
		) VALUES ('midtrans_snap', $1, $2, $3, $4, $5, $6, $7, $8)
		 ON CONFLICT (provider, provider_order_id, transaction_status, signature_hash) DO NOTHING`,
		payload.OrderID, payload.TransactionID, payload.TransactionStatus,
		payload.FraudStatus, payload.PaymentType, payload.StatusCode, payload.GrossAmount, sigHash,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 && source == "webhook" {
		// Duplicate notification safely acknowledged.
		return tx.Commit(ctx)
	}

	var payID, regID, orgID, tournID, userID, currentStatus string
	err = tx.QueryRow(
		ctx,
		`SELECT p.id::text, p.registration_id::text, p.organization_id::text, p.tournament_id::text, p.user_id::text, p.status
		   FROM payments p
		  WHERE p.provider_order_id = $1
		     OR EXISTS (SELECT 1 FROM payment_attempts pa WHERE pa.payment_id = p.id AND pa.provider_order_id = $1)
		  FOR UPDATE OF p`,
		payload.OrderID,
	).Scan(&payID, &regID, &orgID, &tournID, &userID, &currentStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		// Unknown order id: record event and return 200 safely so Midtrans doesn't storm retries.
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}

	nextLocal, attemptStatus, shouldUpdate := MapMidtransStatus(currentStatus, payload.TransactionStatus, payload.FraudStatus)
	if attemptStatus != "" {
		_, _ = tx.Exec(
			ctx,
			`UPDATE payment_attempts SET status = $2, updated_at = NOW() WHERE provider_order_id = $1`,
			payload.OrderID, attemptStatus,
		)
	}

	// Update refund confirmation timestamps when Midtrans sends bank_confirmed_at in refunds[].
	for _, ref := range payload.Refunds {
		if ref.RefundKey != "" && ref.BankConfirmedAt != "" {
			_, _ = tx.Exec(
				ctx,
				`UPDATE payment_refunds
				    SET status = 'confirmed', bank_confirmed_at = NOW(), updated_at = NOW()
				  WHERE payment_id = $1 AND refund_key = $2`,
				payID, ref.RefundKey,
			)
		}
	}

	if shouldUpdate {
		reason := fmt.Sprintf("Midtrans %s (%s via %s)", payload.TransactionStatus, payload.PaymentType, source)
		if _, err := tx.Exec(
			ctx,
			`UPDATE payments
			    SET status = $2,
			        provider_transaction_id = COALESCE(NULLIF($3, ''), provider_transaction_id),
			        provider_payment_type = COALESCE(NULLIF($4, ''), provider_payment_type),
			        provider_status = $5,
			        fraud_status = $6,
			        verification_reason = $7,
			        verified_at = CASE WHEN $2 IN ('approved', 'rejected', 'refunded') THEN NOW() ELSE verified_at END,
			        updated_at = NOW()
			  WHERE id = $1`,
			payID, nextLocal, payload.TransactionID, payload.PaymentType,
			payload.TransactionStatus, payload.FraudStatus, reason,
		); err != nil {
			return err
		}

		// Sync registration status without auto-confirming slot (Organizer still confirms OR can immediately confirm).
		if nextLocal == "approved" {
			_, _ = tx.Exec(ctx, `UPDATE registrations SET status = 'payment_submitted', updated_at = NOW() WHERE id = $1 AND status = 'awaiting_payment'`, regID)
			_, _ = tx.Exec(
				ctx,
				`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
				 VALUES ($1, $2, 'payment', 'Online Payment Settled (Midtrans)', 'Your Midtrans payment has been settled. Organizer will finalize your tournament slot.', '/app')`,
				userID, tournID,
			)
		} else if nextLocal == "rejected" {
			_, _ = tx.Exec(ctx, `UPDATE registrations SET status = 'awaiting_payment', updated_at = NOW() WHERE id = $1 AND status = 'payment_submitted'`, regID)
			_, _ = tx.Exec(
				ctx,
				`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
				 VALUES ($1, $2, 'payment', 'Payment Expired or Failed', $3, '/app')`,
				userID, tournID, fmt.Sprintf("Your Midtrans attempt (%s) did not complete. You can retry payment in My Portal.", payload.TransactionStatus),
			)
		}

		_ = audit.Append(ctx, tx, audit.Entry{
			ScopeType:      string(identity.ScopeTournament),
			OrganizationID: &orgID,
			TournamentID:   &tournID,
			Action:         "payment.midtrans_status_updated",
			ResourceType:   "payment",
			ResourceID:     payID,
			Reason:         reason,
			BeforeState:    map[string]any{"status": currentStatus},
			AfterState: map[string]any{
				"status":             nextLocal,
				"provider_order_id":  payload.OrderID,
				"transaction_status": payload.TransactionStatus,
				"payment_type":       payload.PaymentType,
			},
			RequestID: requestID,
		})
	}

	s.logger.Info("midtrans payment status processed",
		"order_id", payload.OrderID,
		"payment_type", payload.PaymentType,
		"transaction_status", payload.TransactionStatus,
		"fraud_status", payload.FraudStatus,
		"local_status", nextLocal,
		"source", source,
		"request_id", requestID,
	)
	return tx.Commit(ctx)
}

func sha256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}
