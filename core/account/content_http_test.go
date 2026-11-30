package account

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

const syntheticPhrases = `{"revision":3,"phrases":[{"id":"synthetic-1","text":"合成\n常用语😀","group":"合成组","position":17}]}`

func contentHTTPCases() []authHTTPInput {
	var rows []authHTTPInput
	add := func(op, name string, change func(*authHTTPInput)) {
		row := authHTTPInput{ID: "content-" + op + "-" + name, Op: op, Token: strings.Repeat("a", 64), Status: 200, Phrases: syntheticPhrases, Platform: "android", Body: syntheticPhrases}
		if op == "download_link" {
			row.Status, row.Body = 202, `{"sent_to":"s***@example.test"}`
		}
		change(&row)
		rows = append(rows, row)
	}
	for _, op := range []string{"phrases", "put_phrases", "download_link"} {
		add(op, "valid", func(r *authHTTPInput) {})
		add(op, "invalid-token", func(r *authHTTPInput) { r.Token = "opaque-token" })
		for _, status := range []int{302, 401, 409, 429, 503} {
			add(op, httpStatusName(status), func(r *authHTTPInput) {
				r.Status = status
				r.Retry = "11"
				r.Body = `{"error":{"code":"revision_conflict"}}`
			})
		}
		add(op, "large-response", func(r *authHTTPInput) { r.Large = true; r.Body = "x" })
	}
	for _, op := range []string{"phrases", "put_phrases"} {
		for _, row := range []struct{ name, body string }{
			{"empty", `{"revision":0,"phrases":[]}`},
			{"negative-revision", `{"revision":-1,"phrases":[]}`},
			{"missing-list", `{"revision":0}`},
			{"null-list", `{"revision":0,"phrases":null}`},
			{"sequence", `[3,[["a","synthetic","",0]]]`},
			{"duplicate-field", `{"revision":3,"revision":4,"phrases":[]}`},
			{"duplicate-unknown", `{"revision":0,"phrases":[],"extra":1,"extra":2}`},
			{"duplicate-id", `{"revision":3,"phrases":[{"id":"a","text":"x","group":"","position":0},{"id":"a","text":"y","group":"","position":1}]}`},
			{"nul-text", strings.Replace(syntheticPhrases, `合成\n常用语😀`, `a\u0000b`, 1)},
			{"control-group", strings.Replace(syntheticPhrases, "合成组", `bad\u0085group`, 1)},
			{"float-position", strings.Replace(syntheticPhrases, ":17", ":17.0", 1)},
			{"unicode-utf16-limit", strings.Replace(syntheticPhrases, `合成\n常用语😀`, strings.Repeat("😀", 1000), 1)},
			{"unicode-utf16-overflow", strings.Replace(syntheticPhrases, `合成\n常用语😀`, strings.Repeat("😀", 1001), 1)},
		} {
			add(op, row.name, func(r *authHTTPInput) { r.Body = row.body })
		}
	}
	for _, row := range []struct{ name, value string }{
		{"negative-revision", `{"revision":-1,"phrases":[]}`},
		{"empty-list", `{"revision":0,"phrases":[]}`},
		{"whitespace-text", strings.Replace(syntheticPhrases, `合成\n常用语😀`, ` \t\n`, 1)},
		{"control-text-allowed", strings.Replace(syntheticPhrases, `合成\n常用语😀`, `a\u0007b`, 1)},
		{"invalid-id", strings.Replace(syntheticPhrases, "synthetic-1", "bad id", 1)},
		{"empty-text", strings.Replace(syntheticPhrases, `合成\n常用语😀`, "", 1)},
		{"nul-text", strings.Replace(syntheticPhrases, `合成\n常用语😀`, `\u0000`, 1)},
		{"negative-position", strings.Replace(syntheticPhrases, ":17", ":-1", 1)},
		{"large-position", strings.Replace(syntheticPhrases, ":17", ":1000001", 1)},
	} {
		add("put_phrases", "request-"+row.name, func(r *authHTTPInput) { r.Phrases = row.value })
	}
	add("put_phrases", "request-too-large", func(r *authHTTPInput) { r.LargePhrases = true })
	for _, platform := range []string{"windows", "macos", "linux", "harmony-pc", "ios", "harmony", "", "Android", "../ios", "unknown"} {
		add("download_link", "platform-"+platform, func(r *authHTTPInput) { r.Platform = platform })
	}
	for _, row := range []struct{ name, body string }{
		{"empty-body", ""}, {"invalid-json", "not JSON"}, {"missing", `{}`}, {"null", `{"sent_to":null}`}, {"number", `{"sent_to":7}`},
		{"empty-address", `{"sent_to":""}`}, {"control", `{"sent_to":"a\u0007b"}`},
		{"duplicate", `{"sent_to":"first","sent_to":"second"}`}, {"duplicate-unknown", `{"sent_to":"synthetic","extra":1,"extra":2}`},
		{"sequence", `["synthetic"]`}, {"maximum", `{"sent_to":"` + strings.Repeat("a", 320) + `"}`}, {"overflow", `{"sent_to":"` + strings.Repeat("a", 321) + `"}`},
	} {
		add("download_link", "response-"+row.name, func(r *authHTTPInput) { r.Body = row.body })
	}
	add("download_link", "no-verified-email", func(r *authHTTPInput) { r.Status = 409; r.Body = `{"error":{"code":"no_verified_email"}}` })
	return rows
}

func httpStatusName(status int) string {
	return map[int]string{302: "redirect", 401: "unauthorized", 409: "conflict", 429: "limited", 503: "unavailable"}[status]
}

func TestContentHTTPMatchesFrozenOriginalRust(t *testing.T) {
	oracle := os.Getenv("MSIME_ACCOUNT_HTTP_ORACLE")
	if oracle == "" {
		t.Skip("explicit frozen original account client required")
	}
	for _, row := range contentHTTPCases() {
		t.Run(row.ID, func(t *testing.T) {
			actual, err := json.Marshal(runAuthHTTP(t, row, ""))
			if err != nil {
				t.Fatal(err)
			}
			want, err := json.Marshal(runAuthHTTP(t, row, oracle))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, want)) {
				t.Fatalf("Go: %s\nRust: %s", actual, want)
			}
		})
	}
}
