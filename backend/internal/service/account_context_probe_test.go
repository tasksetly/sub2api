//go:build unit

package service

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai_compat"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestAccountContextTestTolerance(t *testing.T) {
	for _, tc := range []struct {
		name     string
		reported int
		inflated bool
	}{
		{"equal", 10000, false},
		{"within tolerance", 10999, false},
		{"exactly ten percent", 11000, false},
		{"above tolerance", 11001, true},
		{"one point seven times", 17000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := accountContextTestResult(&accountContextTestProbe{estimatedTokens: 10000, reportedTokens: tc.reported})
			require.NoError(t, err)
			require.Equal(t, tc.inflated, result.Inflated)
			require.InDelta(t, float64(tc.reported)/10000, result.Ratio, 0.000001)
			require.InDelta(t, float64(tc.reported-10000)/100, result.InflationPercent, 0.000001)
		})
	}
}

func TestAccountContextTestRequiresValidUsage(t *testing.T) {
	for _, value := range []any{nil, float64(0), float64(-1), 1.5, 1e20, "17000"} {
		t.Run(fmt.Sprint(value), func(t *testing.T) {
			c, _ := newTestContext()
			probe := &accountContextTestProbe{estimatedTokens: 10000}
			c.Set(accountContextTestKey, probe)
			captureAccountContextUsage(c, map[string]any{"input_tokens": value}, "input_tokens")
			_, err := accountContextTestResult(probe)
			require.Error(t, err)
		})
	}
}

func TestAccountContextTestUsageAcrossProtocols(t *testing.T) {
	for _, chat := range []bool{false, true} {
		t.Run(fmt.Sprintf("chat=%v", chat), func(t *testing.T) {
			c, _ := newTestContext()
			probe := &accountContextTestProbe{estimatedTokens: 10000}
			c.Set(accountContextTestKey, probe)
			svc := &AccountTestService{}
			var err error
			if chat {
				err = svc.processOpenAIChatCompletionsStream(c, strings.NewReader(
					"data: {\"choices\":[{\"delta\":{\"content\":\"OK\"},\"finish_reason\":\"stop\"}]}\n\n"+
						"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10000,\"completion_tokens\":9,\"total_tokens\":10009,\"prompt_tokens_details\":{\"cached_tokens\":9000}}}\n\n"+
						"data: [DONE]"))
			} else {
				err = svc.processOpenAIStream(c, strings.NewReader(
					`data: {"type":"response.completed","response":{"output_text":"OK","usage":{"input_tokens":10000,"output_tokens":9,"total_tokens":10009,"input_tokens_details":{"cached_tokens":9000}}}}`))
			}
			require.NoError(t, err)
			result, err := accountContextTestResult(probe)
			require.NoError(t, err)
			require.Equal(t, 10000, result.ReportedInputTokens)
			require.False(t, result.Inflated)
		})
	}
}

func TestAccountContextProbeCountsInstructionsAndRequestsChatUsage(t *testing.T) {
	c, _ := newTestContext()
	probe := &accountContextTestProbe{}
	c.Set(accountContextTestKey, probe)
	payload := createOpenAITestPayload("gpt-5.4", false, "hello")
	require.NoError(t, prepareAccountContextProbe(c, payload))
	withInstructions := probe.estimatedTokens
	delete(payload, "instructions")
	require.NoError(t, prepareAccountContextProbe(c, payload))
	require.Greater(t, withInstructions, probe.estimatedTokens)

	chatPayload := createOpenAIChatCompletionsTestPayload("gpt-5.4", "hello")
	require.NoError(t, prepareAccountContextProbe(c, chatPayload))
	require.Equal(t, map[string]any{"include_usage": true}, chatPayload["stream_options"])
	require.Positive(t, probe.estimatedTokens)

	normalContext, _ := newTestContext()
	normalPayload := createOpenAIChatCompletionsTestPayload("gpt-5.4", "hello")
	require.NoError(t, prepareAccountContextProbe(normalContext, normalPayload))
	require.NotContains(t, normalPayload, "stream_options")
}

func TestAccountContextTestEntryPoint(t *testing.T) {
	for _, tc := range []struct {
		name      string
		chat      bool
		body      string
		wantError bool
	}{
		{"responses inflation", false, `data: {"type":"response.completed","response":{"output_text":"OK","usage":{"input_tokens":30000}}}` + "\n\n", false},
		{"chat inflation", true, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"},\"finish_reason\":\"stop\"}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":30000}}\n\ndata: [DONE]\n\n", false},
		{"missing usage", false, successfulResponsesProbeSSE, true},
		{"incomplete stream", false, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"OK\"}\n\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{
				ID: 81, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "test-key", "base_url": "https://api.openai.com"},
				Extra:       map[string]any{openai_compat.ExtraKeyResponsesSupported: !tc.chat},
			}
			repo := &openAIAccountTestRepo{mockAccountRepoForGemini: mockAccountRepoForGemini{accountsByID: map[int64]*Account{account.ID: account}}}
			upstream := &queuedHTTPUpstream{responses: []*http.Response{newJSONResponse(http.StatusOK, tc.body)}}
			svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: &config.Config{}}
			c, recorder := newTestContext()
			err := svc.TestAccountConnection(c, account.ID, "gpt-5.4", "ignored prompt", AccountTestModeContext)
			if tc.wantError {
				require.Error(t, err)
				require.NotContains(t, recorder.Body.String(), `"context_result"`)
				require.NotContains(t, recorder.Body.String(), `"success":true`)
				return
			}
			require.NoError(t, err)
			require.Len(t, upstream.requests, 1)
			require.Contains(t, recorder.Body.String(), `"inflated":true`)
			require.Contains(t, recorder.Body.String(), `"context_result"`)
			require.NotContains(t, recorder.Body.String(), `"success":true`)
			if tc.chat {
				require.Equal(t, "/v1/chat/completions", upstream.requests[0].URL.Path)
			} else {
				require.Equal(t, "/v1/responses", upstream.requests[0].URL.Path)
			}
		})
	}
}

func TestAccountContextTestRejectsUnsupportedInputs(t *testing.T) {
	for _, tc := range []struct {
		platform string
		model    string
		size     int
		code     string
	}{
		{PlatformAnthropic, "claude-sonnet-4-6", 16000, "unsupported_account"},
		{PlatformOpenAI, "claude-sonnet-4-6", 16000, "unsupported_model"},
		{PlatformOpenAI, "gpt-image-2", 16000, "unsupported_model"},
		{PlatformOpenAI, "gpt-5.4", -1, "invalid_size"},
		{PlatformOpenAI, "gpt-5.4", 999999999, "invalid_size"},
	} {
		t.Run(tc.code+tc.model+fmt.Sprint(tc.size), func(t *testing.T) {
			c, recorder := newTestContext()
			svc := &AccountTestService{}
			err := svc.testAccountContext(c, &Account{Platform: tc.platform}, tc.model, tc.size)
			require.Error(t, err)
			require.Contains(t, recorder.Body.String(), `"code":"`+tc.code+`"`)
		})
	}
}

func TestAccountContextTestLongSampleAndCancellation(t *testing.T) {
	prompt, err := createAccountContextTestPrompt("gpt-5.4", 275000)
	require.NoError(t, err)
	codec, err := openAIInputTokensCodecForModel("gpt-5.4")
	require.NoError(t, err)
	tokens, err := codec.Count(prompt)
	require.NoError(t, err)
	require.InDelta(t, 275000, tokens, 100)

	c, recorder := newTestContext()
	ctx, cancel := context.WithCancel(c.Request.Context())
	cancel()
	c.Request = c.Request.WithContext(ctx)
	upstream := &queuedHTTPUpstream{}
	svc := &AccountTestService{httpUpstream: upstream}
	err = svc.testAccountContext(c, &Account{Platform: PlatformOpenAI}, "gpt-5.4", 16000)
	require.Error(t, err)
	require.NotContains(t, recorder.Body.String(), `"success":true`)
}

func TestAccountContextResultEventShape(t *testing.T) {
	result, err := accountContextTestResult(&accountContextTestProbe{model: "gpt-5.4", estimatedTokens: 10000, reportedTokens: 17000})
	require.NoError(t, err)
	c, recorder := newTestContext()
	(&AccountTestService{}).sendEvent(c, TestEvent{Type: "context_result", Data: result})
	raw := strings.TrimSpace(strings.TrimPrefix(recorder.Body.String(), "data:"))
	require.Equal(t, 1.7, gjson.Get(raw, "data.ratio").Float())
	require.InDelta(t, 70, gjson.Get(raw, "data.inflation_percent").Float(), 0.000001)
}
