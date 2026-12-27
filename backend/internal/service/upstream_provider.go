package service

import (
	"context"
	"math"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

// UpstreamProvider 是一个上游 sub2api / NewAPI 供应商。
//
// sub2api 密码/TOTP/access token/refresh token，以及 NewAPI 的 dashboard PAT 或 relay API key，
// 在仓储层用 AES-256-GCM 加解密；这里的字段是明文，但绝不能进入 DTO 响应——
// 见 dto.UpstreamProviderFromService。
const (
	// UpstreamProviderTypeSub2API 使用 sub2api 自有 JWT 管理接口。
	UpstreamProviderTypeSub2API = "sub2api"
	// UpstreamProviderTypeNewAPI 使用 NewAPI dashboard PAT（nap_）或 relay API key。
	UpstreamProviderTypeNewAPI = "newapi"
)

type UpstreamProvider struct {
	ID           int64
	ProviderType string
	Name         string
	BaseURL      string
	Notes        *string

	Username   string
	Password   string
	TotpSecret string

	// RateCorrection 抹平各上游充值比例差异的修正系数。
	// 充值比例 10 倍就填 0.1；比价倍率 = 上游声明倍率 × RateCorrection。
	RateCorrection float64

	Token          string
	RefreshToken   string
	TokenExpiresAt *time.Time

	// 同步来的只读快照
	Balance             *float64
	FrozenBalance       *float64
	UpstreamConcurrency *int
	UpstreamUserID      string

	Status        string
	LastSyncAt    *time.Time
	LastSyncError string
	SyncEnabled   bool
	Automation    UpstreamProviderAutomation

	CreatedAt time.Time
	UpdatedAt time.Time

	// Groups 是同步下来的分组快照（按需加载）
	Groups  []UpstreamGroup
	Finance *UpstreamFinance
}

func (p *UpstreamProvider) IsActive() bool {
	return p.Status == StatusActive
}

// HasValidToken 报告缓存的 token 是否还能用（留了提前过期的安全边界）。
func (p *UpstreamProvider) HasValidToken(now time.Time) bool {
	if p.ProviderType == UpstreamProviderTypeNewAPI && p.Token != "" {
		// NewAPI tokens are opaque and ordinary API tokens do not expose an
		// expiry claim. Let the upstream decide whether a revoked token works.
		return true
	}
	if p.Token == "" || p.TokenExpiresAt == nil {
		return false
	}
	return p.TokenExpiresAt.After(now.Add(upstreamProviderTokenSkew))
}

// UpstreamGroup 是上游分组的只读镜像，用于横向比价。
type UpstreamGroup struct {
	ID                 int64
	UpstreamProviderID int64
	// RemoteGroupID 是用于兼容旧 sub2api 数字分组 ID 的稳定本地标识。
	// NewAPI 的真实分组键保存在 RemoteGroupName 中。
	RemoteGroupID    int64
	RemoteGroupName  string
	Name             string
	Platform         string
	SubscriptionType string

	RateMultiplier float64
	// EffectiveRateMultiplier 叠加了专属倍率后的实际倍率，nil 表示无覆盖
	EffectiveRateMultiplier *float64
	PeakRateEnabled         bool
	PeakRateMultiplier      *float64
	PeakStart               string
	PeakEnd                 string

	DailyLimitUSD   *float64
	WeeklyLimitUSD  *float64
	MonthlyLimitUSD *float64

	SyncedAt  time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ComparableRate 返回该分组用于比价的倍率：优先专属倍率，回退基础倍率。
//
// 注意这是**上游声明的原始倍率**，未做充值比例修正。跨上游比价要用
// UpstreamGroupComparison.CorrectedRate()。
func (g *UpstreamGroup) ComparableRate() float64 {
	if g.EffectiveRateMultiplier != nil {
		return *g.EffectiveRateMultiplier
	}
	return g.RateMultiplier
}

// NormalizeRateCorrection 把非法的修正系数收敛到 1.0（不修正）。
//
// 0 和负数都不是有意义的充值比例：0 会让所有分组的比价倍率变成 0 而排在最前，
// 反而误导决策。缺失/非法一律按「不修正」处理。
func NormalizeRateCorrection(value float64) float64 {
	if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return 1.0
	}
	return value
}

// UpstreamProviderWithStats 是列表页用的聚合视图：上游快照 + 本地实际用量成本。
//
// LocalCostUSD 是按请求落账的账号成本估算；Finance 是上游账单的独立快照。
type UpstreamProviderWithStats struct {
	UpstreamProvider
	AccountCount       int64
	GroupCount         int64
	LocalCostUSD       float64
	LocalRequests      int64
	LocalUserBilledUSD float64
	// MinRate/MaxRate 是该上游各分组比价倍率的区间，便于列表页横向扫
	MinRate *float64
	MaxRate *float64
}

// UpstreamGroupComparison 是跨上游拉平的分组视图，用于横向比价。
//
// 与 UpstreamGroup 的区别：带上了所属上游的名称和余额，因此单独一行就能
// 判断「这个价格值不值得用」——倍率再低，上游没余额也用不了。
type UpstreamGroupComparison struct {
	UpstreamGroup
	ProviderName    string
	ProviderStatus  string
	ProviderBalance *float64
	// ProviderSyncEnabled 为 false 时该行数据可能已经过期
	ProviderSyncEnabled bool
	// ProviderRateCorrection 是该上游的充值比例修正系数
	ProviderRateCorrection float64
	// LocalAccountCount 是本地已经基于该上游分组建了几个账号；
	// >0 说明这个价位已经在用了
	LocalAccountCount int64
}

// CorrectedRate 返回跨上游可比的真实成本倍率：声明倍率 × 充值比例修正。
//
// 这才是排序和比价该用的值。只用 ComparableRate() 会把「倍率 1.0 但充值
// 比例 10 倍」的上游排在「倍率 0.2 且 1:1 充值」之后，结论正好相反。
func (c *UpstreamGroupComparison) CorrectedRate() float64 {
	return c.ComparableRate() * NormalizeRateCorrection(c.ProviderRateCorrection)
}

// UpstreamBalanceSummary 保留原始余额合计，并按每个上游自己的修正系数先折算再求和。
type UpstreamBalanceSummary struct {
	TotalBalance          float64 `json:"total_balance"`
	TotalCorrectedBalance float64 `json:"total_corrected_balance"`
}

// UpstreamProviderRepository 是上游供应商的持久化接口。
// 实现负责 password/totp_secret/access token/refresh token 的加解密。
type UpstreamProviderRepository interface {
	Create(ctx context.Context, provider *UpstreamProvider) error
	GetByID(ctx context.Context, id int64) (*UpstreamProvider, error)
	Update(ctx context.Context, provider *UpstreamProvider) error
	Delete(ctx context.Context, id int64) error

	List(ctx context.Context, params pagination.PaginationParams, status, search string) ([]UpstreamProviderWithStats, *pagination.PaginationResult, error)
	BalanceSummary(ctx context.Context) (UpstreamBalanceSummary, error)
	ListSyncable(ctx context.Context) ([]UpstreamProvider, error)
	ListAll(ctx context.Context) ([]UpstreamProvider, error)
	ExistsByName(ctx context.Context, name string, excludeID int64) (bool, error)
	// ListNamesByIDs 批量取 id → 名称，供账号列表回填「来自哪个上游」。
	// 只查名称，不解密任何凭据：这条路径每次列表请求都会走，没必要付解密开销。
	// 包含软删除的上游——账号还在用它签发的 Key，名称得照样显示得出来。
	ListNamesByIDs(ctx context.Context, ids []int64) (map[int64]string, error)

	// ClaimScheduledSync atomically advances a due schedule before contacting the upstream.
	ClaimScheduledSync(ctx context.Context, id int64, cron string, now, next time.Time) (bool, error)
	// PrepareBalanceAlert records a fresh balance and reserves one notification per low-balance episode.
	PrepareBalanceAlert(ctx context.Context, provider *UpstreamProvider, snapshot UpstreamSyncSnapshot, claimedAt time.Time) (bool, error)
	FinishBalanceAlert(ctx context.Context, id int64, claimedAt time.Time, lastError string) error

	// UpdateSession 只更新会话缓存，避免整行覆盖把并发的同步结果写丢。
	UpdateSession(ctx context.Context, id int64, token, refreshToken string, expiresAt time.Time) error
	// UpdateSyncSnapshot 写入余额/并发/同步状态。
	UpdateSyncSnapshot(ctx context.Context, id int64, snapshot UpstreamSyncSnapshot) error
	// MarkSyncFailed 记录同步失败原因，供前端展示。
	MarkSyncFailed(ctx context.Context, id int64, reason string, at time.Time) error

	// ReplaceGroups 用最新一次同步结果整体覆盖该上游的分组快照。
	ReplaceGroups(ctx context.Context, providerID int64, groups []UpstreamGroup) error
	ListGroups(ctx context.Context, providerID int64) ([]UpstreamGroup, error)
	GetGroupByRemoteID(ctx context.Context, providerID, remoteGroupID int64) (*UpstreamGroup, error)

	// ListAllGroupsForComparison 跨上游拉平所有分组，按比价倍率升序。
	// platform 为空表示不过滤。
	ListAllGroupsForComparison(
		ctx context.Context, platform string, params pagination.PaginationParams,
	) ([]UpstreamGroupComparison, *pagination.PaginationResult, error)
}

// UpstreamSyncSnapshot 是一次成功同步后要落库的上游账户信息。
type UpstreamSyncSnapshot struct {
	Balance             *float64
	FrozenBalance       *float64
	UpstreamConcurrency *int
	UpstreamUserID      string
	SyncedAt            time.Time
	Finance             *UpstreamFinance
}
