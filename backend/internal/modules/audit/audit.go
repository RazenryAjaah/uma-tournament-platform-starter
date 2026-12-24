package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX abstracts *pgxpool.Pool and pgx.Tx so audit records commit inside the caller's transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Entry captures a single append-only audit event. Never place secrets, passwords,
// or session tokens inside BeforeState or AfterState.
type Entry struct {
	ActorUserID    *string
	ScopeType      string
	OrganizationID *string
	TournamentID   *string
	Action         string
	ResourceType   string
	ResourceID     string
	Reason         string
	BeforeState    any
	AfterState     any
	RequestID      string
	IPAddress      *netip.Addr
}

// Record represents a persisted row in audit_logs.
type Record struct {
	ID             string          `json:"id"`
	ActorUserID    *string         `json:"actor_user_id,omitempty"`
	ScopeType      string          `json:"scope_type"`
	OrganizationID *string         `json:"organization_id,omitempty"`
	TournamentID   *string         `json:"tournament_id,omitempty"`
	Action         string          `json:"action"`
	ResourceType   string          `json:"resource_type"`
	ResourceID     string          `json:"resource_id"`
	Reason         string          `json:"reason,omitempty"`
	BeforeState    json.RawMessage `json:"before_state,omitempty"`
	AfterState     json.RawMessage `json:"after_state,omitempty"`
	RequestID      string          `json:"request_id,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}

// Append inserts an immutable audit record using db (pool or active transaction).
func Append(ctx context.Context, db DBTX, entry Entry) error {
	var beforeJSON, afterJSON []byte
	var err error

	if entry.BeforeState != nil {
		beforeJSON, err = json.Marshal(entry.BeforeState)
		if err != nil {
			return fmt.Errorf("marshal audit before_state: %w", err)
		}
	}
	if entry.AfterState != nil {
		afterJSON, err = json.Marshal(entry.AfterState)
		if err != nil {
			return fmt.Errorf("marshal audit after_state: %w", err)
		}
	}

	const q = `
INSERT INTO audit_logs (
	actor_user_id,
	scope_type,
	organization_id,
	tournament_id,
	action,
	resource_type,
	resource_id,
	reason,
	before_state,
	after_state,
	request_id,
	ip_address
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`

	_, err = db.Exec(
		ctx,
		q,
		entry.ActorUserID,
		entry.ScopeType,
		entry.OrganizationID,
		entry.TournamentID,
		entry.Action,
		entry.ResourceType,
		entry.ResourceID,
		entry.Reason,
		beforeJSON,
		afterJSON,
		entry.RequestID,
		entry.IPAddress,
	)
	if err != nil {
		return fmt.Errorf("insert audit log (%s): %w", entry.Action, err)
	}
	return nil
}

// ListByOrganization returns paginated audit logs scoped strictly to organizationID.
func ListByOrganization(ctx context.Context, db DBTX, organizationID string, limit, offset int) ([]Record, int64, error) {
	var total int64
	if err := db.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM audit_logs WHERE organization_id = $1`,
		organizationID,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count organization audit logs: %w", err)
	}

	rows, err := db.Query(
		ctx,
		`SELECT id::text, actor_user_id::text, scope_type, organization_id::text, tournament_id::text,
		        action, resource_type, resource_id, reason, before_state, after_state, request_id, created_at
		   FROM audit_logs
		  WHERE organization_id = $1
		  ORDER BY created_at DESC
		  LIMIT $2 OFFSET $3`,
		organizationID,
		limit,
		offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query organization audit logs: %w", err)
	}
	defer rows.Close()

	records := make([]Record, 0, limit)
	for rows.Next() {
		var rec Record
		if err := rows.Scan(
			&rec.ID,
			&rec.ActorUserID,
			&rec.ScopeType,
			&rec.OrganizationID,
			&rec.TournamentID,
			&rec.Action,
			&rec.ResourceType,
			&rec.ResourceID,
			&rec.Reason,
			&rec.BeforeState,
			&rec.AfterState,
			&rec.RequestID,
			&rec.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan audit log row: %w", err)
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate audit logs: %w", err)
	}

	return records, total, nil
}
