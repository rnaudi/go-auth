package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const maxSessionEventLimit = 1000

// SessionEvent is a safe session lifecycle event for operator inspection.
type SessionEvent struct {
	ID                string
	Type              string
	SessionID         string
	UserID            string
	RefreshGeneration *int64
	CurrentGeneration *int64
	CreatedAt         time.Time
}

// SessionEvents returns recent safe session lifecycle events.
func (s *Store) SessionEvents(ctx context.Context, limit int) ([]SessionEvent, error) {
	if limit < 1 || limit > maxSessionEventLimit {
		return nil, fmt.Errorf("session event limit must be between 1 and %d", maxSessionEventLimit)
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT id,
	type,
	session_id,
	user_id,
	refresh_generation,
	current_generation,
	created_at
FROM session_events
ORDER BY created_at DESC, id DESC
LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query session events: %w", err)
	}
	defer rows.Close()

	var events []SessionEvent
	for rows.Next() {
		var event SessionEvent
		var refreshGeneration, currentGeneration sql.NullInt64
		var createdAt string
		if err := rows.Scan(
			&event.ID,
			&event.Type,
			&event.SessionID,
			&event.UserID,
			&refreshGeneration,
			&currentGeneration,
			&createdAt,
		); err != nil {
			return nil, fmt.Errorf("scan session event: %w", err)
		}

		event.RefreshGeneration = int64Ptr(refreshGeneration)
		event.CurrentGeneration = int64Ptr(currentGeneration)
		event.CreatedAt, err = parseTime(createdAt)
		if err != nil {
			return nil, fmt.Errorf("parse session event created time: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate session events: %w", err)
	}
	return events, nil
}

func int64Ptr(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	v := value.Int64
	return &v
}
