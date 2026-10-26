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

// Row is one choice in a list message (title max 24 chars, description max 72).
type Row struct {
	ID          string
	Title       string
	Description string
}

// SendList sends an interactive list: one "open" button that shows up to 10 choices (24h window
// only). Use it instead of SendButtons when there are more than 3 choices.
func (c *Client) SendList(ctx context.Context, to, text, openLabel string, rows []Row) (string, error) {
	var rs []map[string]string
	for _, r := range rows {
		row := map[string]string{"id": r.ID, "title": r.Title}
		if r.Description != "" {
			row["description"] = r.Description
		}
		rs = append(rs, row)
	}
	return c.send(ctx, to, map[string]any{
		"type": "interactive",
		"interactive": map[string]any{
			"type": "list",
			"body": map[string]string{"text": text},
			"action": map[string]any{
				"button":   openLabel,
				"sections": []map[string]any{{"title": "Eyevixa", "rows": rs}},
			},
		},
	})
}

// MarkReadTyping marks the customer's message as read (blue ticks) and shows "typing…"
// in their chat until we reply or 25 seconds pass.
func (c *Client) MarkReadTyping(ctx context.Context, wamid string) error {
	_, err := c.post(ctx, map[string]any{
		"messaging_product": "whatsapp",
		"status":            "read",
		"message_id":        wamid,
		"typing_indicator":  map[string]string{"type": "text"},
	})
	return err
}

// send posts a message payload and returns the new message id (wamid).
func (c *Client) send(ctx context.Context, to string, msg map[string]any) (string, error) {
	msg["messaging_product"] = "whatsapp"
	msg["recipient_type"] = "individual"
	msg["to"] = to
	body, err := c.post(ctx, msg)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(body, &parsed)
	if len(parsed.Messages) == 0 {
		return "", fmt.Errorf("whatsapp api: no message id in response")
	}
	return parsed.Messages[0].ID, nil
}

// post sends a payload to the /messages endpoint and returns the response body.
func (c *Client) post(ctx context.Context, payload map[string]any) ([]byte, error) {
	buf, _ := json.Marshal(payload)

	base := c.BaseURL
	if base == "" {
		base = "https://graph.facebook.com"
	}
	url := fmt.Sprintf("%s/%s/%s/messages", base, c.Version, c.PhoneNumberID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")

	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))

	var parsed struct {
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
		return nil, e
	}
	return body, nil
}

// maxMediaBytes caps a downloaded media file; WhatsApp voice notes are far smaller.
const maxMediaBytes = 16 << 20

// Media downloads an inbound media file by its id: first the temporary download URL, then the bytes.
// Meta only keeps media for about 30 days; after that this returns an APIError.
func (c *Client) Media(ctx context.Context, mediaID string) (data []byte, mime string, err error) {
	base := c.BaseURL
	if base == "" {
		base = "https://graph.facebook.com"
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	get := func(url string, limit int64) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
		res, err := hc.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(res.Body, limit))
		if res.StatusCode >= 300 {
			return nil, &APIError{Status: res.StatusCode, Message: string(body)}
		}
		return body, nil
	}

	meta, err := get(fmt.Sprintf("%s/%s/%s", base, c.Version, mediaID), 1<<20)
	if err != nil {
		return nil, "", err
	}
	var info struct {
		URL      string `json:"url"`
		MimeType string `json:"mime_type"`
	}
	if err := json.Unmarshal(meta, &info); err != nil || info.URL == "" {
		return nil, "", fmt.Errorf("whatsapp api: no download url for media %s", mediaID)
	}
	data, err = get(info.URL, maxMediaBytes)
	return data, info.MimeType, err
}
