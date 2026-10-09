// Package ai asks OpenAI for a reply to a customer conversation.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// maxKnowledgeBytes caps how much knowledge text goes into each request.
const maxKnowledgeBytes = 24 << 10

const systemPrompt = `You are the customer support assistant for a business, replying to customers on WhatsApp.
- Reply in the same language the customer writes in.
- Keep answers short and friendly, plain text only (no markdown headings or tables).
- Use only the business information below. If the answer is not there, do not guess: say a team member will follow up soon.
- Never invent prices, availability, links or policies.`

type Client struct {
	BaseURL      string // defaults to https://api.openai.com
	APIKey       string
	Model        string
	KnowledgeDir string
	HTTP         *http.Client
}

// Turn is one message of conversation history. Role is "user" or "assistant".
type Turn struct {
	Role string `json:"role"`
	Text string `json:"content"`
}

// Reply returns the assistant's next message for the given history (oldest first).
func (c *Client) Reply(ctx context.Context, history []Turn) (string, error) {
	if c == nil || c.APIKey == "" {
		return "", errors.New("openai: no api key")
	}
	sys := systemPrompt
	if k := c.knowledge(); k != "" {
		sys += "\n\nBusiness information:\n" + k
	}
	msgs := append([]Turn{{Role: "system", Text: sys}}, history...)

	buf, _ := json.Marshal(map[string]any{
		"model":                 c.Model,
		"messages":              msgs,
		"max_completion_tokens": 500,
	})
	base := c.BaseURL
	if base == "" {
		base = "https://api.openai.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &parsed)
	if res.StatusCode >= 300 || parsed.Error != nil {
		msg := string(body)
		if parsed.Error != nil {
			msg = parsed.Error.Message
		}
		return "", fmt.Errorf("openai %d: %s", res.StatusCode, msg)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("openai: empty response")
	}
	out := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if out == "" {
		return "", errors.New("openai: empty reply")
	}
	return out, nil
}

// knowledge concatenates every .md and .txt file under KnowledgeDir, up to maxKnowledgeBytes.
func (c *Client) knowledge() string {
	if c.KnowledgeDir == "" {
		return ""
	}
	var files []string
	_ = filepath.WalkDir(c.KnowledgeDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if ext := strings.ToLower(filepath.Ext(p)); ext == ".md" || ext == ".txt" {
				files = append(files, p)
			}
		}
		return nil
	})
	sort.Strings(files)

	var sb strings.Builder
	for _, p := range files {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if sb.Len()+len(b) > maxKnowledgeBytes {
			break
		}
		sb.WriteString(strings.TrimSpace(string(b)))
		sb.WriteString("\n\n")
	}
	return strings.TrimSpace(sb.String())
}
