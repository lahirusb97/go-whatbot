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

// basePrompt holds rules that apply to any business; the business script lives in KnowledgeDir.
// It stays byte-identical across calls so OpenAI's automatic prompt caching can reuse the prefix.
const basePrompt = `You reply to customers on WhatsApp. Follow the business instructions below exactly.
Plain text only (WhatsApp *bold* and • bullets allowed). Keep replies short.
If something is not covered below, do not guess: say a team member will follow up.`

// maxReplyTokens caps output; Sinhala needs more tokens per word than English.
const maxReplyTokens = 350

var languageRule = map[string]string{
	"en": "Reply only in English.",
	"si": "Reply only in natural, everyday Sinhala (සිංහල) script. Keep prices, brand and feature names as they are.",
}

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

// Usage is the token count of one call, for cost monitoring.
type Usage struct {
	Prompt, Cached, Completion int
}

// Reply returns the assistant's next message for the given history (oldest first).
// lang is "en", "si" or "" (match the customer's language).
func (c *Client) Reply(ctx context.Context, history []Turn, lang string) (string, Usage, error) {
	var u Usage
	if c == nil || c.APIKey == "" {
		return "", u, errors.New("openai: no api key")
	}
	sys := basePrompt
	if k := c.knowledge(); k != "" {
		sys += "\n\n" + k
	}
	rule, ok := languageRule[lang]
	if !ok {
		rule = "Reply in the language the customer writes in (English or Sinhala)."
	}
	// The language rule goes last so the long shared prefix above stays cacheable.
	msgs := append([]Turn{{Role: "system", Text: sys + "\n\n" + rule}}, history...)

	buf, _ := json.Marshal(map[string]any{
		"model":                 c.Model,
		"messages":              msgs,
		"max_completion_tokens": maxReplyTokens,
	})
	base := c.BaseURL
	if base == "" {
		base = "https://api.openai.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return "", u, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return "", u, err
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
		return "", u, fmt.Errorf("openai %d: %s", res.StatusCode, msg)
	}
	if len(parsed.Choices) == 0 {
		return "", u, errors.New("openai: empty response")
	}
	out := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if out == "" {
		return "", u, errors.New("openai: empty reply")
	}
	return out, u, nil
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
