package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

// Internal payment redemptions must not be separately invoiced, even if the order
// was refunded or did not finish. Only positive balance and subscription codes qualify.
const invoiceRedeemEligibility = `r.status = 'used' AND r.used_by IS NOT NULL AND r.used_at IS NOT NULL
	AND ((r.type = 'balance' AND r.value > 0) OR (r.type = 'subscription' AND r.validity_days > 0))
	AND NOT EXISTS (SELECT 1 FROM payment_orders p WHERE p.recharge_code <> '' AND p.recharge_code = r.code)`

const invoiceRedeemReserved = `EXISTS (SELECT 1 FROM invoice_application_redeems a WHERE a.redeem_code_id = r.id AND a.reserved)`

type InvoiceRedeem struct {
	ID              int64     `json:"id"`
	Type            string    `json:"type"`
	CodePreview     string    `json:"code_preview"`
	Value           float64   `json:"value"`
	ValidityDays    int       `json:"validity_days"`
	GroupName       string    `json:"group_name"`
	UsedAt          time.Time `json:"used_at"`
	PaidAmount      *string   `json:"paid_amount"`
	InvoiceReserved bool      `json:"invoice_reserved"`
}

func (s *InvoiceApplicationService) ListInvoiceRedeems(ctx context.Context, userID int64, limit, offset int) ([]InvoiceRedeem, int64, error) {
	if err := s.requireDatabase(); err != nil {
		return nil, 0, err
	}
	where := ` FROM redeem_codes r WHERE r.used_by = $1 AND ` + invoiceRedeemEligibility
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*)`+where, userID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count invoice redemption records: %w", err)
	}
	// Match the redemption history preview without returning the full code, even for short codes.
	query := `SELECT r.id, r.type, CASE WHEN char_length(r.code) > 8 THEN left(r.code, 8) || '...' ELSE '' END,
		r.value, r.validity_days, COALESCE(g.name, ''), r.used_at, p.paid_amount::text, ` + invoiceRedeemReserved + `
		FROM redeem_codes r
		LEFT JOIN groups g ON g.id = r.group_id AND g.deleted_at IS NULL
		LEFT JOIN invoice_redeem_payments p ON p.redeem_code_id = r.id
		WHERE r.used_by = $1 AND ` + invoiceRedeemEligibility + ` ORDER BY r.used_at DESC, r.id DESC LIMIT $2 OFFSET $3`
	rows, err := s.db.QueryContext(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list invoice redemption records: %w", err)
	}
	defer rows.Close()
	result := make([]InvoiceRedeem, 0)
	for rows.Next() {
		var item InvoiceRedeem
		if err := rows.Scan(&item.ID, &item.Type, &item.CodePreview, &item.Value, &item.ValidityDays, &item.GroupName,
			&item.UsedAt, &item.PaidAmount, &item.InvoiceReserved); err != nil {
			return nil, 0, fmt.Errorf("scan invoice redemption record: %w", err)
		}
		result = append(result, item)
	}
	return result, total, rows.Err()
}

type InvoiceRedeemPayment struct {
	PaidAmount      *string `json:"paid_amount"`
	InvoiceReserved bool    `json:"invoice_reserved"`
}

func (s *InvoiceApplicationService) GetInvoiceRedeemPayment(ctx context.Context, id int64) (InvoiceRedeemPayment, error) {
	if err := s.requireDatabase(); err != nil {
		return InvoiceRedeemPayment{}, err
	}
	var result InvoiceRedeemPayment
	query := `SELECT p.paid_amount::text, ` + invoiceRedeemReserved + ` FROM redeem_codes r
		LEFT JOIN invoice_redeem_payments p ON p.redeem_code_id = r.id WHERE r.id = $1 AND ` + invoiceRedeemEligibility
	err := s.db.QueryRowContext(ctx, query, id).Scan(&result.PaidAmount, &result.InvoiceReserved)
	if errors.Is(err, sql.ErrNoRows) {
		return result, invoiceRedeemIneligible()
	}
	return result, err
}

func (s *InvoiceApplicationService) SetInvoiceRedeemPayment(ctx context.Context, id int64, rawAmount string) error {
	if err := s.requireDatabase(); err != nil {
		return err
	}
	rawAmount = strings.TrimSpace(rawAmount)
	if rawAmount != "" {
		amount, err := parseInvoiceAmount(rawAmount)
		if err != nil || !amount.IsPositive() || amount.GreaterThan(decimal.RequireFromString("9999999999.99")) {
			return infraerrors.BadRequest("INVALID_INVOICE_REDEEM_AMOUNT", "enter the verified CNY payment amount with up to two decimal places")
		}
		rawAmount = amount.StringFixed(2)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Same lock order as invoice submission: lock the redemption before touching
	// its verified price or reserving it. Check reservation in a separate statement.
	var locked int64
	err = tx.QueryRowContext(ctx, `SELECT r.id FROM redeem_codes r WHERE r.id = $1 AND `+invoiceRedeemEligibility+` FOR UPDATE OF r`, id).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return invoiceRedeemIneligible()
	}
	if err != nil {
		return err
	}
	var reserved bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invoice_application_redeems WHERE redeem_code_id = $1 AND reserved)`, id).Scan(&reserved); err != nil {
		return err
	}
	if reserved {
		return invoiceRedeemReservedError()
	}
	if rawAmount == "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM invoice_redeem_payments WHERE redeem_code_id = $1`, id)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO invoice_redeem_payments (redeem_code_id, paid_amount) VALUES ($1, $2)
			ON CONFLICT (redeem_code_id) DO UPDATE SET paid_amount = EXCLUDED.paid_amount, updated_at = NOW()`, id, rawAmount)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func sumInvoiceRedeems(ctx context.Context, q invoiceQueryer, userID int64, ids []int64, lock bool) (decimal.Decimal, error) {
	if len(ids) == 0 {
		return decimal.Zero, nil
	}
	args := []any{userID}
	marks := make([]string, len(ids))
	for i, id := range ids {
		args = append(args, id)
		marks[i] = "$" + strconv.Itoa(i+2)
	}
	where := ` WHERE r.used_by = $1 AND r.id IN (` + strings.Join(marks, ",") + `) AND ` + invoiceRedeemEligibility
	if lock {
		// Take row locks before reading verified amounts in a fresh statement, so
		// a concurrent administrator price update cannot leave a stale snapshot.
		rows, err := q.QueryContext(ctx, `SELECT r.id FROM redeem_codes r`+where+` ORDER BY r.id FOR UPDATE OF r`, args...)
		if err != nil {
			return decimal.Zero, err
		}
		count := 0
		for rows.Next() {
			count++
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return decimal.Zero, err
		}
		if count != len(ids) {
			return decimal.Zero, invoiceRedeemIneligible()
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT p.paid_amount::text, `+invoiceRedeemReserved+` FROM redeem_codes r
		LEFT JOIN invoice_redeem_payments p ON p.redeem_code_id = r.id`+where, args...)
	if err != nil {
		return decimal.Zero, fmt.Errorf("load invoice redemption amounts: %w", err)
	}
	defer rows.Close()
	total, count := decimal.Zero, 0
	for rows.Next() {
		var paid sql.NullString
		var reserved bool
		if err := rows.Scan(&paid, &reserved); err != nil {
			return decimal.Zero, err
		}
		if reserved {
			return decimal.Zero, invoiceRedeemReservedError()
		}
		amount, err := parseInvoiceAmount(paid.String)
		if !paid.Valid || err != nil || !amount.IsPositive() {
			return decimal.Zero, infraerrors.BadRequest("INVOICE_REDEEM_UNVERIFIED", "the redemption payment amount has not been verified")
		}
		total = total.Add(amount)
		count++
	}
	if err := rows.Err(); err != nil {
		return decimal.Zero, err
	}
	if count != len(ids) {
		return decimal.Zero, invoiceRedeemIneligible()
	}
	return total, nil
}

func reserveInvoiceRedeems(ctx context.Context, tx *sql.Tx, applicationID int64, ids []int64) error {
	for _, id := range ids {
		result, err := tx.ExecContext(ctx, `INSERT INTO invoice_application_redeems (application_id, redeem_code_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, applicationID, id)
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return invoiceRedeemReservedError()
		}
	}
	return nil
}

func invoiceRedeemIneligible() error {
	return infraerrors.BadRequest("INVOICE_REDEEM_INELIGIBLE", "only eligible used card-store redemption records can be invoiced")
}

func invoiceRedeemReservedError() error {
	return infraerrors.Conflict("INVOICE_REDEEM_RESERVED", "a redemption already belongs to an invoice application")
}
