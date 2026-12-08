package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
)

const (
	// SettingKeyUserJWTIPWhitelistPrefix 保存用户级 JWT（面板会话）IP 白名单。
	// 这是“个人资料 - 安全设置”的账户级限制，只作用于 JWT 认证的面板请求；
	// API Key 网关请求走独立的 api_key_auth 中间件，不受影响。
	SettingKeyUserJWTIPWhitelistPrefix = "user_jwt_ip_whitelist:"

	userJWTIPWhitelistMaxRules = 100

	// userJWTIPWhitelistCacheTTL 是账户白名单的进程内缓存时长。JWT 中间件每个请求
	// 都会校验一次，缓存把数据库读取从“每请求一次”降到“每实例每用户每 10 分钟一次”。
	// 保存白名单会立即失效本实例缓存；多实例部署时其他实例最多延迟一个 TTL（10 分钟）生效，
	// 需要跨实例即时生效时应改为 Redis 共享缓存或调小该值。
	userJWTIPWhitelistCacheTTL = 10 * time.Minute
	// userJWTIPWhitelistCacheMaxEntries 限制缓存条目数，超出后先清理过期条目。
	userJWTIPWhitelistCacheMaxEntries = 4096
)

// jwtIPWhitelistCacheEntry 是 IsJWTIPAllowed 使用的短 TTL 缓存条目。
type jwtIPWhitelistCacheEntry struct {
	whitelist *UserJWTIPWhitelist
	expiresAt time.Time
}

var (
	ErrJWTIPNotAllowed           = infraerrors.Forbidden("IP_NOT_ALLOWED", "current IP is not allowed by the account IP whitelist")
	ErrJWTIPWhitelistUnavailable = infraerrors.ServiceUnavailable("IP_WHITELIST_UNAVAILABLE", "account IP whitelist could not be verified, please retry")
	// ErrJWTIPWhitelistInvalid 表示提交的 IP/CIDR 规则格式非法。
	ErrJWTIPWhitelistInvalid = infraerrors.BadRequest("IP_WHITELIST_INVALID", "invalid IP or CIDR pattern")
	// ErrJWTIPWhitelistTooMany 表示规则条数超限。
	ErrJWTIPWhitelistTooMany = infraerrors.BadRequest("IP_WHITELIST_TOO_MANY", "too many IP whitelist rules")
	// ErrJWTIPWhitelistLockout 表示保存后当前 IP 将无法访问面板，拒绝保存。
	ErrJWTIPWhitelistLockout = infraerrors.BadRequest(
		"IP_WHITELIST_LOCKS_OUT_CURRENT_IP",
		"the whitelist does not include the current IP; saving it would lock this account out",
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

// fetchJWTIPWhitelist 从设置表读取白名单（不走缓存），用于设置页展示与缓存回填。
func (s *UserService) fetchJWTIPWhitelist(ctx context.Context, userID int64) (*UserJWTIPWhitelist, error) {
	if s == nil {
		return fetchJWTIPWhitelist(ctx, nil, userID)
	}
	return fetchJWTIPWhitelist(ctx, s.settingRepo, userID)
}

func fetchJWTIPWhitelist(ctx context.Context, repo SettingRepository, userID int64) (*UserJWTIPWhitelist, error) {
	result := &UserJWTIPWhitelist{Rules: []string{}}
	if repo == nil || userID <= 0 {
		return result, nil
	}
	raw, err := repo.GetValue(ctx, userJWTIPWhitelistKey(userID))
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

// GetJWTIPWhitelist 读取当前账户的 JWT IP 白名单（设置页读最新值，不走缓存）。
func (s *UserService) GetJWTIPWhitelist(ctx context.Context, userID int64) (*UserJWTIPWhitelist, error) {
	return s.fetchJWTIPWhitelist(ctx, userID)
}

// loadJWTIPWhitelistCached 供每个 JWT 请求调用：命中未过期的进程内缓存时不再查库。
func (s *UserService) loadJWTIPWhitelistCached(ctx context.Context, userID int64) (*UserJWTIPWhitelist, error) {
	now := time.Now()
	s.jwtIPWhitelistMu.RLock()
	entry, cached := s.jwtIPWhitelistCache[userID]
	s.jwtIPWhitelistMu.RUnlock()
	if cached && now.Before(entry.expiresAt) {
		return entry.whitelist, nil
	}

	whitelist, err := s.fetchJWTIPWhitelist(ctx, userID)
	if err != nil {
		return nil, err
	}

	s.jwtIPWhitelistMu.Lock()
	if s.jwtIPWhitelistCache == nil {
		s.jwtIPWhitelistCache = make(map[int64]jwtIPWhitelistCacheEntry)
	}
	if len(s.jwtIPWhitelistCache) >= userJWTIPWhitelistCacheMaxEntries {
		for id, item := range s.jwtIPWhitelistCache {
			if now.After(item.expiresAt) {
				delete(s.jwtIPWhitelistCache, id)
			}
		}
	}
	// 清理后仍然满额时只回落到查库，避免缓存无界增长。
	if len(s.jwtIPWhitelistCache) < userJWTIPWhitelistCacheMaxEntries {
		s.jwtIPWhitelistCache[userID] = jwtIPWhitelistCacheEntry{
			whitelist: whitelist,
			expiresAt: now.Add(userJWTIPWhitelistCacheTTL),
		}
	}
	s.jwtIPWhitelistMu.Unlock()
	return whitelist, nil
}

// invalidateJWTIPWhitelistCache 在保存后立即让本实例的下一次校验读到新配置。
func (s *UserService) invalidateJWTIPWhitelistCache(userID int64) {
	s.jwtIPWhitelistMu.Lock()
	delete(s.jwtIPWhitelistCache, userID)
	s.jwtIPWhitelistMu.Unlock()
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
	// 保存后立即失效本实例缓存，下一次 JWT 校验即按新配置执行。
	s.invalidateJWTIPWhitelistCache(userID)
	return &UserJWTIPWhitelist{Enabled: input.Enabled, Rules: rules}, nil
}

// IsJWTIPAllowed 判断 clientIP 是否允许以 JWT 身份访问面板。
// 返回值：(是否允许, 读取失败时的错误)。未配置白名单时始终允许。
func (s *UserService) IsJWTIPAllowed(ctx context.Context, userID int64, clientIP string) (bool, error) {
	if s == nil || s.settingRepo == nil {
		return true, nil
	}
	whitelist, err := s.loadJWTIPWhitelistCached(ctx, userID)
	if err != nil {
		return false, err
	}
	return whitelist.allows(clientIP), nil
}

func (w *UserJWTIPWhitelist) allows(clientIP string) bool {
	if w == nil || !w.Enabled || len(w.Rules) == 0 {
		return true
	}
	allowed, _ := ip.CheckIPRestrictionWithCompiledRules(clientIP, ip.CompileIPRules(w.Rules), nil)
	return allowed
}

// CheckLoginIP checks the latest rules when issuing or refreshing a panel session.
func (s *AuthService) CheckLoginIP(ctx context.Context, userID int64) error {
	clientIP, fromAuthRequest := ctx.Value(ctxkey.ClientIP).(string)
	if !fromAuthRequest || s.settingService == nil {
		return nil
	}
	whitelist, err := fetchJWTIPWhitelist(ctx, s.settingService.settingRepo, userID)
	if err != nil {
		return ErrJWTIPWhitelistUnavailable.WithCause(err)
	}
	if !whitelist.allows(clientIP) {
		return ErrJWTIPNotAllowed
	}
	return nil
}
