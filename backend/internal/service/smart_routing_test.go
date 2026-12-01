package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSmartRoutingOrderBestModeRespectsPriorityThenWeight(t *testing.T) {
	priorities := []int{2, 1, 1, 1}
	weights := []float64{0.99, 0.2, 0.9, 0.5}
	order := smartRoutingOrder(len(priorities),
		func(i int) int { return priorities[i] },
		func(i int) float64 { return weights[i] },
		SmartRoutingModeBest)
	require.Equal(t, []int{2, 3, 1, 0}, order)
}

func TestSmartRoutingOrderWeightedKeepsTiersAndAllCandidates(t *testing.T) {
	priorities := []int{1, 1, 0}
	weights := []float64{0.5, 0.5, 0.01}
	for range 50 {
		order := smartRoutingOrder(len(priorities),
			func(i int) int { return priorities[i] },
			func(i int) float64 { return weights[i] },
			SmartRoutingModeWeighted)
		require.Len(t, order, 3)
		require.Equal(t, 2, order[0], "higher priority tier must come first regardless of weight")
		require.ElementsMatch(t, []int{0, 1}, order[1:])
	}
}

func TestSmartRoutingWeightUsesIdlenessAndExponent(t *testing.T) {
	require.InDelta(t, 0.9, smartRoutingWeight(0.9, 0, 1), 1e-9)
	require.InDelta(t, 0.45, smartRoutingWeight(0.9, 50, 1), 1e-9)
	require.InDelta(t, 0.81, smartRoutingWeight(0.9, 0, 2), 1e-9)
	require.InDelta(t, 0.01, smartRoutingWeight(0.9, 100, 2), 1e-9)
}

func TestSmartRoutingSelectionWeightBestModeIgnoresLoad(t *testing.T) {
	snap := &smartRoutingSnapshot{
		cfg:    SmartRoutingConfig{SelectionMode: SmartRoutingModeBest, ScoreExponent: 2},
		scores: map[int64]float64{1: 0.9, 2: 0.6},
	}
	require.Greater(t, snap.selectionWeight(1, 90), snap.selectionWeight(2, 0))
	require.Greater(t, snap.selectionWeight(1, 0), snap.selectionWeight(1, 50))

	snap.cfg.SelectionMode = SmartRoutingModeWeighted
	require.Less(t, snap.selectionWeight(1, 90), snap.selectionWeight(2, 0))
	require.InDelta(t, 0.25, snap.selectionWeight(99, 0), 1e-9, "unscored accounts default to 0.5")
}

func TestSmartRoutingConfigNormalize(t *testing.T) {
	cfg := SmartRoutingConfig{
		GroupIDs:       []int64{3, 3, 0, 5},
		SelectionMode:  "unknown",
		PlatformModels: map[string][]string{"anthropic": {" opus ", "", "opus", "sonnet"}, "gemini": {" "}},
		ProbeWeight:    2,
		CostWeight:     -1,
		ScoreExponent:  9,
	}.Normalize()
	require.Equal(t, 5.0, cfg.ScoreExponent)
	require.Equal(t, 2.0, SmartRoutingConfig{}.Normalize().ScoreExponent)
	require.Equal(t, []int64{3, 5}, cfg.GroupIDs)
	require.Equal(t, SmartRoutingModeWeighted, cfg.SelectionMode)
	require.Equal(t, []string{"opus", "sonnet"}, cfg.PlatformModels["anthropic"])
	require.NotContains(t, cfg.PlatformModels, "gemini")
	require.Equal(t, 1.0, cfg.ProbeWeight)
	require.Equal(t, DefaultSmartRoutingConfig().CostWeight, cfg.CostWeight)
	require.Equal(t, []string{""}, cfg.ProbeModelsFor("openai"))
}

func TestSmartRoutingFilterAccountsFallsBackWhenAllAbnormal(t *testing.T) {
	future := time.Now().Add(time.Hour)
	snap := &smartRoutingSnapshot{abnormal: map[int64]time.Time{1: future, 2: future}}
	idOf := func(a Account) int64 { return a.ID }

	kept := smartRoutingFilterAccounts(snap, []Account{{ID: 1}, {ID: 3}}, idOf)
	require.Len(t, kept, 1)
	require.Equal(t, int64(3), kept[0].ID)

	all := smartRoutingFilterAccounts(snap, []Account{{ID: 1}, {ID: 2}}, idOf)
	require.Len(t, all, 2)
}

func TestSummarizeSmartProbesWeightsRecentResults(t *testing.T) {
	now := time.Now()
	m := summarizeSmartProbes([]*SmartProbeResult{
		{Success: true, Model: "opus", LatencyMs: 1000, CreatedAt: now},
		{Success: false, CreatedAt: now.Add(-time.Minute)},
		{Success: true, Model: "opus", LatencyMs: 3000, CreatedAt: now.Add(-2 * time.Minute)},
	})
	require.Equal(t, 3, m.samples)
	require.Equal(t, "opus", m.model)
	require.InDelta(t, 2000, m.latencyMs, 1e-9)
	expected := (1 + 0.85*0.85) / (1 + 0.85 + 0.85*0.85)
	require.InDelta(t, expected, m.successRate, 1e-9)
}

func TestSmartProbeModelUnavailable(t *testing.T) {
	require.True(t, smartProbeModelUnavailable(404, `{"error":{"message":"model not found: claude-x"}}`))
	require.True(t, smartProbeModelUnavailable(400, `{"error":{"code":"model_not_found","message":"The model does not exist"}}`))
	require.True(t, smartProbeModelUnavailable(0, "model gpt-x is not supported by this account"))
	require.False(t, smartProbeModelUnavailable(500, "internal server error"))
	require.False(t, smartProbeModelUnavailable(0, "context deadline exceeded"))
	require.False(t, smartProbeModelUnavailable(503, "model overloaded, not available"))
}

func TestSmartProbeAnswerOK(t *testing.T) {
	require.True(t, smartProbeAnswerOK("The answer is 2.", "2"))
	require.True(t, smartProbeAnswerOK("2", "2"))
	require.True(t, smartProbeAnswerOK("答案是 2", "2"))
	require.True(t, smartProbeAnswerOK("答案是2。", "2"))
	require.False(t, smartProbeAnswerOK("x2", "2"))
	require.True(t, smartProbeAnswerOK("`2`", "2"))
	require.True(t, smartProbeAnswerOK("12 or 2", "2"))
	require.True(t, smartProbeAnswerOK("anything", ""))
	require.False(t, smartProbeAnswerOK("3", "2"))
	require.False(t, smartProbeAnswerOK("12", "2"))
	require.False(t, smartProbeAnswerOK("3.2", "2"))
	require.False(t, smartProbeAnswerOK("2.5", "2"))
}

func TestSmartProbeTransientCode(t *testing.T) {
	for _, code := range []int{429, 503, 529} {
		require.True(t, smartProbeTransientCode(code), code)
	}
	for _, code := range []int{0, 400, 401, 500, 502, 504} {
		require.False(t, smartProbeTransientCode(code), code)
	}
}

func TestSmartRoutingAbnormalOnNilSnapshot(t *testing.T) {
	var snap *smartRoutingSnapshot
	require.False(t, snap.isAbnormal(1, time.Now()))
	items := []Account{{ID: 1}}
	require.Equal(t, items, smartRoutingFilterAccounts(snap, items, func(a Account) int64 { return a.ID }))
}
