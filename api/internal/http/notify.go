package http

import (
	"strings"

	"whatsapp-api/internal/hub"
)

// productTitles name the product in a notification's title; unknown products are left out.
var productTitles = map[string]string{
	productOptical: "Optical", productChanneling: "Channeling", productHotel: "Hotel",
}

// notifyPreview is the notification body: the message text, or a label for media without a caption.
func notifyPreview(typ, text string) string {
	if text = strings.TrimSpace(text); text != "" {
		return text
	}
	switch typ {
	case "image":
		return "📷 Photo"
	case "audio":
		return "🎤 Voice message"
	case "video":
		return "🎥 Video"
	case "document":
		return "📄 Document"
	case "sticker":
		return "Sticker"
	}
	return "New message"
}

// notifyInbound tells the mobile apps about a new customer message over the live event stream.
// The title is the customer's name (or number) plus the product they asked about, when we know it.
// Call it after the product has been set.
func (d Deps) notifyInbound(convID int64, typ, text string) {
	conv, err := d.Store.GetConversation(convID)
	if err != nil {
		d.Log.Error("notify: load conversation", "conversation", convID, "err", err)
		return
	}
	product, _ := d.Store.Product(convID)
	title := conv.ContactName
	if title == "" {
		title = "+" + conv.WAID
	}
	if p := productTitles[product]; p != "" {
		title += " · " + p
	}
	d.Hub.Publish(hub.Event{Type: "message.inbound", ConversationID: convID, Title: title, Body: notifyPreview(typ, text)})
}
