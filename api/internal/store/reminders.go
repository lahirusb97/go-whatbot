package store

import (
	"database/sql"
	"time"
)

// Reminder is a follow-up on a chat, with the customer's details for the reminders report.
type Reminder struct {
	ID             int64  `json:"id"`
	ConversationID int64  `json:"conversationId"`
	ContactName    string `json:"contactName"`
	WAID           string `json:"waId"`
	Product        string `json:"product"`
	DueAt          int64  `json:"dueAt"`
	Note           string `json:"note"`
	DoneAt         int64  `json:"doneAt"` // 0 while still open
	CreatedBy      string `json:"createdBy"`
	CreatedAt      int64  `json:"createdAt"`
}

// AddReminder creates an open reminder on the chat.
func (s *Store) AddReminder(convID, dueAt int64, note, by string) (int64, error) {
	var id int64
	err := s.DB.QueryRow(
		`INSERT INTO reminders (conversation_id, due_at, note, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		convID, dueAt, note, by, time.Now().Unix(),
	).Scan(&id)
	return id, err
}

// ListReminders returns reminders soonest first. convID 0 means every chat.
func (s *Store) ListReminders(convID int64) ([]Reminder, error) {
	rows, err := s.DB.Query(
		`SELECT r.id, r.conversation_id, ct.name, ct.wa_id, COALESCE(p.product, ''),
		        r.due_at, r.note, COALESCE(r.done_at, 0), r.created_by, r.created_at
		 FROM reminders r
		 JOIN conversations c ON c.id = r.conversation_id
		 JOIN contacts ct ON ct.id = c.contact_id
		 LEFT JOIN conversation_prefs p ON p.conversation_id = c.id
		 WHERE ($1::bigint = 0 OR r.conversation_id = $1)
		 ORDER BY r.due_at, r.id
		 LIMIT 1000`, convID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reminder{}
	for rows.Next() {
		var r Reminder
		if err := rows.Scan(&r.ID, &r.ConversationID, &r.ContactName, &r.WAID, &r.Product,
			&r.DueAt, &r.Note, &r.DoneAt, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetReminderDone ticks a reminder off (or re-opens it). It reports whether the reminder exists.
func (s *Store) SetReminderDone(id int64, done bool) (bool, error) {
	var doneAt any
	if done {
		doneAt = time.Now().Unix()
	}
	res, err := s.DB.Exec(`UPDATE reminders SET done_at = $2 WHERE id = $1`, id, doneAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DeleteReminder removes a reminder. It reports whether the reminder existed.
func (s *Store) DeleteReminder(id int64) (bool, error) {
	res, err := s.DB.Exec(`DELETE FROM reminders WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// AIReminderBy marks reminders the assistant created from the chat.
const AIReminderBy = "ai"

// SetAIReminder books the call-back the customer asked for. While the assistant's earlier reminder
// on the chat is still open it is updated (the customer changed the time, or we learned more);
// otherwise a new one is added.
func (s *Store) SetAIReminder(convID, dueAt int64, note string) (int64, error) {
	var id int64
	err := s.DB.QueryRow(
		`UPDATE reminders SET due_at = $2, note = $3
		 WHERE id = (SELECT id FROM reminders
		             WHERE conversation_id = $1 AND created_by = $4 AND done_at IS NULL
		             ORDER BY id DESC LIMIT 1)
		 RETURNING id`, convID, dueAt, note, AIReminderBy).Scan(&id)
	if err == sql.ErrNoRows {
		return s.AddReminder(convID, dueAt, note, AIReminderBy)
	}
	return id, err
}
