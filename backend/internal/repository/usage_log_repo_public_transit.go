package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// GetGroupCacheUsageSummary returns rolling cache usage totals grouped by public group ID.
func (r *usageLogRepository) GetGroupCacheUsageSummary(ctx context.Context, since24h, since7d time.Time) ([]service.PublicTransitGroupCacheUsageSummary, error) {
	const query = `
		SELECT
			g.id,
			COALESCE(SUM(CASE WHEN ul.created_at >= $1 THEN ul.input_tokens ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ul.created_at >= $1 THEN ul.cache_creation_tokens ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ul.created_at >= $1 THEN ul.cache_read_tokens ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ul.created_at >= $2 THEN ul.input_tokens ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ul.created_at >= $2 THEN ul.cache_creation_tokens ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ul.created_at >= $2 THEN ul.cache_read_tokens ELSE 0 END), 0),
			COALESCE(SUM(ul.input_tokens), 0),
			COALESCE(SUM(ul.cache_creation_tokens), 0),
			COALESCE(SUM(ul.cache_read_tokens), 0)
		FROM groups g
		LEFT JOIN usage_logs ul ON ul.group_id = g.id
		GROUP BY g.id
	`

	rows, err := r.sql.QueryContext(ctx, query, since24h, since7d)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var results []service.PublicTransitGroupCacheUsageSummary
	for rows.Next() {
		var row service.PublicTransitGroupCacheUsageSummary
		row.Last24h.Period = "last_24h"
		row.Last7d.Period = "last_7d"
		row.Total.Period = "total"
		if err := rows.Scan(
			&row.GroupID,
			&row.Last24h.InputTokens,
			&row.Last24h.CacheCreationTokens,
			&row.Last24h.CacheReadTokens,
			&row.Last7d.InputTokens,
			&row.Last7d.CacheCreationTokens,
			&row.Last7d.CacheReadTokens,
			&row.Total.InputTokens,
			&row.Total.CacheCreationTokens,
			&row.Total.CacheReadTokens,
		); err != nil {
			return nil, err
		}
		row.Last24h.CacheHitRate = publicCacheHitRate(row.Last24h)
		row.Last7d.CacheHitRate = publicCacheHitRate(row.Last7d)
		row.Total.CacheHitRate = publicCacheHitRate(row.Total)
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate group cache usage: %w", err)
	}
	return results, nil
}

func publicCacheHitRate(window service.PublicTransitCacheUsageWindow) float64 {
	promptTokens := window.InputTokens + window.CacheCreationTokens + window.CacheReadTokens
	if promptTokens <= 0 || window.CacheReadTokens <= 0 {
		return 0
	}
	return float64(window.CacheReadTokens) / float64(promptTokens) * 100
}
