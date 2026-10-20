// Package provision registers a customer's free trial account in the product's own app
// (Eyevixa Optical or Personal Doctor Clinic) and gets back a one-time sign-in link,
// so the customer never has to fill in a form, a user name or a password.
package provision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Products that have a trial account to register. Channeling Center has no trial (demo only).
const (
	Optical = "optical"
	Clinic  = "clinic"
)

// Target is one app's provisioning endpoint and the key it expects.
type Target struct {
	URL string // e.g. https://myclinic.eyevixa.com/api/provision
	Key string
}

type Client struct {
	Optical Target
	Clinic  Target
	HTTP    *http.Client
}

// Details is what the assistant collected in the chat.
type Details struct {
	Name         string // the owner's / doctor's name
	BusinessName string // shop or clinic name
	Address      string // town or city; required for clinics
}

// Result is the link to send back. Created is false when the number already had an account:
// the link then signs in to that account.
type Result struct {
	LoginURL string
	Created  bool
}

// ErrNotConfigured means the product's endpoint or key is not set.
var ErrNotConfigured = errors.New("provisioning not configured for this product")

// Enabled reports whether product can be registered from the chat.
func (c *Client) Enabled(product string) bool {
	t, ok := c.target(product)
	return ok && t.URL != "" && t.Key != ""
}

func (c *Client) target(product string) (Target, bool) {
	if c == nil {
		return Target{}, false
	}
	switch product {
	case Optical:
		return c.Optical, true
	case Clinic:
		return c.Clinic, true
	}
	return Target{}, false
}

// LocalMobile turns a WhatsApp id into the number the apps sign in with: Sri Lankan numbers
// in the local 07X form people type ("94771234567" -> "0771234567"), others as "+<digits>".
func LocalMobile(waID string) string {
	d := strings.TrimPrefix(strings.TrimSpace(waID), "+")
	if strings.HasPrefix(d, "94") && len(d) == 11 {
		return "0" + d[2:]
	}
	return "+" + d
}

// Register creates the account (or finds the number's existing one) and returns a sign-in link.
func (c *Client) Register(ctx context.Context, product, waID string, d Details) (Result, error) {
	if !c.Enabled(product) {
		return Result{}, ErrNotConfigured
	}
	t, _ := c.target(product)
	mobile := LocalMobile(waID)

	// The two apps were written separately and name their fields differently.
	var payload map[string]string
	if product == Clinic {
		payload = map[string]string{"name": d.Name, "mobileNumber": mobile, "clinicName": d.BusinessName, "address": d.Address}
	} else {
		payload = map[string]string{"name": d.Name, "mobile": mobile, "shop_name": d.BusinessName}
	}
	buf, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.URL, bytes.NewReader(buf))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+t.Key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "fetch") // the clinic app's CSRF guard

	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		return Result{}, fmt.Errorf("provision %s: %d %s", product, res.StatusCode, strings.TrimSpace(string(body)))
	}

	var out struct {
		LoginURL      string `json:"loginUrl"`
		LoginURLSnake string `json:"login_url"`
		Created       bool   `json:"created"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return Result{}, fmt.Errorf("provision %s: bad response: %w", product, err)
	}
	link := out.LoginURL
	if link == "" {
		link = out.LoginURLSnake
	}
	if !strings.HasPrefix(link, "https://") && !strings.HasPrefix(link, "http://") {
		return Result{}, fmt.Errorf("provision %s: response has no login link", product)
	}
	return Result{LoginURL: link, Created: out.Created}, nil
}
