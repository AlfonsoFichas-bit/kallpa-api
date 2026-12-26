package chat

import (
	"context"

	"kallpa-api/internal/domain"
)

// Repository defines data operations for chat sessions and AI logs.
type Repository interface {
	GetActiveSession(ctx context.Context, storeID, customerID int64) (*domain.ChatSession, error)
	UpsertSession(ctx context.Context, session *domain.ChatSession) error
	DeactivateActiveSessions(ctx context.Context, storeID, customerID int64) error
	CreateLog(ctx context.Context, log *domain.AiLog) error
	ListRecentLogs(ctx context.Context, sessionID int64, limit int) ([]domain.AiLog, error)
}
