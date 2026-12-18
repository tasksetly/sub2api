import type { AccountPlatform } from '@/types'

/**
 * 上游 sub2api 供应商管理类型。
 *
 * 上游本身也是 sub2api 实例，所以这里的字段与本仓库用户侧接口对齐。
 * 安全约定：后端绝不回传明文密码/token，只给 has_password / has_totp_secret / has_refresh_token 布尔位。
 */

export interface UpstreamProviderAutomationConfig {
  sync_cron: string
  balance_alert_enabled: boolean
  balance_alert_threshold: number
  balance_alert_email: string
}

export interface UpstreamProviderAutomation extends UpstreamProviderAutomationConfig {
  next_sync_at: string | null
  balance_alert_sent_at: string | null
  balance_alert_last_error?: string
}

export interface UpstreamProvider {
  id: number
  provider_type: 'sub2api' | 'newapi'
  name: string
  base_url: string
  notes: string | null

  /** NewAPI providers are token-only; the token may be a nap_ dashboard PAT or sk- relay key. */
  username?: string
  has_password: boolean
  has_totp_secret: boolean
  /** 是否存了上游 access JWT（手填的或自动登录缓存的） */
  has_token: boolean
  /** 是否存了上游登录返回的 refresh token，可自动续期 access JWT */
  has_refresh_token: boolean
  /** 已存 access token 的到期时间 */
  token_expires_at: string | null

  /**
   * 充值比例修正系数，用于抹平各上游充值比例的差异。
   * 比价倍率 = 上游声明倍率 × 它；1.0 表示 1:1 充值、不修正。
   */
  rate_correction: number

  /** 上游账户余额（同步来的只读快照） */
  balance: number | null
  frozen_balance: number | null
  /** 上游账户的并发限制 */
  upstream_concurrency: number | null
  upstream_user_id?: string

  status: 'active' | 'inactive'
  last_sync_at: string | null
  /** 上次同步失败原因；空表示成功。验证码/2FA/密码错误都会落在这里 */
  last_sync_error?: string
  sync_enabled: boolean
  automation?: UpstreamProviderAutomation

  created_at: string
  updated_at: string
}

/** 列表页的聚合视图：上游快照 + 本地实际用量成本 */
export interface UpstreamProviderWithStats extends UpstreamProvider {
  account_count: number
  group_count: number
  /** 本地按请求落账的账号成本估算，与供应商成本表一致 */
  local_cost_usd: number
  local_requests: number
  local_user_billed_usd?: number
  finance?: UpstreamFinanceSummary | null
  /** 该上游各分组比价倍率的区间 */
  min_rate: number | null
  max_rate: number | null
}

export interface UpstreamFinanceSummary {
  order_count: number
  recharge_usd: number
  unknown_credit_orders: number
  unknown_paid_orders: number
  paid_amounts: Record<string, number>
  orders_synced_at: string | null
  orders_error?: string
  coverage: 'upstream_history' | 'observed_history'
  used_usd: number | null
  usage_synced_at: string | null
  usage_error?: string
  consumed_cost_usd: number | null
  gross_profit_usd: number | null
  cost_difference_usd: number | null
}

/** 上游分组快照，用于横向比价 */
export interface UpstreamGroup {
  id: number
  upstream_provider_id: number
  /** 分组在上游的主键，创建 API Key 时要回传给上游 */
  remote_group_id: number
  remote_group_name?: string
  name: string
  platform: string
  subscription_type: string

  rate_multiplier: number
  /** 叠加了专属倍率后的实际倍率；null 表示无覆盖 */
  effective_rate_multiplier: number | null
  /** 该用来排序比价的值：有专属倍率用它，否则用基础倍率 */
  comparable_rate: number
  peak_rate_enabled: boolean
  peak_rate_multiplier: number | null
  peak_start?: string
  peak_end?: string

  daily_limit_usd: number | null
  weekly_limit_usd: number | null
  monthly_limit_usd: number | null

  synced_at: string
}

/**
 * 跨上游拉平的分组比价视图。
 *
 * 带上游名称和余额：倍率再低，上游没余额也用不了，两者要一起看。
 */
export interface UpstreamGroupComparison extends UpstreamGroup {
  provider_name: string
  provider_status: 'active' | 'inactive'
  provider_balance: number | null
  provider_sync_enabled: boolean
  /** 该上游的充值比例修正系数 */
  provider_rate_correction: number
  /**
   * 跨上游可比的真实成本倍率：声明倍率 × 修正系数。
   * 后端排序用的就是这个值，展示也该用它而不是 comparable_rate。
   */
  corrected_rate: number
  /** >0 说明这个价位本地已经在用了 */
  local_account_count: number
}

/** 测试连接返回的上游账户信息 */
export interface UpstreamProfile {
  email: string
  username: string
  balance: number
  frozen_balance: number
  concurrency: number
  status: string
}

/** password、access token、refresh token 至少提供一个；refresh token 可单独续期 access JWT */
export interface CreateUpstreamProviderRequest {
  provider_type?: 'sub2api' | 'newapi'
  name: string
  base_url: string
  username?: string
  password?: string
  /** NewAPI: dashboard PAT (nap_...) or relay API key (usually sk-); sub2api: access JWT */
  token?: string
  /** 与 access JWT 配对的上游 refresh token，可单独填写 */
  refresh_token?: string
  /** 充值比例修正系数（充值 10 倍填 0.1）；省略按 1.0 处理 */
  rate_correction?: number
  totp_secret?: string
  notes?: string | null
  sync_enabled?: boolean
  automation?: UpstreamProviderAutomationConfig
}

/** password/totp_secret/token/refresh_token 留空表示不修改 */
export interface UpdateUpstreamProviderRequest {
  provider_type?: 'sub2api' | 'newapi'
  name: string
  base_url: string
  username?: string
  password?: string
  /** NewAPI: dashboard PAT (nap_...) or relay API key; sub2api: access JWT */
  token?: string
  /** 非空时更新缓存的 refresh token，可单独补填 */
  refresh_token?: string
  /** 省略表示不修改 */
  rate_correction?: number
  totp_secret?: string
  notes?: string | null
  status?: 'active' | 'inactive'
  sync_enabled?: boolean
  automation?: UpstreamProviderAutomationConfig
}

export interface ProvisionAccountsRequest {
  /** 勾选的上游分组（remote_group_id） */
  remote_group_ids: number[]
  /** 可选：统一覆盖本次创建的本地账号平台，省略时跟随各上游分组 */
  platform?: AccountPlatform
  /** 可选：把新账号绑定到哪些本地分组 */
  local_group_ids?: number[]
  concurrency?: number
  priority?: number
  key_name_prefix?: string
}

/** 单个分组的建号结果；逐个独立，失败不影响其他 */
export interface ProvisionedAccount {
  remote_group_id: number
  group_name: string
  account_id: number
  account_name: string
  error?: string
}

export interface ProvisionAccountsResponse {
  results: ProvisionedAccount[]
}

/** 批量刷新结果 */
export interface SyncAllResult {
  succeeded: number
  failed: number
}

/** 批量设置上游 Key 的 IP 白名单入参 */
export interface AddUpstreamKeyIPWhitelistRequest {
  ip: string
  /** 省略或为 0 时默认取上游数量 × 2 */
  concurrency?: number
}

export interface UpstreamKeyIPWhitelistProviderResult {
  provider_id: number
  provider: string
  provider_type: string
  keys: number
  updated: number
  skipped: number
  failed: number
  errors?: string[]
  error?: string
}

export interface UpstreamKeyIPWhitelistResult {
  ip: string
  concurrency: number
  keys: number
  updated: number
  skipped: number
  failed: number
  providers: UpstreamKeyIPWhitelistProviderResult[]
}
