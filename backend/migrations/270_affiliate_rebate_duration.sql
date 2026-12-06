ALTER TABLE user_affiliates
    ADD COLUMN aff_rebate_duration_days INTEGER
        CHECK (aff_rebate_duration_days BETWEEN 0 AND 3650);

DROP INDEX IF EXISTS idx_user_affiliates_admin_settings;

CREATE INDEX idx_user_affiliates_admin_settings
    ON user_affiliates (updated_at)
    WHERE aff_code_custom = true OR aff_rebate_rate_percent IS NOT NULL OR aff_rebate_duration_days IS NOT NULL;

COMMENT ON COLUMN user_affiliates.aff_rebate_duration_days IS '专属返现有效期（天，0 表示永久，NULL 表示沿用全局）';
