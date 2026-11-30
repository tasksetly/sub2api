package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type smartRoutingRepository struct {
	db *sql.DB
}

func NewSmartRoutingRepository(db *sql.DB) service.SmartRoutingRepository {
	return &smartRoutingRepository{db: db}
}

const smartScoreColumns = `account_id, score, probe_score, live_score, cost_score, probe_weight,
 probe_success_rate, probe_latency_ms, probe_samples, probe_model, live_requests, live_errors,
 live_error_rate, live_ttft_ms, cost_rate, unsupported_models, consecutive_failures, abnormal_until,
 last_error, last_probe_at, next_probe_at, scored_at, updated_at`

func nullFloatPtr(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	f := v.Float64
	return &f
}

func nullTimePtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}

func (r *smartRoutingRepository) ListScores(ctx context.Context, accountIDs []int64) ([]*service.AccountSmartScore, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+smartScoreColumns+` FROM account_smart_scores WHERE account_id = ANY($1)`, pq.Array(accountIDs))
	if err != nil {
		return nil, fmt.Errorf("list smart scores: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.AccountSmartScore, 0)
	for rows.Next() {
		var item service.AccountSmartScore
		var probeScore, liveScore, costScore, probeRate sql.NullFloat64
		var liveErrorRate, liveTTFT, costRate sql.NullFloat64
		var probeLatency sql.NullInt64
		var unsupported []byte
		var abnormalUntil, lastProbeAt, nextProbeAt, scoredAt sql.NullTime
		if err := rows.Scan(&item.AccountID, &item.Score, &probeScore, &liveScore, &costScore, &item.ProbeWeight,
			&probeRate, &probeLatency, &item.ProbeSamples, &item.ProbeModel, &item.LiveRequests, &item.LiveErrors,
			&liveErrorRate, &liveTTFT, &costRate, &unsupported, &item.ConsecutiveFailures, &abnormalUntil,
			&item.LastError, &lastProbeAt, &nextProbeAt, &scoredAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.ProbeScore = nullFloatPtr(probeScore)
		item.LiveScore = nullFloatPtr(liveScore)
		item.CostScore = nullFloatPtr(costScore)
		item.ProbeSuccessRate = nullFloatPtr(probeRate)
		item.LiveErrorRate = nullFloatPtr(liveErrorRate)
		item.LiveTTFTMs = nullFloatPtr(liveTTFT)
		item.CostRate = nullFloatPtr(costRate)
		if probeLatency.Valid {
			v := probeLatency.Int64
			item.ProbeLatencyMs = &v
		}
		item.UnsupportedModels = map[string]time.Time{}
		if len(unsupported) > 0 {
			_ = json.Unmarshal(unsupported, &item.UnsupportedModels)
		}
		item.AbnormalUntil = nullTimePtr(abnormalUntil)
		item.LastProbeAt = nullTimePtr(lastProbeAt)
		item.NextProbeAt = nullTimePtr(nextProbeAt)
		item.ScoredAt = nullTimePtr(scoredAt)
		out = append(out, &item)
	}
	return out, rows.Err()
}

func (r *smartRoutingRepository) ListScoreBrief(ctx context.Context) ([]service.SmartRoutingScoreBrief, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT account_id, score, abnormal_until FROM account_smart_scores`)
	if err != nil {
		return nil, fmt.Errorf("list smart score brief: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.SmartRoutingScoreBrief, 0)
	for rows.Next() {
		var item service.SmartRoutingScoreBrief
		var abnormal sql.NullTime
		if err := rows.Scan(&item.AccountID, &item.Score, &abnormal); err != nil {
			return nil, err
		}
		item.AbnormalUntil = nullTimePtr(abnormal)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *smartRoutingRepository) UpsertProbeState(ctx context.Context, state *service.AccountSmartScore) error {
	unsupported, err := json.Marshal(state.UnsupportedModels)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO account_smart_scores
        (account_id, unsupported_models, consecutive_failures, abnormal_until, last_error, last_probe_at, next_probe_at, updated_at)
        VALUES ($1, $2::jsonb, $3, $4, $5, $6, $7, NOW())
        ON CONFLICT (account_id) DO UPDATE SET
        unsupported_models = EXCLUDED.unsupported_models,
        consecutive_failures = EXCLUDED.consecutive_failures,
        abnormal_until = EXCLUDED.abnormal_until,
        last_error = EXCLUDED.last_error,
        last_probe_at = EXCLUDED.last_probe_at,
        next_probe_at = EXCLUDED.next_probe_at,
        updated_at = NOW()`,
		state.AccountID, string(unsupported), state.ConsecutiveFailures, state.AbnormalUntil,
		state.LastError, state.LastProbeAt, state.NextProbeAt)
	if err != nil {
		return fmt.Errorf("upsert smart probe state: %w", err)
	}
	return nil
}

func (r *smartRoutingRepository) UpsertScores(ctx context.Context, scores []*service.AccountSmartScore) error {
	if len(scores) == 0 {
		return nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO account_smart_scores
        (account_id, score, probe_score, live_score, cost_score, probe_weight, probe_success_rate,
         probe_latency_ms, probe_samples, probe_model, live_requests, live_errors, live_error_rate,
         live_ttft_ms, cost_rate, scored_at, updated_at)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, NOW())
        ON CONFLICT (account_id) DO UPDATE SET
        score = EXCLUDED.score,
        probe_score = EXCLUDED.probe_score,
        live_score = EXCLUDED.live_score,
        cost_score = EXCLUDED.cost_score,
        probe_weight = EXCLUDED.probe_weight,
        probe_success_rate = EXCLUDED.probe_success_rate,
        probe_latency_ms = EXCLUDED.probe_latency_ms,
        probe_samples = EXCLUDED.probe_samples,
        probe_model = EXCLUDED.probe_model,
        live_requests = EXCLUDED.live_requests,
        live_errors = EXCLUDED.live_errors,
        live_error_rate = EXCLUDED.live_error_rate,
        live_ttft_ms = EXCLUDED.live_ttft_ms,
        cost_rate = EXCLUDED.cost_rate,
        scored_at = EXCLUDED.scored_at,
        updated_at = NOW()`)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()
	for _, s := range scores {
		if _, err := stmt.ExecContext(ctx, s.AccountID, s.Score, s.ProbeScore, s.LiveScore, s.CostScore, s.ProbeWeight,
			s.ProbeSuccessRate, s.ProbeLatencyMs, s.ProbeSamples, s.ProbeModel, s.LiveRequests, s.LiveErrors,
			s.LiveErrorRate, s.LiveTTFTMs, s.CostRate, s.ScoredAt); err != nil {
			return fmt.Errorf("upsert smart score account=%d: %w", s.AccountID, err)
		}
	}
	return tx.Commit()
}

func (r *smartRoutingRepository) InsertProbeResult(ctx context.Context, result *service.SmartProbeResult, keep int) error {
	attempts, err := json.Marshal(result.Attempts)
	if err != nil {
		return err
	}
	if result.Attempts == nil {
		attempts = []byte("[]")
	}
	if _, err := r.db.ExecContext(ctx, `INSERT INTO account_smart_probe_results
        (account_id, success, model, latency_ms, error_code, error_message, attempts)
        VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb)`,
		result.AccountID, result.Success, result.Model, result.LatencyMs, result.ErrorCode, result.ErrorMessage, string(attempts)); err != nil {
		return fmt.Errorf("insert smart probe result: %w", err)
	}
	_, err = r.db.ExecContext(ctx, `DELETE FROM account_smart_probe_results
        WHERE account_id = $1 AND id NOT IN (
            SELECT id FROM account_smart_probe_results WHERE account_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2)`,
		result.AccountID, keep)
	if err != nil {
		return fmt.Errorf("trim smart probe results: %w", err)
	}
	return nil
}

func scanSmartProbeResult(rows *sql.Rows) (*service.SmartProbeResult, error) {
	var item service.SmartProbeResult
	var attempts []byte
	if err := rows.Scan(&item.ID, &item.AccountID, &item.Success, &item.Model, &item.LatencyMs,
		&item.ErrorCode, &item.ErrorMessage, &attempts, &item.CreatedAt); err != nil {
		return nil, err
	}
	item.Attempts = []service.SmartProbeAttempt{}
	if len(attempts) > 0 {
		_ = json.Unmarshal(attempts, &item.Attempts)
	}
	return &item, nil
}

func (r *smartRoutingRepository) ListRecentProbeResults(ctx context.Context, accountIDs []int64, perAccount int) (map[int64][]*service.SmartProbeResult, error) {
	out := map[int64][]*service.SmartProbeResult{}
	if len(accountIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, account_id, success, model, latency_ms, error_code, error_message, attempts, created_at
        FROM (
            SELECT *, ROW_NUMBER() OVER (PARTITION BY account_id ORDER BY created_at DESC, id DESC) AS rn
            FROM account_smart_probe_results WHERE account_id = ANY($1)
        ) t WHERE rn <= $2 ORDER BY account_id, created_at DESC, id DESC`, pq.Array(accountIDs), perAccount)
	if err != nil {
		return nil, fmt.Errorf("list recent smart probe results: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		item, err := scanSmartProbeResult(rows)
		if err != nil {
			return nil, err
		}
		out[item.AccountID] = append(out[item.AccountID], item)
	}
	return out, rows.Err()
}

func (r *smartRoutingRepository) ListProbeResults(ctx context.Context, accountID int64, limit int) ([]*service.SmartProbeResult, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, account_id, success, model, latency_ms, error_code, error_message, attempts, created_at
        FROM account_smart_probe_results WHERE account_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, accountID, limit)
	if err != nil {
		return nil, fmt.Errorf("list smart probe results: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.SmartProbeResult, 0)
	for rows.Next() {
		item, err := scanSmartProbeResult(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *smartRoutingRepository) ListLiveSuccess(ctx context.Context, accountIDs []int64, since time.Time) ([]service.SmartLiveStat, error) {
	if len(accountIDs) == 0 {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, `SELECT account_id, COALESCE(model, ''), COUNT(*),
        COALESCE(AVG(first_token_ms) FILTER (WHERE first_token_ms > 0), 0)
        FROM usage_logs WHERE account_id = ANY($1) AND created_at >= $2
        GROUP BY account_id, model`, pq.Array(accountIDs), since)
	if err != nil {
		return nil, fmt.Errorf("list smart live success: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.SmartLiveStat, 0)
	for rows.Next() {
		var item service.SmartLiveStat
		if err := rows.Scan(&item.AccountID, &item.Model, &item.Requests, &item.TTFTMs); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ListLiveErrors 只统计上游原因的错误，口径与运维大盘的上游错误一致（排除 429/529 与业务限制）。
func (r *smartRoutingRepository) ListLiveErrors(ctx context.Context, accountIDs []int64, since time.Time) (map[int64]int, error) {
	out := map[int64]int{}
	if len(accountIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `SELECT account_id, COUNT(*) FROM ops_error_logs
        WHERE account_id = ANY($1) AND created_at >= $2
          AND error_owner = 'provider' AND NOT is_business_limited
          AND COALESCE(is_count_tokens, false) = false
          AND COALESCE(upstream_status_code, status_code, 0) NOT IN (429, 529)
        GROUP BY account_id`, pq.Array(accountIDs), since)
	if err != nil {
		return nil, fmt.Errorf("list smart live errors: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var count int
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		out[id] = count
	}
	return out, rows.Err()
}
