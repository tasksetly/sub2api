package invoice

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type IssuedEvent struct {
	EventID   string    `json:"eventId"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"createdAt"`
	Data      struct {
		OrderID       string          `json:"orderId"`
		ClientOrderNo string          `json:"clientOrderNo"`
		PDFVersion    string          `json:"pdfVersion"`
		PDFPath       string          `json:"pdfPath"`
		PDFCount      int             `json:"pdfCount"`
		PDFs          json.RawMessage `json:"pdfs,omitempty"`
	} `json:"data"`
}

// VerifyCallback authenticates the exact bytes received before decoding JSON.
func VerifyCallback(rawBody []byte, headers http.Header, secret string) (*IssuedEvent, error) {
	if secret == "" {
		return nil, errors.New("invoice callback secret is not configured")
	}
	timestamp := headers.Get("X-Invoice-Timestamp")
	eventID := headers.Get("X-Invoice-Event-Id")
	signature := headers.Get("X-Invoice-Signature")
	if len(timestamp) != 13 || strings.Trim(timestamp, "0123456789") != "" || len(eventID) != 36 {
		return nil, errors.New("invalid invoice callback headers")
	}
	if _, err := uuid.Parse(eventID); err != nil {
		return nil, errors.New("invalid invoice callback event ID")
	}
	millis, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || millis < time.Now().Add(-5*time.Minute).UnixMilli() || millis > time.Now().Add(5*time.Minute).UnixMilli() {
		return nil, errors.New("invoice callback timestamp is outside the allowed window")
	}
	if len(signature) != 64 || strings.Trim(signature, "0123456789abcdef") != "" {
		return nil, errors.New("invalid invoice callback signature")
	}
	digest := sha256.Sum256(rawBody)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strings.Join([]string{"v1", timestamp, eventID, hex.EncodeToString(digest[:])}, "\n")))
	actual, err := hex.DecodeString(signature)
	if err != nil || !hmac.Equal(mac.Sum(nil), actual) {
		return nil, errors.New("invalid invoice callback signature")
	}
	var event IssuedEvent
	if err := json.Unmarshal(rawBody, &event); err != nil {
		return nil, errors.New("invalid invoice callback JSON")
	}
	if event.EventID != eventID || event.Type != "invoice.issued" || event.CreatedAt.IsZero() || len(event.Data.OrderID) != 36 || event.Data.ClientOrderNo == "" || event.Data.PDFVersion == "" {
		return nil, errors.New("invalid invoice callback event")
	}
	if _, err := uuid.Parse(event.Data.OrderID); err != nil {
		return nil, errors.New("invalid invoice callback order ID")
	}
	return &event, nil
}
