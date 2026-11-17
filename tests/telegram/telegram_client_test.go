package telegram_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"kallpa-api/internal/telegram"
)

func TestTelegramClient_SendMessage(t *testing.T) {
	// Create a test HTTP server that accepts any message
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	// Override the base URL to use the test server
	testClient := telegram.NewClientWithBaseURL(server.URL)

	ctx := context.Background()
	botToken := "test_token"
	chatID := int64(12345)
	text := "Hello, test!"

	err := testClient.SendMessage(ctx, botToken, chatID, text)
	if err != nil {
		t.Fatalf("SendMessage should not error when server responds OK, got: %v", err)
	}
}

func TestTelegramClient_SendMessage_ErrorStatus(t *testing.T) {
	// Create a test HTTP server that returns an error status
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	testClient := telegram.NewClientWithBaseURL(server.URL)

	ctx := context.Background()
	botToken := "test_token"
	chatID := int64(12345)
	text := "Hello, test!"

	err := testClient.SendMessage(ctx, botToken, chatID, text)
	if err == nil {
		t.Error("SendMessage should return error when server returns 500")
	}
}

func TestTelegramClient_GetFileURL(t *testing.T) {
	// Create a test HTTP server that returns a valid file path
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		jsonResult := `{"ok": true, "result": {"file_path": "test/file.jpg"}}`
		w.Write([]byte(jsonResult))
	}))
	defer server.Close()

	// Override the base URL to use the test server
	testClient := telegram.NewClientWithBaseURL(server.URL)

	ctx := context.Background()
	botToken := "test_token"
	fileID := "test_file_id"

	fileURL, err := testClient.GetFileURL(ctx, botToken, fileID)
	if err != nil {
		t.Fatalf("GetFileURL should not error when server responds OK, got: %v", err)
	}
	if fileURL == "" {
		t.Error("GetFileURL should return a non-empty file URL")
	}
	if !contains(fileURL, "test/file.jpg") {
		t.Errorf("Expected fileURL to contain 'test/file.jpg', got '%s'", fileURL)
	}
}

func TestTelegramClient_GetFileURL_ErrorStatus(t *testing.T) {
	// Create a test HTTP server that returns an error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	testClient := telegram.NewClientWithBaseURL(server.URL)

	ctx := context.Background()
	botToken := "test_token"
	fileID := "test_file_id"

	_, err := testClient.GetFileURL(ctx, botToken, fileID)
	if err == nil {
		t.Error("GetFileURL should return error when server returns 404")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && containsStr(s, substr)
}

func containsStr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
