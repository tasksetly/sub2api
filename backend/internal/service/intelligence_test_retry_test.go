//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIntelligenceTestRetriesOnlyFailedDetections(t *testing.T) {
	for _, tc := range []struct {
		name       string
		mode       string
		failures   int
		failedRun  *ScheduledTestResult
		runErr     error
		answer     string
		wantStatus string
		wantError  string
		wantCalls  int
	}{
		{name: "passed", mode: "candy", answer: "21", wantStatus: "validated", wantCalls: 1},
		{name: "incorrect", mode: "candy", answer: "29", wantStatus: "incorrect", wantCalls: 1},
		{
			name: "transport failure recovers", mode: "candy", failures: 1,
			runErr: errors.New("connection reset"), answer: "21", wantStatus: "validated", wantCalls: 2,
		},
		{
			name: "timeout recovers", mode: "candy", failures: 1,
			runErr: context.DeadlineExceeded, answer: "21", wantStatus: "validated", wantCalls: 2,
		},
		{
			name: "empty answer recovers to incorrect", mode: "candy", failures: 1,
			failedRun: &ScheduledTestResult{Status: "success", ResponseText: " \n"},
			answer: "29", wantStatus: "incorrect", wantCalls: 2,
		},
		{
			name: "third retry passes", mode: "candy", failures: 3,
			failedRun: &ScheduledTestResult{Status: "failed", ErrorCode: 503},
			answer: "21", wantStatus: "validated", wantCalls: 4,
		},
		{
			name: "upstream failures exhausted", mode: "candy", failures: 4,
			failedRun: &ScheduledTestResult{Status: "failed", ErrorCode: 503, ResponseText: "private body 21"},
			wantStatus: "failed", wantError: "upstream HTTP 503", wantCalls: 4,
		},
		{
			name: "empty answers exhausted", mode: "candy", failures: 4,
			failedRun: &ScheduledTestResult{Status: "success", ResponseText: " \n"},
			wantStatus: "failed", wantError: "empty_response", wantCalls: 4,
		},
		{
			name: "missing results exhausted", mode: "candy", failures: 4,
			wantStatus: "failed", wantError: "upstream test failed", wantCalls: 4,
		},
		{
			name: "invalid SVG recovers", mode: "svg", failures: 1,
			failedRun: &ScheduledTestResult{Status: "success", ResponseText: "just text"},
			answer: "<svg/>", wantStatus: "validated", wantCalls: 2,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			started := time.Now().Add(-time.Second)
			result := &IntelligenceTestResult{AnswerMode: tc.mode, StartedAt: started}
			var attempts []context.Context
			runIntelligenceTestWithRetry(context.Background(), result, func(ctx context.Context) (*ScheduledTestResult, error) {
				require.Less(t, len(attempts), tc.wantCalls, "unexpected retry")
				require.NoError(t, ctx.Err())
				deadline, ok := ctx.Deadline()
				require.True(t, ok)
				require.InDelta(t, (15 * time.Minute).Seconds(), time.Until(deadline).Seconds(), 1)
				attempts = append(attempts, ctx)
				if len(attempts) <= tc.failures {
					return tc.failedRun, tc.runErr
				}
				now := time.Now()
				return &ScheduledTestResult{Status: "success", ResponseText: tc.answer, StartedAt: now, FinishedAt: now}, nil
			})

			require.Len(t, attempts, tc.wantCalls)
			require.Equal(t, tc.wantStatus, result.Status)
			require.Equal(t, tc.wantStatus == "validated", result.Check)
			require.Equal(t, tc.wantError, result.ErrorMessage)
			require.Equal(t, started, result.StartedAt)
			require.GreaterOrEqual(t, result.LatencyMs, int64(1000))
			require.Equal(t, result.FinishedAt.Sub(started).Milliseconds(), result.LatencyMs)
			if tc.mode == "candy" && tc.wantStatus != "failed" {
				require.Equal(t, tc.answer, result.ResponseText)
			} else {
				require.Empty(t, result.ResponseText)
			}
			if tc.mode == "svg" && tc.wantStatus == "validated" {
				require.Equal(t, tc.answer, result.SVGContent)
			} else {
				require.Empty(t, result.SVGContent)
			}
			for _, ctx := range attempts {
				require.ErrorIs(t, ctx.Err(), context.Canceled)
			}
		})
	}
}

func TestIntelligenceTestRetriesStopWhenParentContextEnds(t *testing.T) {
	for _, tc := range []struct {
		name      string
		beforeRun bool
		wantCalls int
	}{
		{name: "before first attempt", beforeRun: true, wantCalls: 0},
		{name: "during first attempt", wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.beforeRun {
				cancel()
			}
			calls := 0
			result := &IntelligenceTestResult{AnswerMode: "candy", StartedAt: time.Now()}
			runIntelligenceTestWithRetry(ctx, result, func(context.Context) (*ScheduledTestResult, error) {
				calls++
				cancel()
				return &ScheduledTestResult{Status: "success", ResponseText: "21"}, nil
			})
			require.Equal(t, tc.wantCalls, calls)
			require.Equal(t, "failed", result.Status)
			require.False(t, result.Check)
			require.Empty(t, result.ResponseText)
		})
	}
}

func TestIntelligenceTestRetriesRespectParentDeadline(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	result := &IntelligenceTestResult{AnswerMode: "candy", StartedAt: time.Now()}
	runIntelligenceTestWithRetry(ctx, result, func(context.Context) (*ScheduledTestResult, error) {
		t.Fatal("expired benchmark started an upstream attempt")
		return nil, nil
	})
	require.Equal(t, "failed", result.Status)
	require.Equal(t, "benchmark timed out", result.ErrorMessage)
	require.Empty(t, result.ResponseText)
}
