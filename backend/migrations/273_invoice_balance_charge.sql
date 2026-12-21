-- NULL hold and charge identify historical applications or rejected applications.
ALTER TABLE invoice_applications
    ADD COLUMN balance_hold_amount NUMERIC(20,2) CHECK (balance_hold_amount >= 0),
    ADD COLUMN balance_charged_amount NUMERIC(20,2) CHECK (balance_charged_amount >= 0);
