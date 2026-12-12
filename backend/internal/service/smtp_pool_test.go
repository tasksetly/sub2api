//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

type smtpPoolTestRepo struct {
	SettingRepository
	mu  sync.Mutex
	raw string
}

func (r *smtpPoolTestRepo) GetValue(context.Context, string) (string, error) {
	return r.raw, nil
}

func (r *smtpPoolTestRepo) Set(_ context.Context, _ string, value string) error {
	r.raw = value
	return nil
}

func (r *smtpPoolTestRepo) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{SettingKeySMTPPool: r.raw, SettingKeySMTPHost: "legacy.example.com"}, nil
}

func (r *smtpPoolTestRepo) WithSMTPPoolUpdate(ctx context.Context, fn func(context.Context) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	before := r.raw
	if err := fn(ctx); err != nil {
		r.raw = before
		return err
	}
	return nil
}

func smtpPoolTestProvider(id string, limit int64) SMTPProviderConfig {
	return SMTPProviderConfig{ID: id, Name: id, Host: id + ".example.com", Port: 587,
		Username: "sender", Password: "secret", From: "sender@example.com", UseTLS: true,
		Enabled: true, DailyLimit: limit}
}

func smtpPoolTestService(t *testing.T, pool *smtpPoolState) (*EmailService, *smtpPoolTestRepo) {
	t.Helper()
	raw, err := json.Marshal(pool)
	require.NoError(t, err)
	repo := &smtpPoolTestRepo{raw: string(raw)}
	return NewEmailService(repo, nil), repo
}

func TestSMTPPoolRotationQuotaAndRollover(t *testing.T) {
	now := time.Date(2026, 12, 12, 23, 59, 0, 0, timezone.Location())
	pool := &smtpPoolState{Enabled: true, Providers: []smtpProviderState{
		{SMTPProviderConfig: smtpPoolTestProvider("a", 1)},
		{SMTPProviderConfig: smtpPoolTestProvider("b", 2)},
		{SMTPProviderConfig: smtpPoolTestProvider("disabled", 100)},
	}}
	pool.Providers[2].Enabled = false
	for _, host := range []string{"a.example.com", "b.example.com", "b.example.com"} {
		config, err := reserveSMTPProvider(pool, "", now)
		require.NoError(t, err)
		require.Equal(t, host, config.Host)
	}
	_, err := reserveSMTPProvider(pool, "", now)
	require.ErrorIs(t, err, ErrSMTPDailyQuotaExceeded)
	require.Zero(t, pool.Providers[2].Used)
	view := smtpPoolView(pool, now.Add(2*time.Minute))
	require.Zero(t, view.Providers[0].SentToday)
	require.Zero(t, view.Providers[1].SentToday)
	config, err := reserveSMTPProvider(pool, "", now.Add(2*time.Minute))
	require.NoError(t, err)
	require.Equal(t, "a.example.com", config.Host)
	require.EqualValues(t, 1, pool.Providers[0].Used)
}

func TestSMTPPoolUnlimitedAndExplicitProvider(t *testing.T) {
	pool := &smtpPoolState{Providers: []smtpProviderState{{SMTPProviderConfig: smtpPoolTestProvider("a", 0)}}}
	_, err := reserveSMTPProvider(pool, "", time.Now())
	require.ErrorIs(t, err, ErrEmailNotConfigured)
	for range 5 {
		_, err := reserveSMTPProvider(pool, "a", time.Now())
		require.NoError(t, err, "explicit provider tests work before enabling rotation")
	}
	require.EqualValues(t, 5, pool.Providers[0].Used)
	_, err = reserveSMTPProvider(pool, "missing", time.Now())
	require.ErrorIs(t, err, ErrEmailNotConfigured)
}

func TestSMTPPoolReadinessAndLegacyConfiguration(t *testing.T) {
	pool := &smtpPoolState{Enabled: true, Providers: []smtpProviderState{{SMTPProviderConfig: smtpPoolTestProvider("a", 10)}}}
	svc, repo := smtpPoolTestService(t, pool)
	config, err := svc.GetSMTPConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, "a.example.com", config.Host)
	config, err = svc.GetLegacySMTPConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, "legacy.example.com", config.Host)
	stored, err := decodeSMTPPool(repo.raw)
	require.NoError(t, err)
	require.Zero(t, stored.Providers[0].Used, "readiness checks must not consume quota")
	repo.raw = ""
	config, err = svc.GetSMTPConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, "legacy.example.com", config.Host)
}

func TestSMTPPoolSavePreservesSecretsUsageAndCursor(t *testing.T) {
	provider := smtpPoolTestProvider("a", 100)
	pool := &smtpPoolState{Enabled: true, Version: "v1", LastProviderID: "a", Providers: []smtpProviderState{
		{SMTPProviderConfig: provider, UsageDate: timezone.Now().Format(time.DateOnly), Used: 3},
	}}
	svc, repo := smtpPoolTestService(t, pool)
	view, err := svc.GetSMTPPoolSettings(context.Background())
	require.NoError(t, err)
	require.Empty(t, view.Providers[0].Password)
	require.True(t, view.Providers[0].PasswordConfigured)
	_, err = svc.reserveSMTPProvider(context.Background(), "")
	require.NoError(t, err)
	provider.Password = ""
	provider.DailyLimit = 50
	view, err = svc.UpdateSMTPPoolSettings(context.Background(), UpdateSMTPPoolInput{Enabled: true, Version: view.Version, Providers: []SMTPProviderConfig{provider}})
	require.NoError(t, err)
	require.EqualValues(t, 4, view.Providers[0].SentToday)
	require.NotEqual(t, "v1", view.Version)
	require.Empty(t, view.Providers[0].Password)
	stored, err := decodeSMTPPool(repo.raw)
	require.NoError(t, err)
	require.Equal(t, "secret", stored.Providers[0].Password)
	require.Equal(t, "a", stored.LastProviderID)
	before := repo.raw
	_, err = svc.UpdateSMTPPoolSettings(context.Background(), UpdateSMTPPoolInput{Enabled: true, Version: "v1", Providers: []SMTPProviderConfig{provider}})
	require.Error(t, err)
	require.Equal(t, before, repo.raw)
}

func TestSMTPPoolConcurrentReservationsAcrossInstances(t *testing.T) {
	pool := &smtpPoolState{Enabled: true, Providers: []smtpProviderState{
		{SMTPProviderConfig: smtpPoolTestProvider("a", 7)},
		{SMTPProviderConfig: smtpPoolTestProvider("b", 7)},
	}}
	svc, repo := smtpPoolTestService(t, pool)
	services := []*EmailService{svc, NewEmailService(repo, nil)}
	var accepted atomic.Int64
	var unexpected atomic.Int64
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := services[i%2].reserveSMTPProvider(context.Background(), "")
			if err == nil {
				accepted.Add(1)
			} else if !errors.Is(err, ErrSMTPDailyQuotaExceeded) {
				unexpected.Add(1)
			}
		}()
	}
	wg.Wait()
	require.EqualValues(t, 14, accepted.Load())
	require.Zero(t, unexpected.Load())
	view, err := svc.GetSMTPPoolSettings(context.Background())
	require.NoError(t, err)
	for _, provider := range view.Providers {
		require.EqualValues(t, 7, provider.SentToday)
	}
}

func TestSMTPPoolFailedAttemptRemainsCounted(t *testing.T) {
	pool := &smtpPoolState{Enabled: true, Providers: []smtpProviderState{{SMTPProviderConfig: smtpPoolTestProvider("a", 1)}}}
	svc, _ := smtpPoolTestService(t, pool)
	// Message validation fails before any network call; the reserved attempt stays used.
	err := svc.SendEmailWithSMTPProvider(context.Background(), "a", "invalid address", "test", "test")
	require.Error(t, err)
	view, err := svc.GetSMTPPoolSettings(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 1, view.Providers[0].SentToday)
	_, err = svc.reserveSMTPProvider(context.Background(), "a")
	require.ErrorIs(t, err, ErrSMTPDailyQuotaExceeded)
}

func TestSMTPPoolInvalidProviderSaveIsAtomic(t *testing.T) {
	provider := smtpPoolTestProvider("a", 10)
	svc, repo := smtpPoolTestService(t, &smtpPoolState{Version: "v1", Providers: []smtpProviderState{{SMTPProviderConfig: provider}}})
	for _, mutate := range []func(*SMTPProviderConfig){
		func(p *SMTPProviderConfig) { p.Port = 65536 },
		func(p *SMTPProviderConfig) { p.DailyLimit = -1 },
		func(p *SMTPProviderConfig) { p.Host = "bad\r\nhost" },
		func(p *SMTPProviderConfig) { p.From = "bad address" },
		func(p *SMTPProviderConfig) { p.ID = "unknown" },
	} {
		invalid := provider
		mutate(&invalid)
		before := repo.raw
		_, err := svc.UpdateSMTPPoolSettings(context.Background(), UpdateSMTPPoolInput{Version: "v1", Providers: []SMTPProviderConfig{invalid}})
		require.Error(t, err)
		require.Equal(t, before, repo.raw)
	}
}
