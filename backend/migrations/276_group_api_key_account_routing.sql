-- Admin-only API Key ID -> preferred upstream account ID rules.
ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS api_key_account_routing JSONB NOT NULL DEFAULT '{}'::jsonb;
