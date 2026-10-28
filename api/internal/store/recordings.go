package store

import "time"

// Recording is a phone call recording uploaded from the mobile app.
type Recording struct {
	ID             int64  `json:"id"`
	ConversationID int64  `json:"conversationId"`
	Ext            string `json:"ext"` // file extension, e.g. ".m4a"
	Size           int64  `json:"size"`
	DurationSec    int    `json:"durationSec"`
	RecordedAt     int64  `json:"recordedAt"` // unix seconds, when the call was recorded
	CreatedBy      string `json:"createdBy"`
	CreatedAt      int64  `json:"createdAt"` // when it was uploaded
}

// AddRecording stores the recording's details; the file itself is saved by the caller under the returned ID.
func (s *Store) AddRecording(r Recording) (Recording, error) {
	r.CreatedAt = time.Now().Unix()
	err := s.DB.QueryRow(
		`INSERT INTO call_recordings (conversation_id, ext, size, duration_sec, recorded_at, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		r.ConversationID, r.Ext, r.Size, r.DurationSec, r.RecordedAt, r.CreatedBy, r.CreatedAt,
	).Scan(&r.ID)
	return r, err
}

// DeleteRecording removes the row (used when saving the file failed).
func (s *Store) DeleteRecording(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM call_recordings WHERE id = $1`, id)
	return err
}

// ListRecordings returns the chat's recordings, newest recording first.
func (s *Store) ListRecordings(convID int64) ([]Recording, error) {
	rows, err := s.DB.Query(
		`SELECT id, conversation_id, ext, size, duration_sec, recorded_at, created_by, created_at
		 FROM call_recordings WHERE conversation_id = $1 ORDER BY recorded_at DESC, id DESC LIMIT 200`, convID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Recording{}
	for rows.Next() {
		var r Recording
		if err := rows.Scan(&r.ID, &r.ConversationID, &r.Ext, &r.Size, &r.DurationSec, &r.RecordedAt, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRecording returns one recording (sql.ErrNoRows when missing).
func (s *Store) GetRecording(id int64) (Recording, error) {
	var r Recording
	err := s.DB.QueryRow(
		`SELECT id, conversation_id, ext, size, duration_sec, recorded_at, created_by, created_at
		 FROM call_recordings WHERE id = $1`, id,
	).Scan(&r.ID, &r.ConversationID, &r.Ext, &r.Size, &r.DurationSec, &r.RecordedAt, &r.CreatedBy, &r.CreatedAt)
	return r, err
}
