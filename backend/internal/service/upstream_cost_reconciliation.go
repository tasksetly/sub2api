package service

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

type upstreamReconciliationRepository interface {
	ReconciliationEmail(context.Context) (string, error)
	SetReconciliationEmail(context.Context, string) error
	ClaimReconciliationSlot(context.Context, string) (bool, error)
	ReconciliationLocalCost(context.Context, int64, time.Time, time.Time) (float64, error)
}

type UpstreamReconciliationResult struct {
	ProviderID   int64     `json:"provider_id"`
	Provider     string    `json:"provider"`
	Start        time.Time `json:"start"`
	End          time.Time `json:"end"`
	UpstreamCost float64   `json:"upstream_cost"`
	LocalCost    float64   `json:"local_cost"`
	Difference   float64   `json:"difference"`
	Error        string    `json:"error,omitempty"`
	EmailError   string    `json:"email_error,omitempty"`
}

const upstreamReconciliationAlertThresholdUSD = 5.0

func (s *UpstreamProviderService) ReconciliationEmail(ctx context.Context) (string, error) {
	repo, ok := s.repo.(upstreamReconciliationRepository)
	if !ok {
		return "", fmt.Errorf("reconciliation unavailable")
	}
	return repo.ReconciliationEmail(ctx)
}

func (s *UpstreamProviderService) SetReconciliationEmail(ctx context.Context, email string) error {
	email = strings.TrimSpace(email)
	if email != "" {
		address, err := parseSMTPAddress(email, "recipient")
		if err != nil || len(email) > 254 {
			return infraerrors.BadRequest("RECONCILIATION_EMAIL_INVALID", "invalid recipient email")
		}
		email = address.Address
	}
	repo, ok := s.repo.(upstreamReconciliationRepository)
	if !ok {
		return fmt.Errorf("reconciliation unavailable")
	}
	return repo.SetReconciliationEmail(ctx, email)
}

// ReconcileUpstreamCosts reads fresh upstream usage and the durable local ledger.
func (s *UpstreamProviderService) ReconcileUpstreamCosts(ctx context.Context) ([]UpstreamReconciliationResult, error) {
	repo, ok := s.repo.(upstreamReconciliationRepository)
	if !ok {
		return nil, fmt.Errorf("reconciliation unavailable")
	}
	email, err := repo.ReconciliationEmail(ctx)
	if err != nil {
		return nil, err
	}
	providers, err := s.repo.ListSyncable(ctx)
	if err != nil {
		return nil, err
	}
	results := make([]UpstreamReconciliationResult, 0, len(providers))
	for i := range providers {
		p := &providers[i]
		result := UpstreamReconciliationResult{ProviderID: p.ID, Provider: p.Name}
		err := s.reconcileProvider(ctx, repo, p, &result)
		if err != nil {
			result.Error = err.Error()
			results = append(results, result)
			continue
		}
		results = append(results, result)
	}
	if email != "" {
		s.notifyUpstreamReconciliation(ctx, email, results)
	}
	return results, nil
}

func (s *UpstreamProviderService) notifyUpstreamReconciliation(ctx context.Context, email string, results []UpstreamReconciliationResult) {
	var upstreamTotal, localTotal, totalDifference float64
	var body strings.Builder
	var firstSuccessful = -1
	var failed []string
	for i, result := range results {
		if result.Error != "" {
			failed = append(failed, html.EscapeString(result.Provider))
			continue
		}
		if firstSuccessful < 0 {
			firstSuccessful = i
		}
		upstreamTotal += result.UpstreamCost
		localTotal += result.LocalCost
		totalDifference += result.Difference
		fmt.Fprintf(&body, "<tr><td>%s</td><td>%.8f</td><td>%.8f</td><td>%.8f</td><td>%s — %s</td></tr>",
			html.EscapeString(result.Provider), result.UpstreamCost, result.LocalCost, result.Difference,
			html.EscapeString(result.Start.Format(time.RFC3339)), html.EscapeString(result.End.Format(time.RFC3339)))
	}
	if firstSuccessful < 0 || totalDifference <= upstreamReconciliationAlertThresholdUSD {
		return
	}
	message := fmt.Sprintf("<p>已成功核对的上游成本合计超过本地成本 %.8f USD，请检查是否存在未授权使用。记账延迟或计价口径不同也可能产生差异。</p><p>上游成本合计：%.8f USD<br>本地成本合计：%.8f USD</p><table border=1 cellpadding=6><tr><th>上游</th><th>上游成本 USD</th><th>本地成本 USD</th><th>差额 USD</th><th>核对区间</th></tr>%s</table>", totalDifference, upstreamTotal, localTotal, body.String())
	if len(failed) > 0 {
		message += "<p>以下上游核对失败，未计入合计：" + strings.Join(failed, "、") + "</p>"
	}
	if s.emailService == nil {
		results[firstSuccessful].EmailError = "email service unavailable"
		return
	}
	if err := s.emailService.SendEmail(ctx, email, "上游成本核对汇总异常 / Upstream cost discrepancy", message); err != nil {
		results[firstSuccessful].EmailError = err.Error()
	}
}

func (s *UpstreamProviderService) reconcileProvider(ctx context.Context, repo upstreamReconciliationRepository, p *UpstreamProvider, result *UpstreamReconciliationResult) error {
	token, err := s.ensureToken(ctx, p)
	if err != nil {
		return err
	}
	now := timezone.Now()
	start := timezone.StartOfDay(now)
	result.Start = start
	var path string
	if p.ProviderType == UpstreamProviderTypeNewAPI {
		if !isNewAPIDashboardToken(token) {
			return fmt.Errorf("NewAPI requires a dashboard PAT with access to usage statistics")
		}
		if now.Unix() <= start.Unix() {
			return fmt.Errorf("wait until the first second of the day has elapsed")
		}
		// NewAPI's end timestamp is inclusive and has one-second precision.
		path = fmt.Sprintf("/api/log/self/stat?type=2&start_timestamp=%d&end_timestamp=%d", start.Unix(), now.Unix()-1)
	} else {
		path = "/api/v1/usage/stats?period=today&timezone=" + url.QueryEscape(timezone.Name())
	}
	body, err := s.client.do(ctx, p.BaseURL, http.MethodGet, path, token, nil)
	if err != nil {
		return err
	}
	result.End = timezone.Now()
	if !timezone.StartOfDay(result.End).Equal(start) {
		return fmt.Errorf("reconciliation crossed midnight; retry")
	}
	if p.ProviderType == UpstreamProviderTypeNewAPI {
		result.End = now.Truncate(time.Second)
	}
	var data struct {
		TotalActualCost *float64 `json:"total_actual_cost"`
		Quota           *float64 `json:"quota"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return err
	}
	var used *float64
	if p.ProviderType == UpstreamProviderTypeNewAPI {
		if data.Quota != nil {
			value := *data.Quota / NewAPIQuotaPerUnit
			used = &value
		}
	} else {
		used = data.TotalActualCost
	}
	if used == nil || !validUpstreamMoney(*used) {
		return fmt.Errorf("upstream did not report valid consumption")
	}
	local, err := repo.ReconciliationLocalCost(ctx, p.ID, start, result.End)
	if err != nil {
		return err
	}
	result.UpstreamCost = *used * NormalizeRateCorrection(p.RateCorrection)
	result.LocalCost = local
	result.Difference = result.UpstreamCost - local
	return nil
}

func (s *UpstreamProviderService) ReconcileScheduled(ctx context.Context) {
	now := timezone.Now()
	if now.Hour() != 6 && now.Hour() != 12 && now.Hour() != 18 {
		return
	}
	repo, ok := s.repo.(upstreamReconciliationRepository)
	if !ok {
		return
	}
	slot := now.Format("2006-01-02-15")
	claimed, err := repo.ClaimReconciliationSlot(ctx, slot)
	if err != nil {
		slog.Warn("upstream_reconciliation_claim_failed", "error", err)
		return
	}
	if !claimed {
		return
	}
	results, err := s.ReconcileUpstreamCosts(ctx)
	if err != nil {
		slog.Warn("upstream_reconciliation_failed", "error", err)
		return
	}
	for _, result := range results {
		if result.Error != "" || result.EmailError != "" {
			slog.Warn("upstream_reconciliation_provider_failed", "provider_id", result.ProviderID, "error", result.Error, "email_error", result.EmailError)
		}
	}
}
