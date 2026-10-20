package http

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/provision"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

// trialText is the fixed wording around registration, per language. The link message is fixed text,
// not model output, so the link is never garbled or invented.
type trialText struct {
	// confirm offers the WhatsApp name and number (buttons yes/no); confirmed asks for the business
	// name after a yes (name, mobile, then the question); changeDetails is the reply to a no.
	confirm, yesBtn, noBtn, changeDetails string
	confirmed                             map[string]string // by product
	// created carries the sign-in details (mobile, password, login page) after the link;
	// createdNoPassword is for an app that didn't return a password.
	created, createdNoPassword, existing, needTown, needDetails, failed, taken string
}

var trialTexts = map[string]trialText{
	"en": {
		confirm: "Wonderful! 🎉 Shall I register your free 30-day trial with these details?\nName: *%s*\nMobile: *%s*",
		yesBtn:  "Yes, register",
		noBtn:   "No, change",
		confirmed: map[string]string{
			provision.Optical: "Great! I'll register it for *%s* with *%s*. What is the name of your optical shop?",
			provision.Clinic:  "Great! I'll register it for *%s* with *%s*. What is the name of your clinic?",
		},
		changeDetails: "No problem. What name should we use, and which mobile number do you want to sign in with?",
		created: "🎉 Your free 30-day trial is ready, %s!\nTap this link to open %s. It signs you straight in:\n%s\n" +
			"(The link works once and is valid for 24 hours.)\n\n" +
			"Your sign-in details for next time:\nMobile: *%s*\nPassword: *%s*\nSign in at: %s",
		createdNoPassword: "🎉 Your free 30-day trial is ready, %s!\nTap this link to open %s. It signs you straight in, no user name or password needed:\n%s\n" +
			"The link works once and is valid for 24 hours. To sign in again later, just message us here and we'll send a new link.",
		existing:    "Welcome back, %s! Here is your sign-in link for %s, no password needed:\n%s\nThe link works once and is valid for 24 hours.",
		needTown:    "Which town or city is your clinic in?",
		needDetails: "Could you tell me your name and the name of your shop or clinic?",
		failed:      "Sorry, we couldn't finish setting up your trial just now. Our team will help you shortly on this WhatsApp number.",
		taken:       "That mobile number already has an account. Please send a different number, or message us from that number's WhatsApp to get its sign-in link.",
	},
	"si": {
		confirm: "නියමයි! 🎉 මේ විස්තර එක්ක ඔබේ නොමිල දින 30 trial එක register කරන්නද?\nනම: *%s*\nMobile: *%s*",
		yesBtn:  "ඔව්, register කරන්න",
		noBtn:   "නෑ, වෙනස් කරන්න",
		confirmed: map[string]string{
			provision.Optical: "හොඳයි! *%s* නමින්, *%s* number එකෙන් register කරනවා. ඔබේ optical shop එකේ නම මොකක්ද?",
			provision.Clinic:  "හොඳයි! *%s* නමින්, *%s* number එකෙන් register කරනවා. ඔබේ clinic එකේ නම මොකක්ද?",
		},
		changeDetails: "කමක් නෑ. register කරන්න ඕන නම මොකක්ද, login වෙන්න ඕන mobile number එක මොකක්ද?",
		created: "🎉 ඔබේ නොමිල දින 30 trial එක ready, %s!\nමේ link එක tap කරන්න, %s එකට කෙලින්ම login වෙනවා:\n%s\n" +
			"(මේ link එක වැඩ කරන්නේ එක පාරයි, පැය 24ක් valid.)\n\n" +
			"ඊළඟ පාර login වෙන්න ඔබේ විස්තර:\nMobile: *%s*\nPassword: *%s*\nLogin වෙන්න: %s",
		createdNoPassword: "🎉 ඔබේ නොමිල දින 30 trial එක ready, %s!\nමේ link එක tap කරන්න. user name, password නැතුවම %s එකට කෙලින්ම login වෙනවා:\n%s\n" +
			"මේ link එක වැඩ කරන්නේ එක පාරයි, පැය 24ක් valid. පස්සේ ආයෙත් login වෙන්න ඕන නම් මෙතනට message එකක් දාන්න, අපි අලුත් link එකක් එවනවා.",
		existing:    "ආයුබෝවන් %s! මෙන්න ඔබේ %s login link එක, password ඕන නෑ:\n%s\nමේ link එක වැඩ කරන්නේ එක පාරයි, පැය 24ක් valid.",
		needTown:    "ඔබේ clinic එක තියෙන්නේ මොන නගරයේද?",
		needDetails: "ඔබේ නමයි, ඔබේ shop එකේ හෝ clinic එකේ නමයි කියන්න පුළුවන්ද?",
		failed:      "සමාවෙන්න, දැන්ම ඔබේ trial එක set up කරන්න බැරි වුණා. අපේ team එක මේ WhatsApp number එකෙන්ම ඉක්මනින් ඔබට උදව් කරනවා.",
		taken:       "ඒ mobile number එකට දැනටමත් account එකක් තියෙනවා. වෙන number එකක් එවන්න, නැත්නම් ඒ number එකේ WhatsApp එකෙන් message එකක් දාලා login link එක ගන්න.",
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
	// A mobile the customer typed (not their WhatsApp number) may only open a new account: the
	// "existing account gets a link" path is safe only for the Meta-verified WhatsApp number.
	waMobile := provision.LocalMobile(conv.WAID)
	mobile := waMobile
	if m := provision.NormalizeMobile(reg.Mobile); m != "" {
		mobile = m
	}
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

	res, err := d.Provision.Register(ctx, reg.Product, mobile, provision.Details{
		Name: reg.Name, BusinessName: reg.BusinessName, Address: reg.Address, NewOnly: mobile != waMobile,
	})
	if errors.Is(err, provision.ErrTaken) {
		d.sendTrialText(ctx, conv, t.taken)
		return
	}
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
	name := productNames[reg.Product]
	var msg string
	switch {
	case res.Created && res.Password != "":
		msg = fmt.Sprintf(t.created, reg.Name, name, res.LoginURL, res.Mobile, res.Password, res.LoginPage())
	case res.Created:
		msg = fmt.Sprintf(t.createdNoPassword, reg.Name, name, res.LoginURL)
	default:
		msg = fmt.Sprintf(t.existing, reg.Name, name, res.LoginURL)
	}
	if err := d.deliverSecretText(ctx, conv, msg, res.Password); err != nil {
		d.Log.Error("auto-reply: send login link", "conversation", conv.ID, "err", err)
		return
	}
	d.Log.Info("auto-reply: trial registered", "conversation", conv.ID, "product", reg.Product, "created", res.Created)
}

// confirmDetails offers to register with the customer's WhatsApp profile name and number (Yes / No
// buttons). It returns false, so the caller asks for the name instead, when the product can't be
// registered from the chat or the profile name isn't usable.
func (d Deps) confirmDetails(ctx context.Context, conv store.Conversation, lang, product string) bool {
	name := profileName(conv.ContactName)
	if name == "" || !d.Provision.Enabled(product) {
		return false
	}
	t := trialFor(lang)
	d.sendButtons(ctx, conv, fmt.Sprintf(t.confirm, name, provision.LocalMobile(conv.WAID)), []wa.Button{
		{ID: confirmYes, Title: t.yesBtn},
		{ID: confirmNo, Title: t.noBtn},
	})
	return true
}

// detailsConfirmed answers a "yes": the reply names the confirmed name and number, which tells the
// model (it reads this message in the history) what to pass to register_trial, and asks for the
// shop or clinic name.
func (d Deps) detailsConfirmed(ctx context.Context, conv store.Conversation, lang, product string) {
	t := trialFor(lang)
	q, ok := t.confirmed[product]
	if !ok {
		q = t.confirmed[provision.Optical]
	}
	d.sendTrialText(ctx, conv, fmt.Sprintf(q, profileName(conv.ContactName), provision.LocalMobile(conv.WAID)))
}

const (
	confirmYes = "trial_yes"
	confirmNo  = "trial_no"
)

// confirmAnswer recognises the reply to the confirm question: a tapped Yes / No button (any language),
// or a short typed yes / no right after that question. Returns "yes", "no" or "".
func confirmAnswer(text string, msgs []store.Message) string {
	t := strings.ToLower(strings.TrimSpace(text))
	for _, tt := range trialTexts {
		switch t {
		case strings.ToLower(tt.yesBtn):
			return "yes"
		case strings.ToLower(tt.noBtn):
			return "no"
		}
	}
	if !askedToConfirm(msgs) {
		return ""
	}
	t = strings.Trim(t, " .!")
	switch t {
	case "yes", "y", "ok", "okay", "sure", "yes please", "ඔව්", "ඔව්.", "හා", "හරි", "ow", "ou", "hari":
		return "yes"
	case "no", "n", "nope", "නෑ", "නැහැ", "නැ", "na", "naa", "nehe":
		return "no"
	}
	return ""
}

// askedToConfirm reports whether our latest message (before the customer's last one) is the confirm question.
func askedToConfirm(msgs []store.Message) bool {
	for i := len(msgs) - 2; i >= 0; i-- {
		if m := msgs[i]; m.Direction == "out" {
			if m.Type != "interactive" {
				return false
			}
			txt := bodyText(m)
			for _, tt := range trialTexts {
				if prefix, _, _ := strings.Cut(tt.confirm, "%s"); strings.HasPrefix(txt, prefix) {
					return true
				}
			}
			return false
		}
	}
	return false
}

// profileName cleans a WhatsApp profile name into a usable owner name: letters (any script), marks,
// spaces and . ' - only, so "Nimal 🙂" becomes "Nimal". "" when fewer than two letters are left.
func profileName(raw string) string {
	var b strings.Builder
	letters := 0
	for _, r := range raw {
		switch {
		case unicode.IsLetter(r):
			letters++
			b.WriteRune(r)
		case unicode.IsMark(r), r == '.', r == '\'', r == '-':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		}
	}
	name := strings.Trim(strings.Join(strings.Fields(b.String()), " "), ".-' ")
	if letters < 2 {
		return ""
	}
	if r := []rune(name); len(r) > 60 {
		name = strings.TrimSpace(string(r[:60]))
	}
	return name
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

// deliverSecretText sends text as is, but stores it with the sign-in token and any secrets (the
// password) masked: the stored copy is shown to staff on the dashboard and fed back to the model,
// and neither should be able to sign in to the customer's account with it.
func (d Deps) deliverSecretText(ctx context.Context, conv store.Conversation, text string, secrets ...string) error {
	stored := maskToken(text)
	for _, s := range secrets {
		if s != "" {
			stored = strings.ReplaceAll(stored, s, "•••")
		}
	}
	wamid, sendErr := d.WA.SendText(ctx, conv.WAID, text)
	status, errText := "sent", ""
	if sendErr != nil {
		status, errText = "failed", sendErr.Error()
	}
	if _, err := d.Store.SaveOutbound(conv.ID, wamid, "text", store.Body{Text: stored}, status, errText); err != nil {
		return err
	}
	d.Hub.Publish(hub.Event{Type: "message.new", ConversationID: conv.ID})
	return sendErr
}
