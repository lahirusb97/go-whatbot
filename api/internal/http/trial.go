package http

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/provision"
	"whatsapp-api/internal/store"
)

// trialText is the fixed wording around registration, per language. The link message is fixed text,
// not model output, so the link is never garbled or invented.
type trialText struct {
	created, existing, needTown, needDetails, failed string
}

var trialTexts = map[string]trialText{
	"en": {
		created: "🎉 Your free 30-day trial is ready, %s!\nTap this link to open %s. It signs you straight in, no user name or password needed:\n%s\n" +
			"The link works once and is valid for 24 hours. To sign in again later, just message us here and we'll send a new link.",
		existing:    "Welcome back, %s! Here is your sign-in link for %s, no password needed:\n%s\nThe link works once and is valid for 24 hours.",
		needTown:    "Which town or city is your clinic in?",
		needDetails: "Could you tell me your name and the name of your shop or clinic?",
		failed:      "Sorry, we couldn't finish setting up your trial just now. Our team will help you shortly on this WhatsApp number.",
	},
	"si": {
		created: "🎉 ඔබේ නොමිල දින 30 trial එක ready, %s!\nමේ link එක tap කරන්න. user name, password නැතුවම %s එකට කෙලින්ම login වෙනවා:\n%s\n" +
			"මේ link එක වැඩ කරන්නේ එක පාරයි, පැය 24ක් valid. පස්සේ ආයෙත් login වෙන්න ඕන නම් මෙතනට message එකක් දාන්න, අපි අලුත් link එකක් එවනවා.",
		existing:    "ආයුබෝවන් %s! මෙන්න ඔබේ %s login link එක, password ඕන නෑ:\n%s\nමේ link එක වැඩ කරන්නේ එක පාරයි, පැය 24ක් valid.",
		needTown:    "ඔබේ clinic එක තියෙන්නේ මොන නගරයේද?",
		needDetails: "ඔබේ නමයි, ඔබේ shop එකේ හෝ clinic එකේ නමයි කියන්න පුළුවන්ද?",
		failed:      "සමාවෙන්න, දැන්ම ඔබේ trial එක set up කරන්න බැරි වුණා. අපේ team එක මේ WhatsApp number එකෙන්ම ඉක්මනින් ඔබට උදව් කරනවා.",
	},
}

var productNames = map[string]string{
	provision.Optical: "Eyevixa Optical",
	provision.Clinic:  "Personal Doctor Clinic",
}

func trialFor(lang string) trialText {
	if t, ok := trialTexts[lang]; ok {
		return t
	}
	return trialTexts["en"]
}

// registerTrial registers the customer's trial account from the details the model collected and
// sends them a one-time sign-in link. Missing details are asked for instead of guessed.
func (d Deps) registerTrial(ctx context.Context, conv store.Conversation, lang, product string, reg ai.Registration) {
	t := trialFor(lang)
	reg.Name, reg.BusinessName, reg.Address = strings.TrimSpace(reg.Name), strings.TrimSpace(reg.BusinessName), strings.TrimSpace(reg.Address)
	switch {
	case !d.Provision.Enabled(reg.Product):
		d.Log.Error("auto-reply: register for a product that can't be registered", "conversation", conv.ID, "product", reg.Product)
		d.sendTrialText(ctx, conv, t.failed)
		return
	case reg.Name == "" || reg.BusinessName == "":
		d.sendTrialText(ctx, conv, t.needDetails)
		return
	case reg.Product == provision.Clinic && reg.Address == "":
		d.sendTrialText(ctx, conv, t.needTown)
		return
	}

	res, err := d.Provision.Register(ctx, reg.Product, conv.WAID, provision.Details{
		Name: reg.Name, BusinessName: reg.BusinessName, Address: reg.Address,
	})
	if err != nil {
		d.Log.Error("auto-reply: register trial", "conversation", conv.ID, "product", reg.Product, "err", err)
		d.sendTrialText(ctx, conv, t.failed)
		return
	}
	if product != reg.Product {
		if err := d.Store.SetProduct(conv.ID, reg.Product); err != nil {
			d.Log.Error("auto-reply: set product", "conversation", conv.ID, "err", err)
		}
	}
	tmpl := t.created
	if !res.Created {
		tmpl = t.existing
	}
	msg := fmt.Sprintf(tmpl, reg.Name, productNames[reg.Product], res.LoginURL)
	if err := d.deliverSecretText(ctx, conv, msg); err != nil {
		d.Log.Error("auto-reply: send login link", "conversation", conv.ID, "err", err)
		return
	}
	d.Log.Info("auto-reply: trial registered", "conversation", conv.ID, "product", reg.Product, "created", res.Created)
}

func (d Deps) sendTrialText(ctx context.Context, conv store.Conversation, text string) {
	if _, err := d.deliverText(ctx, conv, text); err != nil {
		d.Log.Error("auto-reply: send", "conversation", conv.ID, "err", err)
	}
}

// tokenRe matches the secret part of a sign-in link.
var tokenRe = regexp.MustCompile(`token=[^\s&]+`)

// maskToken hides a sign-in link's token, e.g. for the stored copy of a message.
func maskToken(text string) string { return tokenRe.ReplaceAllString(text, "token=•••") }

// deliverSecretText sends text as is, but stores it with the sign-in token masked: the stored copy is
// shown to staff on the dashboard and fed back to the model, and neither should be able to sign in
// to the customer's account with it.
func (d Deps) deliverSecretText(ctx context.Context, conv store.Conversation, text string) error {
	wamid, sendErr := d.WA.SendText(ctx, conv.WAID, text)
	status, errText := "sent", ""
	if sendErr != nil {
		status, errText = "failed", sendErr.Error()
	}
	if _, err := d.Store.SaveOutbound(conv.ID, wamid, "text", store.Body{Text: maskToken(text)}, status, errText); err != nil {
		return err
	}
	d.Hub.Publish(hub.Event{Type: "message.new", ConversationID: conv.ID})
	return sendErr
}
