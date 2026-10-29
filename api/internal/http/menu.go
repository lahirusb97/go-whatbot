package http

import (
	"context"
	"strings"

	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

// Quick-reply button ids for the main menu shown after the customer picks a language.
const (
	menuButtonTrial = "menu_trial"
	menuButtonInfo  = "menu_info"
	// Re-sends the language buttons, i.e. starts the conversation over.
	menuButtonRestart = "menu_restart"
)

// Quick-reply button ids for the "which software?" question (at most three buttons fit).
const (
	pickOptical    = "pick_optical"
	pickChanneling = "pick_channeling"
	pickHotel      = "pick_hotel"
)

var productByButton = map[string]string{
	pickOptical: productOptical, pickChanneling: productChanneling, pickHotel: productHotel,
}

// menuText holds the fixed (no OpenAI call) wording of the menu flow, per language.
type menuText struct {
	menu, infoFollowUp, trialStart string
	// productQuestion asks which software the customer wants; the three buttons answer it
	// (WhatsApp limits button titles to 20 characters).
	productQuestion                     string
	opticalBtn, channelingBtn, hotelBtn string
	// picked confirms the software the customer chose (before the menu), per product.
	picked                        map[string]string
	trialBtn, infoBtn, restartBtn string
	// Channeling Center has no trial: its customers book a demo instead.
	demoBtn, demoFollowUp, demoStart string
	// Hotel Management has no trial or demo yet: its customers talk to our team instead.
	teamBtn, teamFollowUp, teamStart string
	// info describes the software, keyed by product; "" is for a customer whose product is unknown.
	info map[string]string
}

// demoLink is the live Channeling Center demo (signs in with the demo account pre-filled).
// Channel centers get this instead of a free trial.
const demoLink = "https://chanel.eyevixa.com/#/login"

var menus = map[string]menuText{
	"en": {
		menu:            "Great! How can we help you today?",
		productQuestion: "Which software do you need? 👇\nPlease tap one below.",
		picked: map[string]string{
			productOptical:    "🎁 *Special Offer!*\n\nTry our Optical Management Software *FREE for 7 days*. No payment needed!\n\nTest it with your own shop and see if it suits your business before you decide.\n\nTap below to get started!",
			productChanneling: "🎁 *Special Offer!*\n\nGet a *FREE Demo* of our Channeling Center Software. See if it suits your center before you pay anything.\n\nTap below to get started!",
			productHotel:      "🎁 *Special Offer!*\n\nGet a *FREE Demo* of our Hotel Management Software. See if it suits your hotel before you pay anything.\n\nTap below to get started!",
		},
		opticalBtn:    "Optical software",
		channelingBtn: "Channel software",
		hotelBtn:      "Hotel software",
		trialBtn:      "Start Free Trial",
		infoBtn:       "More Details",
		restartBtn:    "Change Language",
		info: map[string]string{
			productOptical: "*Eyevixa* is cloud software for optical shops and eye clinics. It includes:\n" +
				"• Patient records\n" +
				"• Vision (eye test) management\n" +
				"• Order management: frames, stock lenses and external lenses\n" +
				"• Inventory management for all of them\n" +
				"• Order creation and tracking\n" +
				"• Revenue collection and advance payments",
			productChanneling: "Our *Channeling Center* software is for channel centers to manage Doctor Appointments:\n" +
				"one system to manage the center's doctors and their Appointments, Support multiple doctors and multiple branches.",
			productHotel: "Our *Hotel Management* software is for hotels, resorts and guest houses: one system to manage your property.",
			"": "*Eyevixa* makes cloud software for:\n" +
				"• Optical shops and eye clinics\n" +
				"• Channel centers with several doctors and branches\n" +
				"• Hotels, resorts and guest houses",
		},
		infoFollowUp: "Would you like to try it? You can activate a free 7-day trial.",
		trialStart:   "Wonderful! 🎉 Let's get your free 7-day trial started. What is your name?",
		teamBtn:      "Talk to our team",
		teamFollowUp: "Would you like our team to show you how it works for your hotel? Tap below.",
		teamStart:    "Wonderful! 🎉 Our team will contact you on this WhatsApp number to show you how it works. What is your name?",
		demoBtn:      "Book a demo",
		demoFollowUp: "Would you like to see it in action? Tap below and I'll send you our live demo.",
		demoStart: "Wonderful! 🎉 Here is our live demo of the Channeling Center system:\n" + demoLink + "\n" +
			"Just tap *Sign in*, it is already filled in. Please take a look and review the system at your convenience.\n\n" +
			"What would be a good time for our team to contact you?",
	},
	"si": {
		menu:            "හොඳයි! අද අපි ඔබට උදව් කරන්නේ කොහොමද?",
		productQuestion: "ඔබට ඕන software එක මොකක්ද? 👇\nකරුණාකර පහතින් එකක් tap කරන්න.",
		picked: map[string]string{
			productOptical:    "🎁 *විශේෂ දීමනාවක්!*\n\nදින 7ක් නොමිලේ අපගේ Optical Software එක භාවිතා කර බලන්න. මුලින් මුදල් ගෙවන්න අවශ්‍ය නැහැ!\n\nඔබේම ආයතනයේ භාවිතා කර, ඔබට ගැළපෙනවාද කියලා බලන්න.\n\nපහතින් තෝරන්න!",
			productChanneling: "🎁 *විශේෂ දීමනාවක්!*\n\nඅපගේ Channeling Center Software එකේ FREE Demo එකක් ලබාගන්න. මුදල් ගෙවීමට පෙර එය ඔබේ ආයතනයට ගැළපෙනවාද කියලා බලන්න.\n\nපහතින් තෝරන්න!",
			productHotel:      "🎁 *විශේෂ දීමනාවක්!*\n\nඅපගේ Hotel Management Software එකේ FREE Demo එකක් ලබාගන්න. මුදල් ගෙවීමට පෙර එය ඔබේ හෝටලයට ගැළපෙනවාද කියලා බලන්න.\n\nපහතින් තෝරන්න!",
		},
		opticalBtn:    "Optical software",
		channelingBtn: "Channel software",
		hotelBtn:      "Hotel software",
		trialBtn:      "නොමිලේ අරඹන්න",
		infoBtn:       "වැඩි විස්තර",
		restartBtn:    "භාෂාව වෙනස් කරන්න",
		info: map[string]string{
			productOptical: "*Eyevixa* කියන්නේ optical shops සහ eye clinics සඳහා හදපු cloud software එකක්. මේකේ තියෙන්නේ:\n" +
				"• Patient records\n" +
				"• Vision (eye test) management\n" +
				"• Order management: frames, stock lenses සහ external lenses\n" +
				"• ඒ ඔක්කොම සඳහා Inventory management\n" +
				"• Orders හදලා track කරන්න\n" +
				"• Revenue එක collect කිරීම සහ advance payments",
			productChanneling: "අපේ *Channeling Center* software එක doctors කිහිප දෙනෙක් ඉන්න channel centers සඳහා හදපු software එකක්. " +
				"Center එකේ doctors ලා සහ ඔවුන්ගේ channeling, doctors කිහිප දෙනෙක් සහ branches කිහිපයක් තිබුණත් එකම system එකකින් manage කරන්න පුළුවන්.",
			productHotel: "අපේ *Hotel Management* software එක hotels, resorts සහ guest houses සඳහා හදපු software එකක්: ඔබේ property එක manage කරන්න එකම system එකක්.",
			"": "*Eyevixa* මේවා සඳහා cloud software හදනවා:\n" +
				"• Optical shops සහ eye clinics\n" +
				"• doctors කිහිප දෙනෙක් සහ branches කිහිපයක් ඉන්න channel centers\n" +
				"• Hotels, resorts සහ guest houses",
		},
		infoFollowUp: "උත්සාහ කරලා බලන්න කැමතිද? නොමිලේ දින 7ක trial එකක් activate කරගන්න පුළුවන්.",
		trialStart:   "නියමයි! 🎉 ඔබේ නොමිල දින 7 trial එක පටන් ගමු. ඔබේ නම කියන්න පුළුවන්ද?",
		teamBtn:      "Team එකට කතා කරන්න",
		teamFollowUp: "ඔබේ hotel එකට මේක වැඩ කරන හැටි අපේ team එකෙන් පෙන්නන්න කැමතිද? පහතින් tap කරන්න.",
		teamStart:    "නියමයි! 🎉 අපේ team එක මේ WhatsApp number එකටම ඔබව අමතලා මේක වැඩ කරන හැටි පෙන්නනවා. ඔබේ නම කියන්න පුළුවන්ද?",
		demoBtn:      "Demo එකක් ගන්න",
		demoFollowUp: "System එක වැඩ කරන හැටි බලන්න කැමතිද? පහතින් tap කරන්න, මම live demo එකේ link එක එවන්නම්.",
		demoStart: "නියමයි! 🎉 මේ තියෙන්නේ Channeling Center system එකේ live demo එක:\n" + demoLink + "\n" +
			"*Sign in* එක tap කරන්න, හැම දෙයක්ම කලින්ම පුරවලා තියෙනවා. කරුණාකර ඔබට පහසු වෙලාවක demo එක බලලා system එක review කරන්න.\n\n" +
			"අපේ team එකට ඔබව අමතන්න ඔබට සුදුසු වෙලාව කියන්න පුළුවන්ද?",
	},
}

func menuFor(lang string) menuText {
	if m, ok := menus[lang]; ok {
		return m
	}
	return menus["en"]
}

// next returns the product's next-step button, the line offering it, and its first question:
// a demo for Channeling Center, a chat with our team for Hotel, the free trial for Optical.
func (m menuText) next(product string) (btn, followUp, start string) {
	switch product {
	case productChanneling:
		return m.demoBtn, m.demoFollowUp, m.demoStart
	case productHotel:
		return m.teamBtn, m.teamFollowUp, m.teamStart
	}
	return m.trialBtn, m.infoFollowUp, m.trialStart
}

// menuAction recognises the tapped menu button (or a short typed equivalent):
// "trial" (the next step: trial or demo), "info" or "".
func menuAction(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))
	if t == "" || len(strings.Fields(t)) > 4 {
		return ""
	}
	if strings.Contains(t, "trial") || strings.Contains(t, "demo") || strings.Contains(t, "team") || strings.Contains(t, "නොමිලේ අරඹන්න") {
		return "trial"
	}
	if strings.Contains(t, "info") || strings.Contains(t, "detail") || strings.Contains(t, "විස්තර") {
		return "info"
	}
	return ""
}

// sendButtons sends a quick-reply message and stores it in the conversation.
func (d Deps) sendButtons(ctx context.Context, conv store.Conversation, text string, buttons []wa.Button) {
	wamid, sendErr := d.WA.SendButtons(ctx, conv.WAID, text, buttons)
	status, errText := "sent", ""
	if sendErr != nil {
		status, errText = "failed", sendErr.Error()
		d.Log.Error("auto-reply: send buttons", "conversation", conv.ID, "err", sendErr)
	}
	if _, err := d.Store.SaveOutbound(conv.ID, wamid, "interactive", store.Body{Text: text}, status, errText); err != nil {
		d.Log.Error("auto-reply: save buttons", "conversation", conv.ID, "err", err)
		return
	}
	d.Hub.Publish(hub.Event{Type: "message.new", ConversationID: conv.ID})
}

// sendMenu offers the next step (free trial or demo) and the software information.
func (d Deps) sendMenu(ctx context.Context, conv store.Conversation, lang, product string) {
	m := menuFor(lang)
	btn, _, _ := m.next(product)
	text := m.menu
	if p := m.picked[product]; p != "" {
		text = p // the offer ends with its own call to action
	}
	d.sendButtons(ctx, conv, text, []wa.Button{
		{ID: menuButtonTrial, Title: btn},
		{ID: menuButtonInfo, Title: m.infoBtn},
		{ID: menuButtonRestart, Title: m.restartBtn},
	})
}

// sendInfo describes the product the customer asked about (or all of them), then offers the next step again.
func (d Deps) sendInfo(ctx context.Context, conv store.Conversation, lang, product string) {
	m := menuFor(lang)
	info, ok := m.info[product]
	if !ok {
		info = m.info[""]
	}
	if _, err := d.deliverText(ctx, conv, info); err != nil {
		d.Log.Error("auto-reply: send info", "conversation", conv.ID, "err", err)
		return
	}
	btn, followUp, _ := m.next(product)
	d.sendButtons(ctx, conv, followUp, []wa.Button{
		{ID: menuButtonTrial, Title: btn},
		{ID: menuButtonRestart, Title: m.restartBtn},
	})
}

// startTrial starts the trial or books the demo. For a trial we can register from the chat, it
// offers the WhatsApp name and number for confirmation (see confirmDetails); otherwise it asks for
// the name and the model collects the rest (see the product's knowledge file).
func (d Deps) startTrial(ctx context.Context, conv store.Conversation, lang, product string) {
	if d.confirmDetails(ctx, conv, lang, product) {
		return
	}
	_, _, start := menuFor(lang).next(product)
	if _, err := d.deliverText(ctx, conv, start); err != nil {
		d.Log.Error("auto-reply: start trial", "conversation", conv.ID, "err", err)
	}
}

// sendProductPicker asks which software the customer wants with three quick-reply buttons.
func (d Deps) sendProductPicker(ctx context.Context, conv store.Conversation, lang string) {
	m := menuFor(lang)
	d.sendButtons(ctx, conv, m.productQuestion, []wa.Button{
		{ID: pickOptical, Title: m.opticalBtn},
		{ID: pickChanneling, Title: m.channelingBtn},
		{ID: pickHotel, Title: m.hotelBtn},
	})
}

// pickedProduct recognises a tapped product button by its title (any language), or "".
func pickedProduct(text string) string {
	t := strings.ToLower(strings.TrimSpace(text))
	for _, m := range menus {
		switch t {
		case strings.ToLower(m.opticalBtn):
			return productOptical
		case strings.ToLower(m.channelingBtn):
			return productChanneling
		case strings.ToLower(m.hotelBtn):
			return productHotel
		}
	}
	return ""
}
