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
	pickAll        = "pick_all"
	pickOptical    = "pick_optical"
	pickChanneling = "pick_channeling"
	pickClinic     = "pick_clinic"
)

var productByButton = map[string]string{
	pickOptical: productOptical, pickChanneling: productChanneling, pickClinic: productClinic,
}

// menuText holds the fixed (no OpenAI call) wording of the menu flow, per language.
type menuText struct {
	menu, infoFollowUp, trialStart string
	// productQuestion asks which software the customer wants; the three buttons answer it
	// (WhatsApp limits button titles to 20 characters).
	productQuestion                      string
	opticalBtn, channelingBtn, clinicBtn string
	// The product list: allBtn shows every product's details; *Desc are the one-line row captions.
	// channelQuestion asks channel center or own clinic (two buttons) when the customer came about "channeling".
	channelQuestion             string
	allBtn, openList            string
	opticalDesc, channelingDesc string
	clinicDesc, allDesc         string
	// picked confirms the software the customer chose (before the menu), per product.
	picked                        map[string]string
	trialBtn, infoBtn, restartBtn string
	// Channeling Center has no trial: its customers book a demo instead.
	demoBtn, demoFollowUp, demoStart string
	// info describes the software, keyed by product; "" is for a customer whose product is unknown.
	info map[string]string
}

// demoLink is the live Channeling Center demo (signs in with the demo account pre-filled).
// Channel centers get this instead of a free trial.
const demoLink = "https://chanel.eyevixa.com/#/login"

var menus = map[string]menuText{
	"en": {
		menu:            "Great! How can we help you today?",
		productQuestion: "Which Eyevixa software do you need? 👇\nPlease tap one below.",
		picked: map[string]string{
			productOptical:    "You chose *Eyevixa Optical* (optical shops and eye clinics). It comes with a free 30-day trial.",
			productChanneling: "You chose *Channeling Center* software (centers with several doctors). It has no trial; you get a live demo link instead.",
			productClinic:     "You chose *Personal Doctor Clinic* software (a doctor's own clinic). It comes with a free 30-day trial.",
		},
		opticalBtn:      "Optical shop",
		channelingBtn:   "Channel center",
		clinicBtn:       "My own clinic",
		allBtn:          "All products",
		openList:        "Choose software",
		opticalDesc:     "Optical shop or eye clinic · free 30-day trial",
		channelingDesc:  "Several doctors & branches · demo",
		clinicDesc:      "A doctor's own clinic · free 30-day trial",
		allDesc:         "See every Eyevixa product and its details",
		channelQuestion: "Is this for a channel center with several doctors, or for your own personal clinic? 👇\nPlease tap one below.",
		trialBtn:        "Free 30-day trial",
		infoBtn:         "Software info",
		restartBtn:      "Change language",
		info: map[string]string{
			productOptical: "*Eyevixa* is cloud software for optical shops and eye clinics. It includes:\n" +
				"• Patient records\n" +
				"• Vision (eye test) management\n" +
				"• Order management: frames, stock lenses and external lenses\n" +
				"• Inventory management for all of them\n" +
				"• Order creation and tracking\n" +
				"• Revenue collection and advance payments",
			productChanneling: "Our *Channeling Center* software is for channel centers with several doctors: " +
				"one system to manage the center's doctors and their channeling, across multiple doctors and multiple branches.\n" +
				"• Price: *Rs. 40,000* one-time, including multi-branch support\n" +
				"• Or installments: *Rs. 10,000 a month for 4 months*",
			productClinic: "Our *Personal Doctor Clinic* software is cloud software for a doctor's own clinic. One system to manage your own personal channeling.",
			"": "*Eyevixa* makes cloud software for:\n" +
				"• Optical shops and eye clinics\n" +
				"• Channel centers with several doctors and branches\n" +
				"• Doctors' own clinics: personal channeling",
		},
		infoFollowUp: "Would you like to try it? You can activate a free 30-day trial.",
		trialStart:   "Wonderful! 🎉 Let's get your free 30-day trial started. What is your name?",
		demoBtn:      "Book a demo",
		demoFollowUp: "Would you like to see it in action? Tap below and I'll send you our live demo.",
		demoStart: "Wonderful! 🎉 Here is our live demo of the Channeling Center system:\n" + demoLink + "\n" +
			"Just tap *Sign in*, it is already filled in. Channel centers do not get a free trial, so this demo is for you to review the system.\n\n" +
			"So our team can follow up with you, what is your name?",
	},
	"si": {
		menu:            "හොඳයි! අද අපි ඔබට උදව් කරන්නේ කොහොමද?",
		productQuestion: "ඔබට ඕන Eyevixa software එක මොකක්ද? 👇\nකරුණාකර පහතින් එකක් tap කරන්න.",
		picked: map[string]string{
			productOptical:    "ඔබ තෝරගත්තේ *Eyevixa Optical* (optical shops සහ eye clinics). මේකට නොමිල දින 30 trial එකක් තියෙනවා.",
			productChanneling: "ඔබ තෝරගත්තේ *Channeling Center* software (doctors කිහිප දෙනෙක් ඉන්න centers). මේකට trial එකක් නෑ, ඒ වෙනුවට live demo link එකක් දෙනවා.",
			productClinic:     "ඔබ තෝරගත්තේ *Personal Doctor Clinic* software (doctor කෙනෙක්ගේම clinic). මේකට නොමිල දින 30 trial එකක් තියෙනවා.",
		},
		opticalBtn:      "Optical shop එක",
		channelingBtn:   "Channel center එක",
		clinicBtn:       "මගේම clinic එක",
		allBtn:          "සියලු products",
		openList:        "Software තෝරන්න",
		opticalDesc:     "Optical shop / eye clinic · නොමිල දින 30 trial",
		channelingDesc:  "Doctors සහ branches කිහිපයක් · demo",
		clinicDesc:      "Doctor කෙනෙක්ගේම clinic · නොමිල දින 30 trial",
		allDesc:         "Eyevixa products ඔක්කොමේ විස්තර බලන්න",
		channelQuestion: "මේක doctors කිහිප දෙනෙක් ඉන්න channel center එකකටද, නැත්නම් ඔබේම personal clinic එකකටද? 👇\nකරුණාකර පහතින් එකක් tap කරන්න.",
		trialBtn:        "නොමිල දින 30 trial",
		infoBtn:         "Software විස්තර",
		restartBtn:      "භාෂාව වෙනස් කරන්න",
		info: map[string]string{
			productOptical: "*Eyevixa* කියන්නේ optical shops සහ eye clinics සඳහා හදපු cloud software එකක්. මේකේ තියෙන්නේ:\n" +
				"• Patient records\n" +
				"• Vision (eye test) management\n" +
				"• Order management: frames, stock lenses සහ external lenses\n" +
				"• ඒ ඔක්කොම සඳහා Inventory management\n" +
				"• Orders හදලා track කරන්න\n" +
				"• Revenue එක collect කිරීම සහ advance payments",
			productChanneling: "අපේ *Channeling Center* software එක doctors කිහිප දෙනෙක් ඉන්න channel centers සඳහා හදපු software එකක්. " +
				"Center එකේ doctors ලා සහ ඔවුන්ගේ channeling, doctors කිහිප දෙනෙක් සහ branches කිහිපයක් තිබුණත් එකම system එකකින් manage කරන්න පුළුවන්.\n" +
				"• මිල: *රු. 40,000* (එක පාරක් ගෙව්වම ඇති), multi-branch support එකත් ඇතුළුව\n" +
				"• නැත්නම් installment: *මාසෙට රු. 10,000 බැගින් මාස 4ක්*",
			productClinic: "අපේ *Personal Doctor Clinic* software එක doctor කෙනෙක්ගේම clinic එකට හදපු cloud software එකක්. ඔබේම personal channeling එක manage කරන්න එකම system එකක්.",
			"": "*Eyevixa* මේවා සඳහා cloud software හදනවා:\n" +
				"• Optical shops සහ eye clinics\n" +
				"• doctors කිහිප දෙනෙක් සහ branches කිහිපයක් ඉන්න channel centers\n" +
				"• doctors ලගේම clinics: personal channeling",
		},
		infoFollowUp: "උත්සාහ කරලා බලන්න කැමතිද? නොමිලේ දින 30ක trial එකක් activate කරගන්න පුළුවන්.",
		trialStart:   "නියමයි! 🎉 ඔබේ නොමිල දින 30 trial එක පටන් ගමු. ඔබේ නම කියන්න පුළුවන්ද?",
		demoBtn:      "Demo එකක් ගන්න",
		demoFollowUp: "System එක වැඩ කරන හැටි බලන්න කැමතිද? පහතින් tap කරන්න, මම live demo එකේ link එක එවන්නම්.",
		demoStart: "නියමයි! 🎉 මේ තියෙන්නේ Channeling Center system එකේ live demo එක:\n" + demoLink + "\n" +
			"*Sign in* එක tap කරන්න, හැම දෙයක්ම කලින්ම පුරවලා තියෙනවා. Channel centers වලට නොමිල trial එකක් නෑ, ඒ නිසා මේ demo එක system එක බලන්න.\n\n" +
			"අපේ team එකට ඔබව අමතන්න, ඔබේ නම කියන්න පුළුවන්ද?",
	},
}

func menuFor(lang string) menuText {
	if m, ok := menus[lang]; ok {
		return m
	}
	return menus["en"]
}

// next returns the product's next-step button, the line offering it, and its first question:
// a demo for Channeling Center (it has no trial), the free trial for everything else.
func (m menuText) next(product string) (btn, followUp, start string) {
	if product == productChanneling {
		return m.demoBtn, m.demoFollowUp, m.demoStart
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
	if strings.Contains(t, "trial") || strings.Contains(t, "demo") {
		return "trial"
	}
	if strings.Contains(t, "info") || strings.Contains(t, "විස්තර") {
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
		text = p + "\n\n" + m.menu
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

// sendProductPicker asks which software the customer wants, as a tap list: the three products
// plus "All products", which shows every product's details (more than the 3 buttons WhatsApp allows).
func (d Deps) sendProductPicker(ctx context.Context, conv store.Conversation, lang string) {
	m := menuFor(lang)
	// Came about "channeling": the only real question is channel center or their own clinic.
	if msgs, err := d.Store.ListMessages(conv.ID, 0, historyMessages); err == nil && cameAboutChanneling(msgs) {
		d.sendButtons(ctx, conv, m.channelQuestion, []wa.Button{
			{ID: pickChanneling, Title: m.channelingBtn},
			{ID: pickClinic, Title: m.clinicBtn},
		})
		return
	}
	rows := []wa.Row{
		{ID: pickOptical, Title: m.opticalBtn, Description: m.opticalDesc},
		{ID: pickChanneling, Title: m.channelingBtn, Description: m.channelingDesc},
		{ID: pickClinic, Title: m.clinicBtn, Description: m.clinicDesc},
		{ID: pickAll, Title: m.allBtn, Description: m.allDesc},
	}
	wamid, sendErr := d.WA.SendList(ctx, conv.WAID, m.productQuestion, m.openList, rows)
	status, errText := "sent", ""
	if sendErr != nil {
		status, errText = "failed", sendErr.Error()
		d.Log.Error("auto-reply: send product list", "conversation", conv.ID, "err", sendErr)
	}
	if _, err := d.Store.SaveOutbound(conv.ID, wamid, "interactive", store.Body{Text: m.productQuestion}, status, errText); err != nil {
		d.Log.Error("auto-reply: save product list", "conversation", conv.ID, "err", err)
		return
	}
	d.Hub.Publish(hub.Event{Type: "message.new", ConversationID: conv.ID})
}

// wantsAllProducts recognises a tapped "All products" row by its title (any language).
func wantsAllProducts(text string) bool {
	t := strings.ToLower(strings.TrimSpace(text))
	for _, m := range menus {
		if t == strings.ToLower(m.allBtn) {
			return true
		}
	}
	return false
}

// sendAllProducts describes every product (what it is, price, trial or demo), then asks again
// which one the customer wants.
func (d Deps) sendAllProducts(ctx context.Context, conv store.Conversation, lang string) {
	m := menuFor(lang)
	var parts []string
	for _, p := range []string{productOptical, productClinic, productChanneling} {
		parts = append(parts, m.info[p])
	}
	if _, err := d.deliverText(ctx, conv, strings.Join(parts, "\n\n")); err != nil {
		d.Log.Error("auto-reply: send all products", "conversation", conv.ID, "err", err)
		return
	}
	d.sendProductPicker(ctx, conv, lang)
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
		case strings.ToLower(m.clinicBtn):
			return productClinic
		}
	}
	return ""
}

// cameAboutChanneling reports whether any message from the customer mentions channeling, as the
// ad's first message does ("…the Smart Channeling System").
func cameAboutChanneling(msgs []store.Message) bool {
	for _, m := range msgs {
		if m.Direction == "in" && productFromText(bodyText(m)) == productChanneling {
			return true
		}
	}
	return false
}
