package main

import "testing"

func TestSystemUILocale(t *testing.T) {
	for _, tc := range []struct {
		prefs []string
		want  string
	}{
		{[]string{"zh-CN", "en-US"}, "zh-CN"},
		{[]string{"en-US"}, "en-US"},
		{[]string{"fr-FR", "zh-TW"}, "zh-TW"},
		{[]string{"fr-FR"}, "fr-FR"},
		{nil, ""},
	} {
		if got := systemUILocale(tc.prefs); got != tc.want {
			t.Errorf("systemUILocale(%v) = %q, want %q", tc.prefs, got, tc.want)
		}
	}
}
