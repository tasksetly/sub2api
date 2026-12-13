CREATE TABLE IF NOT EXISTS upstream_cost_reconciliation_settings (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    email TEXT NOT NULL DEFAULT '',
    last_slot TEXT NOT NULL DEFAULT ''
);
INSERT INTO upstream_cost_reconciliation_settings (id) VALUES (1) ON CONFLICT DO NOTHING;
