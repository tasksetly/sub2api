//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUpstreamBalanceSummaryCorrectsEachProviderBeforeSumming(t *testing.T) {
	ctx := context.Background()
	tx := testEntTx(t)
	client := tx.Client().UpstreamProvider
	repo := &upstreamProviderRepository{sql: tx}
	before, err := repo.BalanceSummary(ctx)
	require.NoError(t, err)

	firstBalance, secondBalance, legacyBalance := 100.0, 20.0, 30.0
	first := client.Create().SetName("balance-summary-first").
		SetBaseURL("https://example.com").SetUsername("admin@example.com").SetPasswordEncrypted("").
		SetBalance(firstBalance).SetRateCorrection(0.1).SaveX(ctx)
	client.Create().SetName("balance-summary-second").
		SetBaseURL(first.BaseURL).SetUsername(first.Username).SetPasswordEncrypted("").
		SetBalance(secondBalance).SetRateCorrection(0.5).SetStatus("inactive").SetSyncEnabled(false).SaveX(ctx)
	client.Create().SetName("balance-summary-legacy").
		SetBaseURL(first.BaseURL).SetUsername(first.Username).SetPasswordEncrypted("").
		SetBalance(legacyBalance).SetRateCorrection(0).SaveX(ctx)
	client.Create().SetName("balance-summary-unknown").
		SetBaseURL(first.BaseURL).SetUsername(first.Username).SetPasswordEncrypted("").SaveX(ctx)
	client.Create().SetName("balance-summary-deleted").
		SetBaseURL(first.BaseURL).SetUsername(first.Username).SetPasswordEncrypted("").
		SetBalance(700).SetRateCorrection(0.1).SetDeletedAt(time.Now()).SaveX(ctx)

	got, err := repo.BalanceSummary(ctx)
	require.NoError(t, err)
	require.InDelta(t, 150, got.TotalBalance-before.TotalBalance, 1e-8)
	require.InDelta(t, 50, got.TotalCorrectedBalance-before.TotalCorrectedBalance, 1e-8)

	// A change of correction takes effect on the existing raw snapshot, without another sync.
	client.UpdateOneID(first.ID).SetRateCorrection(0.2).SaveX(ctx)
	updated, err := repo.BalanceSummary(ctx)
	require.NoError(t, err)
	require.Equal(t, got.TotalBalance, updated.TotalBalance)
	require.InDelta(t, 10, updated.TotalCorrectedBalance-got.TotalCorrectedBalance, 1e-8)
}
