-- 优惠码：可选「每个 IP 只能使用一次」，使用记录保存注册时的客户端 IP。
-- 两列都不在 ent schema 中，由 promo_code_repo 用原生 SQL 读写。
ALTER TABLE promo_codes ADD COLUMN IF NOT EXISTS ip_once BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE promo_code_usages ADD COLUMN IF NOT EXISTS ip_address VARCHAR(45);

CREATE INDEX IF NOT EXISTS idx_promo_code_usages_code_ip
    ON promo_code_usages(promo_code_id, ip_address)
    WHERE ip_address IS NOT NULL;
