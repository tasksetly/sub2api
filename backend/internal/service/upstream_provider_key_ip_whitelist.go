package service

import (
	"context"
	"fmt"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	ippkg "github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"golang.org/x/sync/errgroup"
)

const (
	// 默认并发数 = 上游数量 × 2；显式设置时允许的上限。
	upstreamKeyWhitelistDefaultMultiplier = 2
	upstreamKeyWhitelistMaxConcurrency    = 64
	upstreamKeyListPageSize               = 100
	upstreamKeyListMaxPages               = 100
	upstreamKeyWhitelistMaxErrors         = 20
)

// UpstreamKeyIPWhitelistInput 是批量把 IP 追加到上游全部 Key 白名单的入参。
type UpstreamKeyIPWhitelistInput struct {
	IP string
	// Concurrency 为 0 时按上游数量 × 2 计算。
	Concurrency int
}

// UpstreamKeyIPWhitelistProviderResult 是单个上游站点的处理结果。
type UpstreamKeyIPWhitelistProviderResult struct {
	ProviderID   int64    `json:"provider_id"`
	Provider     string   `json:"provider"`
	ProviderType string   `json:"provider_type"`
	Keys         int      `json:"keys"`
	Updated      int      `json:"updated"`
	Skipped      int      `json:"skipped"`
	Failed       int      `json:"failed"`
	Errors       []string `json:"errors,omitempty"`
	Error        string   `json:"error,omitempty"`
}

// UpstreamKeyIPWhitelistResult 是批量设置上游 Key 白名单的结果。
type UpstreamKeyIPWhitelistResult struct {
	IP          string                                 `json:"ip"`
	Concurrency int                                    `json:"concurrency"`
	Keys        int                                    `json:"keys"`
	Updated     int                                    `json:"updated"`
	Skipped     int                                    `json:"skipped"`
	Failed      int                                    `json:"failed"`
	Providers   []UpstreamKeyIPWhitelistProviderResult `json:"providers"`
}

type upstreamKeyWhitelistTask struct {
	providerIndex int
	token         string
	keyID         int64
	keyName       string
	whitelist     []string
	newAPIToken   UpstreamNewAPIToken
}

type upstreamKeyWhitelistOutcome struct {
	providerIndex int
	status        int // 0 skipped, 1 updated, 2 failed
	err           error
}

func normalizeUpstreamKeyWhitelistIP(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", infraerrors.BadRequest(
			"UPSTREAM_KEY_WHITELIST_IP_REQUIRED", "ip is required",
		)
	}
	if !ippkg.ValidateIPPattern(value) {
		return "", infraerrors.BadRequest(
			"UPSTREAM_KEY_WHITELIST_IP_INVALID", "invalid IP or CIDR pattern",
		)
	}
	return value, nil
}

func resolveUpstreamKeyWhitelistConcurrency(requested, providerCount int) (int, error) {
	if requested < 0 {
		return 0, infraerrors.BadRequest(
			"UPSTREAM_KEY_WHITELIST_CONCURRENCY_INVALID", "concurrency must be positive",
		)
	}
	if requested == 0 {
		requested = providerCount * upstreamKeyWhitelistDefaultMultiplier
		if requested < 1 {
			requested = 1
		}
		if requested > upstreamKeyWhitelistMaxConcurrency {
			requested = upstreamKeyWhitelistMaxConcurrency
		}
	}
	if requested > upstreamKeyWhitelistMaxConcurrency {
		return 0, infraerrors.BadRequest(
			"UPSTREAM_KEY_WHITELIST_CONCURRENCY_INVALID",
			fmt.Sprintf("concurrency must not exceed %d", upstreamKeyWhitelistMaxConcurrency),
		)
	}
	return requested, nil
}

// AddIPToUpstreamKeysWhitelist 把指定 IP 追加到所有上游账号下全部 API Key 的白名单。
//
// 已有白名单条目会保留，已经包含该 IP 的 Key 直接跳过。处理顺序按站点轮询
// 交错排列（A1,B1,A2,B2...）后按并发数分批，优先让同一批请求落在不同站点上，
// 同一站点尽量不在同一批里重复出现，降低并发触发的上游限流。
func (s *UpstreamProviderService) AddIPToUpstreamKeysWhitelist(
	ctx context.Context, input UpstreamKeyIPWhitelistInput,
) (*UpstreamKeyIPWhitelistResult, error) {
	ip, err := normalizeUpstreamKeyWhitelistIP(input.IP)
	if err != nil {
		return nil, err
	}
	providers, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list upstream providers: %w", err)
	}
	concurrency, err := resolveUpstreamKeyWhitelistConcurrency(input.Concurrency, len(providers))
	if err != nil {
		return nil, err
	}

	result := &UpstreamKeyIPWhitelistResult{
		IP:          ip,
		Concurrency: concurrency,
		Providers:   make([]UpstreamKeyIPWhitelistProviderResult, len(providers)),
	}
	for i := range providers {
		result.Providers[i] = UpstreamKeyIPWhitelistProviderResult{
			ProviderID:   providers[i].ID,
			Provider:     providers[i].Name,
			ProviderType: providers[i].ProviderType,
		}
	}

	// 阶段一：每个站点只由一个 goroutine 拉取 Key 列表（含登录/续期），
	// 站点之间互不影响，单站点内部串行分页。
	perProviderTasks := make([][]upstreamKeyWhitelistTask, len(providers))
	var listGroup errgroup.Group
	for i := range providers {
		i := i
		provider := &providers[i]
		listGroup.Go(func() error {
			tasks, listErr := s.prepareUpstreamKeyWhitelistTasks(ctx, provider)
			if listErr != nil {
				result.Providers[i].Error = listErr.Error()
				return nil
			}
			for t := range tasks {
				tasks[t].providerIndex = i
			}
			perProviderTasks[i] = tasks
			result.Providers[i].Keys = len(tasks)
			return nil
		})
	}
	_ = listGroup.Wait()

	// 阶段二：按站点轮询交错，再按并发数分批处理。
	ordered := interleaveUpstreamKeyWhitelistTasks(perProviderTasks)
	for start := 0; start < len(ordered); start += concurrency {
		end := start + concurrency
		if end > len(ordered) {
			end = len(ordered)
		}
		batch := ordered[start:end]
		outcomes := make([]upstreamKeyWhitelistOutcome, len(batch))
		var batchGroup errgroup.Group
		for j := range batch {
			j := j
			task := batch[j]
			provider := &providers[task.providerIndex]
			batchGroup.Go(func() error {
				outcome := s.applyUpstreamKeyWhitelistTask(ctx, provider, task, ip)
				outcomes[j] = outcome
				return nil
			})
		}
		_ = batchGroup.Wait()
		for _, outcome := range outcomes {
			providerResult := &result.Providers[outcome.providerIndex]
			switch outcome.status {
			case 1:
				providerResult.Updated++
			case 2:
				providerResult.Failed++
				if outcome.err != nil && len(providerResult.Errors) < upstreamKeyWhitelistMaxErrors {
					providerResult.Errors = append(providerResult.Errors, outcome.err.Error())
				}
			default:
				providerResult.Skipped++
			}
		}
	}

	for i := range result.Providers {
		result.Keys += result.Providers[i].Keys
		result.Updated += result.Providers[i].Updated
		result.Skipped += result.Providers[i].Skipped
		result.Failed += result.Providers[i].Failed
	}
	return result, nil
}

// prepareUpstreamKeyWhitelistTasks 获取上游凭据并分页拉取全部 Key。
func (s *UpstreamProviderService) prepareUpstreamKeyWhitelistTasks(
	ctx context.Context, provider *UpstreamProvider,
) ([]upstreamKeyWhitelistTask, error) {
	token, err := s.ensureToken(ctx, provider)
	if err != nil {
		return nil, err
	}
	if provider.ProviderType == UpstreamProviderTypeNewAPI {
		return s.prepareNewAPITokenWhitelistTasks(ctx, provider, token)
	}
	return s.prepareSub2APIKeyWhitelistTasks(ctx, provider, token)
}

func (s *UpstreamProviderService) prepareSub2APIKeyWhitelistTasks(
	ctx context.Context, provider *UpstreamProvider, token string,
) ([]upstreamKeyWhitelistTask, error) {
	tasks := make([]upstreamKeyWhitelistTask, 0)
	var total int64
	for page := 1; page <= upstreamKeyListMaxPages; page++ {
		keys, pageTotal, err := s.client.ListAPIKeys(ctx, provider.BaseURL, token, page, upstreamKeyListPageSize)
		if err != nil {
			return nil, err
		}
		if page == 1 {
			total = pageTotal
		}
		for _, key := range keys {
			tasks = append(tasks, upstreamKeyWhitelistTask{
				token:     token,
				keyID:     key.ID,
				keyName:   key.Name,
				whitelist: key.IPWhitelist,
			})
		}
		if len(keys) == 0 {
			break
		}
		if total > 0 && int64(len(tasks)) >= total {
			break
		}
		if page == upstreamKeyListMaxPages {
			return nil, fmt.Errorf("upstream key list exceeded %d pages", upstreamKeyListMaxPages)
		}
	}
	if total > 0 && int64(len(tasks)) < total {
		return nil, fmt.Errorf("upstream key list incomplete: got %d of %d", len(tasks), total)
	}
	return tasks, nil
}

func (s *UpstreamProviderService) prepareNewAPITokenWhitelistTasks(
	ctx context.Context, provider *UpstreamProvider, token string,
) ([]upstreamKeyWhitelistTask, error) {
	if !isNewAPIDashboardToken(token) {
		return nil, fmt.Errorf("NewAPI requires a dashboard PAT with access to token management")
	}
	tasks := make([]upstreamKeyWhitelistTask, 0)
	var total int64
	for page := 1; page <= upstreamKeyListMaxPages; page++ {
		tokens, pageTotal, err := s.client.ListNewAPITokens(ctx, provider.BaseURL, token, page, upstreamKeyListPageSize)
		if err != nil {
			return nil, err
		}
		if page == 1 {
			total = pageTotal
		}
		for _, item := range tokens {
			tasks = append(tasks, upstreamKeyWhitelistTask{
				token:       token,
				keyID:       item.ID,
				keyName:     item.Name,
				newAPIToken: item,
			})
		}
		if len(tokens) == 0 {
			break
		}
		if total > 0 && int64(len(tasks)) >= total {
			break
		}
		if page == upstreamKeyListMaxPages {
			return nil, fmt.Errorf("NewAPI token list exceeded %d pages", upstreamKeyListMaxPages)
		}
	}
	if total > 0 && int64(len(tasks)) < total {
		return nil, fmt.Errorf("NewAPI token list incomplete: got %d of %d", len(tasks), total)
	}
	return tasks, nil
}

// interleaveUpstreamKeyWhitelistTasks 按站点轮询交错：A1, B1, C1, A2, B2, C2...
// 相邻任务尽量来自不同站点，分到同一批时就不会集中在单个站点上。
func interleaveUpstreamKeyWhitelistTasks(groups [][]upstreamKeyWhitelistTask) []upstreamKeyWhitelistTask {
	total := 0
	for _, group := range groups {
		total += len(group)
	}
	ordered := make([]upstreamKeyWhitelistTask, 0, total)
	cursors := make([]int, len(groups))
	for len(ordered) < total {
		progressed := false
		for i := range groups {
			if cursors[i] >= len(groups[i]) {
				continue
			}
			ordered = append(ordered, groups[i][cursors[i]])
			cursors[i]++
			progressed = true
		}
		if !progressed {
			break
		}
	}
	return ordered
}

func (s *UpstreamProviderService) applyUpstreamKeyWhitelistTask(
	ctx context.Context, provider *UpstreamProvider, task upstreamKeyWhitelistTask, ip string,
) upstreamKeyWhitelistOutcome {
	outcome := upstreamKeyWhitelistOutcome{providerIndex: task.providerIndex}
	if provider.ProviderType == UpstreamProviderTypeNewAPI {
		existing := splitNewAPIAllowIPs(task.newAPIToken.AllowIps)
		if containsTrimmed(existing, ip) {
			outcome.status = 0
			return outcome
		}
		next := append(existing, ip)
		if err := s.client.UpdateNewAPITokenAllowIPs(
			ctx, provider.BaseURL, task.token, task.newAPIToken, strings.Join(next, "\n"),
		); err != nil {
			outcome.status = 2
			outcome.err = fmt.Errorf("token %s (%d): %w", task.keyName, task.keyID, err)
			return outcome
		}
		outcome.status = 1
		return outcome
	}

	if containsTrimmed(task.whitelist, ip) {
		outcome.status = 0
		return outcome
	}
	next := make([]string, 0, len(task.whitelist)+1)
	next = append(next, task.whitelist...)
	next = append(next, ip)
	if err := s.client.UpdateAPIKeyIPWhitelist(ctx, provider.BaseURL, task.token, task.keyID, next); err != nil {
		outcome.status = 2
		outcome.err = fmt.Errorf("key %s (%d): %w", task.keyName, task.keyID, err)
		return outcome
	}
	outcome.status = 1
	return outcome
}

func containsTrimmed(values []string, target string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == target {
			return true
		}
	}
	return false
}

// splitNewAPIAllowIPs 兼容 NewAPI 的换行分隔与逗号分隔两种历史写法。
func splitNewAPIAllowIPs(raw *string) []string {
	if raw == nil {
		return nil
	}
	cleaned := strings.ReplaceAll(*raw, " ", "")
	cleaned = strings.NewReplacer(",", "\n", "\r", "\n").Replace(cleaned)
	values := make([]string, 0)
	for _, line := range strings.Split(cleaned, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			values = append(values, line)
		}
	}
	return values
}
