package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// ContactOf returns the contact id of a conversation.
func (s *Store) ContactOf(convID int64) (int64, error) {
	var id int64
	err := s.DB.QueryRow(`SELECT contact_id FROM conversations WHERE id = $1`, convID).Scan(&id)
	return id, err
}

// Profile returns what we know about a contact; an empty map when nothing is stored yet.
func (s *Store) Profile(contactID int64) (map[string]any, error) {
	var raw []byte
	err := s.DB.QueryRow(`SELECT facts FROM customer_profiles WHERE contact_id = $1`, contactID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	facts := map[string]any{}
	if err := json.Unmarshal(raw, &facts); err != nil {
		return map[string]any{}, nil // a corrupt row must not break replies
	}
	return facts, nil
}

// SaveProfile replaces the stored facts of a contact.
func (s *Store) SaveProfile(contactID int64, facts map[string]any) error {
	b, err := json.Marshal(facts)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(
		`INSERT INTO customer_profiles (contact_id, facts, updated_at) VALUES ($1, $2::jsonb, $3)
		 ON CONFLICT(contact_id) DO UPDATE SET facts = excluded.facts, updated_at = excluded.updated_at`,
		contactID, string(b), time.Now().Unix())
	return err
}

// Summary is the memory of one past session of a conversation.
type Summary struct {
	ID            int64
	FromMessageID int64
	ToMessageID   int64
	Text          string
	CreatedAt     int64
}

// AddSummary stores a session summary. An empty text is allowed: it still advances the
// "summarised up to" mark so the same messages are not offered again.
func (s *Store) AddSummary(convID, fromID, toID int64, text string) error {
	_, err := s.DB.Exec(
		`INSERT INTO conversation_summaries (conversation_id, from_message_id, to_message_id, summary, created_at)
		 VALUES ($1, $2, $3, $4, $5)`, convID, fromID, toID, text, time.Now().Unix())
	return err
}

// RecentSummaries returns up to limit non-empty summaries, oldest first.
func (s *Store) RecentSummaries(convID int64, limit int) ([]Summary, error) {
	rows, err := s.DB.Query(
		`SELECT id, from_message_id, to_message_id, summary, created_at FROM conversation_summaries
		 WHERE conversation_id = $1 AND summary <> '' ORDER BY to_message_id DESC LIMIT $2`, convID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		var m Summary
		if err := rows.Scan(&m.ID, &m.FromMessageID, &m.ToMessageID, &m.Text, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

// IdleConversationsToSummarise returns conversations that have gone quiet since idleBefore (unix
// seconds) and hold customer messages newer than their latest summary.
func (s *Store) IdleConversationsToSummarise(idleBefore int64, limit int) ([]int64, error) {
	rows, err := s.DB.Query(
		`SELECT c.id FROM conversations c
		 WHERE c.last_message_at > 0 AND c.last_message_at < $1
		   AND EXISTS (
		     SELECT 1 FROM messages m
		     WHERE m.conversation_id = c.id AND m.direction = 'in'
		       AND m.id > COALESCE((SELECT max(to_message_id) FROM conversation_summaries s WHERE s.conversation_id = c.id), 0))
		 ORDER BY c.last_message_at LIMIT $2`, idleBefore, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// UnsummarisedMessages returns up to limit messages of a conversation newer than its latest
// summary, oldest first.
func (s *Store) UnsummarisedMessages(convID int64, limit int) ([]Message, error) {
	rows, err := s.DB.Query(
		`SELECT id, COALESCE(wamid, ''), conversation_id, direction, type, body, status, COALESCE(error, ''), created_at
		 FROM messages
		 WHERE conversation_id = $1
		   AND id > COALESCE((SELECT max(to_message_id) FROM conversation_summaries WHERE conversation_id = $1), 0)
		 ORDER BY id LIMIT $2`, convID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		var body string
		if err := rows.Scan(&m.ID, &m.WAMID, &m.ConversationID, &m.Direction, &m.Type, &body, &m.Status, &m.Error, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Body = json.RawMessage(body)
		out = append(out, m)
	}
	return out, rows.Err()
}

// AIRun is one model call, recorded for cost and quality tracking.
type AIRun struct {
	ConversationID   int64
	MessageID        int64 // 0 when no reply was stored
	Kind             string
	Model            string
	PromptVersion    string
	PromptTokens     int
	CachedTokens     int
	CompletionTokens int
	LatencyMS        int
	Outcome          string
	Error            string
}

func (s *Store) RecordAIRun(r AIRun) error {
	if r.Kind == "" {
		r.Kind = "reply"
	}
	var msgID any
	if r.MessageID != 0 {
		msgID = r.MessageID
	}
	var errv any
	if r.Error != "" {
		errv = r.Error
	}
	_, err := s.DB.Exec(
		`INSERT INTO ai_runs (conversation_id, message_id, kind, model, prompt_version, prompt_tokens, cached_tokens,
		   completion_tokens, latency_ms, outcome, error, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		r.ConversationID, msgID, r.Kind, r.Model, r.PromptVersion, r.PromptTokens, r.CachedTokens,
		r.CompletionTokens, r.LatencyMS, r.Outcome, errv, time.Now().Unix())
	return err
}

// PurgeWebhookEvents deletes raw webhook payloads received before the cutoff (unix seconds).
func (s *Store) PurgeWebhookEvents(before int64) (int64, error) {
	res, err := s.DB.Exec(`DELETE FROM webhook_events WHERE received_at < $1`, before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// MediaPath returns the saved file name of a message's media, or "" when none is stored yet.
func (s *Store) MediaPath(msgID int64) (string, error) {
	var p sql.NullString
	err := s.DB.QueryRow(`SELECT media_path FROM messages WHERE id = $1`, msgID).Scan(&p)
	return p.String, err
}

func (s *Store) SetMediaPath(msgID int64, name string) error {
	_, err := s.DB.Exec(`UPDATE messages SET media_path = $1 WHERE id = $2`, name, msgID)
	return err
}
