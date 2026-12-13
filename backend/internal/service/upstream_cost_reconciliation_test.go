package service

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestUpstreamReconciliationSummaryEmail(t *testing.T) {
	cases := []struct {
		name    string
		results []UpstreamReconciliationResult
		calls   int
	}{
		{"combined differences exceed threshold", []UpstreamReconciliationResult{
			{Provider: "first", UpstreamCost: 2, Difference: 2},
			{Provider: "second", UpstreamCost: 4, Difference: 4},
		}, 1},
		{"equal to threshold", []UpstreamReconciliationResult{
			{UpstreamCost: 2, Difference: 2}, {UpstreamCost: 3, Difference: 3},
		}, 0},
		{"negative differences offset positive differences", []UpstreamReconciliationResult{
			{UpstreamCost: 8, Difference: 8}, {LocalCost: 3, Difference: -3},
		}, 0},
		{"failed provider excluded", []UpstreamReconciliationResult{
			{UpstreamCost: 4, Difference: 4}, {UpstreamCost: 10, Difference: 10, Error: "failed"},
		}, 0},
		{"no successful providers", []UpstreamReconciliationResult{{Error: "failed"}}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mailer := &upstreamAlertMailStub{}
			svc := &UpstreamProviderService{emailService: mailer}
			svc.notifyUpstreamReconciliation(context.Background(), "ops@example.com", tc.results)
			if mailer.calls != tc.calls {
				t.Fatalf("sent %d emails, want %d", mailer.calls, tc.calls)
			}
			if tc.calls > 0 && (mailer.to != "ops@example.com" || !strings.Contains(mailer.body, "first") || !strings.Contains(mailer.body, "second")) {
				t.Fatalf("summary missing recipient or provider details: to=%q body=%q", mailer.to, mailer.body)
			}
		})
	}
}

func TestUpstreamReconciliationSummaryErrorsAndEscaping(t *testing.T) {
	mailer := &upstreamAlertMailStub{err: errors.New("SMTP failed")}
	svc := &UpstreamProviderService{emailService: mailer}
	results := []UpstreamReconciliationResult{
		{Provider: "<failed>", Error: "failed"},
		{Provider: "<provider>", UpstreamCost: 6, Difference: 6},
	}
	svc.notifyUpstreamReconciliation(context.Background(), "ops@example.com", results)
	if mailer.calls != 1 || results[1].EmailError != "SMTP failed" {
		t.Fatalf("sending failure not reported: calls=%d results=%+v", mailer.calls, results)
	}
	if !strings.Contains(mailer.body, "&lt;provider&gt;") || !strings.Contains(mailer.body, "&lt;failed&gt;") {
		t.Fatalf("provider names not escaped or missing from summary: %q", mailer.body)
	}
}
