package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

type invoiceFeeQuote struct {
	data                      map[string]json.RawMessage
	fee                       decimal.Decimal
	providerBalanceSufficient bool
}

func previewInvoiceFee(ctx context.Context, client *invoice.Client, body []byte) (invoiceFeeQuote, error) {
	var quote invoiceFeeQuote
	data, err := callInvoiceJSON(ctx, client, "POST", "/openapi/v1/orders/preview", body)
	if err != nil {
		return quote, err
	}
	var fee struct {
		ChargedAmount     string `json:"chargedAmount"`
		PayableAmount     string `json:"payableAmount"`
		BalanceSufficient *bool  `json:"balanceSufficient"`
	}
	if err := json.Unmarshal(sanitizeInvoiceData(data), &quote.data); err != nil || quote.data == nil {
		return quote, invalidInvoiceFeeQuote()
	}
	if err := json.Unmarshal(data, &fee); err != nil || fee.BalanceSufficient == nil {
		return quote, invalidInvoiceFeeQuote()
	}
	if fee.ChargedAmount == "" {
		fee.ChargedAmount = fee.PayableAmount
	}
	quote.fee, err = parseInvoiceAmount(fee.ChargedAmount)
	if err != nil {
		return quote, invalidInvoiceFeeQuote()
	}
	quote.data["chargedAmount"] = json.RawMessage(fmt.Sprintf("%q", quote.fee.StringFixed(2)))
	quote.providerBalanceSufficient = *fee.BalanceSufficient
	return quote, nil
}

func invalidInvoiceFeeQuote() error {
	return infraerrors.ServiceUnavailable("INVOICE_API_UNAVAILABLE", "invoice service returned an invalid fee preview")
}

func holdInvoiceBalance(ctx context.Context, tx *sql.Tx, userID int64, fee decimal.Decimal) error {
	if fee.IsZero() {
		return nil
	}
	var id int64
	err := tx.QueryRowContext(ctx, `
		UPDATE users SET balance = balance - $2::numeric,
		       frozen_balance = frozen_balance + $2::numeric, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL AND balance >= $2::numeric
		RETURNING id`, userID, fee.StringFixed(2)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return infraerrors.Conflict("INVOICE_USER_BALANCE_INSUFFICIENT", "user balance is insufficient for the invoice service fee")
	}
	if err != nil {
		return fmt.Errorf("hold user balance for invoice: %w", err)
	}
	return nil
}

// The accepted upstream charge is final. Apply the difference from the hold
// at 1:1, including when a fee increase consumes the remaining balance.
func settleInvoiceBalance(ctx context.Context, tx *sql.Tx, userID int64, hold, fee string) error {
	if hold == "0.00" && fee == "0.00" {
		return nil
	}
	var id int64
	err := tx.QueryRowContext(ctx, `
		UPDATE users SET balance = balance + $2::numeric - $3::numeric,
		       frozen_balance = frozen_balance - $2::numeric, updated_at = NOW()
		WHERE id = $1 AND frozen_balance >= $2::numeric
		RETURNING id`, userID, hold, fee).Scan(&id)
	if err != nil {
		return fmt.Errorf("settle user balance for invoice: %w", err)
	}
	return nil
}

func (s *InvoiceApplicationService) invalidateBalanceCache(ctx context.Context, userID int64) {
	if s.redeem == nil {
		return
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	s.redeem.invalidateRedeemCaches(cacheCtx, userID, &RedeemCode{Type: RedeemTypeBalance})
}
