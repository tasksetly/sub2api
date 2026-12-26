package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

type invoiceSettingRepoStub struct {
	SettingRepository
	values map[string]string
}

func (r *invoiceSettingRepoStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	values := make(map[string]string)
	for _, key := range keys {
		if value, ok := r.values[key]; ok {
			values[key] = value
		}
	}
	return values, nil
}

func (r *invoiceSettingRepoStub) SetMultiple(_ context.Context, values map[string]string) error {
	for key, value := range values {
		r.values[key] = value
	}
	return nil
}

func TestInvoiceSettingsApplyWithoutRestartAndDoNotReturnSecrets(t *testing.T) {
	ctx := context.Background()
	db, _, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &invoiceSettingRepoStub{values: make(map[string]string)}
	s := NewInvoiceApplicationService(db, config.InvoiceAPIConfig{}, nil, repo)
	_, err = s.configuredClient(ctx)
	require.Equal(t, "INVOICE_API_NOT_CONFIGURED", infraerrors.Reason(err))

	baseURL, keyID, callback := "https://invoice.example.test/openapi/v1/", "member-key", "new-callback-secret"
	view, err := s.UpdateInvoiceSettings(ctx, UpdateInvoiceSettingsRequest{
		BaseURL: &baseURL, KeyID: &keyID, Secret: "new-api-secret", WebhookSecret: &callback,
	})
	require.NoError(t, err)
	require.Equal(t, InvoiceSettingsView{"https://invoice.example.test", keyID, true, true}, view)

	client, err := s.configuredClient(ctx)
	require.NoError(t, err)
	require.True(t, client.Configured())
	settings, err := s.loadInvoiceSettings(ctx)
	require.NoError(t, err)
	require.Equal(t, "new-api-secret", settings.Secret)
	require.Equal(t, callback, settings.webhookSecret)

	returned, err := s.GetInvoiceSettings(ctx)
	require.NoError(t, err)
	require.Equal(t, view, returned)
	data, err := json.Marshal(returned)
	require.NoError(t, err)
	require.NotContains(t, string(data), "new-api-secret")
	require.NotContains(t, string(data), callback)
}

func TestInvoiceSettingsPreserveLegacyCredentialsUnlessOverridden(t *testing.T) {
	ctx := context.Background()
	repo := &invoiceSettingRepoStub{values: make(map[string]string)}
	legacy := config.InvoiceAPIConfig{BaseURL: "https://legacy.example.test", KeyID: "legacy-key", Secret: "legacy-api-secret", WebhookSecret: "legacy-callback"}
	s := NewInvoiceApplicationService(nil, legacy, nil, repo)
	view, err := s.GetInvoiceSettings(ctx)
	require.NoError(t, err)
	require.True(t, view.APIConfigured && view.WebhookSecretConfigured)

	blank := ""
	view, err = s.UpdateInvoiceSettings(ctx, UpdateInvoiceSettingsRequest{WebhookSecret: &blank})
	require.NoError(t, err)
	require.True(t, view.APIConfigured)
	require.False(t, view.WebhookSecretConfigured)
	require.Equal(t, map[string]string{settingInvoiceWebhookSecret: ""}, repo.values)

	settings, err := s.loadInvoiceSettings(ctx)
	require.NoError(t, err)
	require.Equal(t, legacy.Secret, settings.Secret)
	require.Empty(t, settings.webhookSecret)

	_, err = s.UpdateInvoiceSettings(ctx, UpdateInvoiceSettingsRequest{BaseURL: &legacy.BaseURL, KeyID: &legacy.KeyID})
	require.NoError(t, err)
	_, stored := repo.values[settingInvoiceAPICredentials]
	require.False(t, stored)
}

func TestInvoiceSettingsValidateChangesBeforeSaving(t *testing.T) {
	ctx := context.Background()
	repo := &invoiceSettingRepoStub{values: make(map[string]string)}
	s := NewInvoiceApplicationService(nil, config.InvoiceAPIConfig{KeyID: "existing", Secret: "old"}, nil, repo)
	for _, tc := range []struct {
		baseURL string
		keyID   string
		secret  string
		reason  string
	}{
		{"https://other.example.test", "existing", "", "INVOICE_API_SECRET_REQUIRED"},
		{"https://agent-qq.com", "replacement", "", "INVOICE_API_SECRET_REQUIRED"},
		{"http://invoice.example.test", "existing", "new", "INVALID_INVOICE_BASE_URL"},
		{"https://127.0.0.1", "existing", "new", "INVALID_INVOICE_BASE_URL"},
		{"https://100.100.100.200", "existing", "new", "INVALID_INVOICE_BASE_URL"},
		{"https://user:pass@invoice.example.test", "existing", "new", "INVALID_INVOICE_BASE_URL"},
		{"https://invoice.example.test/path", "existing", "new", "INVALID_INVOICE_BASE_URL"},
		{"https://invoice.example.test", "", "new", "INVALID_INVOICE_API_CREDENTIALS"},
	} {
		callback := "test-callback"
		_, err := s.UpdateInvoiceSettings(ctx, UpdateInvoiceSettingsRequest{
			BaseURL: &tc.baseURL, KeyID: &tc.keyID, Secret: tc.secret, WebhookSecret: &callback,
		})
		require.Equal(t, tc.reason, infraerrors.Reason(err), tc.baseURL)
		require.Empty(t, repo.values)
	}
}
