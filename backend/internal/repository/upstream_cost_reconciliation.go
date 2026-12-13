package repository

import (
	"context"
	"time"
)

func (r *upstreamProviderRepository) ReconciliationEmail(ctx context.Context) (string, error) {
	var email string
	err := scanSingleRow(ctx, r.sql, `SELECT email FROM upstream_cost_reconciliation_settings WHERE id = 1`, nil, &email)
	return email, err
}

func (r *upstreamProviderRepository) SetReconciliationEmail(ctx context.Context, email string) error {
	_, err := r.sql.ExecContext(ctx, `UPDATE upstream_cost_reconciliation_settings SET email = $1 WHERE id = 1`, email)
	return err
}

func (r *upstreamProviderRepository) ClaimReconciliationSlot(ctx context.Context, slot string) (bool, error) {
	result, err := r.sql.ExecContext(ctx, `UPDATE upstream_cost_reconciliation_settings SET last_slot = $1 WHERE id = 1 AND email <> '' AND last_slot <> $1`, slot)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (r *upstreamProviderRepository) ReconciliationLocalCost(ctx context.Context, id int64, start, end time.Time) (float64, error) {
	var cost float64
	err := scanSingleRow(ctx, r.sql, `SELECT COALESCE(SUM(account_cost), 0) FROM upstream_cost_entries WHERE provider_id = $1 AND created_at >= $2 AND created_at < $3`, []any{id, start, end}, &cost)
	return cost, err
}
