package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

func TestSumInvoiceBillsRequiresMoreThanOneHundred(t *testing.T) {
	for _, tc := range []struct {
		name    string
		amounts []string
		want    string
	}{
		{name: "single below minimum", amounts: []string{"99.99"}},
		{name: "single at minimum", amounts: []string{"100.00"}},
		{name: "combined at minimum", amounts: []string{"60.00", "40.00"}},
		{name: "single above minimum", amounts: []string{"100.01"}, want: "100.01"},
		{name: "combined above minimum", amounts: []string{"60.00", "40.01"}, want: "100.01"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			rows := sqlmock.NewRows([]string{"id", "status", "pay_amount", "refund_amount", "provider_snapshot"})
			ids := make([]int64, len(tc.amounts))
			for index, amount := range tc.amounts {
				ids[index] = int64(index + 1)
				rows.AddRow(ids[index], "COMPLETED", amount, "0.00", []byte(`{"currency":"CNY"}`))
			}
			mock.ExpectQuery("SELECT id, status, pay_amount::text").WillReturnRows(rows)
			amount, err := sumInvoiceSources(context.Background(), db, 7, InvoiceApplicationInput{PaymentOrderIDs: ids}, false)
			if tc.want == "" {
				if infraerrors.Reason(err) != "INVOICE_AMOUNT_TOO_LOW" {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if err != nil || amount.StringFixed(2) != tc.want {
				t.Fatalf("amount = %s, error = %v", amount, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAcceptedInvoiceSettlesFeeOnceAcrossRepeatedResponses(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := &InvoiceApplicationService{db: db}
	const remoteID = "abcdefab-1234-1234-1234-abcdefabcdef"
	data := json.RawMessage(`{"orderId":"abcdefab-1234-1234-1234-abcdefabcdef","chargedAmount":"6.00","availableBalance":"99.00"}`)
	for attempt := 0; attempt < 2; attempt++ {
		mock.ExpectBegin()
		rows := sqlmock.NewRows([]string{"balance_hold_amount"})
		if attempt == 0 {
			rows.AddRow("5.25")
		} else {
			rows.AddRow(nil)
		}
		mock.ExpectQuery("SELECT balance_hold_amount::text").WithArgs(int64(10), int64(7), remoteID).WillReturnRows(rows)
		if attempt == 0 {
			mock.ExpectQuery("UPDATE users SET balance").WithArgs(int64(7), "5.25", "6.00").
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
		}
		mock.ExpectExec("UPDATE invoice_applications").WithArgs(int64(10), remoteID, "processing", "6.00", string(sanitizeInvoiceData(data)), attempt == 0).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()
		if err := service.updateRemoteData(context.Background(), 7, 10, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRejectedInvoiceReleasesFeeAndOrdersOnce(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := &InvoiceApplicationService{db: db}
	apiErr := &invoice.APIError{StatusCode: 409, Code: "BALANCE_INSUFFICIENT", Message: "insufficient provider balance"}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT balance_hold_amount::text FROM invoice_applications").WithArgs(int64(10), int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"balance_hold_amount"}).AddRow("5.25"))
	mock.ExpectQuery("UPDATE users SET balance").WithArgs(int64(7), "5.25", "0.00").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectExec("UPDATE invoice_applications").WithArgs(int64(10), apiErr.Code, apiErr.Message).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE invoice_application_orders SET reserved = FALSE").WithArgs(int64(10)).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec("UPDATE invoice_application_redeems SET reserved = FALSE").WithArgs(int64(10)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if rejected, err := service.rejectApplication(context.Background(), 7, 10, apiErr); err != nil || !rejected {
		t.Fatalf("rejected = %v, error = %v", rejected, err)
	}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT balance_hold_amount::text FROM invoice_applications").WithArgs(int64(10), int64(7)).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	if rejected, err := service.rejectApplication(context.Background(), 7, 10, apiErr); err != nil || rejected {
		t.Fatalf("rejected = %v, error = %v", rejected, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestInvoiceHoldRejectsInsufficientBalance(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectBegin()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := holdInvoiceBalance(context.Background(), tx, 7, decimal.Zero); err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery("UPDATE users SET balance = balance -").WithArgs(int64(7), "5.25").WillReturnError(sql.ErrNoRows)
	if err := holdInvoiceBalance(context.Background(), tx, 7, decimal.RequireFromString("5.25")); infraerrors.Reason(err) != "INVOICE_USER_BALANCE_INSUFFICIENT" {
		t.Fatalf("unexpected balance error: %v", err)
	}
	mock.ExpectRollback()
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReservedInvoiceBillsAreQueriedBeyondRecentApplicationHistory(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := &InvoiceApplicationService{db: db}
	mock.ExpectQuery("SELECT orders.payment_order_id FROM invoice_application_orders").WithArgs(int64(7), int64(1), int64(2)).
		WillReturnRows(sqlmock.NewRows([]string{"payment_order_id"}).AddRow(1))
	reserved, err := service.ReservedOrderIDs(context.Background(), 7, []int64{1, 2})
	if err != nil || !reserved[1] || reserved[2] {
		t.Fatalf("reserved = %v, error = %v", reserved, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
