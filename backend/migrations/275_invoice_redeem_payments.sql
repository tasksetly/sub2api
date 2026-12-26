-- Card-store invoice amounts are verified separately from the credit granted by the code.
CREATE TABLE invoice_redeem_payments (
    redeem_code_id BIGINT PRIMARY KEY REFERENCES redeem_codes(id) ON DELETE CASCADE,
    paid_amount NUMERIC(12,2) NOT NULL CHECK (paid_amount > 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Keep historical application links even if an administrator later deletes a used code.
CREATE TABLE invoice_application_redeems (
    application_id BIGINT NOT NULL REFERENCES invoice_applications(id) ON DELETE CASCADE,
    redeem_code_id BIGINT NOT NULL,
    reserved BOOLEAN NOT NULL DEFAULT TRUE,
    PRIMARY KEY (application_id, redeem_code_id)
);
CREATE UNIQUE INDEX idx_invoice_application_redeems_reserved
    ON invoice_application_redeems(redeem_code_id) WHERE reserved;

-- Online recharge creates an internal redemption code. It is only invoiceable via the payment order.
CREATE INDEX idx_payment_orders_invoice_recharge_code ON payment_orders(recharge_code) WHERE recharge_code <> '';
