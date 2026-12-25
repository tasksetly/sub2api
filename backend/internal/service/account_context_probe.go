package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/tiktoken-go/tokenizer"
)

const (
	AccountTestModeContext          = "context"
	accountContextTestKey           = "account_context_test"
	accountContextTestDefaultTokens = 16000
	accountContextTestTolerance     = 10
	// Framing overhead for system/message wrappers. Negligible next to the
	// smallest 16K probe, but keeps small synthetic estimates sane.
	accountContextFramingTokens = 16
)

type AccountContextTestResult struct {
	Model                string  `json:"model"`
	EstimatedInputTokens int     `json:"estimated_input_tokens"`
	ReportedInputTokens  int     `json:"reported_input_tokens"`
	Ratio                float64 `json:"ratio"`
	InflationPercent     float64 `json:"inflation_percent"`
	TolerancePercent     int     `json:"tolerance_percent"`
	Inflated             bool    `json:"inflated"`
}

type accountContextTestProbe struct {
	model           string
	estimatedTokens int
	reportedTokens  int
}

func accountContextProbe(c *gin.Context) *accountContextTestProbe {
	value, _ := c.Get(accountContextTestKey)
	probe, _ := value.(*accountContextTestProbe)
	return probe
}

// Compare the complete outgoing text payload with upstream input usage. The
// shared estimator includes instructions and message framing as well as text.
func prepareAccountContextProbe(c *gin.Context, payload map[string]any) error {
	probe := accountContextProbe(c)
	if probe == nil {
		return nil
	}
	if _, chat := payload["messages"]; chat {
		payload["stream_options"] = map[string]any{"include_usage": true}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var request struct {
		openAIInputTokensCountRequest
		Messages json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return err
	}
	if len(request.Messages) > 0 {
		request.Input = request.Messages
	}
	probe.model = request.Model
	probe.estimatedTokens, err = estimateOpenAIInputTokens(request.openAIInputTokensCountRequest)
	return err
}

func captureAccountContextUsage(c *gin.Context, raw any, field string) {
	probe := accountContextProbe(c)
	if probe == nil {
		return
	}
	usage, _ := raw.(map[string]any)
	tokens, ok := accountContextTokenCount(usage[field])
	// input_tokens / prompt_tokens already includes cached tokens. Adding the
	// cached subset again would manufacture the inflation being measured.
	if ok && tokens > 0 {
		probe.reportedTokens = tokens
	}
}

func accountContextTokenCount(raw any) (int, bool) {
	tokens, ok := raw.(float64)
	if !ok || tokens < 0 || tokens > 1e9 || math.Trunc(tokens) != tokens {
		return 0, false
	}
	return int(tokens), true
}

// Claude reports prompt tokens split across input_tokens, cache writes and
// cache reads. Their sum is the complete input usage for the request.
func captureAccountContextClaudeUsage(c *gin.Context, raw any) {
	probe := accountContextProbe(c)
	if probe == nil {
		return
	}
	usage, _ := raw.(map[string]any)
	if usage == nil {
		return
	}
	total := 0
	seen := false
	for _, field := range []string{"input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens"} {
		value, ok := usage[field]
		if !ok {
			continue
		}
		tokens, valid := accountContextTokenCount(value)
		if !valid || total+tokens > 1e9 {
			return
		}
		seen = true
		total += tokens
	}
	// Keep the largest total seen; a trailing event must not replace the full
	// cached+uncached breakdown with a partial input-only count.
	if seen && total > probe.reportedTokens {
		probe.reportedTokens = total
	}
}

func prepareClaudeAccountContextProbe(c *gin.Context, model string, payload map[string]any) error {
	probe := accountContextProbe(c)
	if probe == nil {
		return nil
	}
	if model = strings.TrimSpace(model); model != "" {
		probe.model = model
	} else if value, ok := payload["model"].(string); ok {
		probe.model = value
	}
	estimated, err := estimateAccountContextPayloadTokens(probe.model, payload)
	if err != nil {
		return err
	}
	probe.estimatedTokens = estimated
	return nil
}

func prepareGeminiAccountContextProbe(c *gin.Context, model string, payload []byte) error {
	probe := accountContextProbe(c)
	if probe == nil {
		return nil
	}
	probe.model = model
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return err
	}
	estimated, err := estimateAccountContextPayloadTokens(model, decoded)
	if err != nil {
		return err
	}
	probe.estimatedTokens = estimated
	return nil
}

func estimateAccountContextPayloadTokens(model string, payload any) (int, error) {
	codec, err := accountContextTestCodecForModel(model)
	if err != nil {
		return 0, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return 0, err
	}
	var texts []string
	collectAccountContextTexts(decoded, &texts)
	total := accountContextFramingTokens
	for _, text := range texts {
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		count, err := codec.Count(text)
		if err != nil {
			return 0, err
		}
		total += count
	}
	return total, nil
}

// collectAccountContextTexts walks the provider payloads and collects user
// visible text fields: parts/text blocks, string message contents, system
// prompts and instructions.
func collectAccountContextTexts(value any, texts *[]string) {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if text, ok := item.(string); ok {
				switch key {
				case "text", "content", "instructions", "system":
					*texts = append(*texts, text)
					continue
				}
			}
			collectAccountContextTexts(item, texts)
		}
	case []any:
		for _, item := range typed {
			collectAccountContextTexts(item, texts)
		}
	}
}

func accountContextTestResult(probe *accountContextTestProbe) (*AccountContextTestResult, error) {
	if probe.estimatedTokens <= 0 || probe.reportedTokens <= 0 {
		return nil, fmt.Errorf("Upstream did not return valid input token usage")
	}
	ratio := float64(probe.reportedTokens) / float64(probe.estimatedTokens)
	return &AccountContextTestResult{
		Model:                probe.model,
		EstimatedInputTokens: probe.estimatedTokens,
		ReportedInputTokens:  probe.reportedTokens,
		Ratio:                ratio,
		InflationPercent:     (ratio - 1) * 100,
		TolerancePercent:     accountContextTestTolerance,
		// Integer comparison keeps an exact 10% increase inside the tolerance.
		Inflated: int64(probe.reportedTokens)*100 > int64(probe.estimatedTokens)*(100+accountContextTestTolerance),
	}, nil
}

func accountContextTestCodecForModel(model string) (tokenizer.Codec, error) {
	// Claude and Gemini use their own tokenizers, which are not available
	// locally. Their probe sample is plain English words that every family
	// tokenizes at roughly one token per word, so o200k is a close stand-in.
	modelName := strings.ToLower(strings.TrimSpace(model))
	if strings.Contains(modelName, "claude") || strings.Contains(modelName, "gemini") {
		return tokenizer.Get(tokenizer.O200kBase)
	}
	return openAIInputTokensCodecForModel(model)
}

func createAccountContextTestPrompt(model string, targetTokens int) (string, error) {
	codec, err := accountContextTestCodecForModel(model)
	if err != nil {
		return "", err
	}
	const sample = " apple river paper green table stone cloud light water field house plant"
	count, err := codec.Count(sample)
	if err != nil {
		return "", err
	}
	if count <= 0 {
		return "", fmt.Errorf("Cannot tokenize the context test sample")
	}
	return "This is a token accounting check. Read the sample without quoting it. Reply with OK only.\n<sample>\n" +
		strings.Repeat(sample, max(1, targetTokens/count)) +
		"\n</sample>\nReply with OK only.", nil
}

func (s *AccountTestService) testAccountContext(c *gin.Context, account *Account, modelID string, targetTokens int) error {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	if err := c.Request.Context().Err(); err != nil {
		return s.sendErrorAndEnd(c, err.Error())
	}
	if account.IsSyntheticUITest() {
		return s.sendAccountContextError(c, "unsupported_account", "Context usage checks require an OpenAI, Claude or Gemini account")
	}
	if targetTokens == 0 {
		targetTokens = accountContextTestDefaultTokens
	}
	switch targetTokens {
	case 16000, 64000, 128000, 275000:
	default:
		return s.sendAccountContextError(c, "invalid_size", "Context test size must be 16000, 64000, 128000 or 275000 tokens")
	}
	switch account.Platform {
	case PlatformOpenAI:
		return s.testOpenAIContext(c, account, modelID, targetTokens)
	case PlatformAnthropic:
		return s.testClaudeContext(c, account, modelID, targetTokens)
	case PlatformGemini:
		return s.testGeminiContext(c, account, modelID, targetTokens)
	default:
		return s.sendAccountContextError(c, "unsupported_account", "Context usage checks require an OpenAI, Claude or Gemini account")
	}
}

func (s *AccountTestService) testOpenAIContext(c *gin.Context, account *Account, modelID string, targetTokens int) error {
	if modelID = strings.TrimSpace(modelID); modelID == "" {
		modelID = openai.DefaultTestModel
	}
	mappedModel := account.GetMappedModel(modelID)
	// Other model families can be exposed through OpenAI-compatible accounts.
	// They need their own tokenizer before the 10% tolerance can be applied.
	modelName := strings.ToLower(mappedModel)
	if index := strings.LastIndex(modelName, "/"); index >= 0 {
		modelName = modelName[index+1:]
	}
	supportedFamily := strings.HasPrefix(modelName, "gpt-") ||
		strings.HasPrefix(modelName, "chatgpt-") || strings.HasPrefix(modelName, "codex-") ||
		strings.HasPrefix(modelName, "o1") || strings.HasPrefix(modelName, "o3") || strings.HasPrefix(modelName, "o4")
	if !supportedFamily || isOpenAIImageModel(modelName) || strings.HasPrefix(modelName, "gpt-oss") ||
		strings.Contains(modelName, "audio") || strings.Contains(modelName, "realtime") {
		return s.sendAccountContextError(c, "unsupported_model", "Select a GPT or OpenAI reasoning text model for context usage checks")
	}
	prompt, err := createAccountContextTestPrompt(mappedModel, targetTokens)
	if err != nil {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Failed to prepare context test: %s", err))
	}
	return s.runAccountContextProbe(c, account, modelID, mappedModel, func(probeContext *gin.Context) error {
		return s.testOpenAIAccountConnection(probeContext, account, modelID, prompt, AccountTestModeDefault)
	})
}

func (s *AccountTestService) testClaudeContext(c *gin.Context, account *Account, modelID string, targetTokens int) error {
	if modelID = strings.TrimSpace(modelID); modelID == "" {
		modelID = claude.DefaultTestModel
	}
	mappedModel := account.GetMappedModel(modelID)
	if !isClaudeContextTestModel(mappedModel) {
		return s.sendAccountContextError(c, "unsupported_model", "Select a Claude text model for context usage checks")
	}
	prompt, err := createAccountContextTestPrompt(mappedModel, targetTokens)
	if err != nil {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Failed to prepare context test: %s", err))
	}
	return s.runAccountContextProbe(c, account, modelID, mappedModel, func(probeContext *gin.Context) error {
		if account.IsBedrock() {
			// Bedrock usage arrives in the message_start stream event; force
			// streaming so non-stream responses cannot skip the probe capture.
			probeContext.Set(accountTestBenchmarkOptionsKey, AccountTestOptions{Stream: true})
		}
		return s.testClaudeAccountConnection(probeContext, account, modelID, prompt)
	})
}

func (s *AccountTestService) testGeminiContext(c *gin.Context, account *Account, modelID string, targetTokens int) error {
	if modelID = strings.TrimSpace(modelID); modelID == "" {
		modelID = geminiDefaultTestModel(account)
	}
	mappedModel := modelID
	if account.Type == AccountTypeAPIKey || account.Type == AccountTypeServiceAccount {
		if mapped, ok := account.GetModelMapping()[modelID]; ok {
			mappedModel = mapped
		}
	}
	if !isGeminiContextTestModel(mappedModel) {
		return s.sendAccountContextError(c, "unsupported_model", "Select a Gemini text model for context usage checks")
	}
	prompt, err := createAccountContextTestPrompt(mappedModel, targetTokens)
	if err != nil {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Failed to prepare context test: %s", err))
	}
	return s.runAccountContextProbe(c, account, modelID, mappedModel, func(probeContext *gin.Context) error {
		return s.testGeminiAccountConnection(probeContext, account, modelID, prompt)
	})
}

func isClaudeContextTestModel(model string) bool {
	return strings.Contains(strings.ToLower(model), "claude")
}

func isGeminiContextTestModel(model string) bool {
	name := strings.ToLower(strings.TrimSpace(model))
	name = strings.TrimPrefix(name, "models/")
	if index := strings.LastIndex(name, "/"); index >= 0 {
		name = name[index+1:]
	}
	if !strings.HasPrefix(name, "gemini-") {
		return false
	}
	if isImageGenerationModel(name) || strings.Contains(name, "image") {
		return false
	}
	for _, marker := range []string{"audio", "tts", "embedding", "live", "realtime"} {
		if strings.Contains(name, marker) {
			return false
		}
	}
	return true
}

func (s *AccountTestService) runAccountContextProbe(c *gin.Context, account *Account, modelID, mappedModel string, run func(probeContext *gin.Context) error) error {
	s.sendEvent(c, TestEvent{Type: "test_start", Model: mappedModel})
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Minute)
	defer cancel()
	recorder := httptest.NewRecorder()
	probeContext, _ := gin.CreateTestContext(recorder)
	probeContext.Request = c.Request.WithContext(ctx)
	probe := &accountContextTestProbe{}
	probeContext.Set(accountContextTestKey, probe)
	initAccountTestLogger(probeContext, account.ID, modelID, AccountTestModeContext)
	bindAccountTestPlatform(probeContext, account)
	probeErrors := make(chan error, 1)
	go func() {
		probeErrors <- run(probeContext)
	}()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	var err error
waitForProbe:
	for {
		select {
		case err = <-probeErrors:
			if err != nil {
				return s.sendErrorAndEnd(c, err.Error())
			}
			break waitForProbe
		case <-ctx.Done():
			return s.sendErrorAndEnd(c, ctx.Err().Error())
		case <-ticker.C:
			if _, writeErr := fmt.Fprint(c.Writer, ": keepalive\n\n"); writeErr != nil {
				return writeErr
			}
			c.Writer.Flush()
		}
	}
	if err := ctx.Err(); err != nil {
		return s.sendErrorAndEnd(c, err.Error())
	}
	result, err := accountContextTestResult(probe)
	if err != nil {
		return s.sendAccountContextError(c, "missing_usage", err.Error())
	}
	s.sendEvent(c, TestEvent{Type: "context_result", Data: result})
	s.sendEvent(c, TestEvent{Type: "test_complete", Success: !result.Inflated})
	return nil
}

func (s *AccountTestService) sendAccountContextError(c *gin.Context, code, message string) error {
	logAccountTestError(c, message)
	s.sendEvent(c, TestEvent{Type: "error", Code: code, Error: message})
	return fmt.Errorf("%s", message)
}
