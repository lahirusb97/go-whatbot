package hub

import "sync"

// Event tells the UI something changed. The UI refetches the affected data.
type Event struct {
	Type           string `json:"type"` // message.new | message.status | message.inbound
	ConversationID int64  `json:"conversationId"`
	// Title and Body are set on message.inbound only: what the mobile app shows as a notification.
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty"`
}

type Hub struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
}

func New() *Hub { return &Hub{subs: map[chan Event]struct{}{}} }

func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 16)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

// Publish never blocks: a slow subscriber just misses events (it refetches on reconnect).
func (h *Hub) Publish(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- e:
		default:
		}
	}
}
