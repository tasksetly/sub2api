package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

func (s *InvoiceApplicationService) HandleWebhook(ctx context.Context, rawBody []byte, headers http.Header) error {
	if err := s.requireDatabase(); err != nil {
		return err
	}
	settings, err := s.loadInvoiceSettings(ctx)
	if err != nil {
		return err
	}
	if settings.webhookSecret == "" {
		return infraerrors.ServiceUnavailable("INVOICE_WEBHOOK_NOT_CONFIGURED", "invoice callback secret is not configured")
	}
	event, err := invoice.VerifyCallback(rawBody, headers, settings.webhookSecret)
	if err != nil {
		return infraerrors.Unauthorized("INVOICE_WEBHOOK_INVALID", "invalid invoice callback")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin invoice callback: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Serialize callbacks with submissions and balance settlement for this application.
	var applicationID int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM invoice_applications
		WHERE client_order_no = $1 AND status <> 'rejected'
		  AND (remote_order_id IS NULL OR remote_order_id = $2)
		FOR UPDATE`, event.Data.ClientOrderNo, event.Data.OrderID).Scan(&applicationID)
	if errors.Is(err, sql.ErrNoRows) {
		return infraerrors.NotFound("INVOICE_NOT_FOUND", "invoice callback order not found")
	}
	if err != nil {
		return fmt.Errorf("lock invoice callback application: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO invoice_webhook_events(event_id, application_id, occurred_at, payload)
		VALUES ($1, $2, $3, $4::jsonb)
		ON CONFLICT (event_id) DO NOTHING`, event.EventID, applicationID, event.CreatedAt, string(rawBody))
	if err != nil {
		return fmt.Errorf("persist invoice callback: %w", err)
	}
	inserted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read persisted invoice callback result: %w", err)
	}
	if inserted == 0 {
		return tx.Commit()
	}
	data, err := json.Marshal(event.Data)
	if err != nil {
		return fmt.Errorf("encode issued invoice details: %w", err)
	}
	// Settle fees from the original order snapshot when the application is refreshed.
	// Downloads refresh the order to obtain the current PDF version.
	if _, err := tx.ExecContext(ctx, `
		UPDATE invoice_applications SET remote_order_id = $2, status = 'issued',
		    remote_data = COALESCE(remote_data, '{}'::jsonb) || $3::jsonb || '{"status":"issued","partialIssued":false}'::jsonb,
		    error_code = '', error_message = '', updated_at = NOW()
		WHERE id = $1 AND NOT EXISTS (
		    SELECT 1 FROM invoice_webhook_events WHERE application_id = $1 AND occurred_at > $4
		)`, applicationID, event.Data.OrderID, string(data), event.CreatedAt); err != nil {
		return fmt.Errorf("apply invoice callback: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit invoice callback: %w", err)
	}
	return nil
}
