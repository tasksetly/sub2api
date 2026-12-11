//go:build unit

package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

func TestIsDeepSeekModel(t *testing.T) {
	deepseek := []string{
		"deepseek-flash", "deepseek-v4-flash", "deepseek-v4-pro", "deepseek-v4-flash-vision-exp",
		"deepseek-chat", "deepseek-reasoner", "deepseek-v3-2-251201",
		"deepseek-coder", "deepseek-foo", "deepseek-v4-pro-0813",
		"DEEPSEEK-V4-PRO", " deepseek-v4-flash ",
	}
	for _, m := range deepseek {
		require.True(t, isDeepSeekModel(m), "model %q should be deepseek", m)
	}

	nonDeepseek := []string{
		"gpt-5.4", "claude-sonnet-4", "deepseekcoder", // 无连字符不算 deepseek- 前缀
		"", " deepseek", // 无连字符后缀
	}
	for _, m := range nonDeepseek {
		require.False(t, isDeepSeekModel(m), "model %q should not be deepseek", m)
	}
}

// ---------------------------------------------------------------------------
// DeepSeek 默认价卡始终按官方峰值计费；分组/渠道自定义定价保持配置值
// ---------------------------------------------------------------------------

func TestCalculateCostUnified_DeepseekDefaultCardAlwaysUsesPeakPrice(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	peakTotal := 1000*2e-6 + 500*8e-6 + 1000*4e-8

	firstTime, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-flash", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, peakTotal, firstTime.TotalCost, 1e-10)

	secondTime, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-flash", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, peakTotal, secondTime.TotalCost, 1e-10)
}

func TestCalculateCostUnified_DeepseekProDefaultCardAlwaysUsesPeakPrice(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	peakTotal := 1000*9e-6 + 500*27e-6 + 1000*0.3e-6

	firstTime, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-pro", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, peakTotal, firstTime.TotalCost, 1e-10)

	secondTime, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-pro", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 6, 30, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, peakTotal, secondTime.TotalCost, 1e-10)
}

func TestCalculateCostUnified_DeepseekVersionedNameAlwaysUsesPeakPrice(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	peakTotal := 1000*2e-6 + 500*8e-6 + 1000*4e-8

	firstTime, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-flash-0731", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, peakTotal, firstTime.TotalCost, 1e-10)

	secondTime, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-flash-0731", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, peakTotal, secondTime.TotalCost, 1e-10)
}

func TestCalculateCostUnified_DeepseekGroupPricingUsesConfiguredRates(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	inputPrice := 1e-6
	outputPrice := 2e-6
	group := &Group{
		ID: 1, Name: "ds-group", Platform: PlatformDeepseek, Status: StatusActive,
		ModelPricing: []ChannelModelPricing{{
			Models: []string{"deepseek-v4-flash"}, BillingMode: BillingModeToken,
			InputPrice: &inputPrice, OutputPrice: &outputPrice,
		}},
	}
	resolved := resolver.Resolve(context.Background(), PricingInput{Model: "deepseek-v4-flash", Group: group})
	require.Equal(t, PricingSourceGroup, resolved.Source)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	// 缓存读取未配置时沿用 DeepSeek 峰值缓存读取价。
	groupTotal := 1000*1e-6 + 500*2e-6 + 1000*4e-8

	for _, pricingAt := range []time.Time{
		time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC), // 低谷
		time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC),  // 高峰
	} {
		cost, err := bs.CalculateCostUnified(CostInput{
			Ctx: context.Background(), Model: "deepseek-v4-flash", Group: group,
			Tokens: tokens, RateMultiplier: 1.0, Resolver: resolver, PricingAt: pricingAt,
		})
		require.NoError(t, err)
		require.InDelta(t, groupTotal, cost.TotalCost, 1e-10,
			"分组自定义定价应按配置数值计费（pricingAt=%v）", pricingAt)
	}
}

func TestCalculateCostUnified_NonDeepseekDefaultCardNotScaledByPeak(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500}
	total := 1000*3e-6 + 500*15e-6 // claude-sonnet-4 fallback

	for _, pricingAt := range []time.Time{
		time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC),
	} {
		cost, err := bs.CalculateCostUnified(CostInput{
			Ctx: context.Background(), Model: "claude-sonnet-4", Tokens: tokens,
			RateMultiplier: 1.0, Resolver: resolver, PricingAt: pricingAt,
		})
		require.NoError(t, err)
		require.InDelta(t, total, cost.TotalCost, 1e-10,
			"非 DeepSeek 默认价不应随请求时点变化（pricingAt=%v）", pricingAt)
	}
}

func TestCalculateCostUnified_DeepseekPricingAtZeroFallsBackToNow(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500}
	base := CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-flash", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
	}

	// PricingAt 零值 → 回退 timezone.Now()，与显式传入当前时刻结果一致。
	costZero, err := bs.CalculateCostUnified(base)
	require.NoError(t, err)

	costNow, err := bs.CalculateCostUnified(CostInput{
		Ctx: base.Ctx, Model: base.Model, Tokens: base.Tokens,
		RateMultiplier: base.RateMultiplier, Resolver: base.Resolver,
		PricingAt: timezone.Now(),
	})
	require.NoError(t, err)
	require.Equal(t, costZero.TotalCost, costNow.TotalCost)
}

// ---------------------------------------------------------------------------
// 官方价强制覆盖（远端旧价兜底）与未知 deepseek-* flash 兜底
// ---------------------------------------------------------------------------

func TestGetModelPricing_DeepseekForcesOfficialRatesOverJSON(t *testing.T) {
	// JSON 给任意价（模拟远端外币/旧价），deepseek-* 必须被强制覆盖为官方人民币峰值价。
	pricingSvc := &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"deepseek-flash":               {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
		"deepseek-v4-flash":            {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
		"deepseek-v4-pro":              {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
		"deepseek-v4-flash-vision-exp": {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
		"deepseek-chat":                {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
		"deepseek-reasoner":            {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
	}}
	bs := NewBillingService(&config.Config{}, pricingSvc)

	tests := []struct {
		model                    string
		input, output, cacheRead float64
	}{
		{"deepseek-flash", 2e-6, 8e-6, 4e-8},
		{"deepseek-v4-flash", 2e-6, 8e-6, 4e-8},
		{"deepseek-v4-flash-vision-exp", 2e-6, 8e-6, 4e-8},
		// 已停服的 chat/reasoner 统一沿用固定 Flash 峰值价。
		{"deepseek-chat", 2e-6, 8e-6, 4e-8},
		{"deepseek-reasoner", 2e-6, 8e-6, 4e-8},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			// Flash 默认价格不随请求时段切换。
			pricing, err := bs.GetModelPricing(tt.model)
			require.NoError(t, err)
			require.InDelta(t, tt.input, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, tt.output, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, tt.cacheRead, pricing.CacheReadPricePerToken, 1e-15)
			// 固定时点复核：仍走 Flash 峰值价。
			atPricing, err := bs.getModelPricingAt(tt.model, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
			require.NoError(t, err)
			require.InDelta(t, tt.input, atPricing.InputPricePerToken, 1e-15)
			require.InDelta(t, tt.output, atPricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, tt.cacheRead, atPricing.CacheReadPricePerToken, 1e-15)
			require.True(t, bs.HasIdentifiedTokenPricing(tt.model))
		})
	}

	// pro 档（含版本化名称）：断言经固定时点的 getModelPricingAt，不依赖墙上时钟。
	for _, model := range []string{"deepseek-v4-pro", "deepseek-v4-pro-0813"} {
		t.Run(model+"/after-september-14", func(t *testing.T) {
			pricing, err := bs.getModelPricingAt(model, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
			require.NoError(t, err)
			require.InDelta(t, 9e-6, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, 27e-6, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, 0.3e-6, pricing.CacheReadPricePerToken, 1e-15)
		})
	}

	// 原计划切换时点前后均保持 Pro 价。
	proBefore, err := bs.getModelPricingAt("deepseek-v4-pro", time.Date(2026, 9, 14, 3, 59, 59, 0, time.UTC))
	require.NoError(t, err)
	require.InDelta(t, 9e-6, proBefore.InputPricePerToken, 1e-15)
	require.InDelta(t, 27e-6, proBefore.OutputPricePerToken, 1e-15)
	require.InDelta(t, 0.3e-6, proBefore.CacheReadPricePerToken, 1e-15)
	proAtCutoff, err := bs.getModelPricingAt("deepseek-v4-pro", time.Date(2026, 9, 14, 4, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.InDelta(t, 9e-6, proAtCutoff.InputPricePerToken, 1e-15)
	require.InDelta(t, 27e-6, proAtCutoff.OutputPricePerToken, 1e-15)
	require.InDelta(t, 0.3e-6, proAtCutoff.CacheReadPricePerToken, 1e-15)

	// 版本化名称（不在 JSON / fallbackPrices 精确表中）：按子串归档计价。
	// flash-0731 归 flash 档，GetModelPricing 断言稳定。
	versioned := []struct {
		model                    string
		input, output, cacheRead float64
	}{
		{"deepseek-v4-flash-0731", 2e-6, 8e-6, 4e-8},
	}
	for _, tt := range versioned {
		t.Run(tt.model, func(t *testing.T) {
			pricing, err := bs.GetModelPricing(tt.model)
			require.NoError(t, err)
			require.InDelta(t, tt.input, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, tt.output, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, tt.cacheRead, pricing.CacheReadPricePerToken, 1e-15)
		})
	}
}

func TestGetModelPricing_UnknownDeepseekMapsToFlash(t *testing.T) {
	// JSON 含 0 占位条目（如旧 deepseek-v3-2-251201）：未知 deepseek-* 不再
	// fail-closed，统一按 Flash 峰值价兜底，不得按 0 计费。
	pricingSvc := &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"deepseek-v3-2-251201": {InputCostPerToken: 0, OutputCostPerToken: 0},
	}}
	bs := NewBillingService(&config.Config{}, pricingSvc)

	for _, m := range []string{"deepseek-v3-2-251201", "deepseek-chat", "deepseek-reasoner", "deepseek-foo"} {
		t.Run(m, func(t *testing.T) {
			pricing, err := bs.GetModelPricing(m)
			require.NoError(t, err)
			require.InDelta(t, 2e-6, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, 8e-6, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, 4e-8, pricing.CacheReadPricePerToken, 1e-15)
		})
	}
}

// ---------------------------------------------------------------------------
// 本地通用价格目录保留上游原始价格；DeepSeek 计费策略会覆盖为人民币峰值价。
// ---------------------------------------------------------------------------

func TestDeepseekPricingFileRetainsRawCatalogRates(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "resources", "model-pricing", "model_prices_and_context_window.json"))
	require.NoError(t, err)

	pricingSvc := &PricingService{}
	pricingData, err := pricingSvc.parsePricingData(data)
	require.NoError(t, err)

	_, ok := pricingData["deepseek-v3-2-251201"]
	require.False(t, ok, "deepseek-v3-2-251201（$0 占位条目）必须从价格表中移除")
	for _, discontinued := range []string{"deepseek-chat", "deepseek-reasoner"} {
		_, ok := pricingData[discontinued]
		require.False(t, ok, "%s 已停止服务，必须从价格表中移除", discontinued)
	}

	tests := []struct {
		model                    string
		input, output, cacheRead float64
	}{
		{"deepseek-flash", 1.5e-7, 6e-7, 3e-9},
		{"deepseek-v4-flash", 1.5e-7, 6e-7, 3e-9},
		{"deepseek-v4-flash-vision-exp", 1.5e-7, 6e-7, 3e-9},
		{"deepseek-v4-pro", 6.6e-7, 1.98e-6, 2.2e-8},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			entry, ok := pricingData[tt.model]
			require.True(t, ok, "model %s must exist in pricing file", tt.model)
			require.InDelta(t, tt.input, entry.InputCostPerToken, 1e-15)
			require.InDelta(t, tt.output, entry.OutputCostPerToken, 1e-15)
			require.InDelta(t, tt.cacheRead, entry.CacheReadInputTokenCost, 1e-15)
		})
	}
}

// ---------------------------------------------------------------------------
// DeepSeek 默认计费固定使用官方峰值价，与请求时段无关。
// ---------------------------------------------------------------------------

func TestCalculateCostUnified_DeepseekFlashAndLegacyFlashShareNewRates(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	peakTotal := 1000*2e-6 + 500*8e-6 + 1000*4e-8

	// 新旧 Flash 名称均固定使用峰值价。
	for _, model := range []string{"deepseek-flash", "deepseek-v4-flash"} {
		cost, err := bs.CalculateCostUnified(CostInput{
			Ctx: context.Background(), Model: model, Tokens: tokens,
			RateMultiplier: 1.0, Resolver: resolver,
			PricingAt: time.Date(2026, 9, 14, 12, 0, 0, 0, time.UTC),
		})
		require.NoError(t, err)
		require.InDelta(t, peakTotal, cost.TotalCost, 1e-10, "model %s must use peak flash rates", model)
	}
}

func TestCalculateCostUnified_DeepseekProRetainsRatesAfterSeptember14(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	proTotal := 1000*9e-6 + 500*27e-6 + 1000*0.3e-6

	// 请求时点早于旧计划切换时间：仍按 Pro 峰值价。
	before, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-pro", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, proTotal, before.TotalCost, 1e-10,
		"deepseek-v4-pro must use Pro rates before September 14")

	// 请求时点经过旧计划切换时间：仍按 Pro 峰值价。
	after, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-pro", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 9, 14, 4, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, proTotal, after.TotalCost, 1e-10,
		"deepseek-v4-pro must retain Pro rates on September 14")

	// 版本化名称同口径：deepseek-v4-pro-0813 也保持 Pro 价。
	versioned, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-pro-0813", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 9, 14, 4, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, proTotal, versioned.TotalCost, 1e-10,
		"versioned pro names must retain Pro rates on September 14")
}

// Explicit override-file token prices are final operator rates, including zero.
// Fields absent from that patch still use the official default and peak policy.
func TestDeepseekOverrideFileTokenPrices(t *testing.T) {
	type prices struct{ input, output, cacheRead float64 }
	official := prices{1.5e-7, 6e-7, 3e-9}
	officialPeak := prices{3e-7, 1.2e-6, 6e-9}
	custom := prices{2e-6, 3e-6, 4e-7}
	fullPatch := `{"input_cost_per_token":0.000002,"output_cost_per_token":0.000003,"cache_read_input_token_cost":0.0000004}`
	cases := []struct {
		name, model, layer, patch string
		offPeak, peak             prices
	}{
		{"flash full", "deepseek-flash", "catalog", fullPatch, custom, custom},
		{"pro full", "deepseek-v4-pro", "catalog", fullPatch, custom, custom},
		{"versioned pro full", "deepseek-v4-pro-0813", "catalog", fullPatch, custom, custom},
		{"fallback full", "deepseek-flash", "fallback", fullPatch, custom, custom},
		{"custom model override only", "deepseek-custom", "override", fullPatch, custom, custom},
		{"override only", "deepseek-flash", "override", fullPatch, custom, custom},
		{"input only", "deepseek-flash", "catalog", `{"input_cost_per_token":0.000002}`, prices{2e-6, 6e-7, 3e-9}, prices{2e-6, 1.2e-6, 6e-9}},
		{"zero input", "deepseek-flash", "catalog", `{"input_cost_per_token":0}`, prices{0, 6e-7, 3e-9}, prices{0, 1.2e-6, 6e-9}},
		{"zero output", "deepseek-flash", "catalog", `{"output_cost_per_token":0}`, prices{1.5e-7, 0, 3e-9}, prices{3e-7, 0, 6e-9}},
		{"zero cache read", "deepseek-flash", "catalog", `{"cache_read_input_token_cost":0}`, prices{1.5e-7, 6e-7, 0}, prices{3e-7, 1.2e-6, 0}},
		{"metadata only", "deepseek-flash", "catalog", `{"supports_prompt_caching":true}`, official, officialPeak},
		{"null input", "deepseek-flash", "catalog", `{"input_cost_per_token":null}`, official, officialPeak},
		{"negative input", "deepseek-flash", "catalog", `{"input_cost_per_token":-0.000002}`, official, officialPeak},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			cfg := &config.Config{}
			cfg.Pricing.DataDir = dir
			cfg.Pricing.OverrideFile = filepath.Join(dir, "overrides.json")
			require.NoError(t, os.WriteFile(cfg.Pricing.OverrideFile, []byte(`{"`+tc.model+`":`+tc.patch+`}`), 0644))
			// Deliberately stale catalog rates must still be corrected for every
			// field that the operator did not explicitly override.
			catalog := []byte(`{"` + tc.model + `":{"input_cost_per_token":0.00001,"output_cost_per_token":0.00002,"cache_read_input_token_cost":0.000001}}`)
			if tc.layer == "fallback" {
				cfg.Pricing.FallbackFile = filepath.Join(dir, "fallback.json")
				require.NoError(t, os.WriteFile(cfg.Pricing.FallbackFile, catalog, 0644))
			}
			if tc.layer != "catalog" {
				catalog = []byte(`{"other-model":{"input_cost_per_token":0.000001}}`)
			}
			svc := &PricingService{cfg: cfg}
			require.NoError(t, os.WriteFile(svc.getPricingFilePath(), catalog, 0644))
			require.NoError(t, svc.loadPricingData(svc.getPricingFilePath()))
			billing := NewBillingService(cfg, svc)
			resolver := NewModelPricingResolver(nil, billing)
			tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 2000}
			for _, slot := range []struct {
				name string
				at   time.Time
				want prices
			}{
				{"off peak", time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC), tc.offPeak},
				{"peak", time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC), tc.peak},
			} {
				t.Run(slot.name, func(t *testing.T) {
					cost, err := billing.CalculateCostUnified(CostInput{
						Ctx: context.Background(), Model: tc.model, Tokens: tokens, RateMultiplier: 1.25,
						Resolver: resolver, PricingAt: slot.at,
					})
					require.NoError(t, err)
					require.InDelta(t, 1000*slot.want.input, cost.InputCost, 1e-12)
					require.InDelta(t, 500*slot.want.output, cost.OutputCost, 1e-12)
					require.InDelta(t, 2000*slot.want.cacheRead, cost.CacheReadCost, 1e-12)
					want := 1000*slot.want.input + 500*slot.want.output + 2000*slot.want.cacheRead
					require.InDelta(t, want, cost.TotalCost, 1e-12)
					require.InDelta(t, want*1.25, cost.ActualCost, 1e-12)
					stats := tryModelFilePricing(billing, tc.model, tokens, "", slot.at, false)
					require.NotNil(t, stats)
					require.InDelta(t, want, *stats, 1e-12, "account statistics use the same override rates")
				})
			}
			// Catalog lookup and legacy estimates also retain the override.
			pricing, err := billing.GetModelPricing(tc.model)
			require.NoError(t, err)
			require.InDelta(t, tc.offPeak.input, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, tc.offPeak.output, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, tc.offPeak.cacheRead, pricing.CacheReadPricePerToken, 1e-15)
			estimate, err := billing.CalculateCost(tc.model, tokens, 1)
			require.NoError(t, err)
			want := 1000*tc.offPeak.input + 500*tc.offPeak.output + 2000*tc.offPeak.cacheRead
			require.InDelta(t, want, estimate.TotalCost, 1e-12)
		})
	}
}

func TestDeepseekOverrideFileReloadRestoresOfficialPolicy(t *testing.T) {
	svc := newHotReloadPricingService(t, `{"deepseek-flash":{"input_cost_per_token":0.00001,"output_cost_per_token":0.00002}}`,
		`{"deepseek-flash":{"input_cost_per_token":0.000002,"output_cost_per_token":0.000003,"cache_read_input_token_cost":0}}`)
	billing := NewBillingService(svc.cfg, svc)
	resolver := NewModelPricingResolver(nil, billing)
	check := func(wantInput, wantOutput, wantCacheRead float64) {
		t.Helper()
		cost, err := billing.CalculateCostUnified(CostInput{Ctx: context.Background(), Model: "deepseek-flash",
			Tokens: UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 2000}, RateMultiplier: 1,
			Resolver: resolver, PricingAt: time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC)})
		require.NoError(t, err)
		require.InDelta(t, wantInput, cost.InputCost, 1e-12)
		require.InDelta(t, wantOutput, cost.OutputCost, 1e-12)
		require.InDelta(t, wantCacheRead, cost.CacheReadCost, 1e-12)
	}
	check(0.002, 0.0015, 0)
	require.NoError(t, os.WriteFile(svc.cfg.Pricing.OverrideFile, []byte(`{"deepseek-flash":{"output_cost_per_token":0}}`), 0644))
	svc.reloadIfCustomFilesChanged()
	check(0.0003, 0, 0.000012)
	require.NoError(t, os.Remove(svc.cfg.Pricing.OverrideFile))
	svc.reloadIfCustomFilesChanged()
	check(0.0003, 0.0006, 0.000012)
}
