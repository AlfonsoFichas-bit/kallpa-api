package chat

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"kallpa-api/internal/domain"
)

// GormRepository implements Repository via GORM.
type GormRepository struct {
	db *gorm.DB
}

// NewRepository creates a new chat repository instance.
func NewRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

// GetActiveSession retrieves the most recent active chat session for a customer in a store.
func (r *GormRepository) GetActiveSession(ctx context.Context, storeID, customerID int64) (*domain.ChatSession, error) {
	var session domain.ChatSession
	err := r.db.WithContext(ctx).
		Where("store_id = ? AND customer_id = ? AND is_active = ?", storeID, customerID, true).
		Order("last_interaction_at DESC, id DESC").
		First(&session).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &session, nil
}

// UpsertSession creates or updates a chat session.
func (r *GormRepository) UpsertSession(ctx context.Context, session *domain.ChatSession) error {
	return r.db.WithContext(ctx).Save(session).Error
}

// DeactivateActiveSessions marks all active sessions for a store customer as inactive in a single query.
func (r *GormRepository) DeactivateActiveSessions(ctx context.Context, storeID, customerID int64) error {
	return r.db.WithContext(ctx).
		Model(&domain.ChatSession{}).
		Where("store_id = ? AND customer_id = ? AND is_active = ?", storeID, customerID, true).
		Update("is_active", false).Error
}

// CreateLog saves an AI log entry.
func (r *GormRepository) CreateLog(ctx context.Context, log *domain.AiLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}

// ListRecentLogs fetches the last N AI interaction logs for a chat session ordered chronologically (oldest to newest).
func (r *GormRepository) ListRecentLogs(ctx context.Context, sessionID int64, limit int) ([]domain.AiLog, error) {
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}

	var logs []domain.AiLog
	err := r.db.WithContext(ctx).
		Where("chat_session_id = ?", sessionID).
		Order("created_at DESC, id DESC").
		Limit(limit).
		Find(&logs).Error
	if err != nil {
		return nil, err
	}

	// Reverse in-place so the slice is chronological (oldest -> newest) for LLM message history.
	for i, j := 0, len(logs)-1; i < j; i, j = i+1, j-1 {
		logs[i], logs[j] = logs[j], logs[i]
	}

	return logs, nil
}
