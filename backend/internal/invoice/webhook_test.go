package invoice

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestVerifyCallbackUsesRawBodyAndIndependentSecret(t *testing.T) {
	const eventID = "12345678-1234-1234-1234-123456789abc"
	body := []byte(fmt.Sprintf(`{"eventId":%q,"type":"invoice.issued","createdAt":"2026-12-26T08:00:00Z","data":{"orderId":"abcdefab-1234-1234-1234-abcdefabcdef","clientOrderNo":"persisted-order","pdfVersion":"original version","pdfCount":2}}`, eventID))
	headers := signedInvoiceCallback(body, eventID, time.Now(), "webhook-secret")
	event, err := VerifyCallback(body, headers, "webhook-secret")
	if err != nil || event.Data.PDFCount != 2 || event.Data.PDFVersion != "original version" {
		t.Fatalf("VerifyCallback() = %#v, %v", event, err)
	}
	for _, tc := range []struct {
		name    string
		body    []byte
		headers http.Header
		secret  string
	}{
		{name: "API secret", body: body, headers: headers, secret: "api-secret"},
		{name: "missing secret", body: body, headers: headers},
		{name: "changed whitespace", body: append([]byte(" "), body...), headers: headers, secret: "webhook-secret"},
		{name: "expired timestamp", body: body, headers: signedInvoiceCallback(body, eventID, time.Now().Add(-6*time.Minute), "webhook-secret"), secret: "webhook-secret"},
		{name: "future timestamp", body: body, headers: signedInvoiceCallback(body, eventID, time.Now().Add(6*time.Minute), "webhook-secret"), secret: "webhook-secret"},
		{name: "mismatched event", body: body, headers: signedInvoiceCallback(body, "87654321-1234-1234-1234-123456789abc", time.Now(), "webhook-secret"), secret: "webhook-secret"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := VerifyCallback(tc.body, tc.headers, tc.secret); err == nil {
				t.Fatal("invalid callback was accepted")
			}
		})
	}
}

func signedInvoiceCallback(body []byte, eventID string, at time.Time, secret string) http.Header {
	timestamp := strconv.FormatInt(at.UnixMilli(), 10)
	digest := sha256.Sum256(body)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strings.Join([]string{"v1", timestamp, eventID, hex.EncodeToString(digest[:])}, "\n")))
	headers := make(http.Header)
	headers.Set("X-Invoice-Timestamp", timestamp)
	headers.Set("X-Invoice-Event-Id", eventID)
	headers.Set("X-Invoice-Signature", hex.EncodeToString(mac.Sum(nil)))
	return headers
}
