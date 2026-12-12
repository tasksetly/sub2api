package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/google/uuid"
)

const SettingKeySMTPPool = "smtp_provider_pool"

var ErrSMTPDailyQuotaExceeded = infraerrors.ServiceUnavailable("SMTP_DAILY_QUOTA_EXCEEDED", "all enabled SMTP providers have reached their daily quota")

type SMTPProviderConfig struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Password   string `json:"password,omitempty"`
	From       string `json:"from_email"`
	FromName   string `json:"from_name"`
	UseTLS     bool   `json:"use_tls"`
	Enabled    bool   `json:"enabled"`
	DailyLimit int64  `json:"daily_limit"`
}

func (p SMTPProviderConfig) smtpConfig() *SMTPConfig {
	return &SMTPConfig{Host: p.Host, Port: p.Port, Username: p.Username, Password: p.Password,
		From: p.From, FromName: p.FromName, UseTLS: p.UseTLS}
}

type SMTPProviderSettings struct {
	SMTPProviderConfig
	PasswordConfigured bool  `json:"password_configured"`
	SentToday          int64 `json:"sent_today"`
}

type SMTPPoolSettings struct {
	Enabled   bool                   `json:"enabled"`
	Version   string                 `json:"version"`
	Timezone  string                 `json:"timezone"`
	Providers []SMTPProviderSettings `json:"providers"`
}

type UpdateSMTPPoolInput struct {
	Enabled   bool
	Version   string
	Providers []SMTPProviderConfig
}

type smtpProviderState struct {
	SMTPProviderConfig
	UsageDate string `json:"usage_date"`
	Used      int64  `json:"used"`
}

type smtpPoolState struct {
	Enabled        bool                `json:"enabled"`
	Version        string              `json:"version"`
	LastProviderID string              `json:"last_provider_id"`
	Providers      []smtpProviderState `json:"providers"`
}

type smtpPoolTransactionalRepository interface {
	WithSMTPPoolUpdate(context.Context, func(context.Context) error) error
}

func decodeSMTPPool(raw string) (*smtpPoolState, error) {
	pool := &smtpPoolState{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), pool); err != nil {
			return nil, fmt.Errorf("decode SMTP provider pool: %w", err)
		}
	}
	return pool, nil
}

func (s *EmailService) readSMTPPool(ctx context.Context) (*smtpPoolState, error) {
	raw, err := s.settingRepo.GetValue(ctx, SettingKeySMTPPool)
	if err != nil && !errors.Is(err, ErrSettingNotFound) {
		return nil, err
	}
	return decodeSMTPPool(raw)
}

func smtpPoolView(pool *smtpPoolState, now time.Time) *SMTPPoolSettings {
	view := &SMTPPoolSettings{Enabled: pool.Enabled, Version: pool.Version,
		Timezone: timezone.Name(), Providers: make([]SMTPProviderSettings, 0, len(pool.Providers))}
	day := now.In(timezone.Location()).Format(time.DateOnly)
	for _, p := range pool.Providers {
		item := SMTPProviderSettings{SMTPProviderConfig: p.SMTPProviderConfig, PasswordConfigured: p.Password != ""}
		item.Password = ""
		if p.UsageDate == day {
			item.SentToday = p.Used
		}
		view.Providers = append(view.Providers, item)
	}
	return view
}

func (s *EmailService) GetSMTPPoolSettings(ctx context.Context) (*SMTPPoolSettings, error) {
	pool, err := s.readSMTPPool(ctx)
	if err != nil {
		return nil, err
	}
	return smtpPoolView(pool, timezone.Now()), nil
}

// Configuration and reservations share one row lock; a settings save must never
// replace usage counters with the older snapshot from an administrator's form.
func (s *EmailService) updateSMTPPool(ctx context.Context, fn func(*smtpPoolState) error) error {
	repo, ok := s.settingRepo.(smtpPoolTransactionalRepository)
	if !ok {
		return infraerrors.ServiceUnavailable("SMTP_POOL_UNAVAILABLE", "SMTP provider pool storage is unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return repo.WithSMTPPoolUpdate(ctx, func(txCtx context.Context) error {
		pool, err := s.readSMTPPool(txCtx)
		if err != nil {
			return err
		}
		if err := fn(pool); err != nil {
			return err
		}
		raw, err := json.Marshal(pool)
		if err != nil {
			return err
		}
		return s.settingRepo.Set(txCtx, SettingKeySMTPPool, string(raw))
	})
}

func normalizeSMTPProvider(p SMTPProviderConfig) (SMTPProviderConfig, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Host = strings.TrimSpace(p.Host)
	p.Username = strings.TrimSpace(p.Username)
	p.From = strings.TrimSpace(p.From)
	p.FromName = strings.TrimSpace(p.FromName)
	if p.Name == "" || len(p.Name) > 100 || p.Host == "" || len(p.Host) > 253 ||
		strings.ContainsAny(p.Host, "\r\n\t /\\:") || p.Port < 1 || p.Port > 65535 ||
		p.DailyLimit < 0 || p.DailyLimit > 1_000_000_000 || len(p.Password) > 4096 ||
		len(p.Username) > 320 || len(p.FromName) > 200 || strings.ContainsAny(p.FromName, "\r\n") {
		return p, infraerrors.BadRequest("SMTP_PROVIDER_INVALID", "invalid SMTP provider name, host, port or daily quota")
	}
	address, err := parseSMTPAddress(p.From, "from")
	if err != nil || address.Address != p.From {
		return p, infraerrors.BadRequest("SMTP_PROVIDER_INVALID", "invalid SMTP sender email")
	}
	return p, nil
}

func (s *EmailService) UpdateSMTPPoolSettings(ctx context.Context, input UpdateSMTPPoolInput) (*SMTPPoolSettings, error) {
	if len(input.Providers) > 50 || (input.Enabled && len(input.Providers) == 0) {
		return nil, infraerrors.BadRequest("SMTP_PROVIDER_INVALID", "configure between 1 and 50 SMTP providers before enabling the pool")
	}
	var result *SMTPPoolSettings
	err := s.updateSMTPPool(ctx, func(pool *smtpPoolState) error {
		if input.Version != pool.Version {
			return infraerrors.Conflict("SMTP_POOL_CONFLICT", "SMTP provider settings changed; reload before saving")
		}
		existing := make(map[string]smtpProviderState, len(pool.Providers))
		for _, p := range pool.Providers {
			existing[p.ID] = p
		}
		providers := make([]smtpProviderState, 0, len(input.Providers))
		seen := make(map[string]bool, len(input.Providers))
		for _, config := range input.Providers {
			p, err := normalizeSMTPProvider(config)
			if err != nil {
				return err
			}
			previous, found := existing[p.ID]
			if p.ID != "" && (!found || seen[p.ID]) {
				return infraerrors.BadRequest("SMTP_PROVIDER_INVALID", "unknown or duplicate SMTP provider ID")
			}
			if p.ID == "" {
				p.ID = uuid.NewString()
			}
			seen[p.ID] = true
			if p.Password == "" && found {
				p.Password = previous.Password
			}
			providers = append(providers, smtpProviderState{SMTPProviderConfig: p,
				UsageDate: previous.UsageDate, Used: previous.Used})
		}
		pool.Enabled = input.Enabled
		pool.Providers = providers
		pool.Version = uuid.NewString()
		result = smtpPoolView(pool, timezone.Now())
		return nil
	})
	return result, err
}

// Reserve before opening SMTP: failed or ambiguous deliveries still consume one
// attempt, avoiding quota overshoot and duplicate mail after a network timeout.
func reserveSMTPProvider(pool *smtpPoolState, providerID string, now time.Time) (*SMTPConfig, error) {
	if providerID == "" && !pool.Enabled {
		return nil, ErrEmailNotConfigured
	}
	day := now.In(timezone.Location()).Format(time.DateOnly)
	start := 0
	for i, p := range pool.Providers {
		if p.ID == pool.LastProviderID {
			start = i + 1
			break
		}
	}
	eligible := false
	for offset := 0; offset < len(pool.Providers); offset++ {
		p := &pool.Providers[(start+offset)%len(pool.Providers)]
		if !p.Enabled || (providerID != "" && p.ID != providerID) {
			continue
		}
		eligible = true
		if p.UsageDate != day {
			p.UsageDate, p.Used = day, 0
		}
		if p.DailyLimit > 0 && p.Used >= p.DailyLimit {
			continue
		}
		p.Used++
		pool.LastProviderID = p.ID
		return p.smtpConfig(), nil
	}
	if !eligible {
		return nil, ErrEmailNotConfigured
	}
	return nil, ErrSMTPDailyQuotaExceeded
}

func (s *EmailService) reserveSMTPProvider(ctx context.Context, providerID string) (*SMTPConfig, error) {
	var config *SMTPConfig
	err := s.updateSMTPPool(ctx, func(pool *smtpPoolState) error {
		var err error
		config, err = reserveSMTPProvider(pool, providerID, timezone.Now())
		return err
	})
	return config, err
}

func (s *EmailService) TestSMTPProviderConnection(ctx context.Context, providerID string) error {
	pool, err := s.readSMTPPool(ctx)
	if err != nil {
		return err
	}
	for _, p := range pool.Providers {
		if p.ID == providerID {
			return s.TestSMTPConnectionWithConfig(p.smtpConfig())
		}
	}
	return infraerrors.NotFound("SMTP_PROVIDER_NOT_FOUND", "SMTP provider not found")
}

func (s *EmailService) SendEmailWithSMTPProvider(ctx context.Context, providerID, to, subject, body string) error {
	config, err := s.reserveSMTPProvider(ctx, providerID)
	if err != nil {
		return err
	}
	return s.SendEmailWithConfig(config, to, subject, body)
}
