-- 智能路由：账号评分与探测历史。
-- 配置（开关、启用分组、权重、各平台探测模型列表）存于 settings.smart_routing_config。

CREATE TABLE IF NOT EXISTS account_smart_scores (
    account_id           BIGINT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    score                DOUBLE PRECISION NOT NULL DEFAULT 0.5,
    probe_score          DOUBLE PRECISION,
    live_score           DOUBLE PRECISION,
    cost_score           DOUBLE PRECISION,
    probe_weight         DOUBLE PRECISION NOT NULL DEFAULT 0,
    probe_success_rate   DOUBLE PRECISION,
    probe_latency_ms     BIGINT,
    probe_samples        INT NOT NULL DEFAULT 0,
    probe_model          TEXT NOT NULL DEFAULT '',
    live_requests        INT NOT NULL DEFAULT 0,
    live_errors          INT NOT NULL DEFAULT 0,
    live_error_rate      DOUBLE PRECISION,
    live_ttft_ms         DOUBLE PRECISION,
    cost_rate            DOUBLE PRECISION,
    unsupported_models   JSONB NOT NULL DEFAULT '{}'::jsonb,
    consecutive_failures INT NOT NULL DEFAULT 0,
    abnormal_until       TIMESTAMPTZ,
    last_error           TEXT NOT NULL DEFAULT '',
    last_probe_at        TIMESTAMPTZ,
    next_probe_at        TIMESTAMPTZ,
    scored_at            TIMESTAMPTZ,
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS account_smart_probe_results (
    id            BIGSERIAL PRIMARY KEY,
    account_id    BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    success       BOOLEAN NOT NULL,
    model         TEXT NOT NULL DEFAULT '',
    latency_ms    BIGINT NOT NULL DEFAULT 0,
    error_code    INT NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    attempts      JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_account_smart_probe_results_account_created
    ON account_smart_probe_results(account_id, created_at DESC);
