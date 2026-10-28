package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

const windowSeconds = 24 * 60 * 60

// Body is the normalized content of a message, stored as JSON in messages.body.
type Body struct {
	Text     string `json:"text,omitempty"`
	MediaID  string `json:"mediaId,omitempty"`
	Mime     string `json:"mimeType,omitempty"`
	Filename string `json:"filename,omitempty"`
}

type Message struct {
	ID             int64           `json:"id"`
	WAMID          string          `json:"wamid,omitempty"`
	ConversationID int64           `json:"conversationId"`
	Direction      string          `json:"direction"`
	Type           string          `json:"type"`
	Body           json.RawMessage `json:"body"`
	Status         string          `json:"status"`
	Error          string          `json:"error,omitempty"`
	CreatedAt      int64           `json:"createdAt"`
}

type LastMessage struct {
	Type      string          `json:"type"`
	Body      json.RawMessage `json:"body"`
	Direction string          `json:"direction"`
	Status    string          `json:"status"`
}

type Conversation struct {
	ID            int64        `json:"id"`
	ContactName   string       `json:"contactName"`
	WAID          string       `json:"waId"`
	LastMessageAt int64        `json:"lastMessageAt"`
	UnreadCount   int          `json:"unreadCount"`
	LastInboundAt int64        `json:"lastInboundAt"`
	WindowOpen    bool         `json:"windowOpen"`
	Last          *LastMessage `json:"lastMessage,omitempty"`
	// Product the customer asked about ("optical", "channeling", "hotel"), "" when not known yet.
	Product string `json:"product"`
	// AIEnabled is false while support has switched the AI auto-reply off for this chat.
	AIEnabled bool `json:"aiEnabled"`
}

func (c *Conversation) setWindow() {
	c.WindowOpen = c.LastInboundAt > 0 && time.Now().Unix()-c.LastInboundAt < windowSeconds
}

type InboundMessage struct {
	WAID      string
	Name      string
	WAMID     string
	Type      string
	Body      Body
	Timestamp int64
}

// IngestInbound stores an inbound message (creating contact and conversation as needed).
// inserted is false when the wamid was already stored (Meta retries / duplicates).
func (s *Store) IngestInbound(in InboundMessage) (msg Message, inserted bool, err error) {
	if in.Timestamp == 0 {
		in.Timestamp = time.Now().Unix()
	}
	body, _ := json.Marshal(in.Body)

	tx, err := s.DB.Begin()
	if err != nil {
		return msg, false, err
	}
	defer tx.Rollback()

	var contactID int64
	err = tx.QueryRow(
		`INSERT INTO contacts (wa_id, name, last_inbound_at) VALUES ($1, $2, $3)
		 ON CONFLICT(wa_id) DO UPDATE SET
		   name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE contacts.name END,
		   last_inbound_at = GREATEST(COALESCE(contacts.last_inbound_at, 0), excluded.last_inbound_at)
		 RETURNING id`,
		in.WAID, in.Name, in.Timestamp,
	).Scan(&contactID)
	if err != nil {
		return msg, false, err
	}

	convID, err := conversationFor(tx, contactID)
	if err != nil {
		return msg, false, err
	}

	var id int64
	err = tx.QueryRow(
		`INSERT INTO messages (wamid, conversation_id, direction, type, body, status, created_at, sender)
		 VALUES ($1, $2, 'in', $3, $4, 'received', $5, 'customer')
		 ON CONFLICT(wamid) DO NOTHING
		 RETURNING id`,
		in.WAMID, convID, in.Type, string(body), in.Timestamp,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return msg, false, tx.Commit() // duplicate delivery
	}
	if err != nil {
		return msg, false, err
	}

	if _, err = tx.Exec(
		`UPDATE conversations SET last_message_at = GREATEST(last_message_at, $1), unread_count = unread_count + 1
		 WHERE id = $2`, in.Timestamp, convID,
	); err != nil {
		return msg, false, err
	}
	if err = tx.Commit(); err != nil {
		return msg, false, err
	}

	return Message{
		ID: id, WAMID: in.WAMID, ConversationID: convID, Direction: "in",
		Type: in.Type, Body: body, Status: "received", CreatedAt: in.Timestamp,
	}, true, nil
}

func conversationFor(tx *sql.Tx, contactID int64) (int64, error) {
	var id int64
	err := tx.QueryRow(`SELECT id FROM conversations WHERE contact_id = $1`, contactID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRow(`INSERT INTO conversations (contact_id) VALUES ($1) RETURNING id`, contactID).Scan(&id)
	}
	return id, err
}

// Senders of outbound messages, stored in messages.sender.
const (
	SenderBot   = "bot"   // scripted menu, product and trial texts
	SenderAI    = "ai"    // model-written reply
	SenderAgent = "agent" // staff typing in the inbox
)

// SaveOutbound stores a scripted message we sent (or tried to send).
func (s *Store) SaveOutbound(convID int64, wamid, typ string, body Body, status, errText string) (Message, error) {
	return s.SaveOutboundAs(convID, wamid, typ, body, status, errText, SenderBot, "")
}

// SaveOutboundAs is SaveOutbound with the sender recorded; agent is the staff email for SenderAgent.
func (s *Store) SaveOutboundAs(convID int64, wamid, typ string, body Body, status, errText, sender, agent string) (Message, error) {
	now := time.Now().Unix()
	b, _ := json.Marshal(body)
	var wm any
	if wamid != "" {
		wm = wamid
	}
	var errv any
	if errText != "" {
		errv = errText
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return Message{}, err
	}
	defer tx.Rollback()

	var id int64
	err = tx.QueryRow(
		`INSERT INTO messages (wamid, conversation_id, direction, type, body, status, error, created_at, sender, agent)
		 VALUES ($1, $2, 'out', $3, $4, $5, $6, $7, $8, NULLIF($9, ''))
		 RETURNING id`,
		wm, convID, typ, string(b), status, errv, now, sender, agent,
	).Scan(&id)
	if err != nil {
		return Message{}, err
	}
	if _, err = tx.Exec(`UPDATE conversations SET last_message_at = GREATEST(last_message_at, $1) WHERE id = $2`, now, convID); err != nil {
		return Message{}, err
	}
	if err = tx.Commit(); err != nil {
		return Message{}, err
	}
	return Message{
		ID: id, WAMID: wamid, ConversationID: convID, Direction: "out", Type: typ,
		Body: b, Status: status, Error: errText, CreatedAt: now,
	}, nil
}

// UpdateStatus advances an outbound message's status (never backwards).
// It returns the conversation id when a row changed, otherwise 0.
func (s *Store) UpdateStatus(wamid, status, errText string) (int64, error) {
	var errv any
	if errText != "" {
		errv = errText
	}
	var convID int64
	err := s.DB.QueryRow(
		`UPDATE messages SET status = $1::text, error = COALESCE($3::text, error),
		   delivered_at = COALESCE(delivered_at, CASE WHEN $1::text IN ('delivered', 'read') THEN $4::bigint END),
		   read_at = COALESCE(read_at, CASE WHEN $1::text = 'read' THEN $4::bigint END)
		 WHERE wamid = $2 AND direction = 'out'
		   AND (CASE status WHEN 'queued' THEN 0 WHEN 'sent' THEN 1 WHEN 'delivered' THEN 2 WHEN 'read' THEN 3 ELSE 4 END)
		     < (CASE $1::text WHEN 'queued' THEN 0 WHEN 'sent' THEN 1 WHEN 'delivered' THEN 2 WHEN 'read' THEN 3 ELSE 4 END)
		 RETURNING conversation_id`,
		status, wamid, errv, time.Now().Unix(),
	).Scan(&convID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return convID, err
}

func (s *Store) SaveWebhookEvent(payload []byte) error {
	_, err := s.DB.Exec(`INSERT INTO webhook_events (payload, received_at) VALUES ($1, $2)`, string(payload), time.Now().Unix())
	return err
}

// ProductOther filters ListConversations to chats whose product isn't known yet.
const ProductOther = "other"

// LegacyListLimit is how many chats ListConversations returns for callers that do not page.
const LegacyListLimit = 200

// ListConversations returns the latest 200 chats matching q (name or number). product narrows them to
// one product's chats ("optical", "channeling", "hotel"), ProductOther to unknown ones, "" to all.
func (s *Store) ListConversations(q, product string) ([]Conversation, error) {
	return s.ListConversationsPage(q, product, LegacyListLimit, 0, 0)
}

// ListConversationsPage returns one page of chats, newest first. The next page starts after the
// cursor (beforeAt, beforeID) = the last chat of the previous page; 0, 0 is the first page.
// The (last_message_at, id) pair is a stable order, so chats never repeat or get skipped.
func (s *Store) ListConversationsPage(q, product string, limit int, beforeAt, beforeID int64) ([]Conversation, error) {
	rows, err := s.DB.Query(
		`SELECT c.id, ct.name, ct.wa_id, c.last_message_at, c.unread_count, COALESCE(ct.last_inbound_at, 0),
		        COALESCE(m.type, ''), COALESCE(m.body, '{}'), COALESCE(m.direction, ''), COALESCE(m.status, ''),
		        COALESCE(p.product, ''), NOT COALESCE(p.ai_paused, FALSE)
		 FROM conversations c
		 JOIN contacts ct ON ct.id = c.contact_id
		 LEFT JOIN conversation_prefs p ON p.conversation_id = c.id
		 LEFT JOIN messages m ON m.id = (
		     SELECT id FROM messages WHERE conversation_id = c.id ORDER BY created_at DESC, id DESC LIMIT 1)
		 WHERE ($1::text = '' OR ct.name ILIKE '%' || $1::text || '%' OR ct.wa_id LIKE '%' || $1::text || '%')
		   AND ($2::text = '' OR COALESCE(p.product, '') = CASE WHEN $2::text = 'other' THEN '' ELSE $2::text END)
		   AND ($3::bigint = 0 OR c.last_message_at < $3::bigint OR (c.last_message_at = $3::bigint AND c.id < $4::bigint))
		 ORDER BY c.last_message_at DESC, c.id DESC
		 LIMIT $5`, q, product, beforeAt, beforeID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Conversation{}
	for rows.Next() {
		var c Conversation
		var lm LastMessage
		var body string
		if err := rows.Scan(&c.ID, &c.ContactName, &c.WAID, &c.LastMessageAt, &c.UnreadCount, &c.LastInboundAt,
			&lm.Type, &body, &lm.Direction, &lm.Status, &c.Product, &c.AIEnabled); err != nil {
			return nil, err
		}
		if lm.Direction != "" {
			lm.Body = json.RawMessage(body)
			c.Last = &lm
		}
		c.setWindow()
		out = append(out, c)
	}
	return out, rows.Err()
}

// UnreadByProduct counts chats with unread messages per product; unknown products count as ProductOther.
func (s *Store) UnreadByProduct() (map[string]int, error) {
	rows, err := s.DB.Query(
		`SELECT COALESCE(NULLIF(p.product, ''), 'other'), count(*)
		 FROM conversations c LEFT JOIN conversation_prefs p ON p.conversation_id = c.id
		 WHERE c.unread_count > 0 GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var p string
		var n int
		if err := rows.Scan(&p, &n); err != nil {
			return nil, err
		}
		out[p] = n
	}
	return out, rows.Err()
}

func (s *Store) GetConversation(id int64) (Conversation, error) {
	var c Conversation
	err := s.DB.QueryRow(
		`SELECT c.id, ct.name, ct.wa_id, c.last_message_at, c.unread_count, COALESCE(ct.last_inbound_at, 0),
		        COALESCE(p.product, ''), NOT COALESCE(p.ai_paused, FALSE)
		 FROM conversations c JOIN contacts ct ON ct.id = c.contact_id
		 LEFT JOIN conversation_prefs p ON p.conversation_id = c.id
		 WHERE c.id = $1`, id,
	).Scan(&c.ID, &c.ContactName, &c.WAID, &c.LastMessageAt, &c.UnreadCount, &c.LastInboundAt, &c.Product, &c.AIEnabled)
	c.setWindow()
	return c, err
}

// ListMessages returns up to limit messages in ascending order, older than beforeID when set.
func (s *Store) ListMessages(convID, beforeID int64, limit int) ([]Message, error) {
	rows, err := s.DB.Query(
		`SELECT id, COALESCE(wamid, ''), conversation_id, direction, type, body, status, COALESCE(error, ''), created_at
		 FROM messages WHERE conversation_id = $1 AND ($2::bigint = 0 OR id < $2::bigint)
		 ORDER BY id DESC LIMIT $3`, convID, beforeID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Message
	for rows.Next() {
		var m Message
		var body string
		if err := rows.Scan(&m.ID, &m.WAMID, &m.ConversationID, &m.Direction, &m.Type, &body, &m.Status, &m.Error, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Body = json.RawMessage(body)
		out = append(out, m)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	if out == nil {
		out = []Message{}
	}
	return out, rows.Err()
}

func (s *Store) MarkRead(convID int64) error {
	_, err := s.DB.Exec(`UPDATE conversations SET unread_count = 0 WHERE id = $1`, convID)
	return err
}

// GetMessage returns one message by id (sql.ErrNoRows when it does not exist).
func (s *Store) GetMessage(id int64) (Message, error) {
	var m Message
	var body string
	err := s.DB.QueryRow(
		`SELECT id, COALESCE(wamid, ''), conversation_id, direction, type, body, status, COALESCE(error, ''), created_at
		 FROM messages WHERE id = $1`, id,
	).Scan(&m.ID, &m.WAMID, &m.ConversationID, &m.Direction, &m.Type, &body, &m.Status, &m.Error, &m.CreatedAt)
	m.Body = json.RawMessage(body)
	return m, err
}
