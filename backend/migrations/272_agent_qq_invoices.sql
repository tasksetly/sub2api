CREATE TABLE IF NOT EXISTS invoice_applications (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_order_no VARCHAR(100) NOT NULL UNIQUE,
    remote_order_id VARCHAR(64),
    status VARCHAR(20) NOT NULL DEFAULT 'submitting',
    invoice_type VARCHAR(80) NOT NULL,
    title VARCHAR(120) NOT NULL,
    category VARCHAR(80) NOT NULL,
    amount NUMERIC(20,2) NOT NULL CHECK (amount > 0),
    charged_amount NUMERIC(20,2) NOT NULL DEFAULT 0,
    request_body TEXT NOT NULL,
    remote_data JSONB,
    error_code VARCHAR(80) NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    last_submit_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_invoice_applications_user_created
    ON invoice_applications(user_id, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_invoice_applications_remote_order
    ON invoice_applications(remote_order_id)
    WHERE remote_order_id IS NOT NULL AND remote_order_id <> '';

CREATE TABLE IF NOT EXISTS invoice_application_orders (
    application_id BIGINT NOT NULL REFERENCES invoice_applications(id) ON DELETE CASCADE,
    payment_order_id BIGINT NOT NULL,
    reserved BOOLEAN NOT NULL DEFAULT TRUE,
    PRIMARY KEY (application_id, payment_order_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_invoice_application_orders_reserved
    ON invoice_application_orders(payment_order_id)
    WHERE reserved;
CREATE INDEX IF NOT EXISTS idx_invoice_application_orders_application
    ON invoice_application_orders(application_id);
