package store

import (
	"database/sql"
	"errors"
	"time"
)

// Outcomes of a support call to the client.
const (
	CallAnswered    = "answered"
	CallNotAnswered = "not_answered"
)

// CallLog is one phone call support made to the client.
type CallLog struct {
	ID        int64  `json:"id"`
	Outcome   string `json:"outcome"` // CallAnswered or CallNotAnswered
	Note      string `json:"note"`
	CreatedBy string `json:"createdBy"` // email of the staff member who logged it
	CreatedAt int64  `json:"createdAt"`
}

// AddCall records the outcome of a call to the chat's client.
func (s *Store) AddCall(convID int64, outcome, note, by string) (CallLog, error) {
	c := CallLog{Outcome: outcome, Note: note, CreatedBy: by, CreatedAt: time.Now().Unix()}
	err := s.DB.QueryRow(
		`INSERT INTO call_logs (conversation_id, outcome, note, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		convID, outcome, note, by, c.CreatedAt,
	).Scan(&c.ID)
	return c, err
}

// ListCalls returns the chat's latest calls, newest first.
func (s *Store) ListCalls(convID int64, limit int) ([]CallLog, error) {
	rows, err := s.DB.Query(
		`SELECT id, outcome, note, created_by, created_at FROM call_logs
		 WHERE conversation_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, convID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CallLog{}
	for rows.Next() {
		var c CallLog
		if err := rows.Scan(&c.ID, &c.Outcome, &c.Note, &c.CreatedBy, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ClientNote is the free-text note kept on the chat's client ("" when none).
func (s *Store) ClientNote(convID int64) (string, error) {
	var note string
	err := s.DB.QueryRow(`SELECT note FROM conversation_prefs WHERE conversation_id = $1`, convID).Scan(&note)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return note, err
}

func (s *Store) SetClientNote(convID int64, note string) error {
	_, err := s.DB.Exec(
		`INSERT INTO conversation_prefs (conversation_id, note) VALUES ($1, $2)
		 ON CONFLICT(conversation_id) DO UPDATE SET note = excluded.note`, convID, note)
	return err
}
