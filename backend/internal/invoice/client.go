package invoice

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL     = "https://agent-qq.com"
	apiPrefix          = "/openapi/v1"
	maxJSONResponse    = 1 << 20
	MaxRequestBytes    = 128 << 10
	maxInvoicePDFBytes = 64 << 20
)

type Config struct {
	BaseURL   string
	KeyID     string
	Secret    string
	Transport http.RoundTripper
}

type Client struct {
	baseURL    *url.URL
	keyID      string
	secret     string
	configErr  error
	httpClient *http.Client
}

type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Data       json.RawMessage
}

func (e *APIError) Error() string {
	if e == nil {
		return "invoice API request failed"
	}
	if e.Code != "" {
		return fmt.Sprintf("invoice API %s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("invoice API returned HTTP %d", e.StatusCode)
}

type PDF struct {
	ContentType string
	Filename    string
	Body        []byte
	Count       int
}

// NormalizeBaseURL accepts an HTTPS origin or an invoice v1 API base and returns the origin.
func NormalizeBaseURL(baseURL string) (*url.URL, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, errors.New("invalid invoice API base URL")
	}
	path := strings.TrimSuffix(parsed.Path, "/")
	if parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || (path != "" && path != apiPrefix) {
		return nil, errors.New("invoice API base URL must be an HTTPS origin or v1 API base")
	}
	parsed.Path = ""
	parsed.RawPath = ""
	return parsed, nil
}

func NewClient(cfg Config) *Client {
	parsed, err := NormalizeBaseURL(cfg.BaseURL)
	return &Client{
		baseURL:   parsed,
		keyID:     strings.TrimSpace(cfg.KeyID),
		secret:    cfg.Secret,
		configErr: err,
		httpClient: &http.Client{
			Timeout:   15 * time.Second,
			Transport: cfg.Transport,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) Configured() bool {
	return c != nil && c.configErr == nil && c.keyID != "" && c.secret != ""
}

func (c *Client) CallJSON(ctx context.Context, method, target string, body []byte) (json.RawMessage, error) {
	request, err := c.newRequest(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("invoice API request: %w", err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxJSONResponse+1))
	if err != nil {
		return nil, fmt.Errorf("read invoice API response: %w", err)
	}
	if len(responseBody) > maxJSONResponse {
		return nil, errors.New("invoice API response exceeds 1 MiB")
	}
	return decodeJSONResponse(response.StatusCode, responseBody)
}

func (c *Client) DownloadPDF(ctx context.Context, target string) (*PDF, error) {
	request, err := c.newRequest(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download invoice PDF: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		responseBody, readErr := io.ReadAll(io.LimitReader(response.Body, maxJSONResponse+1))
		if readErr != nil {
			return nil, fmt.Errorf("read invoice API error response: %w", readErr)
		}
		_, apiErr := decodeJSONResponse(response.StatusCode, responseBody)
		if apiErr != nil {
			return nil, apiErr
		}
		return nil, fmt.Errorf("invoice API returned HTTP %d", response.StatusCode)
	}

	contentType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || !strings.EqualFold(contentType, "application/pdf") {
		return nil, errors.New("invoice API returned a non-PDF response")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxInvoicePDFBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read invoice PDF: %w", err)
	}
	if len(body) > maxInvoicePDFBytes {
		return nil, errors.New("invoice PDF exceeds 64 MiB")
	}
	_, params, _ := mime.ParseMediaType(response.Header.Get("Content-Disposition"))
	count, err := strconv.Atoi(response.Header.Get("X-Invoice-Pdf-Count"))
	if err != nil || count < 1 {
		count = 1
	}
	return &PDF{ContentType: "application/pdf", Filename: params["filename"], Body: body, Count: count}, nil
}

func (c *Client) newRequest(ctx context.Context, method, target string, body []byte) (*http.Request, error) {
	if c == nil {
		return nil, errors.New("invoice API client is unavailable")
	}
	if c.configErr != nil {
		return nil, fmt.Errorf("invalid invoice API configuration: %w", c.configErr)
	}
	if c.keyID == "" || c.secret == "" {
		return nil, errors.New("invoice API credentials are not configured")
	}

	method = strings.ToUpper(method)
	if method != http.MethodGet && method != http.MethodPost {
		return nil, errors.New("invoice API only supports GET and POST")
	}
	if method == http.MethodGet && len(body) != 0 {
		return nil, errors.New("invoice API GET requests must not include a body")
	}
	if len(body) > MaxRequestBytes {
		return nil, errors.New("invoice API request exceeds 128 KiB")
	}
	canonicalTarget, err := canonicalRequestTarget(target)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(canonicalTarget, apiPrefix+"/") {
		return nil, errors.New("invoice API path is outside the v1 API")
	}
	canonicalURL, err := url.ParseRequestURI(canonicalTarget)
	if err != nil {
		return nil, errors.New("invalid canonical invoice API target")
	}

	requestURL := *c.baseURL
	requestURL.Path = canonicalURL.Path
	requestURL.RawPath = ""
	requestURL.RawQuery = canonicalURL.RawQuery
	timestamp := fmt.Sprintf("%d", time.Now().UnixMilli())
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, fmt.Errorf("generate invoice API nonce: %w", err)
	}
	nonce := hex.EncodeToString(nonceBytes)
	signature := requestSignature(c.secret, method, canonicalTarget, timestamp, nonce, body)

	request, err := http.NewRequestWithContext(ctx, method, requestURL.String(), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build invoice API request: %w", err)
	}
	request.Header.Set("Key-Id", c.keyID)
	request.Header.Set("Timestamp", timestamp)
	request.Header.Set("Nonce", nonce)
	request.Header.Set("Signature", signature)
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
	}
	return request, nil
}

func requestSignature(secret, method, target, timestamp, nonce string, body []byte) string {
	bodyDigest := sha256.Sum256(body)
	message := strings.Join([]string{
		"v1",
		method,
		target,
		timestamp,
		nonce,
		hex.EncodeToString(bodyDigest[:]),
	}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

func canonicalRequestTarget(target string) (string, error) {
	parsed, err := url.ParseRequestURI(target)
	if err != nil || parsed.IsAbs() || parsed.Fragment != "" || !strings.HasPrefix(parsed.Path, "/") {
		return "", errors.New("invalid invoice API request target")
	}
	for _, r := range parsed.Path {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '/' || r == '_' || r == '-' {
			continue
		}
		return "", errors.New("invoice API path contains an unsupported character")
	}
	values, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		return "", errors.New("invalid invoice API query string")
	}
	keys := make([]string, 0, len(values))
	for key, items := range values {
		if len(items) != 1 {
			return "", errors.New("duplicate invoice API query parameter")
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	query := make([]string, 0, len(keys))
	for _, key := range keys {
		query = append(query, formEncode(key)+"="+formEncode(values.Get(key)))
	}
	if len(query) == 0 {
		return parsed.Path, nil
	}
	return parsed.Path + "?" + strings.Join(query, "&"), nil
}

func formEncode(value string) string {
	encoded := url.QueryEscape(value)
	encoded = strings.ReplaceAll(encoded, "%2A", "*")
	return strings.ReplaceAll(encoded, "~", "%7E")
}

func decodeJSONResponse(statusCode int, body []byte) (json.RawMessage, error) {
	var envelope struct {
		Success bool            `json:"success"`
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("decode invoice API response (HTTP %d): %w", statusCode, err)
	}
	if statusCode < http.StatusOK || statusCode >= http.StatusMultipleChoices || !envelope.Success {
		return nil, &APIError{StatusCode: statusCode, Code: envelope.Code, Message: envelope.Message, Data: envelope.Data}
	}
	if len(envelope.Data) == 0 {
		return json.RawMessage("null"), nil
	}
	return envelope.Data, nil
}
