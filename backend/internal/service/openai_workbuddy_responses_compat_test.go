//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestWorkBuddyResponsesStreamKeepsCacheWriteTTLForBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const model = "gpt-5.1"
	const delta = `{"type":"response.output_text.delta","item_id":"msg_1","output_index":0,"content_index":0,"delta":"ok"}`
	const completed = `{"type":"response.completed","response":{"id":"resp_wb","object":"response","model":"gpt-5.1","status":"completed","output":[{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105,"input_tokens_details":{"cached_tokens":20,"cache_write_tokens":50,"cache_write_tokens_details":{"ttl_30m_tokens":12,"ttl_12h_tokens":38}}}}}`
	const stream = "event: response.output_text.delta\ndata: " + delta + "\n\nevent: response.completed\ndata: " + completed + "\n\n"

	for _, client := range []struct {
		name      string
		headers   map[string]string
		workBuddy bool
	}{
		{"ide_header", map[string]string{"X-IDE-Type": "WorkBuddy", "User-Agent": "axios/1.13.0"}, true},
		{"user_agent", map[string]string{"User-Agent": "win32/10.0 WorkBuddy/5.12.5"}, true},
		{"other_client", map[string]string{"User-Agent": "NotWorkBuddy/1.0", codeBuddyConversationHeader: "conversation"}, false},
	} {
		for _, route := range []string{"forward", "passthrough", "ws_upstream"} {
			t.Run(client.name+"/"+route, func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				for name, value := range client.headers {
					c.Request.Header.Set(name, value)
				}
				cfg := newOpenAIWSV2TestConfig()
				cfg.Gateway.MaxLineSize = defaultMaxLineSize
				svc := &OpenAIGatewayService{cfg: cfg, toolCorrector: NewCodexToolCorrector()}
				account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1}
				ctx := context.Background()
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(stream))}
				var usage *OpenAIUsage
				switch route {
				case "forward":
					result, err := svc.handleStreamingResponse(ctx, resp, c, account, time.Now(), model, model)
					require.NoError(t, err)
					usage = result.usage
				case "passthrough":
					result, err := svc.handleStreamingResponsePassthrough(ctx, resp, c, account, time.Now(), model, model)
					require.NoError(t, err)
					usage = result.usage
				case "ws_upstream":
					cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
					cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
					pool := newOpenAIWSConnPool(cfg)
					t.Cleanup(pool.Close)
					pool.setClientDialerForTest(&openAIWSCaptureDialer{conn: &openAIWSCaptureConn{
						events: [][]byte{[]byte(delta), []byte(completed)},
					}})
					svc.openaiWSResolver = NewOpenAIWSProtocolResolver(cfg)
					svc.openaiWSPool = pool
					svc.httpUpstream = &httpUpstreamRecorder{}
					svc.cache = &stubGatewayCache{}
					account.Credentials = map[string]any{"api_key": "sk-test"}
					account.Extra = map[string]any{"responses_websockets_v2_enabled": true}
					result, err := svc.Forward(ctx, c, account, []byte(`{"model":"gpt-5.1","stream":true,"input":"hi"}`))
					require.NoError(t, err)
					require.True(t, result.OpenAIWSMode)
					usage = &result.Usage
				}
				require.NotNil(t, usage)
				require.Equal(t, 50, usage.CacheCreationInputTokens)
				require.Equal(t, 12, usage.CacheCreation30mInputTokens)
				require.Equal(t, 38, usage.CacheCreation12hInputTokens)

				var terminal []byte
				var outputDelta string
				forEachOpenAISSEFrame(rec.Body.String(), func(eventType string, data []byte) {
					switch eventType {
					case "response.output_text.delta":
						outputDelta += gjson.GetBytes(data, "delta").String()
					case "response.completed":
						terminal = data
					}
				})
				require.Equal(t, "ok", outputDelta)
				require.Equal(t, "completed", gjson.GetBytes(terminal, "response.status").String())
				require.EqualValues(t, 50, gjson.GetBytes(terminal, "response.usage.input_tokens_details.cache_write_tokens").Int())
				require.EqualValues(t, 20, gjson.GetBytes(terminal, "response.usage.input_tokens_details.cached_tokens").Int())
				details := gjson.GetBytes(terminal, workBuddyCacheWriteDetailsPath)
				if client.workBuddy {
					require.False(t, details.Exists())
				} else {
					require.EqualValues(t, 38, details.Get("ttl_12h_tokens").Int())
				}
			})
		}
	}
}

func TestStripWorkBuddyResponsesCacheWriteDetailsPreservesNumericField(t *testing.T) {
	payload := []byte(`{"type":"response.completed","response":{"usage":{"input_tokens_details":{"cache_write_tokens_details":50}}}}`)
	out, stripped := stripWorkBuddyResponsesCacheWriteDetails(payload)
	require.False(t, stripped)
	require.Equal(t, payload, out)
}
