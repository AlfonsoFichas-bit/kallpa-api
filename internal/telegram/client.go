package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	defaultTelegramBaseURL = "https://api.telegram.org"
	defaultHTTPTimeout     = 15 * time.Second
)

// Client handles interaction with the Telegram Bot API.
type Client interface {
	SendMessage(ctx context.Context, botToken string, chatID int64, text string) error
	SendPhoto(ctx context.Context, botToken string, chatID int64, photoURL string, caption string) error
	GetFileURL(ctx context.Context, botToken, fileID string) (string, error)
}

type client struct {
	httpClient *http.Client
	baseURL    string
}

// NewClient creates a new Telegram Client with an explicit 15s HTTP timeout.
func NewClient() Client {
	return &client{
		httpClient: &http.Client{Timeout: defaultHTTPTimeout},
		baseURL:    defaultTelegramBaseURL,
	}
}

// NewClientWithBaseURL creates a Telegram Client pointing at a custom base URL (useful for tests).
func NewClientWithBaseURL(baseURL string) Client {
	return &client{
		httpClient: &http.Client{Timeout: defaultHTTPTimeout},
		baseURL:    baseURL,
	}
}

// SendMessage sends a text message attempting Markdown formatting first and automatically falling back
// to plain text if Telegram rejects malformed Markdown with HTTP 400.
func (c *client) SendMessage(ctx context.Context, botToken string, chatID int64, text string) error {
	statusCode, err := c.postSendMessage(ctx, botToken, chatID, text, "Markdown")
	if err != nil {
		return err
	}
	if statusCode == http.StatusOK {
		return nil
	}

	if statusCode == http.StatusBadRequest {
		retryStatus, retryErr := c.postSendMessage(ctx, botToken, chatID, text, "")
		if retryErr != nil {
			return retryErr
		}
		if retryStatus == http.StatusOK {
			return nil
		}
		return fmt.Errorf("telegram API error: status %d", retryStatus)
	}

	return fmt.Errorf("telegram API error: status %d", statusCode)
}

func (c *client) postSendMessage(ctx context.Context, botToken string, chatID int64, text, parseMode string) (int, error) {
	url := fmt.Sprintf("%s/bot%s/sendMessage", c.baseURL, botToken)

	payload := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}
	if parseMode != "" {
		payload["parse_mode"] = parseMode
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("marshal sendMessage payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	return resp.StatusCode, nil
}

// SendPhoto sends an image URL (e.g. a payment QR code) via Telegram's sendPhoto endpoint.
func (c *client) SendPhoto(ctx context.Context, botToken string, chatID int64, photoURL, caption string) error {
	url := fmt.Sprintf("%s/bot%s/sendPhoto", c.baseURL, botToken)

	payload := map[string]any{
		"chat_id": chatID,
		"photo":   photoURL,
	}
	if caption != "" {
		payload["caption"] = caption
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal sendPhoto payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("telegram API error: status %d", resp.StatusCode)
	}

	return nil
}

// GetFileURL resolves a Telegram file_id into its downloadable HTTPS file URL.
func (c *client) GetFileURL(ctx context.Context, botToken, fileID string) (string, error) {
	url := fmt.Sprintf("%s/bot%s/getFile?file_id=%s", c.baseURL, botToken, fileID)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return "", err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("telegram API error: status %d", resp.StatusCode)
	}

	var result struct {
		Ok     bool `json:"ok"`
		Result struct {
			FilePath string `json:"file_path"`
		} `json:"result"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}

	if !result.Ok || result.Result.FilePath == "" {
		return "", fmt.Errorf("failed to get file path from telegram")
	}

	return fmt.Sprintf("%s/file/bot%s/%s", c.baseURL, botToken, result.Result.FilePath), nil
}
