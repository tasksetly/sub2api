package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

type UpstreamIPCount struct {
	IP       string `json:"ip"`
	Requests int    `json:"requests"`
}

type UpstreamIPSummary struct {
	ProviderID int64             `json:"provider_id"`
	Provider   string            `json:"provider"`
	IPs        []UpstreamIPCount `json:"ips"`
	Scanned    int               `json:"scanned"`
	MissingIP  int               `json:"missing_ip"`
	Incomplete bool              `json:"incomplete"`
	Error      string            `json:"error,omitempty"`
}

type UpstreamIPReport struct {
	Start     time.Time           `json:"start"`
	End       time.Time           `json:"end"`
	Providers []UpstreamIPSummary `json:"providers"`
	IPs       []UpstreamIPCount   `json:"ips"`
}

// UpstreamRequestIPs reads the upstream's own request logs, not our incoming logs.
func (s *UpstreamProviderService) UpstreamRequestIPs(ctx context.Context) (*UpstreamIPReport, error) {
	providers, err := s.repo.ListSyncable(ctx)
	if err != nil {
		return nil, err
	}
	now := timezone.Now()
	report := &UpstreamIPReport{Start: timezone.StartOfDay(now), End: now, Providers: make([]UpstreamIPSummary, 0, len(providers)), IPs: make([]UpstreamIPCount, 0)}
	counts := make(map[string]int)
	for i := range providers {
		p := &providers[i]
		result := UpstreamIPSummary{ProviderID: p.ID, Provider: p.Name, IPs: make([]UpstreamIPCount, 0)}
		if err := s.readUpstreamRequestIPs(ctx, p, report.Start, report.End, &result); err != nil {
			result.Error = err.Error()
			result.Incomplete = true
		}
		for _, item := range result.IPs {
			counts[item.IP] += item.Requests
		}
		report.Providers = append(report.Providers, result)
	}
	for ip, count := range counts {
		report.IPs = append(report.IPs, UpstreamIPCount{IP: ip, Requests: count})
	}
	sort.Slice(report.IPs, func(i, j int) bool { return report.IPs[i].IP < report.IPs[j].IP })
	return report, nil
}

func (s *UpstreamProviderService) readUpstreamRequestIPs(ctx context.Context, p *UpstreamProvider, start, end time.Time, result *UpstreamIPSummary) error {
	token, err := s.ensureToken(ctx, p)
	if err != nil {
		return err
	}
	if p.ProviderType == UpstreamProviderTypeNewAPI && !isNewAPIDashboardToken(token) {
		return fmt.Errorf("NewAPI requires a dashboard PAT with access to usage logs")
	}
	counts := make(map[string]int)
	seen := make(map[string]bool)
	expected := -1
	processed := 0
	const pageSize, maxPages = 100, 100
	for page := 1; page <= maxPages; page++ {
		var path string
		if p.ProviderType == UpstreamProviderTypeNewAPI {
			path = fmt.Sprintf("/api/log/self?type=2&p=%d&page_size=%d&start_timestamp=%d&end_timestamp=%d", page, pageSize, start.Unix(), end.Unix())
		} else {
			date := start.Format("2006-01-02")
			path = fmt.Sprintf("/api/v1/usage?page=%d&page_size=%d&start_date=%s&end_date=%s&timezone=%s", page, pageSize, date, date, url.QueryEscape(timezone.Name()))
		}
		raw, err := s.client.do(ctx, p.BaseURL, http.MethodGet, path, token, nil)
		if err != nil {
			return err
		}
		var data struct {
			Total *int `json:"total"`
			Items []struct {
				ID        json.Number     `json:"id"`
				CreatedAt json.RawMessage `json:"created_at"`
				IPAddress string          `json:"ip_address"`
				IP        string          `json:"ip"`
			} `json:"items"`
		}
		if err := json.Unmarshal(raw, &data); err != nil {
			return fmt.Errorf("parse usage logs: %w", err)
		}
		if data.Total == nil || *data.Total < 0 || data.Items == nil {
			return fmt.Errorf("upstream usage pagination missing items or total")
		}
		if expected < 0 {
			expected = *data.Total
			if p.ProviderType == UpstreamProviderTypeNewAPI && expected >= 10000 {
				result.Incomplete = true
			}
		} else if expected != *data.Total {
			result.Incomplete = true
		}
		for _, item := range data.Items {
			if item.ID == "" || seen[item.ID.String()] {
				result.Incomplete = true
				continue
			}
			seen[item.ID.String()] = true
			if p.ProviderType != UpstreamProviderTypeNewAPI {
				var created time.Time
				if err := json.Unmarshal(item.CreatedAt, &created); err != nil {
					result.Incomplete = true
					continue
				}
				if created.Before(start) || created.After(end) {
					continue
				}
			}
			result.Scanned++
			ip := item.IPAddress
			if p.ProviderType == UpstreamProviderTypeNewAPI {
				ip = item.IP
			}
			parsed := net.ParseIP(ip)
			if parsed == nil {
				result.MissingIP++
				continue
			}
			counts[parsed.String()]++
		}
		processed += len(data.Items)
		if len(data.Items) == 0 || processed >= *data.Total {
			if processed != *data.Total {
				result.Incomplete = true
			}
			break
		}
		if page == maxPages {
			result.Incomplete = true
		}
	}
	for ip, count := range counts {
		result.IPs = append(result.IPs, UpstreamIPCount{IP: ip, Requests: count})
	}
	sort.Slice(result.IPs, func(i, j int) bool { return result.IPs[i].IP < result.IPs[j].IP })
	return nil
}
