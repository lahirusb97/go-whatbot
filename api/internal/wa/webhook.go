package wa

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// VerifySignature checks Meta's X-Hub-Signature-256 header ("sha256=<hex>") over the raw body.
func VerifySignature(appSecret string, body []byte, header string) bool {
	if appSecret == "" {
		return false
	}
	sig, ok := strings.CutPrefix(header, "sha256=")
	if !ok {
		return false
	}
	got, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

type Payload struct {
	Object string  `json:"object"`
	Entry  []Entry `json:"entry"`
}

type Entry struct {
	Changes []Change `json:"changes"`
}

type Change struct {
	Field string `json:"field"`
	Value Value  `json:"value"`
}

type Value struct {
	Metadata struct {
		PhoneNumberID string `json:"phone_number_id"`
	} `json:"metadata"`
	Contacts []struct {
		WAID    string `json:"wa_id"`
		Profile struct {
			Name string `json:"name"`
		} `json:"profile"`
	} `json:"contacts"`
	Messages []Message `json:"messages"`
	Statuses []Status  `json:"statuses"`
}

type Media struct {
	ID       string `json:"id"`
	MimeType string `json:"mime_type"`
	Caption  string `json:"caption"`
	Filename string `json:"filename"`
}

type Message struct {
	From      string `json:"from"`
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Text      *struct {
		Body string `json:"body"`
	} `json:"text"`
	Image    *Media `json:"image"`
	Video    *Media `json:"video"`
	Audio    *Media `json:"audio"`
	Document *Media `json:"document"`
	Sticker  *Media `json:"sticker"`
	Location *struct {
		Name    string `json:"name"`
		Address string `json:"address"`
	} `json:"location"`
	Button *struct {
		Text string `json:"text"`
	} `json:"button"`
	Interactive *struct {
		ButtonReply *struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"button_reply"`
		ListReply *struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"list_reply"`
	} `json:"interactive"`
	Reaction *struct {
		Emoji string `json:"emoji"`
	} `json:"reaction"`
}

type Status struct {
	ID          string `json:"id"`
	Status      string `json:"status"` // sent | delivered | read | failed
	Timestamp   string `json:"timestamp"`
	RecipientID string `json:"recipient_id"`
	Errors      []struct {
		Code  int    `json:"code"`
		Title string `json:"title"`
	} `json:"errors"`
}

// Content is a message reduced to what the UI needs.
type Content struct {
	Type     string
	Text     string
	MediaID  string
	Mime     string
	Filename string
	ReplyID  string // id of the tapped quick-reply button
}

func (m Message) Content() Content {
	c := Content{Type: m.Type}
	media := func(md *Media) {
		if md == nil {
			return
		}
		c.MediaID, c.Mime, c.Filename, c.Text = md.ID, md.MimeType, md.Filename, md.Caption
	}
	switch m.Type {
	case "text":
		if m.Text != nil {
			c.Text = m.Text.Body
		}
	case "image":
		media(m.Image)
	case "video":
		media(m.Video)
	case "audio":
		media(m.Audio)
	case "document":
		media(m.Document)
	case "sticker":
		media(m.Sticker)
	case "location":
		if m.Location != nil {
			c.Text = strings.TrimSpace(m.Location.Name + " " + m.Location.Address)
		}
	case "button":
		if m.Button != nil {
			c.Text = m.Button.Text
		}
	case "interactive":
		if m.Interactive != nil {
			switch {
			case m.Interactive.ButtonReply != nil:
				c.Text, c.ReplyID = m.Interactive.ButtonReply.Title, m.Interactive.ButtonReply.ID
			case m.Interactive.ListReply != nil:
				c.Text, c.ReplyID = m.Interactive.ListReply.Title, m.Interactive.ListReply.ID
			}
		}
	case "reaction":
		if m.Reaction != nil {
			c.Text = m.Reaction.Emoji
		}
	default:
		c.Type = "unsupported"
	}
	return c
}
