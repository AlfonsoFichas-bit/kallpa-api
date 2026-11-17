package logger_test

import (
	"testing"

	"kallpa-api/internal/platform/logger"
)

func TestLoggerInit_DefaultLevel(t *testing.T) {
	// Default level should be info
	logger.Init("info")
	// Just verify it doesn't panic and returns a logger
	if logger.Init("info") == nil {
		t.Error("Init should return a non-nil logger")
	}
}

func TestLoggerInit_DebugLevel(t *testing.T) {
	logger.Init("debug")
	// Should not panic
}

func TestLoggerInit_InfoLevel(t *testing.T) {
	logger.Init("info")
	// Should not panic
}

func TestLoggerInit_WarnLevel(t *testing.T) {
	logger.Init("warn")
	// Should not panic
}

func TestLoggerInit_ErrorLevel(t *testing.T) {
	logger.Init("error")
	// Should not panic
}
