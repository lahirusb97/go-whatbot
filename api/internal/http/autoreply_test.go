package http

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"whatsapp-api/internal/ai"
	"whatsapp-api/internal/config"
	"whatsapp-api/internal/hub"
	"whatsapp-api/internal/store"
	"whatsapp-api/internal/wa"
)

// lastOpenAIBody holds the most recent request sent to the fake OpenAI server.
var lastOpenAIBody atomic.Value

func autoReplyServer(t *testing.T, mode string) (srv *httptest.Server, st *store.Store, openaiCalls, waCalls *atomic.Int32) {
	t.Helper()
	openaiCalls, waCalls = new(atomic.Int32), new(atomic.Int32)

	oai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		openaiCalls.Add(1)
		b, _ := io.ReadAll(r.Body)
		lastOpenAIBody.Store(string(b))
		io.WriteString(w, `{"choices":[{"message":{"content":"Our SaaS starts at $10."}}],"usage":{"prompt_tokens":900,"completion_tokens":20}}`)
	}))
	t.Cleanup(oai.Close)
	typingDelay = func(string) time.Duration { return 0 }
	waSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), `"typing_indicator"`) {
			io.WriteString(w, `{"success":true}`)
			return
		}
		n := waCalls.Add(1)
		fmt.Fprintf(w, `{"messages":[{"id":"wamid.OUT%d"}]}`, n)
	}))
	t.Cleanup(waSrv.Close)

	st = testStore(t)
	d := Deps{
		Cfg: config.Config{JWTSecret: "j", WAAppSecret: secret, WAPhoneNumberID: "111", AIMode: mode, OpenAIKey: "k"},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st, Hub: hub.New(),
		WA: &wa.Client{BaseURL: waSrv.URL, Version: "v25.0", PhoneNumberID: "111", Token: "tok"},
		AI: &ai.Client{BaseURL: oai.URL, APIKey: "k", Model: "m"},
	}
	srv = httptest.NewServer(NewRouter(d))
	t.Cleanup(srv.Close)
	return srv, st, openaiCalls, waCalls
}

func freshInbound(ts int64) []byte {
	return []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},
 "contacts":[{"wa_id":"94771234567","profile":{"name":"Nimal"}}],
 "messages":[{"from":"94771234567","id":"wamid.IN1","timestamp":"%d","type":"text","text":{"body":"price?"}}]}}]}]}`, ts))
}

func waitFor(cond func() bool) bool {
	for i := 0; i < 100; i++ {
		if cond() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func buttonReply(ts int64, id, title string) []byte {
	return []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},
 "contacts":[{"wa_id":"94771234567","profile":{"name":"Nimal"}}],
 "messages":[{"from":"94771234567","id":"wamid.B_%[2]s","timestamp":"%[1]d","type":"interactive",
   "interactive":{"type":"button_reply","button_reply":{"id":"%[2]s","title":"%[3]s"}}}]}}]}]}`, ts, id, title))
}

func TestAutoReplyAsksLanguageThenAnswers(t *testing.T) {
	srv, st, oaiCalls, waCalls := autoReplyServer(t, "auto")

	// First message: language buttons only, no OpenAI call.
	body := freshInbound(time.Now().Unix())
	if c := post(t, srv.URL+"/webhook", body, sign(body)); c != 200 {
		t.Fatalf("webhook: %d", c)
	}
	if !waitFor(func() bool { return waCalls.Load() == 1 }) {
		t.Fatalf("expected language buttons, wa=%d", waCalls.Load())
	}
	if oaiCalls.Load() != 0 {
		t.Fatalf("language question must not call OpenAI")
	}
	msgs, _ := st.ListMessages(1, 0, 10)
	if len(msgs) != 2 || msgs[1].Type != "interactive" {
		t.Fatalf("want inbound + language question, got %+v", msgs)
	}
	// The product is known (the customer would have tapped it, or the ad named it); the
	// unknown-product buttons are covered by TestUnknownProductIsPickedWithButtons.
	if err := st.SetProduct(1, productOptical); err != nil {
		t.Fatal(err)
	}

	// Customer taps Sinhala: language stored and the menu (trial / info buttons) shown, no OpenAI call.
	body = buttonReply(time.Now().Unix(), "lang_si", "සිංහල")
	if c := post(t, srv.URL+"/webhook", body, sign(body)); c != 200 {
		t.Fatalf("webhook: %d", c)
	}
	if !waitFor(func() bool { return waCalls.Load() == 2 }) {
		t.Fatalf("expected menu, openai=%d wa=%d", oaiCalls.Load(), waCalls.Load())
	}
	if lang, _, _ := st.Language(1); lang != "si" {
		t.Fatalf("language = %q, want si", lang)
	}
	if oaiCalls.Load() != 0 {
		t.Fatalf("menu must not call OpenAI")
	}
	msgs, _ = st.ListMessages(1, 0, 10)
	if m := msgs[len(msgs)-1]; m.Type != "interactive" || bodyText(m) != menus["si"].picked[productOptical] {
		t.Fatalf("last message should be the Sinhala optical offer, got %+v", m)
	}

	// "Software info" button: fixed description plus a trial button (2 sends), no OpenAI call.
	body = buttonReply(time.Now().Unix(), menuButtonInfo, menus["si"].infoBtn)
	post(t, srv.URL+"/webhook", body, sign(body))
	if !waitFor(func() bool { return waCalls.Load() == 4 }) {
		t.Fatalf("expected info + trial button, wa=%d", waCalls.Load())
	}
	msgs, _ = st.ListMessages(1, 0, 20)
	if got := bodyText(msgs[len(msgs)-2]); got != menus["si"].info[productOptical] {
		t.Fatalf("info text = %q", got)
	}
	if m := msgs[len(msgs)-1]; m.Type != "interactive" || bodyText(m) != menus["si"].infoFollowUp {
		t.Fatalf("last message should offer the trial, got %+v", m)
	}

	// "Free trial" button: asks for the name, still no OpenAI call.
	body = buttonReply(time.Now().Unix(), menuButtonTrial, menus["si"].trialBtn)
	post(t, srv.URL+"/webhook", body, sign(body))
	if !waitFor(func() bool { return waCalls.Load() == 5 }) {
		t.Fatalf("expected trial question, wa=%d", waCalls.Load())
	}
	if oaiCalls.Load() != 0 {
		t.Fatalf("fixed menu flow must not call OpenAI")
	}

	// Free text after that goes to the model, with the Sinhala rule and without the buttons.
	body = textInbound(time.Now().Unix(), "wamid.IN7", "Amila")
	post(t, srv.URL+"/webhook", body, sign(body))
	if !waitFor(func() bool { return waCalls.Load() == 6 }) {
		t.Fatalf("expected AI reply, openai=%d wa=%d", oaiCalls.Load(), waCalls.Load())
	}
	req, _ := lastOpenAIBody.Load().(string)
	if !strings.Contains(req, "Reply in Sinhala script") || !strings.Contains(req, "Amila") {
		t.Fatalf("OpenAI request missing Sinhala rule or message: %s", req)
	}
	if strings.Contains(req, "Please choose your language") {
		t.Fatalf("language question should not be sent to OpenAI")
	}
}

func TestRestartForgetsEarlierChat(t *testing.T) {
	srv, st, oaiCalls, waCalls := autoReplyServer(t, "auto")
	now := time.Now().Unix()
	steps := [][]byte{
		freshInbound(now),                                           // 1: language buttons
		buttonReply(now, "lang_en", "English"),                      // 2: menu
		textInbound(now, "wamid.IN5", "Old question about stock"),   // 3: AI
		buttonReply(now, menuButtonRestart, menus["en"].restartBtn), // 4: language buttons again
		buttonReply(now, "lang_si", "සිංහල"),                        // 5: menu
		textInbound(now, "wamid.IN6", "New question"),               // 6: AI
	}
	for i, body := range steps {
		post(t, srv.URL+"/webhook", body, sign(body))
		if !waitFor(func() bool { return waCalls.Load() == int32(i+1) }) {
			t.Fatalf("step %d: wa=%d openai=%d", i+1, waCalls.Load(), oaiCalls.Load())
		}
		if i == 0 { // product known from here on, so free text reaches the model
			if err := st.SetProduct(1, productOptical); err != nil {
				t.Fatal(err)
			}
		}
	}
	if lang, _, _ := st.Language(1); lang != "si" {
		t.Fatalf("language after restart = %q, want si", lang)
	}
	req, _ := lastOpenAIBody.Load().(string)
	if !strings.Contains(req, "New question") || strings.Contains(req, "Old question") || !strings.Contains(req, "Reply in Sinhala script") {
		t.Fatalf("after a restart the model must not see the old chat: %s", req)
	}
}

func TestMenuAction(t *testing.T) {
	for in, want := range map[string]string{
		"Free 7-day trial": "trial", "නොමිල දින 7 trial": "trial", "trial": "trial",
		"Book a demo": "trial", "Demo එකක් ගන්න": "trial",
		"Software info": "info", "Software විස්තර": "info", "info": "info",
		"hi": "", "": "", "can I see what is in the free trial please": "",
	} {
		if got := menuAction(in); got != want {
			t.Errorf("menuAction(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLanguageFromText(t *testing.T) {
	for in, want := range map[string]string{
		"English": "en", " english ": "en", "English please": "en", "ඉංග්‍රීසි": "en",
		"සිංහල": "si", "Sinhala": "si", "sinhala pls": "si",
		"Hi": "", "": "", "I want English documentation for my center": "",
	} {
		if got := languageFromText(in); got != want {
			t.Errorf("languageFromText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWantsLanguageMenu(t *testing.T) {
	for in, want := range map[string]bool{
		"change language": true, "chaneg language": true, "Language": true, "භාෂාව වෙනස් කරන්න": true,
		"i need start begining": true, "Change language": true, "reset": true, "restart": true, "start over": true,
		"English": false, "සිංහල": false, "hi": false, "price?": false,
		"Does the system support a Tamil language option for SMS?": false,
	} {
		if got := wantsLanguageMenu(in); got != want {
			t.Errorf("wantsLanguageMenu(%q) = %v, want %v", in, got, want)
		}
	}
}

func textInbound(ts int64, wamid, text string) []byte {
	return []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},
 "contacts":[{"wa_id":"94771234567","profile":{"name":"Nimal"}}],
 "messages":[{"from":"94771234567","id":"%s","timestamp":"%d","type":"text","text":{"body":"%s"}}]}}]}]}`, wamid, ts, text))
}

func TestChangeLanguageResendsButtons(t *testing.T) {
	srv, st, oaiCalls, waCalls := autoReplyServer(t, "auto")
	now := time.Now().Unix()
	for i, body := range [][]byte{freshInbound(now), buttonReply(now, "lang_en", "English"), textInbound(now, "wamid.IN9", "change language")} {
		post(t, srv.URL+"/webhook", body, sign(body))
		if !waitFor(func() bool { return waCalls.Load() == int32(i+1) }) {
			t.Fatalf("step %d: wa=%d", i, waCalls.Load())
		}
	}
	if oaiCalls.Load() != 0 {
		t.Fatalf("change language must not call OpenAI, openai=%d", oaiCalls.Load())
	}
	msgs, _ := st.ListMessages(1, 0, 10)
	if m := msgs[len(msgs)-1]; m.Type != "interactive" {
		t.Fatalf("last message should be the language buttons, got %+v", m)
	}
}

func TestLateRedeliveryIsNotAnswered(t *testing.T) {
	srv, _, oaiCalls, waCalls := autoReplyServer(t, "auto")
	now := time.Now().Unix()
	for i, body := range [][]byte{freshInbound(now), buttonReply(now, "lang_en", "English")} {
		post(t, srv.URL+"/webhook", body, sign(body))
		waitFor(func() bool { return waCalls.Load() == int32(i+1) })
	}
	// Meta re-delivers a "hi" the customer wrote a few minutes ago, before our last reply.
	body := textInbound(now-300, "wamid.OLD", "hi")
	post(t, srv.URL+"/webhook", body, sign(body))
	time.Sleep(300 * time.Millisecond)
	if waCalls.Load() != 2 || oaiCalls.Load() != 0 {
		t.Fatalf("late re-delivery must not be answered: wa=%d openai=%d", waCalls.Load(), oaiCalls.Load())
	}
}

func TestTypedLanguageSwitchesReplyLanguage(t *testing.T) {
	srv, st, oaiCalls, waCalls := autoReplyServer(t, "auto")
	send := func(body []byte) {
		t.Helper()
		if c := post(t, srv.URL+"/webhook", body, sign(body)); c != 200 {
			t.Fatalf("webhook: %d", c)
		}
	}
	now := time.Now().Unix()
	send(freshInbound(now))
	waitFor(func() bool { return waCalls.Load() == 1 })
	if err := st.SetProduct(1, productOptical); err != nil {
		t.Fatal(err)
	}
	send(buttonReply(now, "lang_si", "සිංහල"))
	waitFor(func() bool { return waCalls.Load() == 2 })
	if lang, _, _ := st.Language(1); lang != "si" {
		t.Fatalf("language = %q, want si", lang)
	}

	// The customer now types "English": language switches and the bot answers in English mode.
	typed := []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},
 "contacts":[{"wa_id":"94771234567","profile":{"name":"Nimal"}}],
 "messages":[{"from":"94771234567","id":"wamid.IN3","timestamp":"%d","type":"text","text":{"body":"English"}}]}}]}]}`, now))
	send(typed)
	if !waitFor(func() bool { return waCalls.Load() == 3 }) {
		t.Fatalf("expected a third send, openai=%d", oaiCalls.Load())
	}
	if lang, _, _ := st.Language(1); lang != "en" {
		t.Fatalf("language after typing English = %q, want en", lang)
	}
	send(textInbound(now, "wamid.IN4", "how much?"))
	if !waitFor(func() bool { return waCalls.Load() == 4 }) {
		t.Fatalf("expected an AI reply, openai=%d", oaiCalls.Load())
	}
	req, _ := lastOpenAIBody.Load().(string)
	if !strings.Contains(req, "Reply in English") {
		t.Fatalf("OpenAI request should carry the English rule: %s", req)
	}
}

func TestAutoReplySkippedWhenWindowClosedOrNotAuto(t *testing.T) {
	// Old inbound timestamp means the 24h window is already closed.
	srv, _, oaiCalls, waCalls := autoReplyServer(t, "auto")
	body := freshInbound(time.Now().Add(-25 * time.Hour).Unix())
	post(t, srv.URL+"/webhook", body, sign(body))
	time.Sleep(300 * time.Millisecond)
	if oaiCalls.Load() != 0 || waCalls.Load() != 0 {
		t.Fatalf("closed window must not reply: openai=%d wa=%d", oaiCalls.Load(), waCalls.Load())
	}

	srv, _, oaiCalls, waCalls = autoReplyServer(t, "suggest")
	body = freshInbound(time.Now().Unix())
	post(t, srv.URL+"/webhook", body, sign(body))
	time.Sleep(300 * time.Millisecond)
	if oaiCalls.Load() != 0 || waCalls.Load() != 0 {
		t.Fatalf("AI_MODE=suggest must not auto-send: openai=%d wa=%d", oaiCalls.Load(), waCalls.Load())
	}
}

func TestProductFromText(t *testing.T) {
	for text, want := range map[string]string{
		"Hello! Can I get more info on this channeling software?": productChanneling,
		"Can I get more info on the optical software?":            productOptical,
		"Hi, I want your hotel management system":                 productHotel,
		"price?": "",
	} {
		if got := productFromText(text); got != want {
			t.Errorf("productFromText(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestAdMessageSetsProduct(t *testing.T) {
	srv, st, _, waCalls := autoReplyServer(t, "auto")
	// The ad's pre-filled message names the product; it drives the info text and the model's rule.
	// Each step is stamped when sent: a timestamp older than our last reply looks like a late
	// redelivery and is skipped.
	for i, step := range []func(ts int64) []byte{
		func(ts int64) []byte {
			return textInbound(ts, "wamid.AD1", "Hello! Can I get more info on this channeling software?") // 1: language buttons
		},
		func(ts int64) []byte { return buttonReply(ts, "lang_en", "English") },                // 2: menu
		func(ts int64) []byte { return buttonReply(ts, menuButtonInfo, menus["en"].infoBtn) }, // 3, 4: info + trial button
		func(ts int64) []byte { return textInbound(ts, "wamid.AD2", "How much is it?") },      // 5: AI reply
	} {
		body := step(time.Now().Unix())
		post(t, srv.URL+"/webhook", body, sign(body))
		want := []int32{1, 2, 4, 5}[i]
		if !waitFor(func() bool { return waCalls.Load() == want }) {
			t.Fatalf("step %d: wa=%d, want %d", i, waCalls.Load(), want)
		}
	}
	if p, _ := st.Product(1); p != productChanneling {
		t.Fatalf("product = %q", p)
	}
	msgs, _ := st.ListMessages(1, 0, 20)
	if !strings.Contains(bodyText(msgs[len(msgs)-4]), "channeling") {
		t.Fatalf("info should describe channeling, got %q", bodyText(msgs[len(msgs)-4]))
	}
	// Channeling Center has no trial: the info is followed by the demo offer.
	if got := bodyText(msgs[len(msgs)-3]); got != menus["en"].demoFollowUp {
		t.Fatalf("channeling should offer a demo, got %q", got)
	}
	if b, _ := lastOpenAIBody.Load().(string); !strings.Contains(b, "Product: Channeling Center") {
		t.Fatalf("model should get the channeling rule: %s", b)
	}
}

func TestProductButtonTitlesFitWhatsApp(t *testing.T) {
	for lang, m := range menus {
		for _, title := range []string{m.opticalBtn, m.channelingBtn, m.hotelBtn} {
			if title == "" || len([]rune(title)) > 20 {
				t.Errorf("%s: button title %q must be 1-20 characters", lang, title)
			}
		}
	}
}

func TestUnknownProductIsPickedWithButtons(t *testing.T) {
	srv, st, oaiCalls, waCalls := autoReplyServer(t, "auto")
	for i, step := range []func(ts int64) []byte{
		func(ts int64) []byte { return textInbound(ts, "wamid.PB1", "Hello") },                // language buttons
		func(ts int64) []byte { return buttonReply(ts, "lang_en", "English") },                // product buttons
		func(ts int64) []byte { return buttonReply(ts, pickOptical, menus["en"].opticalBtn) }, // menu
		func(ts int64) []byte { return buttonReply(ts, menuButtonInfo, menus["en"].infoBtn) }, // info + trial button
	} {
		body := step(time.Now().Unix())
		post(t, srv.URL+"/webhook", body, sign(body))
		want := []int32{1, 2, 3, 5}[i]
		if !waitFor(func() bool { return waCalls.Load() == want }) {
			t.Fatalf("step %d: wa=%d, want %d", i, waCalls.Load(), want)
		}
		if i == 1 {
			msgs, _ := st.ListMessages(1, 0, 20)
			if got := bodyText(msgs[len(msgs)-1]); got != menus["en"].productQuestion {
				t.Fatalf("after the language, expected the product buttons, got %q", got)
			}
		}
	}
	if p, _ := st.Product(1); p != productOptical {
		t.Fatalf("product = %q, want optical", p)
	}
	if oaiCalls.Load() != 0 {
		t.Fatalf("picking a product with buttons must not call the model: openai=%d", oaiCalls.Load())
	}
}

func TestAIOffForOneChatStopsItsAutoReplies(t *testing.T) {
	srv, st, _, waCalls := autoReplyServer(t, "auto")
	body := textInbound(time.Now().Unix(), "wamid.AI1", "Hello")
	post(t, srv.URL+"/webhook", body, sign(body))
	if !waitFor(func() bool { return waCalls.Load() == 1 }) { // language buttons
		t.Fatalf("expected the language question, wa=%d", waCalls.Load())
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if err := st.UpsertUser("a@b.c", string(hash), "admin"); err != nil {
		t.Fatal(err)
	}
	res, _ := http.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"email":"a@b.c","password":"pw"}`))
	if len(res.Cookies()) == 0 {
		t.Fatalf("login failed: %d", res.StatusCode)
	}
	cookie := res.Cookies()[0]
	setAI := func(payload string) int {
		req, _ := http.NewRequest("POST", srv.URL+"/api/v1/conversations/1/ai", strings.NewReader(payload))
		req.AddCookie(cookie)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if c := setAI(`{}`); c != 400 {
		t.Fatalf("missing enabled: want 400, got %d", c)
	}
	if c := setAI(`{"enabled":false}`); c != 204 {
		t.Fatalf("turn AI off: want 204, got %d", c)
	}
	if conv, _ := st.GetConversation(1); conv.AIEnabled {
		t.Fatal("thread should report the AI as off")
	}

	time.Sleep(1100 * time.Millisecond) // a message stamped before our last reply looks like a late redelivery
	body = buttonReply(time.Now().Unix(), "lang_en", "English")
	post(t, srv.URL+"/webhook", body, sign(body))
	time.Sleep(400 * time.Millisecond)
	if waCalls.Load() != 1 {
		t.Fatalf("AI is off for this chat: no reply expected, wa=%d", waCalls.Load())
	}

	if c := setAI(`{"enabled":true}`); c != 204 {
		t.Fatalf("turn AI on: want 204, got %d", c)
	}
	time.Sleep(1100 * time.Millisecond)
	body = textInbound(time.Now().Unix(), "wamid.AI2", "Hello again")
	post(t, srv.URL+"/webhook", body, sign(body))
	if !waitFor(func() bool { return waCalls.Load() > 1 }) {
		t.Fatalf("AI is back on: a reply was expected, wa=%d", waCalls.Load())
	}
}
