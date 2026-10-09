package wa

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	BaseURL       string // defaults to https://graph.facebook.com
	Version       string
	PhoneNumberID string
	Token         string
	HTTP          *http.Client
}

type APIError struct {
	Status  int
	Code    int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("whatsapp api %d (code %d): %s", e.Status, e.Code, e.Message)
}

// SendText sends a free-form text message (only valid inside the 24h window).
func (c *Client) SendText(ctx context.Context, to, text string) (string, error) {
	return c.send(ctx, to, map[string]any{
		"type": "text",
		"text": map[string]any{"body": text, "preview_url": false},
	})
}

// Button is one quick-reply button (max 3 per message, title max 20 chars).
type Button struct {
	ID    string
	Title string
}

// SendButtons sends an interactive message with quick-reply buttons (24h window only).
func (c *Client) SendButtons(ctx context.Context, to, text string, buttons []Button) (string, error) {
	var bs []map[string]any
	for _, b := range buttons {
		bs = append(bs, map[string]any{"type": "reply", "reply": map[string]string{"id": b.ID, "title": b.Title}})
	}
	return c.send(ctx, to, map[string]any{
		"type": "interactive",
		"interactive": map[string]any{
			"type":   "button",
			"body":   map[string]string{"text": text},
			"action": map[string]any{"buttons": bs},
		},
	})
}

// send posts a message payload and returns the new message id (wamid).
func (c *Client) send(ctx context.Context, to string, msg map[string]any) (string, error) {
	msg["messaging_product"] = "whatsapp"
	msg["recipient_type"] = "individual"
	msg["to"] = to
	buf, _ := json.Marshal(msg)

	base := c.BaseURL
	if base == "" {
		base = "https://graph.facebook.com"
	}
	url := fmt.Sprintf("%s/%s/%s/messages", base, c.Version, c.PhoneNumberID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")

	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))

	var parsed struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &parsed)

	if res.StatusCode >= 300 || parsed.Error != nil {
		e := &APIError{Status: res.StatusCode, Message: string(body)}
		if parsed.Error != nil {
			e.Code, e.Message = parsed.Error.Code, parsed.Error.Message
		}
		return "", e
	}
	if len(parsed.Messages) == 0 {
		return "", fmt.Errorf("whatsapp api: no message id in response")
	}
	return parsed.Messages[0].ID, nil
}
