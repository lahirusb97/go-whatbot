package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"whatsapp-api/internal/provision"
)

// registerOptions lists the products a support agent can register from the chat.
func (d Deps) registerOptions(w http.ResponseWriter, _ *http.Request) {
	type option struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	}
	opts := []option{}
	for _, p := range []string{provision.Optical, provision.Clinic} {
		if d.Provision.Enabled(p) {
			opts = append(opts, option{p, productNames[p]})
		}
	}
	writeJSON(w, http.StatusOK, opts)
}

// registerManual is the support agent's version of the bot's trial registration: it creates the
// account (the customer's WhatsApp number unless another mobile is given) and returns the sign-in
// message so the agent can copy it, or sends it to the customer right away when send is true.
func (d Deps) registerManual(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Product      string `json:"product"`
		Language     string `json:"language"`
		Name         string `json:"name"`
		BusinessName string `json:"businessName"`
		Address      string `json:"address"`
		Mobile       string `json:"mobile"`
		Send         bool   `json:"send"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	in.Name, in.BusinessName, in.Address = strings.TrimSpace(in.Name), strings.TrimSpace(in.BusinessName), strings.TrimSpace(in.Address)
	switch {
	case !d.Provision.Enabled(in.Product):
		writeError(w, http.StatusBadRequest, "this product can't be registered from here")
		return
	case in.Name == "" || in.BusinessName == "":
		writeError(w, http.StatusBadRequest, "name and shop/clinic name are required")
		return
	case in.Product == provision.Clinic && in.Address == "":
		writeError(w, http.StatusBadRequest, "town or city is required for a clinic")
		return
	}
	conv, err := d.Store.GetConversation(id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "conversation not found")
		return
	} else if err != nil {
		d.serverError(w, err)
		return
	}

	// Same rule as the bot: only the verified WhatsApp number may be linked to an existing account.
	waMobile := provision.LocalMobile(conv.WAID)
	mobile := waMobile
	if m := provision.NormalizeMobile(in.Mobile); m != "" {
		mobile = m
	}
	res, err := d.Provision.Register(r.Context(), in.Product, mobile, provision.Details{
		Name: in.Name, BusinessName: in.BusinessName, Address: in.Address, NewOnly: mobile != waMobile,
	})
	if errors.Is(err, provision.ErrTaken) {
		writeError(w, http.StatusConflict, "that mobile number already has an account")
		return
	}
	if err != nil {
		d.Log.Error("manual register", "conversation", id, "product", in.Product, "err", err)
		writeError(w, http.StatusBadGateway, "the app could not register this account")
		return
	}
	if conv.Product != in.Product {
		if err := d.Store.SetProduct(conv.ID, in.Product); err != nil {
			d.Log.Error("manual register: set product", "conversation", id, "err", err)
		}
	}

	t := trialFor(in.Language)
	app := productNames[in.Product]
	var msg string
	switch {
	case res.Created && res.Password != "":
		msg = fmt.Sprintf(t.created, in.Name, app, res.LoginURL, res.Mobile, res.Password, res.LoginPage())
	case res.Created:
		msg = fmt.Sprintf(t.createdNoPassword, in.Name, app, res.LoginURL)
	default:
		msg = fmt.Sprintf(t.existing, in.Name, app, res.LoginURL)
	}

	sent, sendErr := false, ""
	if in.Send {
		if err := d.deliverSecretText(r.Context(), conv, msg, res.Password); err != nil {
			sendErr = "registered, but WhatsApp could not deliver the message: " + err.Error()
		} else {
			sent = true
		}
	}
	d.Log.Info("manual register", "conversation", id, "product", in.Product, "created", res.Created, "sent", sent,
		"by", r.Context().Value(ctxKey{}).(*claims).Email)
	writeJSON(w, http.StatusOK, map[string]any{
		"created": res.Created, "mobile": res.Mobile, "password": res.Password,
		"loginUrl": res.LoginURL, "message": msg, "sent": sent, "sendError": sendErr,
	})
}

// sendCredentials sends a sign-in message produced by registerManual. The chat keeps a masked copy
// (see deliverSecretText), so the password never sits in the dashboard history.
func (d Deps) sendCredentials(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Message  string `json:"message"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || strings.TrimSpace(in.Message) == "" {
		writeError(w, http.StatusBadRequest, "message is required")
		return
	}
	conv, err := d.Store.GetConversation(id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "conversation not found")
		return
	} else if err != nil {
		d.serverError(w, err)
		return
	}
	if err := d.deliverSecretText(r.Context(), conv, in.Message, in.Password); err != nil {
		writeError(w, http.StatusBadGateway, "WhatsApp could not deliver the message: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
