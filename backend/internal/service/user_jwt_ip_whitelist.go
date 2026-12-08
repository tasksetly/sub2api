package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
)

const (
	// SettingKeyUserJWTIPWhitelistPrefix 保存用户级 JWT（面板会话）IP 白名单。
	// 这是“个人资料 - 安全设置”的账户级限制，只作用于 JWT 认证的面板请求；
	// API Key 网关请求走独立的 api_key_auth 中间件，不受影响。
	SettingKeyUserJWTIPWhitelistPrefix = "user_jwt_ip_whitelist:"

	userJWTIPWhitelistMaxRules = 100
)

var (
	// ErrJWTIPNotAllowed 表示当前请求 IP 不在账户 JWT 白名单内。
	ErrJWTIPNotAllowed = infraerrors.Forbidden("IP_NOT_ALLOWED", "current IP is not allowed by the account IP whitelist")
	// ErrJWTIPWhitelistInvalid 表示提交的 IP/CIDR 规则格式非法。
	ErrJWTIPWhitelistInvalid = infraerrors.BadRequest("IP_WHITELIST_INVALID", "invalid IP or CIDR pattern")
	// ErrJWTIPWhitelistTooMany 表示规则条数超限。
	ErrJWTIPWhitelistTooMany = infraerrors.BadRequest("IP_WHITELIST_TOO_MANY", "too many IP whitelist rules")
	// ErrJWTIPWhitelistLockout 表示保存后当前 IP 将无法访问面板，拒绝保存。
	ErrJWTIPWhitelistLockout = infraerrors.BadRequest(
		"IP_WHITELIST_LOCKS_OUT_CURRENT_IP",
		"the whitelist does not include the current IP; saving it would lock this account out",
	)
	// ErrJWTIPWhitelistUnavailable 表示无法读取白名单配置，出于安全考虑拒绝 JWT 请求。
	ErrJWTIPWhitelistUnavailable = infraerrors.ServiceUnavailable(
		"IP_WHITELIST_UNAVAILABLE",
		"account IP whitelist could not be verified, please retry",
	)
)

// UserJWTIPWhitelist 是账户级 JWT IP 白名单配置。
// Enabled=false 或 Rules 为空时不限制访问。
type UserJWTIPWhitelist struct {
	Enabled bool     `json:"enabled"`
	Rules   []string `json:"rules"`
}

// UserJWTIPWhitelistUpdate 是保存白名单的入参。
type UserJWTIPWhitelistUpdate struct {
	Enabled bool     `json:"enabled"`
	Rules   []string `json:"rules"`
}

func userJWTIPWhitelistKey(userID int64) string {
	return SettingKeyUserJWTIPWhitelistPrefix + strconv.FormatInt(userID, 10)
}

// normalizeJWTIPWhitelistRules 去空白、去重并保留用户提交顺序。
func normalizeJWTIPWhitelistRules(rules []string) []string {
	out := make([]string, 0, len(rules))
	seen := make(map[string]struct{}, len(rules))
	for _, rule := range rules {
		normalized := strings.TrimSpace(rule)
		if normalized == "" {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out
}

// GetJWTIPWhitelist 读取当前账户的 JWT IP 白名单。
func (s *UserService) GetJWTIPWhitelist(ctx context.Context, userID int64) (*UserJWTIPWhitelist, error) {
	result := &UserJWTIPWhitelist{Rules: []string{}}
	if s == nil || s.settingRepo == nil || userID <= 0 {
		return result, nil
	}
	raw, err := s.settingRepo.GetValue(ctx, userJWTIPWhitelistKey(userID))
	if err != nil {
		if errors.Is(err, ErrSettingNotFound) {
			return result, nil
		}
		return nil, err
	}
	stored := UserJWTIPWhitelist{}
	if strings.TrimSpace(raw) != "" {
		if jsonErr := json.Unmarshal([]byte(raw), &stored); jsonErr != nil {
			slog.Warn("user JWT IP whitelist setting is invalid", "user_id", userID, "error", jsonErr)
			return result, nil
		}
	}
	result.Enabled = stored.Enabled
	result.Rules = normalizeJWTIPWhitelistRules(stored.Rules)
	if result.Rules == nil {
		result.Rules = []string{}
	}
	return result, nil
}

// UpdateJWTIPWhitelist 保存白名单。currentIP 由 handler 从请求中取出，
// 用于阻止把当前 IP 排除在外的配置（否则保存后本人立即无法访问面板）。
func (s *UserService) UpdateJWTIPWhitelist(
	ctx context.Context,
	userID int64,
	input UserJWTIPWhitelistUpdate,
	currentIP string,
) (*UserJWTIPWhitelist, error) {
	if s == nil || s.settingRepo == nil {
		return nil, ErrServiceUnavailable
	}
	rules := normalizeJWTIPWhitelistRules(input.Rules)
	if len(rules) > userJWTIPWhitelistMaxRules {
		return nil, ErrJWTIPWhitelistTooMany
	}
	if invalid := ip.ValidateIPPatterns(rules); len(invalid) > 0 {
		return nil, ErrJWTIPWhitelistInvalid.WithMetadata(map[string]string{"invalid_rules": strings.Join(invalid, ",")})
	}
	if input.Enabled && len(rules) > 0 {
		allowed, _ := ip.CheckIPRestrictionWithCompiledRules(currentIP, ip.CompileIPRules(rules), nil)
		if !allowed {
			return nil, ErrJWTIPWhitelistLockout
		}
	}
	payload, err := json.Marshal(UserJWTIPWhitelist{Enabled: input.Enabled, Rules: rules})
	if err != nil {
		return nil, err
	}
	if err := s.settingRepo.Set(ctx, userJWTIPWhitelistKey(userID), string(payload)); err != nil {
		return nil, err
	}
	return &UserJWTIPWhitelist{Enabled: input.Enabled, Rules: rules}, nil
}

// IsJWTIPAllowed 判断 clientIP 是否允许以 JWT 身份访问面板。
// 返回值：(是否允许, 读取失败时的错误)。未配置白名单时始终允许。
func (s *UserService) IsJWTIPAllowed(ctx context.Context, userID int64, clientIP string) (bool, error) {
	if s == nil || s.settingRepo == nil {
		return true, nil
	}
	raw, err := s.settingRepo.GetValue(ctx, userJWTIPWhitelistKey(userID))
	if err != nil {
		if errors.Is(err, ErrSettingNotFound) {
			return true, nil
		}
		return false, err
	}
	if strings.TrimSpace(raw) == "" {
		return true, nil
	}
	var stored UserJWTIPWhitelist
	if jsonErr := json.Unmarshal([]byte(raw), &stored); jsonErr != nil {
		// 配置损坏（仅本服务写入）时按“未启用”处理，避免把账户锁死。
		slog.Warn("user JWT IP whitelist setting is invalid; allowing request", "user_id", userID, "error", jsonErr)
		return true, nil
	}
	if !stored.Enabled {
		return true, nil
	}
	rules := normalizeJWTIPWhitelistRules(stored.Rules)
	if len(rules) == 0 {
		return true, nil
	}
	allowed, _ := ip.CheckIPRestrictionWithCompiledRules(clientIP, ip.CompileIPRules(rules), nil)
	return allowed, nil
}
