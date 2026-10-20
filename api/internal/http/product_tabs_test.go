package http

import (
	"fmt"
	"testing"
	"time"

	"whatsapp-api/internal/store"
)

func inboundFrom(waID, wamid, text string) []byte {
	return []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},
 "contacts":[{"wa_id":"%[1]s","profile":{"name":"C%[1]s"}}],
 "messages":[{"from":"%[1]s","id":"%[2]s","timestamp":"%[4]d","type":"text","text":{"body":"%[3]s"}}]}}]}]}`,
		waID, wamid, text, time.Now().Unix()))
}

// The first message's product sorts each chat into its inbox tab.
func TestConversationsByProduct(t *testing.T) {
	srv, st := newTestServer(t, "")
	for _, m := range []struct{ wa, text string }{
		{"94770000001", "Hi! I'd like more info about the Smart Channeling System."},
		{"94770000002", "Hello, info on the personal channeling software for my dispensary?"},
		{"94770000003", "Hi, do you have optical shop software?"},
		{"94770000004", "Hello"},
	} {
		body := inboundFrom(m.wa, "wamid."+m.wa, m.text)
		if c := post(t, srv.URL+"/webhook", body, sign(body)); c != 200 {
			t.Fatalf("webhook: %d", c)
		}
	}
	for product, want := range map[string]string{
		productChanneling: "94770000001", productClinic: "94770000002", productOptical: "94770000003", store.ProductOther: "94770000004",
	} {
		convs, err := st.ListConversations("", product)
		if err != nil {
			t.Fatal(err)
		}
		if len(convs) != 1 || convs[0].WAID != want {
			t.Fatalf("tab %q = %+v, want only %s", product, convs, want)
		}
	}
	if all, _ := st.ListConversations("", ""); len(all) != 4 {
		t.Fatalf("all tab has %d chats, want 4", len(all))
	}
	counts, err := st.UnreadByProduct()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{productChanneling, productClinic, productOptical, store.ProductOther} {
		if counts[p] != 1 {
			t.Fatalf("unread counts = %v", counts)
		}
	}
}
