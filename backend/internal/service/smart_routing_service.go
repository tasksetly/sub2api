package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

const (
	smartRoutingLogScope        = "service.smart_routing"
	smartRoutingTickLockKey     = "smart_routing:tick"
	smartRoutingTickLockTTL     = 15 * time.Minute
	smartRoutingTickTimeout     = 12 * time.Minute
	smartRoutingProbeTimeout    = 90 * time.Second
	smartRoutingRefreshInterval = 30 * time.Second
	smartRoutingKeepResults     = 30
	smartRoutingErrorMaxLen     = 500
	// 探测成功率按指数衰减加权，越近的结果权重越高。
	smartRoutingProbeDecay = 0.85
	// 请求错误率放大系数：错误率 25% 时错误分为 0。
	smartRoutingErrorPenalty = 4.0
)

var ErrSmartRoutingProbeRunning = errors.New("smart routing probe already running for this account")

// SmartRoutingService 负责智能路由的配置、定时探测、评分汇总和进程内快照刷新。
type SmartRoutingService struct {
	repo        SmartRoutingRepository
	settingRepo SettingRepository
	accountRepo AccountRepository
	accountTest *AccountTestService
	// 可选依赖：并发服务用于跳过满载账号的探测；OpenAI 网关用于读取 OAuth 调度倍率。
	concurrency   *ConcurrencyService
	openAIGateway *OpenAIGatewayService

	cfg        *config.Config
	lockCache  LeaderLockCache
	db         *sql.DB
	instanceID string

	cron      *cron.Cron
	stopCh    chan struct{}
	startOnce sync.Once
	stopOnce  sync.Once

	// probing 记录正在探测的账号，手动探测与定时探测互斥，避免并发覆盖失败计数。
	probingMu sync.Mutex
	probing   map[int64]struct{}
}

func NewSmartRoutingService(
	repo SmartRoutingRepository,
	settingRepo SettingRepository,
	accountRepo AccountRepository,
	accountTest *AccountTestService,
	cfg *config.Config,
	lockCache LeaderLockCache,
	db *sql.DB,
) *SmartRoutingService {
	return &SmartRoutingService{
		repo:        repo,
		settingRepo: settingRepo,
		accountRepo: accountRepo,
		accountTest: accountTest,
		cfg:         cfg,
		lockCache:   lockCache,
		db:          db,
		instanceID:  uuid.NewString(),
		stopCh:      make(chan struct{}),
		probing:     map[int64]struct{}{},
	}
}

// SetRuntimeDeps 注入可选的运行时依赖（装配时调用）。
func (s *SmartRoutingService) SetRuntimeDeps(concurrency *ConcurrencyService, openAIGateway *OpenAIGatewayService) {
	if s == nil {
		return
	}
	s.concurrency = concurrency
	s.openAIGateway = openAIGateway
}

// Start 启动：每个实例每 30 秒刷新快照；每分钟一次的探测/评分由分布式锁保证单实例执行。
func (s *SmartRoutingService) Start() {
	if s == nil {
		return
	}
	s.startOnce.Do(func() {
		go s.refreshLoop()
		loc := time.Local
		if s.cfg != nil {
			if parsed, err := time.LoadLocation(s.cfg.Timezone); err == nil && parsed != nil {
				loc = parsed
			}
		}
		c := cron.New(cron.WithParser(scheduledTestCronParser), cron.WithLocation(loc))
		if _, err := c.AddFunc("* * * * *", s.runTick); err != nil {
			logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] not started: %v", err)
			return
		}
		s.cron = c
		s.cron.Start()
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] started")
	})
}

func (s *SmartRoutingService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stopCh)
		if s.cron != nil {
			ctx := s.cron.Stop()
			select {
			case <-ctx.Done():
			case <-time.After(3 * time.Second):
				logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] cron stop timed out")
			}
		}
	})
}

func (s *SmartRoutingService) refreshLoop() {
	s.refreshSnapshot(context.Background())
	ticker := time.NewTicker(smartRoutingRefreshInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.refreshSnapshot(context.Background())
		}
	}
}

func (s *SmartRoutingService) refreshSnapshot(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] load config failed: %v", err)
		return
	}
	var briefs []SmartRoutingScoreBrief
	if cfg.Enabled && len(cfg.GroupIDs) > 0 {
		briefs, err = s.repo.ListScoreBrief(ctx)
		if err != nil {
			logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] load scores failed: %v", err)
			return
		}
	}
	storeSmartRoutingSnapshot(cfg, briefs)
}

// ---------------------------------------------------------------------------
// 配置
// ---------------------------------------------------------------------------

func (s *SmartRoutingService) GetConfig(ctx context.Context) (SmartRoutingConfig, error) {
	raw, err := s.settingRepo.GetValue(ctx, SettingKeySmartRoutingConfig)
	if err != nil {
		if errors.Is(err, ErrSettingNotFound) {
			return DefaultSmartRoutingConfig(), nil
		}
		return DefaultSmartRoutingConfig(), err
	}
	return parseSmartRoutingConfig(raw)
}

func (s *SmartRoutingService) SaveConfig(ctx context.Context, cfg SmartRoutingConfig) (SmartRoutingConfig, error) {
	cfg = cfg.Normalize()
	payload, err := json.Marshal(cfg)
	if err != nil {
		return cfg, err
	}
	if err := s.settingRepo.Set(ctx, SettingKeySmartRoutingConfig, string(payload)); err != nil {
		return cfg, err
	}
	s.refreshSnapshot(ctx)
	return cfg, nil
}

// ---------------------------------------------------------------------------
// 查询
// ---------------------------------------------------------------------------

func (s *SmartRoutingService) ListScores(ctx context.Context, accountIDs []int64) ([]*AccountSmartScore, error) {
	if len(accountIDs) == 0 {
		return []*AccountSmartScore{}, nil
	}
	return s.repo.ListScores(ctx, accountIDs)
}

func (s *SmartRoutingService) ListProbeResults(ctx context.Context, accountID int64, limit int) ([]*SmartProbeResult, error) {
	if limit <= 0 || limit > 100 {
		limit = smartRoutingKeepResults
	}
	return s.repo.ListProbeResults(ctx, accountID, limit)
}

// ProbeAccountNow 立即在后台探测一个账号，完成后重新评分。
func (s *SmartRoutingService) ProbeAccountNow(ctx context.Context, accountID int64) error {
	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return err
	}
	if !s.beginProbe(accountID) {
		return ErrSmartRoutingProbeRunning
	}

	go func() {
		defer s.endProbe(accountID)
		bg, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		cfg, err := s.GetConfig(bg)
		if err != nil {
			logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] manual probe account=%d load config: %v", accountID, err)
			return
		}
		states, err := s.loadStates(bg, []int64{accountID})
		if err != nil {
			logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] manual probe account=%d load state: %v", accountID, err)
			return
		}
		s.probeAccount(bg, cfg, account, states[accountID])
		if accounts, err := s.collectAccounts(bg, cfg); err == nil && len(accounts) > 0 {
			s.scoreAccounts(bg, cfg, accounts)
		}
		s.refreshSnapshot(bg)
	}()
	return nil
}

func (s *SmartRoutingService) beginProbe(accountID int64) bool {
	s.probingMu.Lock()
	defer s.probingMu.Unlock()
	if _, running := s.probing[accountID]; running {
		return false
	}
	s.probing[accountID] = struct{}{}
	return true
}

func (s *SmartRoutingService) endProbe(accountID int64) {
	s.probingMu.Lock()
	delete(s.probing, accountID)
	s.probingMu.Unlock()
}

// ---------------------------------------------------------------------------
// 定时任务
// ---------------------------------------------------------------------------

func (s *SmartRoutingService) runTick() {
	ctx, cancel := context.WithTimeout(context.Background(), smartRoutingTickTimeout)
	defer cancel()

	lockCtx, lockCancel := context.WithTimeout(ctx, 2*time.Second)
	release, ok := tryAcquireSingletonLeaderLock(lockCtx, s.lockCache, s.db, smartRoutingTickLockKey, s.instanceID, smartRoutingTickLockTTL)
	lockCancel()
	if !ok {
		return
	}
	defer release()

	cfg, err := s.GetConfig(ctx)
	if err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] tick load config: %v", err)
		return
	}
	if !cfg.Enabled || len(cfg.GroupIDs) == 0 {
		return
	}
	accounts, err := s.collectAccounts(ctx, cfg)
	if err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] tick collect accounts: %v", err)
		return
	}
	if len(accounts) == 0 {
		return
	}
	s.probeDue(ctx, cfg, accounts)
	s.scoreAccounts(ctx, cfg, accounts)
	s.refreshSnapshot(ctx)
}

// collectAccounts 返回启用智能路由的分组内全部启用账号（去重）。
func (s *SmartRoutingService) collectAccounts(ctx context.Context, cfg SmartRoutingConfig) ([]*Account, error) {
	seen := map[int64]struct{}{}
	out := make([]*Account, 0)
	for _, groupID := range cfg.GroupIDs {
		list, err := s.accountRepo.ListByGroup(ctx, groupID)
		if err != nil {
			return nil, fmt.Errorf("list accounts of group %d: %w", groupID, err)
		}
		for i := range list {
			acc := list[i]
			if _, ok := seen[acc.ID]; ok {
				continue
			}
			seen[acc.ID] = struct{}{}
			out = append(out, &acc)
		}
	}
	return out, nil
}

func (s *SmartRoutingService) loadStates(ctx context.Context, ids []int64) (map[int64]*AccountSmartScore, error) {
	rows, err := s.repo.ListScores(ctx, ids)
	if err != nil {
		return nil, err
	}
	states := make(map[int64]*AccountSmartScore, len(rows))
	for _, row := range rows {
		states[row.AccountID] = row
	}
	return states, nil
}

func (s *SmartRoutingService) probeDue(ctx context.Context, cfg SmartRoutingConfig, accounts []*Account) {
	ids := make([]int64, 0, len(accounts))
	for _, acc := range accounts {
		ids = append(ids, acc.ID)
	}
	states, err := s.loadStates(ctx, ids)
	if err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] load probe states: %v", err)
		return
	}
	loads := s.loadRates(ctx, accounts)
	now := time.Now()
	sem := make(chan struct{}, cfg.ProbeConcurrency)
	var wg sync.WaitGroup
	for _, acc := range accounts {
		state := states[acc.ID]
		if state != nil && state.NextProbeAt != nil && now.Before(*state.NextProbeAt) {
			continue
		}
		// 限流、过载、临时不可调度的账号先不探测，避免把限流误判成账号异常。
		if !acc.IsSchedulable() {
			continue
		}
		// 满载账号本轮不探测：探测不占并发槽位，满载时再发请求可能超出上游并发上限；
		// 满载说明有真实流量，请求分会有数据。
		if info, ok := loads[acc.ID]; ok && info != nil && info.LoadRate >= 100 {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		// 正在手动探测的账号本轮跳过。
		if !s.beginProbe(acc.ID) {
			continue
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(a *Account, st *AccountSmartScore) {
			defer wg.Done()
			defer func() { <-sem }()
			defer s.endProbe(a.ID)
			s.probeAccount(ctx, cfg, a, st)
		}(acc, state)
	}
	wg.Wait()
}

// loadRates 批量读取账号当前负载；并发服务不可用或出错时返回空表（不跳过任何账号）。
func (s *SmartRoutingService) loadRates(ctx context.Context, accounts []*Account) map[int64]*AccountLoadInfo {
	if s.concurrency == nil || len(accounts) == 0 {
		return nil
	}
	req := make([]AccountWithConcurrency, 0, len(accounts))
	for _, acc := range accounts {
		req = append(req, AccountWithConcurrency{ID: acc.ID, MaxConcurrency: acc.EffectiveLoadFactor()})
	}
	loads, err := s.concurrency.GetAccountsLoadBatch(ctx, req)
	if err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] load account loads: %v", err)
		return nil
	}
	return loads
}

// probeAccount 按模型列表顺序探测：模型不存在才试下一个；其他错误直接算本次失败。
// 连续失败达到阈值后标记异常，异常期满前不再探测。
func (s *SmartRoutingService) probeAccount(ctx context.Context, cfg SmartRoutingConfig, account *Account, prev *AccountSmartScore) {
	if account == nil || s.accountTest == nil {
		return
	}
	now := time.Now()
	state := &AccountSmartScore{AccountID: account.ID, UnsupportedModels: map[string]time.Time{}}
	if prev != nil {
		state.ConsecutiveFailures = prev.ConsecutiveFailures
		for model, until := range prev.UnsupportedModels {
			if now.Before(until) {
				state.UnsupportedModels[model] = until
			}
		}
	}

	result := &SmartProbeResult{AccountID: account.ID}
	const (
		outcomeNone = iota
		outcomeSuccess
		outcomeFailed
		outcomeRateLimited
	)
	outcome := outcomeNone
	for _, model := range cfg.ProbeModelsFor(account.Platform) {
		if until, ok := state.UnsupportedModels[model]; ok && model != "" && now.Before(until) {
			result.Attempts = append(result.Attempts, SmartProbeAttempt{Model: model, Outcome: "skipped_unsupported"})
			continue
		}
		probeCtx, cancel := context.WithTimeout(ctx, smartRoutingProbeTimeout)
		res, err := s.accountTest.RunTestBackgroundWithOptions(probeCtx, account.ID, model, cfg.ProbePrompt, AccountTestOptions{Stream: true})
		cancel()
		if err != nil {
			result.Attempts = append(result.Attempts, SmartProbeAttempt{Model: model, Outcome: "failed", Error: truncateSmartError(err.Error())})
			result.ErrorMessage = truncateSmartError(err.Error())
			outcome = outcomeFailed
			break
		}
		attempt := SmartProbeAttempt{Model: model, ErrorCode: res.ErrorCode, FirstTokenMs: res.FirstTokenMs}
		if res.FirstTokenMs != nil {
			attempt.LatencyMs = *res.FirstTokenMs
		}
		if res.Status == "success" && res.FirstTokenMs == nil {
			res.Status = "failed"
			res.ErrorMessage = "probe completed without streamed text"
		}
		if res.Status == "success" {
			if smartProbeAnswerOK(res.ResponseText, cfg.ProbeExpectedAnswer) {
				attempt.Outcome = "success"
				result.Attempts = append(result.Attempts, attempt)
				result.Success = true
				result.Model = model
				result.LatencyMs = attempt.LatencyMs
				delete(state.UnsupportedModels, model)
				outcome = outcomeSuccess
				break
			}
			attempt.Outcome = "failed"
			attempt.Error = truncateSmartError("answer mismatch: " + res.ResponseText)
			result.Attempts = append(result.Attempts, attempt)
			result.Model = model
			result.ErrorMessage = attempt.Error
			outcome = outcomeFailed
			break
		}
		attempt.Error = truncateSmartError(res.ErrorMessage)
		if smartProbeTransientCode(res.ErrorCode) {
			attempt.Outcome = "rate_limited"
			result.Attempts = append(result.Attempts, attempt)
			result.ErrorCode = res.ErrorCode
			result.ErrorMessage = attempt.Error
			outcome = outcomeRateLimited
			break
		}
		if model != "" && smartProbeModelUnavailable(res.ErrorCode, res.ErrorMessage) {
			attempt.Outcome = "unsupported"
			result.Attempts = append(result.Attempts, attempt)
			state.UnsupportedModels[model] = now.Add(time.Duration(cfg.UnsupportedModelTTLH) * time.Hour)
			s.markModelUnavailable(ctx, account, model, time.Duration(cfg.UnsupportedModelTTLH)*time.Hour)
			continue
		}
		attempt.Outcome = "failed"
		result.Attempts = append(result.Attempts, attempt)
		result.Model = model
		result.ErrorCode = res.ErrorCode
		result.ErrorMessage = attempt.Error
		outcome = outcomeFailed
		break
	}
	if outcome == outcomeNone {
		outcome = outcomeFailed
		result.ErrorMessage = "all probe models are unavailable on this account"
	}

	finished := time.Now()
	state.LastProbeAt = &finished
	switch outcome {
	case outcomeSuccess:
		state.ConsecutiveFailures = 0
		state.AbnormalUntil = nil
		state.LastError = ""
		next := finished.Add(time.Duration(cfg.ProbeIntervalMinutes) * time.Minute)
		state.NextProbeAt = &next
	case outcomeRateLimited:
		// 限流/上游过载不计入失败，稍后重试；保留原有异常状态。
		if prev != nil {
			state.AbnormalUntil = prev.AbnormalUntil
		}
		state.LastError = result.ErrorMessage
		next := finished.Add(time.Duration(cfg.RetryDelaySeconds) * time.Second)
		state.NextProbeAt = &next
	default:
		state.ConsecutiveFailures++
		state.LastError = result.ErrorMessage
		if state.ConsecutiveFailures >= cfg.FailureThreshold {
			until := finished.Add(time.Duration(cfg.AbnormalMinutes) * time.Minute)
			state.AbnormalUntil = &until
			state.NextProbeAt = &until
		} else {
			next := finished.Add(time.Duration(cfg.RetryDelaySeconds) * time.Second)
			state.NextProbeAt = &next
		}
	}

	if err := s.repo.UpsertProbeState(ctx, state); err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] account=%d save probe state: %v", account.ID, err)
	}
	if outcome != outcomeRateLimited {
		keep := cfg.ProbeHistorySize
		if keep < smartRoutingKeepResults {
			keep = smartRoutingKeepResults
		}
		if err := s.repo.InsertProbeResult(ctx, result, keep); err != nil {
			logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] account=%d save probe result: %v", account.ID, err)
		}
	}
}

// markModelUnavailable 复用现有的账号模型级冷却，让真实请求也直接避开该账号。
func (s *SmartRoutingService) markModelUnavailable(ctx context.Context, account *Account, model string, ttl time.Duration) {
	if s.accountRepo == nil {
		return
	}
	key := strings.TrimSpace(modelRateLimitKeyForUpstreamModelNotFound(ctx, account, model))
	if key == "" {
		return
	}
	resetAt := time.Now().Add(ttl)
	if err := s.accountRepo.SetModelRateLimit(ctx, account.ID, key, resetAt, upstreamModelNotFoundReason); err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] account=%d model=%s set model cooldown: %v", account.ID, model, err)
	}
}

// smartProbeTransientCode 判断是否为限流或上游整体过载：不算账号失败，避免整组被误判为异常。
func smartProbeTransientCode(code int) bool {
	switch code {
	case 429, 503, 529:
		return true
	}
	return false
}

// smartProbeAnswerOK 要求期望答案作为完整的词出现在回复中：「答案是 2」算对，「12」「3.2」算错。
func smartProbeAnswerOK(response, expected string) bool {
	expected = strings.ToLower(normalizeScheduledTestAnswer(expected))
	if expected == "" {
		return true
	}
	response = strings.ToLower(normalizeScheduledTestAnswer(response))
	for from := 0; from <= len(response); {
		idx := strings.Index(response[from:], expected)
		if idx < 0 {
			return false
		}
		start := from + idx
		end := start + len(expected)
		if !smartAnswerWordRuneAt(response, start-1, true) && !smartAnswerWordRuneAt(response, end, false) {
			return true
		}
		from = start + 1
	}
	return false
}

// smartAnswerWordRuneAt 判断边界处是否为字母、数字或小数点（这些字符会让匹配成为更长词的一部分）。
func smartAnswerWordRuneAt(s string, pos int, before bool) bool {
	if pos < 0 || pos >= len(s) {
		return false
	}
	var r rune
	if before {
		r, _ = utf8.DecodeLastRuneInString(s[:pos+1])
	} else {
		r, _ = utf8.DecodeRuneInString(s[pos:])
	}
	if r == '.' {
		// 句末句点不算：「答案是 2.」中 2 后面的点后面没有数字。
		if before {
			return pos > 0 && unicode.IsDigit(rune(s[pos-1]))
		}
		return pos+1 < len(s) && unicode.IsDigit(rune(s[pos+1]))
	}
	// 中文等非 ASCII 文字不算词字符，「答案是2」也能匹配。
	return unicode.IsDigit(r) || (r < utf8.RuneSelf && unicode.IsLetter(r))
}

// smartProbeModelUnavailable 判断探测失败是否因为账号没有这个模型。
func smartProbeModelUnavailable(code int, message string) bool {
	body := []byte(message)
	if isUpstreamModelNotFoundError(code, body) ||
		isOpenAICodexPlanGatedModelError(code, body) ||
		isOpenAIUpstreamModelUnavailableError(code, body) {
		return true
	}
	switch code {
	case 0, 400, 403, 404, 422:
	default:
		return false
	}
	if isOpenAICompatibleModelNotFoundBody(body) {
		return true
	}
	normalized := normalizeModelNotFoundBody(body)
	if !strings.Contains(normalized, "model") {
		return false
	}
	for _, keyword := range []string{"not found", "does not exist", "not supported", "unsupported", "invalid model", "no such model", "not available", "unknown model"} {
		if strings.Contains(normalized, keyword) {
			return true
		}
	}
	return false
}

func truncateSmartError(msg string) string {
	msg = strings.TrimSpace(msg)
	if len([]rune(msg)) > smartRoutingErrorMaxLen {
		return string([]rune(msg)[:smartRoutingErrorMaxLen])
	}
	return msg
}

// ---------------------------------------------------------------------------
// 评分
// ---------------------------------------------------------------------------

type smartProbeMetrics struct {
	samples     int
	successRate float64
	model       string
	latencyMs   float64
	lastAt      time.Time
}

func summarizeSmartProbes(results []*SmartProbeResult) smartProbeMetrics {
	m := smartProbeMetrics{samples: len(results)}
	if len(results) == 0 {
		return m
	}
	m.lastAt = results[0].CreatedAt
	weight, totalWeight, success := 1.0, 0.0, 0.0
	for _, r := range results {
		totalWeight += weight
		if r.Success {
			success += weight
			if m.model == "" {
				m.model = r.Model
			}
		}
		weight *= smartRoutingProbeDecay
	}
	if totalWeight > 0 {
		m.successRate = success / totalWeight
	}
	if m.model != "" || success > 0 {
		sum, n := 0.0, 0
		for _, r := range results {
			if r.Success && r.Model == m.model && r.LatencyMs > 0 {
				// Historical probes stored total duration; only use measured TTFT.
				for _, attempt := range r.Attempts {
					if attempt.Outcome == "success" && attempt.FirstTokenMs != nil {
						sum += float64(*attempt.FirstTokenMs)
						n++
						break
					}
				}
			}
		}
		if n > 0 {
			m.latencyMs = sum / float64(n)
		}
	}
	return m
}

// smartCostRate 取账号的上游成本倍率：OpenAI 系账号与高级调度口径一致（含 OAuth 调度倍率），
// 其他账号优先用上游实时计费倍率，否则用账号计费倍率。
func smartCostRate(account *Account, now time.Time, oauthRate *float64) (float64, bool) {
	if account.IsOpenAIApiKey() || account.IsOpenAIOAuthLike() {
		return openAISchedulingRate(account, now, oauthRate)
	}
	if rate, ok := openAIFreshUpstreamBillingRate(account, now); ok {
		return rate, true
	}
	rate := account.BillingRateMultiplier()
	return rate, !math.IsNaN(rate) && !math.IsInf(rate, 0)
}

func smartFloatPtr(v float64) *float64 { return &v }

// scoreAccounts 汇总探测、真实请求和成本倍率，计算并保存每个账号的评分。
func (s *SmartRoutingService) scoreAccounts(ctx context.Context, cfg SmartRoutingConfig, accounts []*Account) {
	now := time.Now()
	ids := make([]int64, 0, len(accounts))
	for _, acc := range accounts {
		ids = append(ids, acc.ID)
	}
	probes, err := s.repo.ListRecentProbeResults(ctx, ids, cfg.ProbeHistorySize)
	if err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] load probe history: %v", err)
		return
	}
	since := now.Add(-time.Duration(cfg.LiveWindowMinutes) * time.Minute)
	liveRows, err := s.repo.ListLiveSuccess(ctx, ids, since)
	if err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] load live stats: %v", err)
		return
	}
	liveErrors, err := s.repo.ListLiveErrors(ctx, ids, since)
	if err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] load live errors: %v", err)
		return
	}
	states, err := s.loadStates(ctx, ids)
	if err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] load states: %v", err)
		return
	}

	// 探测延迟只在探测同一模型的账号之间比较。
	metrics := make(map[int64]smartProbeMetrics, len(accounts))
	minProbeLatency := map[string]float64{}
	probeModelCount := map[string]int{}
	for _, id := range ids {
		m := summarizeSmartProbes(probes[id])
		metrics[id] = m
		if m.latencyMs > 0 {
			probeModelCount[m.model]++
			if cur, ok := minProbeLatency[m.model]; !ok || m.latencyMs < cur {
				minProbeLatency[m.model] = m.latencyMs
			}
		}
	}

	// 首字延迟按模型在账号之间比较。
	minTTFT := map[string]float64{}
	ttftModelCount := map[string]int{}
	liveByAccount := map[int64][]SmartLiveStat{}
	for _, row := range liveRows {
		liveByAccount[row.AccountID] = append(liveByAccount[row.AccountID], row)
		if row.TTFTMs > 0 {
			ttftModelCount[row.Model]++
			if cur, ok := minTTFT[row.Model]; !ok || row.TTFTMs < cur {
				minTTFT[row.Model] = row.TTFTMs
			}
		}
	}

	// 成本倍率按平台在账号之间比较（取对数后归一化，越低越好）。
	type costSample struct {
		rate float64
		ok   bool
	}
	var oauthRate *float64
	if s.openAIGateway != nil {
		oauthRate = s.openAIGateway.openAIOAuthSchedulingRateMultiplier(ctx)
	}
	costs := make(map[int64]costSample, len(accounts))
	minRate := map[string]float64{}
	for _, acc := range accounts {
		rate, ok := smartCostRate(acc, now, oauthRate)
		costs[acc.ID] = costSample{rate: rate, ok: ok}
		if !ok || rate <= 0 {
			continue
		}
		if cur, exists := minRate[acc.Platform]; !exists || rate < cur {
			minRate[acc.Platform] = rate
		}
	}

	interval := time.Duration(cfg.ProbeIntervalMinutes) * time.Minute
	scores := make([]*AccountSmartScore, 0, len(accounts))
	for _, acc := range accounts {
		row := &AccountSmartScore{AccountID: acc.ID, ScoredAt: &now}

		// 探测分
		m := metrics[acc.ID]
		var probeScore *float64
		probeWeight := 0.0
		if m.samples > 0 {
			latScore := 0.0
			if m.latencyMs > 0 {
				// 只有自己测这个模型时无从比较，给中间分，避免「唯一回退到旧模型」的账号拿满分。
				latScore = 0.5
				if probeModelCount[m.model] > 1 {
					latScore = clamp01(minProbeLatency[m.model] / m.latencyMs)
				}
				row.ProbeLatencyMs = func(v int64) *int64 { return &v }(int64(math.Round(m.latencyMs)))
			}
			probeScore = smartFloatPtr(0.6*m.successRate + 0.4*latScore)
			row.ProbeSuccessRate = smartFloatPtr(m.successRate)
			row.ProbeSamples = m.samples
			row.ProbeModel = m.model
			probeWeight = cfg.ProbeWeight
			// 探测数据过期（超过 3 个周期）后逐步把权重让给请求分，再过 3 个周期降到 0。
			if age := now.Sub(m.lastAt); age > 3*interval {
				probeWeight *= clamp01(1 - float64(age-3*interval)/float64(3*interval))
			}
		}
		row.ProbeScore = probeScore

		// 请求分
		var liveScore *float64
		successCount, ttftWeighted, ttftScoreWeighted, ttftRequests := 0, 0.0, 0.0, 0
		for _, stat := range liveByAccount[acc.ID] {
			successCount += stat.Requests
			if stat.TTFTMs > 0 && minTTFT[stat.Model] > 0 {
				ttftWeighted += stat.TTFTMs * float64(stat.Requests)
				ttftScore := 0.5
				if ttftModelCount[stat.Model] > 1 {
					ttftScore = clamp01(minTTFT[stat.Model] / stat.TTFTMs)
				}
				ttftScoreWeighted += ttftScore * float64(stat.Requests)
				ttftRequests += stat.Requests
			}
		}
		errorsCount := liveErrors[acc.ID]
		total := successCount + errorsCount
		row.LiveRequests = total
		row.LiveErrors = errorsCount
		if total > 0 {
			row.LiveErrorRate = smartFloatPtr(float64(errorsCount) / float64(total))
		}
		if ttftRequests > 0 {
			row.LiveTTFTMs = smartFloatPtr(ttftWeighted / float64(ttftRequests))
		}
		if total >= cfg.LiveMinSamples {
			errScore := clamp01(1 - *row.LiveErrorRate*smartRoutingErrorPenalty)
			if ttftRequests > 0 {
				liveScore = smartFloatPtr(0.6*errScore + 0.4*ttftScoreWeighted/float64(ttftRequests))
			} else {
				liveScore = smartFloatPtr(errScore)
			}
		}
		row.LiveScore = liveScore

		// 质量分：探测与请求按权重合并，任一缺失时由另一方补位。
		quality := 0.5
		switch {
		case probeScore != nil && liveScore != nil && probeWeight+(1-cfg.ProbeWeight) > 0:
			liveWeight := 1 - cfg.ProbeWeight
			quality = (probeWeight*(*probeScore) + liveWeight*(*liveScore)) / (probeWeight + liveWeight)
			row.ProbeWeight = probeWeight / (probeWeight + liveWeight)
		case probeScore != nil && probeWeight > 0:
			quality = *probeScore
			row.ProbeWeight = 1
		case liveScore != nil:
			quality = *liveScore
		}

		// 成本分
		final := quality
		if c := costs[acc.ID]; c.ok {
			row.CostRate = smartFloatPtr(c.rate)
			// 按比例：成本分 = 同平台最低倍率 ÷ 本账号倍率。贵 5% 得 0.95，贵一倍得 0.5；倍率 0 为满分。
			costScore := 1.0
			if lo := minRate[acc.Platform]; c.rate > 0 && lo > 0 {
				costScore = clamp01(lo / c.rate)
			}
			row.CostScore = smartFloatPtr(costScore)
			final = (1-cfg.CostWeight)*quality + cfg.CostWeight*costScore
		}

		// 异常期内评分记为 0（调度层同时会排除该账号）。
		if st := states[acc.ID]; st != nil && st.AbnormalUntil != nil && now.Before(*st.AbnormalUntil) {
			final = 0
		}
		row.Score = clamp01(final)
		scores = append(scores, row)
	}

	if err := s.repo.UpsertScores(ctx, scores); err != nil {
		logger.LegacyPrintf(smartRoutingLogScope, "[SmartRouting] save scores: %v", err)
	}
}
