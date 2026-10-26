package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// PromptVersion is stored with every model call (ai_runs.prompt_version). Bump it whenever
// basePrompt, the knowledge files or the memory block change meaningfully, so replies can be
// compared before and after.
const PromptVersion = "v1"

// ModelFor is the model a reply in the given language is sent to first.
func (c *Client) ModelFor(lang string) string { return c.modelFor(lang) }

// FactKeys are the only profile facts kept about a customer. Anything else the model returns is dropped,
// so the profile stays small, predictable and free of sensitive data.
var FactKeys = []string{"name", "business_name", "town", "product_interest", "stage", "notes"}

const (
	maxFactChars    = 120
	maxSummaryChars = 600
)

// Memory is what the model learned from one stretch of conversation.
type Memory struct {
	Summary string
	Facts   map[string]string
}

const memoryPrompt = `You maintain a short memory of a customer for a business that chats with them on WhatsApp.
You get the customer's known facts (JSON) and a new part of their chat. Reply with JSON only:
{"summary": "...", "facts": {"name": "", "business_name": "", "town": "", "product_interest": "", "stage": "", "notes": ""}}
- summary: 1-3 plain sentences in English: what the customer wanted, what was answered, anything still open. Empty string if the chat has no real content (only greetings or button taps).
- facts: only things the customer clearly said. Use "" for anything unknown. Keep known facts unless the customer corrected them.
- product_interest: optical, channeling or clinic. stage: new, interested, trial_started, or needs_follow_up.
- notes: at most one short line (language preference, objection, budget concern). No phone numbers, passwords, links or payment details.`

var numberRun = regexp.MustCompile(`\+?\d[\d\s().-]{6,}\d`)

// Redact hides phone-number-like digit runs before a transcript is sent for summarising.
func Redact(s string) string { return numberRun.ReplaceAllString(s, "[number]") }

// Extract summarises a transcript and pulls out customer facts.
func (c *Client) Extract(ctx context.Context, known map[string]any, transcript string) (Memory, Usage, error) {
	var u Usage
	if c == nil || c.APIKey == "" {
		return Memory{}, u, errors.New("openai: no api key")
	}
	knownJSON, _ := json.Marshal(known)
	payload := map[string]any{
		"model": c.Model,
		"messages": []Turn{
			{Role: "system", Text: memoryPrompt},
			{Role: "user", Text: "Known facts: " + string(knownJSON) + "\n\nNew chat:\n" + transcript},
		},
		"response_format":       map[string]string{"type": "json_object"},
		"max_completion_tokens": 400,
	}
	buf, _ := json.Marshal(payload)
	base := c.BaseURL
	if base == "" {
		base = "https://api.openai.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return Memory{}, u, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 45 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return Memory{}, u, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens        int `json:"prompt_tokens"`
			CompletionTokens    int `json:"completion_tokens"`
			PromptTokensDetails struct {
				CachedTokens int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		} `json:"usage"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &parsed)
	u = Usage{parsed.Usage.PromptTokens, parsed.Usage.PromptTokensDetails.CachedTokens, parsed.Usage.CompletionTokens}
	if res.StatusCode >= 300 || parsed.Error != nil {
		msg := string(body)
		if parsed.Error != nil {
			msg = parsed.Error.Message
		}
		return Memory{}, u, fmt.Errorf("openai %d: %s", res.StatusCode, msg)
	}
	if len(parsed.Choices) == 0 {
		return Memory{}, u, errors.New("openai: empty response")
	}
	m, err := ParseMemory(parsed.Choices[0].Message.Content)
	return m, u, err
}

// ParseMemory reads the model's JSON answer, keeping only allowed fact keys and bounded lengths.
func ParseMemory(s string) (Memory, error) {
	var raw struct {
		Summary string         `json:"summary"`
		Facts   map[string]any `json:"facts"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(s)), &raw); err != nil {
		return Memory{}, fmt.Errorf("memory: bad json: %w", err)
	}
	m := Memory{Summary: clip(strings.TrimSpace(raw.Summary), maxSummaryChars), Facts: map[string]string{}}
	for _, k := range FactKeys {
		if v, ok := raw.Facts[k].(string); ok {
			if v = clip(strings.TrimSpace(v), maxFactChars); v != "" {
				m.Facts[k] = v
			}
		}
	}
	return m, nil
}

// MergeFacts adds new facts over the known ones. An empty new value never erases a known one.
func MergeFacts(known map[string]any, fresh map[string]string) map[string]any {
	out := make(map[string]any, len(known)+len(fresh))
	for k, v := range known {
		out[k] = v
	}
	for k, v := range fresh {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
