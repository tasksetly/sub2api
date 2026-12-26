CREATE TABLE IF NOT EXISTS invoice_webhook_events (
    event_id UUID PRIMARY KEY,
    application_id BIGINT NOT NULL REFERENCES invoice_applications(id) ON DELETE CASCADE,
    occurred_at TIMESTAMPTZ NOT NULL,
    payload JSONB NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_invoice_webhook_events_application
    ON invoice_webhook_events(application_id, occurred_at DESC);
