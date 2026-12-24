package service

import (
	"context"
	"log/slog"
	"time"
)

const (
	intelligenceTestMaxRetries     = 3
	intelligenceTestAttemptTimeout = 15 * time.Minute
	intelligenceTestRunTimeout     = (intelligenceTestMaxRetries + 1) * intelligenceTestAttemptTimeout
)

func runIntelligenceTestWithRetry(ctx context.Context, result *IntelligenceTestResult, runAttempt func(context.Context) (*ScheduledTestResult, error)) {
	started := result.StartedAt
	for attempt := 0; attempt <= intelligenceTestMaxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			applyIntelligenceTestRun(ctx, result, nil, err)
			break
		}
		attemptCtx, cancel := context.WithTimeout(ctx, intelligenceTestAttemptTimeout)
		run, runErr := runAttempt(attemptCtx)
		if err := attemptCtx.Err(); err != nil {
			runErr = err
		}
		applyIntelligenceTestRun(attemptCtx, result, run, runErr)
		cancel()
		if runErr != nil {
			slog.Error("intelligence_test_upstream_failed", "config_id", result.ConfigID, "result_id", result.ID, "attempt", attempt+1, "error", runErr)
		}
		if result.Status != "failed" {
			break
		}
	}
	result.StartedAt = started
	result.FinishedAt = time.Now()
	result.LatencyMs = result.FinishedAt.Sub(started).Milliseconds()
}
