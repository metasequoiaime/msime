//go:build android

package svc

import (
	"strings"
	"testing"
)

func TestFontFamiliesAndroidResolvesNamesWithoutChangingThem(t *testing.T) {
	for _, test := range []struct {
		params string
		want   string
	}{
		{params: `[]`, want: `{"ok":true,"value":[]}`},
		{params: `["Noto Sans SC","synthetic-family"]`, want: `{"ok":true,"value":["Noto Sans SC","synthetic-family"]}`},
		{params: `["字体"]`, want: `{"ok":true,"value":["字体"]}`},
	} {
		got := string(fontFamiliesAndroidResolve(&Request{Method: "resolve_font_families", Params: []byte(test.params)}))
		if got != test.want {
			t.Errorf("%s = %s, want %s", test.params, got, test.want)
		}
	}
}

func TestFontFamiliesAndroidListIsUnsupported(t *testing.T) {
	for _, params := range []string{"null", "{}"} {
		got := string(fontFamiliesAndroidList(&Request{Method: "list_font_families", Params: []byte(params)}))
		if got != `{"error":"unsupported","ok":false}` {
			t.Errorf("%s = %s", params, got)
		}
	}
	if got := string(fontFamiliesAndroidList(&Request{Method: "list_font_families", Params: []byte(`[]`)})); !strings.Contains(got, `"error":"dispatch_invalid_params"`) {
		t.Fatalf("array params = %s", got)
	}
}

func TestFontFamiliesAndroidRejectsRustBoundaries(t *testing.T) {
	for _, params := range []string{
		`null`,
		`"Noto Sans SC"`,
		`[""]`,
		`["line\nbreak"]`,
		`["` + strings.Repeat("a", fontFamiliesAndroidNameLimit+1) + `"]`,
		`[` + strings.Repeat(`"a",`, fontFamiliesAndroidMaximum) + `"a"]`,
		`[` + strings.Repeat(" ", fontFamiliesAndroidRequestLimit) + `]`,
	} {
		got := string(fontFamiliesAndroidResolve(&Request{Method: "resolve_font_families", Params: []byte(params)}))
		if got != `{"error":"font_family","ok":false}` {
			t.Errorf("%q = %s", params[:min(len(params), 80)], got)
		}
	}
}
