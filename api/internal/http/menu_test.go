package http

import (
	"reflect"
	"testing"
)

// WhatsApp rejects an interactive message with an empty body or title, so every fixed string
// of the menu flow must be filled in for every language.
func TestMenuTextsAreComplete(t *testing.T) {
	for lang, m := range menus {
		v := reflect.ValueOf(m)
		for i := 0; i < v.NumField(); i++ {
			name := v.Type().Field(i).Name
			switch f := v.Field(i); f.Kind() {
			case reflect.String:
				if f.String() == "" {
					t.Errorf("%s: menuText.%s is empty", lang, name)
				}
			case reflect.Map:
				if f.Len() == 0 {
					t.Errorf("%s: menuText.%s is empty", lang, name)
				}
			}
		}
		for _, p := range []string{productOptical, productChanneling, productClinic} {
			if m.info[p] == "" || m.picked[p] == "" {
				t.Errorf("%s: missing info/picked text for %s", lang, p)
			}
		}
		for name, s := range map[string]string{
			"opticalBtn": m.opticalBtn, "channelingBtn": m.channelingBtn, "clinicBtn": m.clinicBtn, "allBtn": m.allBtn,
		} {
			if n := len([]rune(s)); n > 24 {
				t.Errorf("%s: %s is %d chars, WhatsApp allows 24 in a list row (20 on a button)", lang, name, n)
			}
		}
		for name, s := range map[string]string{"opticalBtn": m.opticalBtn, "channelingBtn": m.channelingBtn, "clinicBtn": m.clinicBtn} {
			if n := len([]rune(s)); n > 20 {
				t.Errorf("%s: %s is %d chars, a button title allows 20", lang, name, n)
			}
		}
	}
}
