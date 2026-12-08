package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/mail"
	"net/netip"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

const (
	// SettingKeyAdminNotification 保存管理员资金/安全提醒的开关与收件人。
	SettingKeyAdminNotification = "admin_notification"

	adminNotificationLastLoginKeyPrefix = "admin_notification:last_login:"

	// 同一管理员短时间内 IP 段反复跳变时只提醒一次，避免移动网络切换导致告警风暴。
	adminNotificationLoginAlertCooldown = 10 * time.Minute
	adminNotificationMaxEmailRecipients = 20
)

// AdminNotificationSettings 是管理员提醒配置：可选 webhook（复用全局 webhook
// 地址与签名）和邮件（独立收件人列表）两条通道。
type AdminNotificationSettings struct {
	Enabled         bool     `json:"enabled"`
	RechargeEnabled bool     `json:"recharge_enabled"`
	LoginEnabled    bool     `json:"login_enabled"`
	WebhookEnabled  bool     `json:"webhook_enabled"`
	EmailEnabled    bool     `json:"email_enabled"`
	EmailRecipients []string `json:"email_recipients"`
	// WebhookConfigured 由服务端填充，表示全局 webhook 是否已启用并配置了地址。
	WebhookConfigured bool `json:"webhook_configured"`
}

// UpdateAdminNotificationSettings 是设置页提交的完整表单。
type UpdateAdminNotificationSettings struct {
	Enabled         bool     `json:"enabled"`
	RechargeEnabled bool     `json:"recharge_enabled"`
	LoginEnabled    bool     `json:"login_enabled"`
	WebhookEnabled  bool     `json:"webhook_enabled"`
	EmailEnabled    bool     `json:"email_enabled"`
	EmailRecipients []string `json:"email_recipients"`
}

// AdminBalanceNotice 描述一次管理员余额调整。
type AdminBalanceNotice struct {
	UserID     int64
	UserEmail  string
	UserName   string
	Operation  string
	Before     float64
	After      float64
	ActorID    int64
	ActorEmail string
	Notes      string
	IP         string
	UserAgent  string
}

// AdminLoginNotice 描述一次管理员登录。
type AdminLoginNotice struct {
	UserID    int64
	Email     string
	Username  string
	IP        string
	UserAgent string
}

// AdminActor 由 handler 写入请求上下文，让 service 层能记录操作人。
type AdminActor struct {
	ID        int64
	Email     string
	IP        string
	UserAgent string
}

type adminActorContextKey struct{}

// WithAdminActor 把当前管理员身份附加到上下文。
func WithAdminActor(ctx context.Context, actor AdminActor) context.Context {
	if ctx == nil {
		return ctx
	}
	return context.WithValue(ctx, adminActorContextKey{}, actor)
}

// AdminActorFromContext 读取 WithAdminActor 写入的操作人信息。
func AdminActorFromContext(ctx context.Context) AdminActor {
	actor, _ := ctx.Value(adminActorContextKey{}).(AdminActor)
	return actor
}

// AdminNotificationService 负责管理员余额调整与异地登录提醒。
// 所有发送都在后台 goroutine 中完成，绝不阻塞登录或余额写入请求。
type AdminNotificationService struct {
	settings SettingRepository
	webhook  *NotificationWebhookService
	email    *NotificationEmailService
}

func NewAdminNotificationService(settings SettingRepository, webhook *NotificationWebhookService, email *NotificationEmailService) *AdminNotificationService {
	return &AdminNotificationService{settings: settings, webhook: webhook, email: email}
}

func defaultAdminNotificationSettings() AdminNotificationSettings {
	return AdminNotificationSettings{
		Enabled:         true,
		RechargeEnabled: true,
		LoginEnabled:    true,
		WebhookEnabled:  true,
		EmailEnabled:    false,
		EmailRecipients: []string{},
	}
}

func (s *AdminNotificationService) GetSettings(ctx context.Context) (*AdminNotificationSettings, error) {
	settings := defaultAdminNotificationSettings()
	if s == nil || s.settings == nil {
		return &settings, nil
	}
	raw, err := s.settings.GetValue(ctx, SettingKeyAdminNotification)
	if err != nil && !errors.Is(err, ErrSettingNotFound) {
		return nil, err
	}
	stored := defaultAdminNotificationSettings()
	if strings.TrimSpace(raw) != "" {
		// 配置损坏时回落到默认值，避免管理页被一条脏数据锁死。
		if jsonErr := json.Unmarshal([]byte(raw), &stored); jsonErr == nil {
			settings = stored
		} else {
			slog.Warn("admin notification settings are invalid; using defaults", "error", jsonErr)
		}
	}
	settings.EmailRecipients = normalizeAdminNotificationRecipients(settings.EmailRecipients)
	settings.WebhookConfigured = s.webhookConfigured(ctx)
	return &settings, nil
}

func (s *AdminNotificationService) UpdateSettings(ctx context.Context, input UpdateAdminNotificationSettings) (*AdminNotificationSettings, error) {
	if s == nil || s.settings == nil {
		return nil, ErrServiceUnavailable
	}
	recipients := normalizeAdminNotificationRecipients(input.EmailRecipients)
	if len(recipients) > adminNotificationMaxEmailRecipients {
		return nil, infraerrors.BadRequest("ADMIN_NOTIFY_RECIPIENTS_INVALID", "too many notification email recipients")
	}
	for _, recipient := range recipients {
		if _, err := mail.ParseAddress(recipient); err != nil {
			return nil, infraerrors.BadRequest("ADMIN_NOTIFY_RECIPIENTS_INVALID", "invalid notification email recipient: "+recipient)
		}
	}
	settings := AdminNotificationSettings{
		Enabled:         input.Enabled,
		RechargeEnabled: input.RechargeEnabled,
		LoginEnabled:    input.LoginEnabled,
		WebhookEnabled:  input.WebhookEnabled,
		EmailEnabled:    input.EmailEnabled,
		EmailRecipients: recipients,
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	if err := s.settings.Set(ctx, SettingKeyAdminNotification, string(raw)); err != nil {
		return nil, err
	}
	settings.WebhookConfigured = s.webhookConfigured(ctx)
	return &settings, nil
}

func (s *AdminNotificationService) webhookConfigured(ctx context.Context) bool {
	if s == nil || s.webhook == nil {
		return false
	}
	webhookSettings, err := s.webhook.GetSettings(ctx)
	if err != nil || webhookSettings == nil {
		return false
	}
	return webhookSettings.Enabled && strings.TrimSpace(webhookSettings.URL) != ""
}

// NotifyBalanceChange 在管理员调整用户余额后发出提醒。
func (s *AdminNotificationService) NotifyBalanceChange(notice AdminBalanceNotice) {
	if s == nil {
		return
	}
	s.runAsync(func(ctx context.Context) {
		settings, err := s.GetSettings(ctx)
		if err != nil {
			slog.Warn("admin notification settings unavailable; skip balance notice", "error", err)
			return
		}
		if !settings.Enabled || !settings.RechargeEnabled {
			return
		}
		eventID := WebhookEventAdminBalanceAdjusted + ":" + uuid.NewString()
		now := time.Now().UTC()
		if settings.WebhookEnabled {
			s.enqueueWebhook(ctx, eventID, WebhookEventAdminBalanceAdjusted, map[string]any{
				"id": eventID, "event": WebhookEventAdminBalanceAdjusted, "created_at": now,
				"data": map[string]any{
					"user_id":        notice.UserID,
					"user_email":     notice.UserEmail,
					"user_name":      notice.UserName,
					"operation":      notice.Operation,
					"amount":         notice.After - notice.Before,
					"balance_before": notice.Before,
					"balance_after":  notice.After,
					"actor_admin_id": notice.ActorID,
					"actor_email":    notice.ActorEmail,
					"notes":          notice.Notes,
					"ip":             notice.IP,
					"user_agent":     notice.UserAgent,
					"adjusted_at":    now,
				},
			})
		}
		if settings.EmailEnabled {
			s.sendEmails(ctx, settings, NotificationEmailEventAdminBalanceAdjusted, eventID, map[string]string{
				"target_user_id":    strconv.FormatInt(notice.UserID, 10),
				"target_email":      notice.UserEmail,
				"target_name":       notice.UserName,
				"operation":         notice.Operation,
				"adjustment_amount": formatAdminNotificationAmount(notice.After - notice.Before),
				"balance_before":    formatAdminNotificationAmount(notice.Before),
				"balance_after":     formatAdminNotificationAmount(notice.After),
				"actor_id":          strconv.FormatInt(notice.ActorID, 10),
				"actor_email":       notice.ActorEmail,
				"notes":             notice.Notes,
				"adjusted_at":       now.Format("2006-01-02 15:04:05"),
				"ip":                notice.IP,
			})
		}
	})
}

type adminNotificationLoginRecord struct {
	IPPrefix    string    `json:"ip_prefix"`
	IP          string    `json:"ip"`
	LastSeenAt  time.Time `json:"last_seen_at"`
	LastAlertAt time.Time `json:"last_alert_at,omitempty"`
}

// HandleAdminLogin 记录管理员上次登录网络段，并在网络段变化时发出提醒。
// 该方法是同步的（只读写一条设置），真正的发送在后台完成。
func (s *AdminNotificationService) HandleAdminLogin(ctx context.Context, notice AdminLoginNotice) {
	if s == nil || s.settings == nil || notice.UserID <= 0 {
		return
	}
	currentPrefix := adminNotificationIPPrefix(notice.IP)
	if currentPrefix == "" {
		return
	}
	key := adminNotificationLastLoginKeyPrefix + strconv.FormatInt(notice.UserID, 10)
	var previous adminNotificationLoginRecord
	if raw, err := s.settings.GetValue(ctx, key); err == nil && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &previous)
	}

	isNewLocation := previous.IPPrefix != "" && previous.IPPrefix != currentPrefix
	now := time.Now().UTC()
	shouldAlert := isNewLocation && (previous.LastAlertAt.IsZero() || now.Sub(previous.LastAlertAt) >= adminNotificationLoginAlertCooldown)

	record := adminNotificationLoginRecord{
		IPPrefix:    currentPrefix,
		IP:          notice.IP,
		LastSeenAt:  now,
		LastAlertAt: previous.LastAlertAt,
	}
	if shouldAlert {
		record.LastAlertAt = now
	}
	if raw, err := json.Marshal(record); err == nil {
		if err := s.settings.Set(ctx, key, string(raw)); err != nil {
			slog.Warn("admin notification login record could not be saved", "user_id", notice.UserID, "error", err)
		}
	}
	if !shouldAlert {
		return
	}

	s.runAsync(func(asyncCtx context.Context) {
		settings, err := s.GetSettings(asyncCtx)
		if err != nil {
			slog.Warn("admin notification settings unavailable; skip login notice", "error", err)
			return
		}
		if !settings.Enabled || !settings.LoginEnabled {
			return
		}
		eventID := WebhookEventAdminLoginNewLocation + ":" + uuid.NewString()
		loginTime := now.Format("2006-01-02 15:04:05")
		if settings.WebhookEnabled {
			s.enqueueWebhook(asyncCtx, eventID, WebhookEventAdminLoginNewLocation, map[string]any{
				"id": eventID, "event": WebhookEventAdminLoginNewLocation, "created_at": now,
				"data": map[string]any{
					"user_id":           notice.UserID,
					"email":             notice.Email,
					"username":          notice.Username,
					"login_ip":          notice.IP,
					"previous_ip":       previous.IP,
					"location":          currentPrefix,
					"previous_location": previous.IPPrefix,
					"login_time":        now,
					"user_agent":        notice.UserAgent,
					"login_method":      "web",
				},
			})
		}
		if settings.EmailEnabled {
			s.sendEmails(asyncCtx, settings, NotificationEmailEventAdminLoginNewLocation, eventID, map[string]string{
				"account_email": notice.Email,
				"account_name":  notice.Username,
				"login_ip":      notice.IP,
				"previous_ip":   previous.IP,
				"location":      currentPrefix,
				"login_time":    loginTime,
				"login_method":  "web",
				"user_agent":    notice.UserAgent,
			})
		}
	})
}

func (s *AdminNotificationService) enqueueWebhook(ctx context.Context, eventID, eventType string, payload map[string]any) {
	if s.webhook == nil {
		return
	}
	if _, err := s.webhook.EnqueueEvent(ctx, eventID, eventType, 0, payload); err != nil {
		slog.Warn("admin notification webhook enqueue failed", "event", eventType, "error", err)
	}
}

func (s *AdminNotificationService) sendEmails(ctx context.Context, settings *AdminNotificationSettings, event, sourceID string, variables map[string]string) {
	if s.email == nil || settings == nil || len(settings.EmailRecipients) == 0 {
		return
	}
	for _, recipient := range settings.EmailRecipients {
		err := s.email.Send(ctx, NotificationEmailSendInput{
			Event:          event,
			RecipientEmail: recipient,
			RecipientName:  adminNotificationRecipientName(recipient),
			SourceType:     "admin_notification",
			SourceID:       sourceID,
			Variables:      variables,
		})
		if err != nil {
			slog.Warn("admin notification email failed", "event", event, "error", err)
		}
	}
}

func (s *AdminNotificationService) runAsync(fn func(context.Context)) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		fn(ctx)
	}()
}

func adminNotificationRecipientName(addr string) string {
	if parsed, err := mail.ParseAddress(addr); err == nil && strings.TrimSpace(parsed.Name) != "" {
		return parsed.Name
	}
	if at := strings.IndexByte(addr, '@'); at > 0 {
		return addr[:at]
	}
	return addr
}

func normalizeAdminNotificationRecipients(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		for _, part := range strings.FieldsFunc(value, func(r rune) bool {
			return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' '
		}) {
			recipient := strings.TrimSpace(part)
			if recipient == "" {
				continue
			}
			key := strings.ToLower(recipient)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, recipient)
		}
	}
	return out
}

func formatAdminNotificationAmount(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64)
}

// adminNotificationIPPrefix 把 IP 归一化成 /24（IPv4）或 /48（IPv6）网络段，
// 作为“地点”的轻量近似：同一运营商出口内的 IP 切换不告警，跨网络段才告警。
func adminNotificationIPPrefix(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	var prefix netip.Prefix
	if addr.Is4() {
		prefix, err = addr.Prefix(24)
	} else {
		prefix, err = addr.Prefix(48)
	}
	if err != nil {
		return ""
	}
	return prefix.Masked().String()
}

