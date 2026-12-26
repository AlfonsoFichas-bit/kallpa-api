package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultDeepSeekBaseURL = "https://api.deepseek.com/v1"
	defaultDeepSeekModel   = "deepseek-chat"
	defaultDeepSeekTimeout = 25 * time.Second
	maxCompletionReadBytes = 1 << 20 // 1 MiB cap on upstream completion payloads
)

// DeepSeekConfig configures the OpenAI-compatible DeepSeek LLM client.
type DeepSeekConfig struct {
	APIKey     string
	BaseURL    string
	Model      string
	Timeout    time.Duration
	HTTPClient *http.Client
}

// DeepSeekProvider implements Provider against the DeepSeek / OpenAI Chat Completions API.
type DeepSeekProvider struct {
	apiKey      string
	endpointURL string
	model       string
	httpClient  *http.Client
}

type chatCompletionRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
}

type chatCompletionResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message ChatMessage `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// NewDeepSeekProvider validates configuration and returns a ready DeepSeekProvider.
func NewDeepSeekProvider(cfg DeepSeekConfig) (*DeepSeekProvider, error) {
	apiKey := strings.TrimSpace(cfg.APIKey)
	if apiKey == "" {
		return nil, ErrMissingAPIKey
	}

	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		baseURL = defaultDeepSeekBaseURL
	}

	endpointURL, err := resolveChatCompletionsURL(baseURL)
	if err != nil {
		return nil, err
	}

	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = defaultDeepSeekModel
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		timeout := cfg.Timeout
		if timeout <= 0 {
			timeout = defaultDeepSeekTimeout
		}
		httpClient = &http.Client{Timeout: timeout}
	}

	return &DeepSeekProvider{
		apiKey:      apiKey,
		endpointURL: endpointURL,
		model:       model,
		httpClient:  httpClient,
	}, nil
}

// ProcessMessage builds a basic PromptInput and delegates to ProcessPrompt.
func (p *DeepSeekProvider) ProcessMessage(ctx context.Context, storeID int64, message string, contextData map[string]interface{}) (*ProcessResult, error) {
	return p.ProcessPrompt(ctx, &PromptInput{
		StoreID:        storeID,
		SessionContext: contextData,
		UserMessage:    message,
	})
}

// ProcessPrompt sends the full system prompt, memory context, history, and user message to DeepSeek and parses action tags.
func (p *DeepSeekProvider) ProcessPrompt(ctx context.Context, input *PromptInput) (*ProcessResult, error) {
	if input == nil {
		return nil, ErrNilPromptInput
	}

	reqPayload := chatCompletionRequest{
		Model:    p.model,
		Messages: BuildMessages(input),
	}

	bodyBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("marshal chat completion request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpointURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("build chat completion request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUpstreamAPI, err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxCompletionReadBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: read response body: %w", ErrUpstreamAPI, err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("%w: status %d", ErrUpstreamAPI, resp.StatusCode)
	}

	var completion chatCompletionResponse
	if err := json.Unmarshal(respBytes, &completion); err != nil {
		return nil, fmt.Errorf("%w: decode response: %w", ErrUpstreamAPI, err)
	}

	if len(completion.Choices) == 0 {
		return nil, ErrEmptyResponse
	}

	rawContent := completion.Choices[0].Message.Content
	parsed := ParseResponse(rawContent)

	modelUsed := strings.TrimSpace(completion.Model)
	if modelUsed == "" {
		modelUsed = p.model
	}

	return &ProcessResult{
		Reply:           parsed.CleanText,
		RawResponse:     rawContent,
		Intent:          parsed.Intent,
		MemoryUpdates:   parsed.MemoryUpdates,
		OrderItems:      parsed.OrderItems,
		AssignZoneID:    parsed.AssignZoneID,
		RequestStaticQR: parsed.RequestStaticQR,
		InputTokens:     completion.Usage.PromptTokens,
		OutputTokens:    completion.Usage.CompletionTokens,
		ModelUsed:       modelUsed,
	}, nil
}

func resolveChatCompletionsURL(rawBaseURL string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(rawBaseURL), "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid ai base url %q", rawBaseURL)
	}

	if strings.HasSuffix(parsed.Path, "/chat/completions") {
		return trimmed, nil
	}

	if parsed.Path == "" || parsed.Path == "/" {
		return trimmed + "/v1/chat/completions", nil
	}

	return trimmed + "/chat/completions", nil
}
