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

// languageRule states the customer's chosen language. A bare greeting like "Hi" must not override it;
// only a full sentence in the other language switches the reply language.
var languageRule = map[string]string{
	"en": "Reply in English (the customer's chosen language). Switch to Sinhala only if the customer writes a full sentence in Sinhala.",
	"si": "Reply in Sinhala script (the customer's chosen language; follow the Sinhala style guide), even if their message is just \"Hi\". Switch to English only if the customer writes a full English sentence.",
}

// productRule tells the model which product the customer asked about (from the ad's first message).
var productRule = map[string]string{
	"optical":    `The customer asked about the optical software: talk about "Product: Optical" unless they ask about another product.`,
	"channeling": `The customer asked about the channeling software: talk about "Product: Channeling Center" unless they ask about another product.`,
	"clinic":     `The customer asked about the clinic software: talk about "Product: Personal Doctor Clinic" unless they ask about another product.`,
}

type Client struct {
	BaseURL      string // defaults to https://api.openai.com
	APIKey       string
	Model        string
	ModelSI      string // optional: a stronger model for Sinhala chats; defaults to Model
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
// product is "optical", "channeling", "clinic" or "" (unknown: the model asks).
// A failing ModelSI (outage, empty reply) falls back to Model so the customer still gets an answer.
func (c *Client) Reply(ctx context.Context, history []Turn, lang, product string) (string, Usage, error) {
	if c == nil || c.APIKey == "" {
		return "", Usage{}, errors.New("openai: no api key")
	}
	model := c.modelFor(lang)
	out, u, err := c.reply(ctx, history, lang, product, model)
	if err != nil && model != c.Model {
		out, u, err = c.reply(ctx, history, lang, product, c.Model)
	}
	return out, u, err
}

func (c *Client) reply(ctx context.Context, history []Turn, lang, product, model string) (string, Usage, error) {
	var u Usage
	sys := basePrompt
	if k := c.knowledge(lang, product); k != "" {
		sys += "\n\n" + k
	}
	rule, ok := languageRule[lang]
	if !ok {
		rule = "Reply in the language the customer writes in (English or Sinhala)."
	}
	if r, ok := productRule[product]; ok {
		rule += "\n" + r
	}
	// The language and product rules go last so the long shared prefix above stays cacheable.
	msgs := append([]Turn{{Role: "system", Text: sys + "\n\n" + rule}}, history...)

	buf, _ := json.Marshal(map[string]any{
		"model":                 model,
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

func (c *Client) modelFor(lang string) string {
	if lang == "si" && c.ModelSI != "" {
		return c.ModelSI
	}
	return c.Model
}

// knowledge concatenates every .md and .txt file under KnowledgeDir, up to maxKnowledgeBytes.
// Files named like "*.si.md" are only included for Sinhala chats, so English chats don't pay for them.
// Files under "products/" are named after their product ("channeling.md"); once the product is
// known only its file is included, so the model can't mix up features between products.
func (c *Client) knowledge(lang, product string) string {
	if c.KnowledgeDir == "" {
		return ""
	}
	productsDir := filepath.Join(c.KnowledgeDir, "products")
	var files []string
	_ = filepath.WalkDir(c.KnowledgeDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if ext := strings.ToLower(filepath.Ext(p)); ext == ".md" || ext == ".txt" {
				base := strings.ToLower(filepath.Base(p))
				if strings.Contains(base, ".si.") && lang != "si" {
					return nil
				}
				if product != "" && filepath.Dir(p) == productsDir && !strings.HasPrefix(base, product+".") {
					return nil
				}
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
