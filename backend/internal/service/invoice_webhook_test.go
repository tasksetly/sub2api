package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
)

func TestInvoiceWebhookPersistsOnceAndRollsBackOnUpdateFailure(t *testing.T) {
	for _, tc := range []struct {
		name        string
		inserted    int64
		updateError bool
	}{
		{name: "first delivery", inserted: 1},
		{name: "duplicate delivery"},
		{name: "failed update", inserted: 1, updateError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			service := NewInvoiceApplicationService(db, config.InvoiceAPIConfig{WebhookSecret: "obsolete-secret"}, nil, &invoiceSettingRepoStub{values: map[string]string{settingInvoiceWebhookSecret: "callback-secret"}})
			const eventID = "12345678-1234-1234-1234-123456789abc"
			const orderID = "abcdefab-1234-1234-1234-abcdefabcdef"
			body := []byte(fmt.Sprintf(`{"eventId":%q,"type":"invoice.issued","createdAt":"2026-12-26T08:00:00Z","data":{"orderId":%q,"clientOrderNo":"persisted-order","pdfVersion":"version-1","pdfCount":2}}`, eventID, orderID))
			timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
			digest := sha256.Sum256(body)
			mac := hmac.New(sha256.New, []byte("callback-secret"))
			_, _ = mac.Write([]byte(strings.Join([]string{"v1", timestamp, eventID, hex.EncodeToString(digest[:])}, "\n")))
			headers := make(http.Header)
			headers.Set("X-Invoice-Timestamp", timestamp)
			headers.Set("X-Invoice-Event-Id", eventID)
			headers.Set("X-Invoice-Signature", hex.EncodeToString(mac.Sum(nil)))
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT id FROM invoice_applications").WithArgs("persisted-order", orderID).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(10))
			mock.ExpectExec("INSERT INTO invoice_webhook_events").
				WithArgs(eventID, int64(10), sqlmock.AnyArg(), string(body)).WillReturnResult(sqlmock.NewResult(0, tc.inserted))
			if tc.inserted > 0 {
				update := mock.ExpectExec("UPDATE invoice_applications SET remote_order_id").
					WithArgs(int64(10), orderID, sqlmock.AnyArg(), sqlmock.AnyArg())
				if tc.updateError {
					update.WillReturnError(errors.New("database unavailable"))
				} else {
					update.WillReturnResult(sqlmock.NewResult(0, 1))
				}
			}
			if tc.updateError {
				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}
			if err := service.HandleWebhook(context.Background(), body, headers); (err != nil) != tc.updateError {
				t.Fatalf("HandleWebhook() = %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestScanInvoiceApplicationSpecsSupportsHistoricalAndNormalizedData(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request string
		remote  string
		count   int
	}{
		{name: "historical", request: `{}`, remote: `{}`},
		{name: "pending", request: `{"invoiceSpecs":[{"spec":"标准版"}]}`, remote: `{}`, count: 1},
		{name: "normalized", request: `{"invoiceSpecs":[{"quantity":2}]}`, remote: `{"invoiceSpecs":[{"quantity":"2.000000","unitPrice":""}]}`, count: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			columns := []string{"id", "client_order_no", "remote_order_id", "status", "invoice_type", "title", "category", "amount", "charged_amount", "remote_data", "error_code", "error_message", "created_at", "updated_at", "balance_hold_amount", "balance_charged_amount", "request_body"}
			mock.ExpectQuery("SELECT invoice").WillReturnRows(sqlmock.NewRows(columns).AddRow(1, "persisted-order", nil, "processing", "电子普通发票", "客户", "咨询服务费", "1000.00", "50.00", []byte(tc.remote), "", "", time.Now(), time.Now(), nil, nil, tc.request))
			application, err := scanInvoiceApplication(db.QueryRowContext(context.Background(), "SELECT invoice"))
			if err != nil {
				t.Fatal(err)
			}
			if application.InvoiceSpecs == nil || len(application.InvoiceSpecs) != tc.count {
				t.Fatalf("unexpected specs: %s", application.InvoiceSpecs)
			}
			if !json.Valid(application.RemoteData) {
				t.Fatalf("invalid remote data: %s", application.RemoteData)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
