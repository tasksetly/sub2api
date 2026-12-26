package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"unicode"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
)

const (
	settingInvoiceAPICredentials = "invoice_api_credentials"
	settingInvoiceWebhookSecret  = "invoice_webhook_secret"
)

// Keep admin-supplied destinations on the public network, including after DNS
// changes. Legacy deployment config retains its original transport behavior.
var invoicePanelTransport = &http.Transport{
	DialContext:       safeDialContext,
	ForceAttemptHTTP2: true,
	MaxIdleConns:      16,
	IdleConnTimeout:   monitorIdleConnTimeout,
}

// InvoiceSettingsView is admin-only and never contains the saved secrets.
type InvoiceSettingsView struct {
	BaseURL                 string `json:"base_url"`
	KeyID                   string `json:"key_id"`
	APIConfigured           bool   `json:"api_configured"`
	WebhookSecretConfigured bool   `json:"webhook_secret_configured"`
}

type UpdateInvoiceSettingsRequest struct {
	BaseURL       *string `json:"base_url"`
	KeyID         *string `json:"key_id"`
	Secret        string  `json:"secret"`         // Blank keeps the current secret.
	WebhookSecret *string `json:"webhook_secret"` // Omit to keep it; explicitly empty disables the callback.
}

// Store the URL and API credential pair together so readers never observe a
// half-updated credential set. Store callback overrides independently to avoid
// copying secrets from environment/YAML when changing unrelated settings.
type invoiceAPICredentials struct {
	BaseURL string `json:"base_url"`
	KeyID   string `json:"key_id"`
	Secret  string `json:"secret"`
}

type invoiceRuntimeSettings struct {
	invoiceAPICredentials
	webhookSecret string
	managedAPI    bool
}

func (s *InvoiceApplicationService) loadInvoiceSettings(ctx context.Context) (invoiceRuntimeSettings, error) {
	if s == nil {
		return invoiceRuntimeSettings{}, infraerrors.ServiceUnavailable("INVOICE_SERVICE_UNAVAILABLE", "invoice service is unavailable")
	}
	settings := invoiceRuntimeSettings{
		invoiceAPICredentials: invoiceAPICredentials{BaseURL: s.fallback.BaseURL, KeyID: strings.TrimSpace(s.fallback.KeyID), Secret: s.fallback.Secret},
		webhookSecret:         s.fallback.WebhookSecret,
	}
	if s.settings == nil {
		return settings, nil
	}
	values, err := s.settings.GetMultiple(ctx, []string{settingInvoiceAPICredentials, settingInvoiceWebhookSecret})
	if err != nil {
		return invoiceRuntimeSettings{}, fmt.Errorf("load invoice settings: %w", err)
	}
	if stored := values[settingInvoiceAPICredentials]; stored != "" {
		var credentials invoiceAPICredentials
		if err := json.Unmarshal([]byte(stored), &credentials); err != nil {
			return invoiceRuntimeSettings{}, fmt.Errorf("decode stored invoice credentials: %w", err)
		}
		settings.invoiceAPICredentials = credentials
		settings.managedAPI = true
	}
	if secret, exists := values[settingInvoiceWebhookSecret]; exists {
		settings.webhookSecret = secret
	}
	return settings, nil
}

func (settings invoiceRuntimeSettings) client() *invoice.Client {
	cfg := invoice.Config{BaseURL: settings.BaseURL, KeyID: settings.KeyID, Secret: settings.Secret}
	if settings.managedAPI {
		cfg.Transport = invoicePanelTransport
	}
	return invoice.NewClient(cfg)
}

func (settings invoiceRuntimeSettings) view() InvoiceSettingsView {
	view := InvoiceSettingsView{
		KeyID:                   settings.KeyID,
		APIConfigured:           settings.client().Configured(),
		WebhookSecretConfigured: settings.webhookSecret != "",
	}
	if origin, err := invoice.NormalizeBaseURL(settings.BaseURL); err == nil {
		view.BaseURL = origin.String()
	}
	return view
}

func (s *InvoiceApplicationService) GetInvoiceSettings(ctx context.Context) (InvoiceSettingsView, error) {
	settings, err := s.loadInvoiceSettings(ctx)
	if err != nil {
		return InvoiceSettingsView{}, err
	}
	return settings.view(), nil
}

func (s *InvoiceApplicationService) UpdateInvoiceSettings(ctx context.Context, req UpdateInvoiceSettingsRequest) (InvoiceSettingsView, error) {
	if s == nil || s.settings == nil {
		return InvoiceSettingsView{}, infraerrors.ServiceUnavailable("INVOICE_SERVICE_UNAVAILABLE", "invoice settings are unavailable")
	}
	settings, err := s.loadInvoiceSettings(ctx)
	if err != nil {
		return InvoiceSettingsView{}, err
	}
	updates := make(map[string]string, 2)
	credentials, err := updateInvoiceAPICredentials(settings.invoiceAPICredentials, req)
	if err != nil {
		return InvoiceSettingsView{}, err
	}
	if credentials != nil {
		data, err := json.Marshal(credentials)
		if err != nil {
			return InvoiceSettingsView{}, fmt.Errorf("encode invoice credentials: %w", err)
		}
		updates[settingInvoiceAPICredentials] = string(data)
		settings.invoiceAPICredentials = *credentials
		settings.managedAPI = true
	}
	if req.WebhookSecret != nil {
		secret := *req.WebhookSecret
		if secret != "" && !validInvoiceSettingValue(secret, 4096) {
			return InvoiceSettingsView{}, infraerrors.BadRequest("INVALID_INVOICE_WEBHOOK_SECRET", "invalid invoice callback secret")
		}
		updates[settingInvoiceWebhookSecret] = secret
		settings.webhookSecret = secret
	}
	if len(updates) > 0 {
		if err := s.settings.SetMultiple(ctx, updates); err != nil {
			return InvoiceSettingsView{}, fmt.Errorf("save invoice settings: %w", err)
		}
	}
	return settings.view(), nil
}

func updateInvoiceAPICredentials(current invoiceAPICredentials, req UpdateInvoiceSettingsRequest) (*invoiceAPICredentials, error) {
	if req.BaseURL == nil && req.KeyID == nil && req.Secret == "" {
		return nil, nil
	}
	baseURL, keyID := current.BaseURL, current.KeyID
	if req.BaseURL != nil {
		baseURL = *req.BaseURL
	}
	if req.KeyID != nil {
		keyID = strings.TrimSpace(*req.KeyID)
	}
	origin, err := invoice.NormalizeBaseURL(baseURL)
	if err != nil || len(baseURL) > 2048 {
		return nil, invalidInvoiceBaseURL()
	}
	oldOrigin, _ := invoice.NormalizeBaseURL(current.BaseURL)
	if req.Secret == "" {
		if oldOrigin != nil && strings.EqualFold(origin.Host, oldOrigin.Host) && keyID == current.KeyID {
			return nil, nil
		}
		return nil, infraerrors.BadRequest("INVOICE_API_SECRET_REQUIRED", "re-enter the invoice API secret when changing the URL or Key-Id")
	}
	host := origin.Hostname()
	if _, err := urlvalidator.ValidateHTTPSURL(origin.String(), urlvalidator.ValidationOptions{}); err != nil || isBlockedHostname(host) {
		return nil, invalidInvoiceBaseURL()
	}
	if ip := net.ParseIP(host); ip != nil && isPrivateIP(ip) {
		return nil, invalidInvoiceBaseURL()
	}
	if !validInvoiceSettingValue(keyID, 1024) || !validInvoiceSettingValue(req.Secret, 4096) {
		return nil, infraerrors.BadRequest("INVALID_INVOICE_API_CREDENTIALS", "enter a valid invoice Key-Id and API secret")
	}
	return &invoiceAPICredentials{BaseURL: origin.String(), KeyID: keyID, Secret: req.Secret}, nil
}

func invalidInvoiceBaseURL() error {
	return infraerrors.BadRequest("INVALID_INVOICE_BASE_URL", "use a public HTTPS URL or its /openapi/v1 base")
}

func validInvoiceSettingValue(value string, maxBytes int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= maxBytes && strings.IndexFunc(value, unicode.IsControl) < 0
}
