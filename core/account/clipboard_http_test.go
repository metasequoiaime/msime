package account

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestClipboardHTTPMatchesNativeRust(t *testing.T) {
	oracle := os.Getenv("MSIME_ACCOUNT_HTTP_ORACLE")
	if oracle == "" {
		t.Skip("explicit frozen original account client required")
	}
	for _, row := range clipboardHTTPCases() {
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

func clipboardHTTPCases() []authHTTPInput {
	var rows []authHTTPInput
	add := func(op, name string, change func(*authHTTPInput)) {
		id := strings.Repeat("b", 64)
		row := authHTTPInput{ID: "clipboard-" + op + "-" + name, Op: op, Token: "opaque-token", Status: 204, ClipboardID: &id}
		change(&row)
		rows = append(rows, row)
	}
	for _, op := range []string{"set_clipboard_enabled", "delete_clipboard", "pin_clipboard", "set_clipboard_retention"} {
		add(op, "false-zero", func(r *authHTTPInput) {})
		add(op, "true-seven", func(r *authHTTPInput) { r.Enabled = true; r.Pinned = true; r.Days = 7 })
		add(op, "empty-token", func(r *authHTTPInput) { r.Token = "" })
		add(op, "whitespace-token", func(r *authHTTPInput) { r.Token = "a\u2003b" })
		add(op, "invalid-header-token", func(r *authHTTPInput) { r.Token = "a\x00b" })
		add(op, "empty-success", func(r *authHTTPInput) { r.Status = 200 })
		add(op, "unparsed-success", func(r *authHTTPInput) { r.Status = 200; r.Body = "not JSON" })
		add(op, "large-success", func(r *authHTTPInput) { r.Status = 200; r.Large = true })
		add(op, "unauthorized", func(r *authHTTPInput) { r.Status = 401; r.Body = `{"error":{"code":"expired"}}` })
		add(op, "banned", func(r *authHTTPInput) { r.Status = 403; r.Body = `{"error":{"code":"account_banned"}}` })
		add(op, "conflict", func(r *authHTTPInput) { r.Status = 409; r.Body = `{"error":{"code":"revision_conflict"}}` })
		add(op, "redirect", func(r *authHTTPInput) { r.Status = 302 })
		add(op, "limited", func(r *authHTTPInput) { r.Status = 429; r.Retry = "13" })
	}
	add("delete_clipboard", "all", func(r *authHTTPInput) { r.ClipboardID = nil })
	for _, op := range []string{"delete_clipboard", "pin_clipboard"} {
		for _, entry := range []struct{ name, value string }{{"empty", ""}, {"short", strings.Repeat("b", 63)}, {"upper", strings.Repeat("B", 64)}, {"path", "../settings"}, {"unicode", strings.Repeat("合", 64)}} {
			add(op, entry.name, func(r *authHTTPInput) { r.ClipboardID = &entry.value })
		}
	}
	for _, days := range []uint32{1, 30, 2, 6, 8, 31, 4294967295} {
		add("set_clipboard_retention", strconv.FormatUint(uint64(days), 10), func(r *authHTTPInput) { r.Days = days })
	}
	rows = append(rows, clipboardTransportHTTPCases()...)
	return rows
}

func clipboardTransportHTTPCases() []authHTTPInput {
	var rows []authHTTPInput
	add := func(name string, change func(*authHTTPInput)) {
		row := authHTTPInput{ID: "clipboard-transport-" + name, Op: "clipboard_e2e", Token: "opaque-token", Status: 200, Body: "raw response", ClipboardRequest: &ClipboardHTTPRequest{Method: "GET", Path: clipboardPath}}
		change(&row)
		rows = append(rows, row)
	}
	add("get", func(r *authHTTPInput) {})
	for _, method := range []string{"PUT", "POST", "DELETE"} {
		add(method, func(r *authHTTPInput) {
			body := `{"synthetic":"raw JSON"}`
			r.ClipboardRequest.Method = method
			r.ClipboardRequest.Body = &body
			r.ClipboardRequest.Path += "/devices"
		})
	}
	add("empty-body", func(r *authHTTPInput) { body := ""; r.ClipboardRequest.Body = &body })
	for _, method := range []string{"get", "PATCH", "HEAD", "OPTIONS", ""} {
		add("invalid-method-"+method, func(r *authHTTPInput) { r.ClipboardRequest.Method = method })
	}
	for _, path := range []string{"/v1/users/me", clipboardPath + "other", clipboardPath + "/../settings", clipboardPath + "/a..b", clipboardPath + "#fragment", clipboardPath + "/\\outside"} {
		add("invalid-path-"+strconv.Itoa(len(rows)), func(r *authHTTPInput) { r.ClipboardRequest.Path = path })
	}
	for _, status := range []int{204, 302, 401, 403, 409, 429, 500} {
		add("status-"+strconv.Itoa(status), func(r *authHTTPInput) { r.Status = status; r.Body = `{"error":{"code":"clipboard_device_pending"}}` })
	}
	add("opaque-non-json", func(r *authHTTPInput) { r.Body = "合成正文\x00" })
	add("large-error", func(r *authHTTPInput) { r.Status = 500; r.ResponseBytes = 4097 })
	add("invalid-utf8-error", func(r *authHTTPInput) { r.Status = 500; r.InvalidUTF8 = true })
	add("invalid-utf8-success", func(r *authHTTPInput) { r.InvalidUTF8 = true })
	add("boundary-error", func(r *authHTTPInput) { r.Status = 500; r.ResponseBytes = 4096 })
	add("large-success", func(r *authHTTPInput) { r.ResponseBytes = 2*maxJSONBytes + 1 })
	add("large-request", func(r *authHTTPInput) { body := strings.Repeat("x", maxJSONBytes+1); r.ClipboardRequest.Body = &body })
	add("empty-token", func(r *authHTTPInput) { r.Token = "" })
	return rows
}
