package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// 智能路由：按账号评分（定时探测 + 真实请求 + 上游成本倍率）在同一优先级内分配流量。

const SettingKeySmartRoutingConfig = "smart_routing_config"

const (
	SmartRoutingModeWeighted = "weighted" // 按评分 × 空闲度加权随机
	SmartRoutingModeBest     = "best"     // 总是先试评分最高且有空闲的账号
)

// SmartRoutingConfig 是全局智能路由配置，整体以 JSON 存在 settings 表。
type SmartRoutingConfig struct {
	Enabled       bool    `json:"enabled"`
	GroupIDs      []int64 `json:"group_ids"`
	SelectionMode string  `json:"selection_mode"`

	// 探测：每个平台一组按优先顺序排列的模型，前面的模型不存在才测后面的。
	PlatformModels       map[string][]string `json:"platform_models"`
	ProbePrompt          string              `json:"probe_prompt"`
	ProbeExpectedAnswer  string              `json:"probe_expected_answer"`
	ProbeIntervalMinutes int                 `json:"probe_interval_minutes"`
	ProbeConcurrency     int                 `json:"probe_concurrency"`
	ProbeHistorySize     int                 `json:"probe_history_size"`
	FailureThreshold     int                 `json:"failure_threshold"`
	RetryDelaySeconds    int                 `json:"retry_delay_seconds"`
	AbnormalMinutes      int                 `json:"abnormal_minutes"`
	UnsupportedModelTTLH int                 `json:"unsupported_model_ttl_hours"`

	// 评分
	ProbeWeight       float64 `json:"probe_weight"`
	CostWeight        float64 `json:"cost_weight"`
	// ScoreExponent 是加权分配的集中度：权重 = 评分^N × 空闲度，N 越大流量越集中到高分账号。
	ScoreExponent float64 `json:"score_exponent"`
	LiveWindowMinutes int     `json:"live_window_minutes"`
	LiveMinSamples    int     `json:"live_min_samples"`
}

func DefaultSmartRoutingConfig() SmartRoutingConfig {
	return SmartRoutingConfig{
		SelectionMode:        SmartRoutingModeWeighted,
		PlatformModels:       map[string][]string{},
		ProbePrompt:          "1+1=? Reply with the number only.",
		ProbeExpectedAnswer:  "2",
		ProbeIntervalMinutes: 10,
		ProbeConcurrency:     4,
		ProbeHistorySize:     10,
		FailureThreshold:     2,
		RetryDelaySeconds:    90,
		AbnormalMinutes:      60,
		UnsupportedModelTTLH: 24,
		ProbeWeight:          0.7,
		CostWeight:           0.3,
		ScoreExponent:        2,
		LiveWindowMinutes:    30,
		LiveMinSamples:       20,
	}
}

func smartClampInt(v, lo, hi, def int) int {
	if v <= 0 {
		return def
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func smartClampWeight(v, def float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return def
	}
	if v > 1 {
		return 1
	}
	return v
}

// Normalize 补默认值并修正越界值，返回新副本。
func (c SmartRoutingConfig) Normalize() SmartRoutingConfig {
	def := DefaultSmartRoutingConfig()
	if c.SelectionMode != SmartRoutingModeBest {
		c.SelectionMode = SmartRoutingModeWeighted
	}
	seenGroup := map[int64]struct{}{}
	groups := make([]int64, 0, len(c.GroupIDs))
	for _, id := range c.GroupIDs {
		if _, ok := seenGroup[id]; ok || id <= 0 {
			continue
		}
		seenGroup[id] = struct{}{}
		groups = append(groups, id)
	}
	c.GroupIDs = groups
	models := make(map[string][]string, len(c.PlatformModels))
	for platform, list := range c.PlatformModels {
		platform = strings.TrimSpace(platform)
		if platform == "" {
			continue
		}
		seen := map[string]struct{}{}
		cleaned := make([]string, 0, len(list))
		for _, m := range list {
			m = strings.TrimSpace(m)
			if _, ok := seen[m]; ok || m == "" {
				continue
			}
			seen[m] = struct{}{}
			cleaned = append(cleaned, m)
		}
		if len(cleaned) > 0 {
			models[platform] = cleaned
		}
	}
	c.PlatformModels = models
	c.ProbePrompt = strings.TrimSpace(c.ProbePrompt)
	if c.ProbePrompt == "" {
		c.ProbePrompt = def.ProbePrompt
		if strings.TrimSpace(c.ProbeExpectedAnswer) == "" {
			c.ProbeExpectedAnswer = def.ProbeExpectedAnswer
		}
	}
	c.ProbeExpectedAnswer = strings.TrimSpace(c.ProbeExpectedAnswer)
	c.ProbeIntervalMinutes = smartClampInt(c.ProbeIntervalMinutes, 1, 24*60, def.ProbeIntervalMinutes)
	c.ProbeConcurrency = smartClampInt(c.ProbeConcurrency, 1, 32, def.ProbeConcurrency)
	c.ProbeHistorySize = smartClampInt(c.ProbeHistorySize, 1, 100, def.ProbeHistorySize)
	c.FailureThreshold = smartClampInt(c.FailureThreshold, 1, 10, def.FailureThreshold)
	c.RetryDelaySeconds = smartClampInt(c.RetryDelaySeconds, 30, 3600, def.RetryDelaySeconds)
	c.AbnormalMinutes = smartClampInt(c.AbnormalMinutes, 1, 7*24*60, def.AbnormalMinutes)
	c.UnsupportedModelTTLH = smartClampInt(c.UnsupportedModelTTLH, 1, 30*24, def.UnsupportedModelTTLH)
	c.ProbeWeight = smartClampWeight(c.ProbeWeight, def.ProbeWeight)
	c.CostWeight = smartClampWeight(c.CostWeight, def.CostWeight)
	if math.IsNaN(c.ScoreExponent) || math.IsInf(c.ScoreExponent, 0) || c.ScoreExponent <= 0 {
		c.ScoreExponent = def.ScoreExponent
	}
	c.ScoreExponent = math.Min(math.Max(c.ScoreExponent, 1), 5)
	c.LiveWindowMinutes = smartClampInt(c.LiveWindowMinutes, 5, 24*60, def.LiveWindowMinutes)
	c.LiveMinSamples = smartClampInt(c.LiveMinSamples, 1, 10000, def.LiveMinSamples)
	return c
}

func parseSmartRoutingConfig(raw string) (SmartRoutingConfig, error) {
	cfg := DefaultSmartRoutingConfig()
	if strings.TrimSpace(raw) == "" {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return DefaultSmartRoutingConfig(), fmt.Errorf("parse smart routing config: %w", err)
	}
	return cfg.Normalize(), nil
}

// ProbeModelsFor 返回某平台的探测模型列表；未配置时返回 [""]，即用账号测试的默认模型。
func (c SmartRoutingConfig) ProbeModelsFor(platform string) []string {
	if list := c.PlatformModels[platform]; len(list) > 0 {
		return list
	}
	return []string{""}
}

// ---------------------------------------------------------------------------
// 持久化模型
// ---------------------------------------------------------------------------

// AccountSmartScore 是账号的当前评分及各项明细（分数均为 0~1）。
type AccountSmartScore struct {
	AccountID           int64                `json:"account_id"`
	Score               float64              `json:"score"`
	ProbeScore          *float64             `json:"probe_score"`
	LiveScore           *float64             `json:"live_score"`
	CostScore           *float64             `json:"cost_score"`
	ProbeWeight         float64              `json:"probe_weight"`
	ProbeSuccessRate    *float64             `json:"probe_success_rate"`
	ProbeLatencyMs      *int64               `json:"probe_latency_ms"`
	ProbeSamples        int                  `json:"probe_samples"`
	ProbeModel          string               `json:"probe_model"`
	LiveRequests        int                  `json:"live_requests"`
	LiveErrors          int                  `json:"live_errors"`
	LiveErrorRate       *float64             `json:"live_error_rate"`
	LiveTTFTMs          *float64             `json:"live_ttft_ms"`
	CostRate            *float64             `json:"cost_rate"`
	UnsupportedModels   map[string]time.Time `json:"unsupported_models"`
	ConsecutiveFailures int                  `json:"consecutive_failures"`
	AbnormalUntil       *time.Time           `json:"abnormal_until"`
	LastError           string               `json:"last_error"`
	LastProbeAt         *time.Time           `json:"last_probe_at"`
	NextProbeAt         *time.Time           `json:"next_probe_at"`
	ScoredAt            *time.Time           `json:"scored_at"`
	UpdatedAt           time.Time            `json:"updated_at"`
}

// SmartProbeAttempt 是一次探测中对单个模型的尝试。
type SmartProbeAttempt struct {
	FirstTokenMs *int64 `json:"first_token_ms,omitempty"`
	Model        string `json:"model"`
	Outcome      string `json:"outcome"` // success | unsupported | skipped_unsupported | failed | rate_limited
	ErrorCode    int    `json:"error_code,omitempty"`
	Error        string `json:"error,omitempty"`
	LatencyMs    int64  `json:"latency_ms,omitempty"`
}

// SmartProbeResult 是一次探测（可能包含多个模型尝试）的结果。
type SmartProbeResult struct {
	ID           int64               `json:"id"`
	AccountID    int64               `json:"account_id"`
	Success      bool                `json:"success"`
	Model        string              `json:"model"`
	LatencyMs    int64               `json:"latency_ms"`
	ErrorCode    int                 `json:"error_code"`
	ErrorMessage string              `json:"error_message"`
	Attempts     []SmartProbeAttempt `json:"attempts"`
	CreatedAt    time.Time           `json:"created_at"`
}

// SmartLiveStat 是窗口内某账号某模型的真实请求统计。
type SmartLiveStat struct {
	AccountID int64
	Model     string
	Requests  int
	TTFTMs    float64 // 0 表示无数据
}

type SmartRoutingRepository interface {
	ListScores(ctx context.Context, accountIDs []int64) ([]*AccountSmartScore, error)
	ListScoreBrief(ctx context.Context) ([]SmartRoutingScoreBrief, error)
	UpsertProbeState(ctx context.Context, state *AccountSmartScore) error
	UpsertScores(ctx context.Context, scores []*AccountSmartScore) error
	InsertProbeResult(ctx context.Context, result *SmartProbeResult, keep int) error
	ListRecentProbeResults(ctx context.Context, accountIDs []int64, perAccount int) (map[int64][]*SmartProbeResult, error)
	ListProbeResults(ctx context.Context, accountID int64, limit int) ([]*SmartProbeResult, error)
	ListLiveSuccess(ctx context.Context, accountIDs []int64, since time.Time) ([]SmartLiveStat, error)
	ListLiveErrors(ctx context.Context, accountIDs []int64, since time.Time) (map[int64]int, error)
}

type SmartRoutingScoreBrief struct {
	AccountID     int64
	Score         float64
	AbnormalUntil *time.Time
}

// ---------------------------------------------------------------------------
// 进程内快照：调度热路径只读内存
// ---------------------------------------------------------------------------

type smartRoutingSnapshot struct {
	cfg      SmartRoutingConfig
	groups   map[int64]struct{}
	scores   map[int64]float64
	abnormal map[int64]time.Time
}

var smartRoutingState atomic.Pointer[smartRoutingSnapshot]

func storeSmartRoutingSnapshot(cfg SmartRoutingConfig, briefs []SmartRoutingScoreBrief) {
	snap := &smartRoutingSnapshot{
		cfg:      cfg,
		groups:   make(map[int64]struct{}, len(cfg.GroupIDs)),
		scores:   make(map[int64]float64, len(briefs)),
		abnormal: map[int64]time.Time{},
	}
	for _, id := range cfg.GroupIDs {
		snap.groups[id] = struct{}{}
	}
	for _, b := range briefs {
		snap.scores[b.AccountID] = b.Score
		if b.AbnormalUntil != nil {
			snap.abnormal[b.AccountID] = *b.AbnormalUntil
		}
	}
	smartRoutingState.Store(snap)
}

// smartRoutingForGroup 返回分组生效的智能路由快照；未开启时返回 nil。
func smartRoutingForGroup(groupID *int64) *smartRoutingSnapshot {
	if groupID == nil || *groupID <= 0 {
		return nil
	}
	snap := smartRoutingState.Load()
	if snap == nil || !snap.cfg.Enabled {
		return nil
	}
	if _, ok := snap.groups[*groupID]; !ok {
		return nil
	}
	return snap
}

// smartRoutingEnabledAnywhere 报告智能路由是否已开启且至少启用了一个分组。
func smartRoutingEnabledAnywhere() bool {
	snap := smartRoutingState.Load()
	return snap != nil && snap.cfg.Enabled && len(snap.groups) > 0
}

func (s *smartRoutingSnapshot) isAbnormal(accountID int64, now time.Time) bool {
	if s == nil {
		return false
	}
	until, ok := s.abnormal[accountID]
	return ok && now.Before(until)
}

// score 返回账号评分；尚无评分的账号按中间分 0.5 处理。
func (s *smartRoutingSnapshot) score(accountID int64) float64 {
	if s == nil {
		return 0.5
	}
	if v, ok := s.scores[accountID]; ok && !math.IsNaN(v) {
		return clamp01(v)
	}
	return 0.5
}

// filterAccounts 去掉异常账号；全部异常时原样返回，避免整组不可用。
func smartRoutingFilterAccounts[T any](snap *smartRoutingSnapshot, items []T, idOf func(T) int64) []T {
	if snap == nil || len(snap.abnormal) == 0 || len(items) == 0 {
		return items
	}
	now := time.Now()
	kept := make([]T, 0, len(items))
	for _, item := range items {
		if !snap.isAbnormal(idOf(item), now) {
			kept = append(kept, item)
		}
	}
	if len(kept) == 0 {
		return items
	}
	return kept
}

// smartRoutingWeight 是加权分配的权重：评分^exponent × 空闲度，保底一个很小的正数避免完全饿死。
func smartRoutingWeight(score float64, loadRate int, exponent float64) float64 {
	if exponent < 1 {
		exponent = 1
	}
	idle := 1 - clamp01(float64(loadRate)/100.0)
	w := math.Pow(clamp01(score), exponent) * idle
	if w < 0.01 {
		w = 0.01
	}
	return w
}

// selectionWeight 返回账号的排序权重：
// best 模式只看评分（同分时空闲的略优先），有空槽就先用高分账号；
// weighted 模式为评分^N × 空闲度。
func (s *smartRoutingSnapshot) selectionWeight(accountID int64, loadRate int) float64 {
	score := s.score(accountID)
	if s.cfg.SelectionMode == SmartRoutingModeBest {
		return score + 0.001*(1-clamp01(float64(loadRate)/100.0))
	}
	return smartRoutingWeight(score, loadRate, s.cfg.ScoreExponent)
}

// smartRoutingOrder 返回候选下标的尝试顺序：先按优先级（数值小优先）分层，
// 层内 best 模式按权重降序，weighted 模式按权重加权随机。
func smartRoutingOrder(n int, priority func(int) int, weight func(int) float64, mode string) []int {
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return priority(idx[a]) < priority(idx[b]) })
	out := make([]int, 0, n)
	for start := 0; start < n; {
		end := start + 1
		for end < n && priority(idx[end]) == priority(idx[start]) {
			end++
		}
		tier := append([]int(nil), idx[start:end]...)
		if mode == SmartRoutingModeBest {
			// 同分时随机打散，避免并发请求全部撞到同一个账号。
			rand.Shuffle(len(tier), func(a, b int) { tier[a], tier[b] = tier[b], tier[a] })
			sort.SliceStable(tier, func(a, b int) bool { return weight(tier[a]) > weight(tier[b]) })
			out = append(out, tier...)
		} else {
			weights := make([]float64, len(tier))
			for i, k := range tier {
				weights[i] = weight(k)
			}
			for len(tier) > 0 {
				total := 0.0
				for _, w := range weights {
					total += w
				}
				pick := 0
				if total > 0 {
					r := rand.Float64() * total
					acc := 0.0
					for i, w := range weights {
						acc += w
						if r <= acc {
							pick = i
							break
						}
					}
				} else {
					pick = rand.IntN(len(tier))
				}
				out = append(out, tier[pick])
				tier = append(tier[:pick], tier[pick+1:]...)
				weights = append(weights[:pick], weights[pick+1:]...)
			}
		}
		start = end
	}
	return out
}
