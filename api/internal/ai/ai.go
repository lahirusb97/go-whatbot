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
	// CanRegister reports whether a product's trial can be registered from the chat. When it
	// does, the model is given the register_trial tool for that product.
	CanRegister func(product string) bool
}

// Registration is what the model collected when it calls register_trial.
type Registration struct {
	Product      string `json:"product"` // "optical" or "clinic"
	Name         string `json:"name"`
	BusinessName string `json:"business_name"`
	Address      string `json:"address"`
	Mobile       string `json:"mobile"` // empty: their WhatsApp number
}

// Answer is the model's next step: a message to send, a trial account to register, or the
// product buttons (AskProduct) when it is unsure which software the customer means.
type Answer struct {
	Text        string
	Register    *Registration
	AskProduct  bool
	AskLanguage bool
}

// askLanguageTool lets the model send the English / Sinhala buttons when the customer wants another
// language (however they spell it), instead of listing the languages in text.
const askLanguageTool = `{"type":"function","function":{
"name":"ask_language",
"description":"Show the customer tap buttons to choose English or Sinhala. Call it when they ask to change language or start over, even with a typo. Do not write the languages in text.",
"parameters":{"type":"object","additionalProperties":false,"properties":{}}}}`

// askProductTool is always offered. The product question is sent as tap buttons by the server, with
// the same button names as the menu, so the model never types the options itself.
const askProductTool = `{"type":"function","function":{
"name":"ask_product",
"description":"Show the customer tap buttons to choose the software: Optical shop, Channel center or My own clinic. Call it whenever you are unsure which one they mean, or what they say does not match the product you are on. Do not write the options in text.",
"parameters":{"type":"object","additionalProperties":false,"properties":{}}}}`

// registerTool is sent byte-identical on every call that offers it, so the prompt prefix stays cacheable.
var registerTool = json.RawMessage(`[{"type":"function","function":{
"name":"register_trial",
"description":"Register the customer's free 30-day trial account and send them a one-time link that signs them straight in, with no user name or password. Call it once you have their name and their shop or clinic name (and, for a clinic, its town). Also call it again if the customer asks for a new sign-in link. Never ask for a password or email.",
"parameters":{"type":"object","additionalProperties":false,
"properties":{
"product":{"type":"string","enum":["optical","clinic"],"description":"optical = Eyevixa Optical; clinic = Personal Doctor Clinic"},
"name":{"type":"string","description":"The customer's name (for a clinic, the doctor's name)"},
"business_name":{"type":"string","description":"The optical shop name or the clinic name"},
"address":{"type":"string","description":"Town or city of the clinic. Required for clinic; empty for optical."},
"mobile":{"type":"string","description":"Only if the customer chose a different mobile number to sign in with. Empty to use their WhatsApp number (the default, and always after they confirmed their details)."}},
"required":["product","name","business_name","address","mobile"]}}}]`)

// Turn is one message of conversation history. Role is "user" or "assistant".
type Turn struct {
	Role string `json:"role"`
	Text string `json:"content"`
}

// Usage is the token count of one call, for cost monitoring.
type Usage struct {
	Prompt, Cached, Completion int
}

// Reply returns the assistant's next step for the given history (oldest first): a message, or,
// when the model calls register_trial, the details to register.
// lang is "en", "si" or "" (match the customer's language).
// product is "optical", "channeling", "clinic" or "" (unknown: the model asks).
// A failing ModelSI (outage, empty reply) falls back to Model so the customer still gets an answer.
func (c *Client) Reply(ctx context.Context, history []Turn, lang, product string) (Answer, Usage, error) {
	if c == nil || c.APIKey == "" {
		return Answer{}, Usage{}, errors.New("openai: no api key")
	}
	model := c.modelFor(lang)
	out, u, err := c.reply(ctx, history, lang, product, model)
	if err != nil && model != c.Model {
		out, u, err = c.reply(ctx, history, lang, product, c.Model)
	}
	return out, u, err
}

// offersRegister: the tool is offered for a trial product, or while the product is still unknown
// (the model then works it out first). Never for Channeling Center, which has no trial.
func (c *Client) offersRegister(product string) bool {
	if c.CanRegister == nil {
		return false
	}
	if product == "" {
		return c.CanRegister("optical") || c.CanRegister("clinic")
	}
	return c.CanRegister(product)
}

func (c *Client) reply(ctx context.Context, history []Turn, lang, product, model string) (Answer, Usage, error) {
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

	payload := map[string]any{
		"model":                 model,
		"messages":              msgs,
		"max_completion_tokens": maxReplyTokens,
	}
	tools := []json.RawMessage{json.RawMessage(askProductTool), json.RawMessage(askLanguageTool)}
	if c.offersRegister(product) {
		var reg []json.RawMessage
		_ = json.Unmarshal(registerTool, &reg)
		tools = append(tools, reg...)
	}
	payload["tools"] = tools
	buf, _ := json.Marshal(payload)
	base := c.BaseURL
	if base == "" {
		base = "https://api.openai.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return Answer{}, u, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return Answer{}, u, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))

	var parsed struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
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
		return Answer{}, u, fmt.Errorf("openai %d: %s", res.StatusCode, msg)
	}
	if len(parsed.Choices) == 0 {
		return Answer{}, u, errors.New("openai: empty response")
	}
	m := parsed.Choices[0].Message
	for _, tc := range m.ToolCalls {
		if tc.Function.Name == "ask_language" {
			return Answer{AskLanguage: true}, u, nil
		}
		if tc.Function.Name == "ask_product" {
			return Answer{AskProduct: true}, u, nil
		}
		if tc.Function.Name != "register_trial" {
			continue
		}
		var r Registration
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &r); err != nil {
			return Answer{}, u, fmt.Errorf("openai: bad register_trial arguments: %w", err)
		}
		return Answer{Register: &r}, u, nil
	}
	out := strings.TrimSpace(m.Content)
	if out == "" {
		return Answer{}, u, errors.New("openai: empty reply")
	}
	return Answer{Text: out}, u, nil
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
