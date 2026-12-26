package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadInvoiceAPIFromEnvironment(t *testing.T) {
	resetViperWithJWTSecret(t)
	t.Setenv("INVOICE_BASE_URL", "https://invoice.example.test")
	t.Setenv("INVOICE_KEY_ID", "key-id")
	t.Setenv("INVOICE_SECRET", "raw-secret")
	t.Setenv("INVOICE_WEBHOOK_SECRET", "raw-webhook-secret")

	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, "https://invoice.example.test", cfg.Invoice.BaseURL)
	require.Equal(t, "key-id", cfg.Invoice.KeyID)
	require.Equal(t, "raw-secret", cfg.Invoice.Secret)
	require.Equal(t, "raw-webhook-secret", cfg.Invoice.WebhookSecret)
	require.True(t, cfg.Invoice.IsConfigured())
}
