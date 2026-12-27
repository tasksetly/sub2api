package service

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestListInvoiceRedeemsIncludesMaskedCodeAndRedemptionDetails(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	usedAt := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM redeem_codes r WHERE r.used_by = \$1`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery(`SELECT r.id, r.type, CASE WHEN char_length\(r.code\) > 8 THEN left\(r.code, 8\) \|\| '\.\.\.' ELSE '' END,.*WHERE r.used_by = \$1.*ORDER BY r.used_at DESC, r.id DESC LIMIT \$2 OFFSET \$3`).
		WithArgs(int64(7), 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "type", "code_preview", "value", "validity_days", "group_name", "used_at", "paid_amount", "reserved"}).
			AddRow(42, "subscription", "CARD-001...", 0, 30, "Pro", usedAt, "120.00", true).
			AddRow(41, "balance", "", 30.5, 0, "", usedAt, nil, false))
	s := &InvoiceApplicationService{db: db}
	items, total, err := s.ListInvoiceRedeems(context.Background(), 7, 20, 0)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	paid := "120.00"
	require.Equal(t, []InvoiceRedeem{
		{ID: 42, Type: "subscription", CodePreview: "CARD-001...", ValidityDays: 30, GroupName: "Pro", UsedAt: usedAt, PaidAmount: &paid, InvoiceReserved: true},
		{ID: 41, Type: "balance", Value: 30.5, UsedAt: usedAt},
	}, items)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestInvoiceSourcesUseVerifiedPaymentAndCombineDistinctSourceTypes(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, order, paid, want, reason string
	}{
		{name: "redemption only", paid: "100.01", want: "100.01"},
		{name: "mixed sources with identical IDs", order: "60.00", paid: "40.01", want: "100.01"},
		{name: "mixed sources at threshold", order: "60.00", paid: "40.00", reason: "INVOICE_AMOUNT_TOO_LOW"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			input := InvoiceApplicationInput{RedeemCodeIDs: []int64{42}}
			if tc.order != "" {
				input.PaymentOrderIDs = []int64{42}
				rows := sqlmock.NewRows([]string{"id", "status", "pay_amount", "refund_amount", "provider_snapshot"}).
					AddRow(42, OrderStatusCompleted, tc.order, "0.00", []byte(`{"currency":"CNY"}`))
				mock.ExpectQuery("SELECT id, status, pay_amount::text").WithArgs(int64(7), int64(42)).WillReturnRows(rows)
			}
			mock.ExpectQuery(`SELECT p.paid_amount::text.*WHERE r.used_by = \$1`).WithArgs(int64(7), int64(42)).
				WillReturnRows(sqlmock.NewRows([]string{"paid_amount", "reserved"}).AddRow(tc.paid, false))
			amount, err := sumInvoiceSources(ctx, db, 7, input, false)
			if tc.reason != "" {
				require.Equal(t, tc.reason, infraerrors.Reason(err))
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.want, amount.StringFixed(2))
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestInvoiceRedeemsRejectUnverifiedReservedAndIneligibleRecords(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		row          []any
	}{
		{name: "missing owned eligible record", reason: "INVOICE_REDEEM_INELIGIBLE"},
		{name: "unverified", reason: "INVOICE_REDEEM_UNVERIFIED", row: []any{nil, false}},
		{name: "reserved", reason: "INVOICE_REDEEM_RESERVED", row: []any{"120.00", true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			rows := sqlmock.NewRows([]string{"paid_amount", "reserved"})
			if tc.row != nil {
				rows.AddRow(tc.row[0], tc.row[1])
			}
			mock.ExpectQuery(`SELECT p.paid_amount::text.*WHERE r.used_by = \$1.*NOT EXISTS .*payment_orders`).
				WithArgs(int64(7), int64(42)).WillReturnRows(rows)
			_, err = sumInvoiceRedeems(context.Background(), db, 7, []int64{42}, false)
			require.Equal(t, tc.reason, infraerrors.Reason(err))
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestSetInvoiceRedeemPaymentStoresExactCNYAmount(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	s := &InvoiceApplicationService{db: db}
	require.Equal(t, "INVALID_INVOICE_REDEEM_AMOUNT", infraerrors.Reason(s.SetInvoiceRedeemPayment(context.Background(), 42, "109.991")))
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT r.id .*NOT EXISTS .*payment_orders.*FOR UPDATE OF r`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))
	mock.ExpectQuery(`SELECT EXISTS .*invoice_application_redeems`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"reserved"}).AddRow(false))
	mock.ExpectExec(`INSERT INTO invoice_redeem_payments`).WithArgs(int64(42), "109.90").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	require.NoError(t, s.SetInvoiceRedeemPayment(context.Background(), 42, "109.9"))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestVerifiedRedemptionAmountCannotChangeWhileReserved(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	s := &InvoiceApplicationService{db: db}
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT r.id .*FOR UPDATE OF r`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))
	mock.ExpectQuery(`SELECT EXISTS .*invoice_application_redeems`).WithArgs(int64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"reserved"}).AddRow(true))
	mock.ExpectRollback()
	err = s.SetInvoiceRedeemPayment(context.Background(), 42, "110.00")
	require.Equal(t, "INVOICE_REDEEM_RESERVED", infraerrors.Reason(err))
	require.NoError(t, mock.ExpectationsWereMet())
}
