package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/prefs"
)

type authHTTPInput struct {
	ID               string                `json:"id"`
	Op               string                `json:"op"`
	Origin           string                `json:"origin,omitempty"`
	Provider         string                `json:"provider,omitempty"`
	Target           string                `json:"target,omitempty"`
	Challenge        string                `json:"challenge,omitempty"`
	Credential       string                `json:"credential,omitempty"`
	CodeChallenge    string                `json:"code_challenge,omitempty"`
	App              string                `json:"app,omitempty"`
	Grant            string                `json:"grant,omitempty"`
	Verifier         string                `json:"verifier,omitempty"`
	Token            string                `json:"token,omitempty"`
	Name             string                `json:"name,omitempty"`
	All              bool                  `json:"all,omitempty"`
	Status           int                   `json:"status"`
	Body             string                `json:"body"`
	Retry            string                `json:"retry,omitempty"`
	Large            bool                  `json:"large,omitempty"`
	ImageType        string                `json:"image_type,omitempty"`
	Image            []uint16              `json:"image,omitempty"`
	Preferences      string                `json:"preferences,omitempty"`
	LargePreferences bool                  `json:"large_preferences,omitempty"`
	ClipboardID      *string               `json:"clipboard_id,omitempty"`
	Enabled          bool                  `json:"enabled,omitempty"`
	Pinned           bool                  `json:"pinned,omitempty"`
	Days             uint32                `json:"days,omitempty"`
	ClipboardRequest *ClipboardHTTPRequest `json:"clipboard_request,omitempty"`
	ResponseBytes    int                   `json:"response_bytes,omitempty"`
	InvalidUTF8      bool                  `json:"invalid_utf8,omitempty"`
	Phrases          string                `json:"phrases,omitempty"`
	LargePhrases     bool                  `json:"large_phrases,omitempty"`
	Platform         string                `json:"platform,omitempty"`
	Messages         []ChatMessage         `json:"messages,omitempty"`
	Model            string                `json:"model,omitempty"`
	LargeChat        bool                  `json:"large_chat,omitempty"`
	DeviceID         string                `json:"device_id,omitempty"`
	ContentType      string                `json:"content_type,omitempty"`
	FollowupStatus   int                   `json:"followup_status,omitempty"`
	FollowupBody     string                `json:"followup_body,omitempty"`
	FollowupType     string                `json:"followup_type,omitempty"`
	ResponseBase64   string                `json:"response_base64,omitempty"`
	CancelAfter      *uint64               `json:"cancel_after,omitempty"`
	StreamComments   bool                  `json:"stream_comments,omitempty"`
	StreamDataParts  []int                 `json:"stream_data_parts,omitempty"`
}

type authHTTPRequest struct {
	Method           string      `json:"method"`
	Host             string      `json:"host"`
	Target           string      `json:"target"`
	Headers          http.Header `json:"headers"`
	Body             string      `json:"body"`
	BodyBase64       string      `json:"body_base64,omitempty"`
	TransferEncoding []string    `json:"transfer_encoding,omitempty"`
}

type authHTTPResult struct {
	Outcome  json.RawMessage   `json:"outcome"`
	Requests []authHTTPRequest `json:"requests"`
}

type authHTTPGolden struct {
	Format              int                          `json:"format"`
	SHA256              map[string]string            `json:"sha256"`
	NativeConfirmations map[string]map[string]string `json:"native_confirmations"`
	Inputs              []authHTTPInput              `json:"inputs"`
	Results             []authHTTPResult             `json:"results"`
}

func authHTTPCases() []authHTTPInput {
	var rows []authHTTPInput
	add := func(id string, change func(*authHTTPInput)) {
		row := authHTTPInput{ID: id, Op: "login", Challenge: "synthetic-challenge", Credential: "123456", Token: strings.Repeat("a", 64), Status: 200, Body: syntheticTokensJSON()}
		change(&row)
		rows = append(rows, row)
	}
	add("login", func(r *authHTTPInput) {})
	add("login-unicode-credential", func(r *authHTTPInput) { r.Credential = "合成 Apple 凭据" })
	add("login-empty-challenge", func(r *authHTTPInput) { r.Challenge = "" })
	add("login-empty-credential", func(r *authHTTPInput) { r.Credential = "" })
	add("login-control-credential", func(r *authHTTPInput) { r.Credential = "bad\nvalue" })
	add("login-token-type", func(r *authHTTPInput) { r.Body = strings.Replace(r.Body, "Bearer", "bearer", 1) })
	add("login-token-expiry", func(r *authHTTPInput) {
		r.Body = strings.Replace(r.Body, `"expires_in":900`, `"expires_in":2592001`, 1)
	})
	add("login-empty-name-allowed", func(r *authHTTPInput) { r.Body = strings.Replace(r.Body, "合成用户", "", 1) })
	add("login-missing-user", func(r *authHTTPInput) { r.Body = `{}` })
	add("login-duplicate-field", func(r *authHTTPInput) {
		r.Body = strings.Replace(r.Body, `"token_type":"Bearer"`, `"token_type":"Bearer","token_type":"Bearer"`, 1)
	})
	add("login-duplicate-unknown", func(r *authHTTPInput) { r.Body = `{"unknown":1,"unknown":2,` + r.Body[1:] })
	add("login-redirect", func(r *authHTTPInput) { r.Status = 302; r.Body = "" })
	add("login-error", func(r *authHTTPInput) { r.Status = 403; r.Body = `{"error":{"code":"blocked_content"}}` })
	add("login-large-error", func(r *authHTTPInput) {
		r.Status = 403
		r.Body = `{"error":{"code":"blocked_content"},"padding":"` + strings.Repeat("x", 4096) + `"}`
	})
	add("login-large-success", func(r *authHTTPInput) { r.Large = true; r.Body = "x" })
	add("providers", func(r *authHTTPInput) { r.Op = "providers"; r.Body = `{"providers":{"email":true,"google":false}}` })
	add("providers-empty", func(r *authHTTPInput) { r.Op = "providers"; r.Body = `{"providers":{}}` })
	add("providers-invalid", func(r *authHTTPInput) { r.Op = "providers"; r.Body = `{"providers":{"UPPER":true}}` })
	add("providers-duplicate-map", func(r *authHTTPInput) { r.Op = "providers"; r.Body = `{"providers":{"email":false,"email":true}}` })
	add("challenge-email", func(r *authHTTPInput) {
		r.Op = "challenge"
		r.Provider = "email"
		r.Target = "person@example.test"
		r.Body = `{"challenge_id":"synthetic-challenge","expires_in":300}`
	})
	add("challenge-google-id", func(r *authHTTPInput) {
		r.Op = "challenge"
		r.Provider = "google"
		r.Body = `{"challenge_id":"synthetic-challenge","expires_in":300,"nonce":"synthetic-nonce"}`
	})
	add("challenge-apple", func(r *authHTTPInput) {
		r.Op = "challenge"
		r.Provider = "apple"
		r.Body = `{"challenge_id":"synthetic-challenge","expires_in":300}`
	})
	add("challenge-anonymous", func(r *authHTTPInput) {
		r.Op = "challenge"
		r.Provider = "anonymous"
		r.Target = "msime-abcdefghijklmnop"
		r.Body = `{"challenge_id":"synthetic-challenge","expires_in":300}`
	})
	add("challenge-invalid-target", func(r *authHTTPInput) { r.Op = "challenge"; r.Provider = "email"; r.Target = " person@example.test" })
	add("challenge-detailed", func(r *authHTTPInput) {
		r.Op = "challenge_detailed"
		r.Provider = "apple"
		r.Status = 429
		r.Retry = "+90"
		r.Body = `{"error":{"code":"server_busy"}}`
	})
	add("challenge-detailed-invalid", func(r *authHTTPInput) { r.Op = "challenge_detailed"; r.Provider = "web" })
	add("refresh", func(r *authHTTPInput) { r.Op = "refresh" })
	add("refresh-invalid-token", func(r *authHTTPInput) { r.Op = "refresh"; r.Token = "short" })
	add("profile", func(r *authHTTPInput) {
		r.Op = "profile"
		r.Body = `{"user":` + syntheticUserJSON + `,"identities":[{"provider":"email","subject":"person@example.test"}]}`
	})
	add("profile-invalid-user", func(r *authHTTPInput) {
		r.Op = "profile"
		r.Body = `{"user":{"id":"","display_name":"","created_at":""},"identities":[]}`
	})
	add("rename", func(r *authHTTPInput) { r.Op = "rename"; r.Name = "合成昵称"; r.Body = "" })
	add("rename-invalid", func(r *authHTTPInput) { r.Op = "rename"; r.Name = " leading" })
	add("logout", func(r *authHTTPInput) { r.Op = "logout"; r.Body = "" })
	add("logout-all", func(r *authHTTPInput) { r.Op = "logout"; r.All = true; r.Body = "" })
	add("logout-invalid-header", func(r *authHTTPInput) { r.Op = "logout"; r.Token = "bad\x00header" })
	add("delete", func(r *authHTTPInput) { r.Op = "delete"; r.Body = "" })
	add("delete-old-recent-login", func(r *authHTTPInput) {
		r.Op = "delete"
		r.Status = 403
		r.Body = `{"error":{"code":"recent_login_required"}}`
	})
	add("delete-detailed", func(r *authHTTPInput) {
		r.Op = "delete_detailed"
		r.Status = 403
		r.Body = `{"error":{"code":"recent_login_required"}}`
	})
	add("login-sequence-default-user-fields", func(r *authHTTPInput) {
		r.Body = `["` + strings.Repeat("a", 64) + `","` + strings.Repeat("b", 64) + `","Bearer",900,["synthetic-user","合成用户","2026-01-01T00:00:00Z"]]`
	})
	apple := func(id string, change func(*authHTTPInput)) {
		add(id, func(r *authHTTPInput) {
			r.Op = "apple_web_challenge"
			r.CodeChallenge = strings.Repeat("c", 42) + "A"
			r.App = "app.msime.android"
			r.Body = `{"authorization_url":"https://appleid.apple.com/auth/authorize?state=synthetic-state","expires_in":300}`
			change(r)
		})
	}
	apple("apple-web-challenge", func(r *authHTTPInput) {})
	apple("apple-web-challenge-noncanonical", func(r *authHTTPInput) { r.CodeChallenge = strings.Repeat("c", 42) + "h" })
	apple("apple-web-app-invalid", func(r *authHTTPInput) { r.App = "App.Msime" })
	apple("apple-web-app-long", func(r *authHTTPInput) { r.App = strings.Repeat("a", 129) })
	for _, row := range []struct{ id, url string }{
		{"foreign", "https://other.example/auth/authorize?state=s"},
		{"http", "http://appleid.apple.com/auth/authorize?state=s"},
		{"userinfo", "https://user@appleid.apple.com/auth/authorize?state=s"},
		{"fragment", "https://appleid.apple.com/auth/authorize?state=s#"},
		{"path", "https://appleid.apple.com/other?state=s"},
		{"port", "https://appleid.apple.com:443/auth/authorize?state=s"},
		{"duplicate", "https://appleid.apple.com/auth/authorize?state=s&state=s"},
		{"encoded-duplicate", "https://appleid.apple.com/auth/authorize?state=s&%73tate=s"},
		{"empty", "https://appleid.apple.com/auth/authorize?state="},
		{"missing", "https://appleid.apple.com/auth/authorize"},
		{"nul", "https://appleid.apple.com/auth/authorize?state=%00"},
		{"space", "https://appleid.apple.com/auth/authorize?state=+"},
		{"lossy", "https://appleid.apple.com/auth/authorize?state=%FF"},
		{"invalid-percent", "https://appleid.apple.com/auth/authorize?state=%Q1"},
		{"dot-segment", "https://appleid.apple.com/a/../auth/authorize?state=s"},
	} {
		apple("apple-web-url-"+row.id, func(r *authHTTPInput) {
			body, err := json.Marshal(map[string]any{"authorization_url": row.url, "expires_in": 300})
			if err != nil {
				panic(err)
			}
			r.Body = string(body)
		})
	}
	apple("apple-web-zero-expiry", func(r *authHTTPInput) { r.Body = strings.Replace(r.Body, ":300", ":0", 1) })
	apple("apple-web-missing-expiry", func(r *authHTTPInput) { r.Body = strings.Replace(r.Body, `,"expires_in":300`, "", 1) })
	apple("apple-web-duplicate-expiry", func(r *authHTTPInput) {
		r.Body = strings.Replace(r.Body, `"expires_in":300`, `"expires_in":1,"expires_in":300`, 1)
	})
	apple("apple-web-sequence", func(r *authHTTPInput) { r.Body = `["https://appleid.apple.com/auth/authorize?state=s",300]` })
	apple("apple-web-rate-limit", func(r *authHTTPInput) { r.Status = 429; r.Retry = "12"; r.Body = `{"error":{"code":"rate_limited"}}` })
	login := func(id string, change func(*authHTTPInput)) {
		add(id, func(r *authHTTPInput) {
			r.Op = "apple_web_login"
			r.Grant = strings.Repeat("g", 42) + "A"
			r.Verifier = strings.Repeat("v", 43)
			change(r)
		})
	}
	login("apple-web-login", func(r *authHTTPInput) {})
	login("apple-web-grant-noncanonical", func(r *authHTTPInput) { r.Grant = strings.Repeat("g", 42) + "h" })
	login("apple-web-verifier-short", func(r *authHTTPInput) { r.Verifier = "short" })
	login("apple-web-verifier-limit", func(r *authHTTPInput) { r.Verifier = strings.Repeat("v", 124) + "._-~" })
	login("apple-web-verifier-long", func(r *authHTTPInput) { r.Verifier = strings.Repeat("v", 129) })
	login("apple-web-verifier-newline", func(r *authHTTPInput) { r.Verifier = strings.Repeat("v", 42) + "\n" })
	linkChallenge := func(id string, change func(*authHTTPInput)) {
		add(id, func(r *authHTTPInput) {
			r.Op, r.Provider, r.Target = "link_challenge", "email", "person@example.test"
			r.Body = `{"challenge_id":"synthetic-challenge","expires_in":300}`
			change(r)
		})
	}
	linkChallenge("link-challenge-email", func(r *authHTTPInput) {})
	linkChallenge("link-challenge-google", func(r *authHTTPInput) {
		r.Provider, r.Target = "google", ""
		r.Body = `{"challenge_id":"synthetic-challenge","expires_in":300,"nonce":"synthetic-nonce"}`
	})
	linkChallenge("link-challenge-recent", func(r *authHTTPInput) { r.Status = 403; r.Body = `{"error":{"code":"recent_login_required"}}` })
	linkChallenge("link-challenge-limit", func(r *authHTTPInput) {
		r.Status, r.Retry, r.Body = 429, "60", `{"error":{"code":"rate_limit_exceeded"}}`
	})
	linkChallenge("link-challenge-invalid-target", func(r *authHTTPInput) { r.Target = "" })
	linkChallenge("link-challenge-invalid-header", func(r *authHTTPInput) { r.Token = "contains space" })
	linkLogin := func(id string, change func(*authHTTPInput)) {
		add(id, func(r *authHTTPInput) { r.Op = "link_login"; change(r) })
	}
	linkLogin("link-login", func(r *authHTTPInput) {})
	linkLogin("link-login-invalid", func(r *authHTTPInput) { r.Credential = "" })
	linkLogin("link-login-unauthorized", func(r *authHTTPInput) { r.Status, r.Body = 401, `{"error":{"code":"invalid_credentials"}}` })
	linkLogin("link-login-conflict", func(r *authHTTPInput) { r.Status, r.Body = 409, `{"error":{"code":"identity_already_linked"}}` })
	linkLogin("link-login-limit", func(r *authHTTPInput) {
		r.Status, r.Retry, r.Body = 429, "60", `{"error":{"code":"rate_limit_exceeded"}}`
	})
	linkLogin("link-login-opaque-header", func(r *authHTTPInput) { r.Token = "opaque-synthetic-token" })
	apple("apple-link-challenge", func(r *authHTTPInput) { r.Op = "apple_web_link_challenge" })
	apple("apple-link-invalid-app", func(r *authHTTPInput) { r.Op, r.App = "apple_web_link_challenge", "App.Msime" })
	apple("apple-link-invalid-url", func(r *authHTTPInput) {
		r.Op = "apple_web_link_challenge"
		r.Body = strings.Replace(r.Body, "appleid.apple.com", "other.example", 1)
	})
	apple("apple-link-missing-expiry", func(r *authHTTPInput) {
		r.Op = "apple_web_link_challenge"
		r.Body = strings.Replace(r.Body, `,"expires_in":300`, "", 1)
	})
	login("apple-link-login", func(r *authHTTPInput) { r.Op = "apple_web_link_login" })
	login("apple-link-invalid-grant", func(r *authHTTPInput) { r.Op, r.Grant = "apple_web_link_login", strings.Repeat("g", 42)+"h" })
	login("apple-link-invalid-verifier", func(r *authHTTPInput) { r.Op, r.Verifier = "apple_web_link_login", "short" })
	login("apple-link-unauthorized", func(r *authHTTPInput) {
		r.Op, r.Status, r.Body = "apple_web_link_login", 401, `{"error":{"code":"invalid_credentials"}}`
	})
	login("apple-link-invalid-grant-response", func(r *authHTTPInput) {
		r.Op, r.Status, r.Body = "apple_web_link_login", 400, `{"error":{"code":"invalid_grant"}}`
	})
	login("apple-link-limit", func(r *authHTTPInput) {
		r.Op, r.Status, r.Retry, r.Body = "apple_web_link_login", 429, "60", `{"error":{"code":"rate_limit_exceeded"}}`
	})
	for _, kind := range []string{"image/png", "image/jpeg", "image/webp", "image/gif", ""} {
		add("avatar-upload-"+strings.ReplaceAll(kind, "/", "-"), func(r *authHTTPInput) {
			r.Op = "upload_avatar"
			r.ImageType = kind
			r.Image = []uint16{137, 80, 78, 71, 13, 10, 26, 10, 115, 121, 110, 116, 104, 101, 116, 105, 99}
			r.Body = "arbitrary successful response"
		})
	}
	add("avatar-empty", func(r *authHTTPInput) { r.Op = "upload_avatar"; r.ImageType = "image/png" })
	add("avatar-invalid-token", func(r *authHTTPInput) {
		r.Op = "upload_avatar"
		r.ImageType = "image/png"
		r.Image = []uint16{1}
		r.Token = "bad"
	})
	add("avatar-upload-unauthorized", func(r *authHTTPInput) {
		r.Op = "upload_avatar"
		r.ImageType = "image/png"
		r.Image = []uint16{1}
		r.Status = 401
		r.Body = `{"error":{"code":"expired"}}`
	})
	add("avatar-upload-redirect", func(r *authHTTPInput) {
		r.Op = "upload_avatar"
		r.ImageType = "image/png"
		r.Image = []uint16{1}
		r.Status = 302
		r.Body = ""
	})
	add("avatar-upload-large-success", func(r *authHTTPInput) {
		r.Op = "upload_avatar"
		r.ImageType = "image/png"
		r.Image = []uint16{1}
		r.Large = true
	})
	add("avatar-delete", func(r *authHTTPInput) { r.Op = "delete_avatar"; r.Status = 204; r.Body = "" })
	add("avatar-delete-opaque-token", func(r *authHTTPInput) { r.Op = "delete_avatar"; r.Token = "opaque-token"; r.Status = 204; r.Body = "" })
	add("avatar-delete-forbidden", func(r *authHTTPInput) {
		r.Op = "delete_avatar"
		r.Status = 403
		r.Body = `{"error":{"code":"account_banned"}}`
	})
	add("login-empty-optional-user-strings", func(r *authHTTPInput) {
		r.Body = strings.Replace(r.Body, `"created_at":`, `"email":"","avatar_url":"","created_at":`, 1)
	})
	add("profile-empty-optional-user-strings", func(r *authHTTPInput) {
		r.Op = "profile"
		r.Body = strings.Replace(syntheticProfileJSON(), `"created_at":`, `"email":"","avatar_url":"","created_at":`, 1)
	})
	for _, op := range []string{"preference_schema", "preference_schema_detailed"} {
		for _, entry := range []struct{ name, body string }{
			{"valid", syntheticPreferenceSchema},
			{"camel", strings.NewReplacer("maximum_bytes", "maximumBytes", "update_mode", "updateMode", "revision_required", "revisionRequired").Replace(syntheticPreferenceSchema)},
			{"duplicate-alias", strings.Replace(syntheticPreferenceSchema, `"maximum_bytes":1048576`, `"maximum_bytes":1048576,"maximumBytes":1048576`, 1)},
			{"invalid-mode", strings.Replace(syntheticPreferenceSchema, "replace", "merge", 1)},
			{"invalid-type", strings.Replace(syntheticPreferenceSchema, "boolean", "object", 1)},
			{"missing-fields", `{}`},
		} {
			add(op+"-"+entry.name, func(r *authHTTPInput) { r.Op = op; r.Body = entry.body })
		}
		add(op+"-invalid-token", func(r *authHTTPInput) { r.Op = op; r.Token = "bad"; r.Body = syntheticPreferenceSchema })
		add(op+"-banned", func(r *authHTTPInput) {
			r.Op = op
			r.Status = 403
			r.Retry = "12"
			r.Body = `{"error":{"code":"account_banned"}}`
		})
	}
	for _, op := range []string{"preferences", "preferences_detailed"} {
		for _, entry := range []struct{ name, body string }{
			{"valid", syntheticPreferences},
			{"empty", `{"revision":0,"settings":{}}`},
			{"duplicate-value", `{"revision":3,"settings":{"x":false,"x":true}}`},
			{"invalid-first-duplicate-value", `{"revision":3,"settings":{"x":{},"x":true}}`},
			{"invalid-last-duplicate-value", `{"revision":3,"settings":{"x":true,"x":{}}}`},
			{"null-value", `{"revision":3,"settings":{"x":null}}`},
			{"negative-revision", `{"revision":-1,"settings":{}}`},
			{"large-integer", `{"revision":3,"settings":{"x":18446744073709551615}}`},
			{"duplicate-revision", `{"revision":3,"revision":4,"settings":{}}`},
		} {
			add(op+"-"+entry.name, func(r *authHTTPInput) { r.Op = op; r.Body = entry.body })
		}
	}
	for _, op := range []string{"put_preferences", "put_preferences_detailed"} {
		add(op+"-valid", func(r *authHTTPInput) { r.Op = op; r.Preferences = syntheticPreferences; r.Body = syntheticPreferences })
		add(op+"-invalid-token", func(r *authHTTPInput) { r.Op = op; r.Preferences = syntheticPreferences; r.Token = "bad" })
		add(op+"-negative-revision", func(r *authHTTPInput) { r.Op = op; r.Preferences = `{"revision":-1,"settings":{}}` })
		add(op+"-large-body", func(r *authHTTPInput) { r.Op = op; r.Preferences = syntheticPreferences; r.LargePreferences = true })
		add(op+"-conflict", func(r *authHTTPInput) {
			r.Op = op
			r.Preferences = syntheticPreferences
			r.Status = 409
			r.Retry = "7"
			r.Body = `{"error":{"code":"revision_conflict"}}`
		})
		add(op+"-invalid-response", func(r *authHTTPInput) {
			r.Op = op
			r.Preferences = syntheticPreferences
			r.Body = `{"revision":3,"settings":{"x":[]}}`
		})
	}
	rows = append(rows, clipboardHTTPCases()...)
	rows = append(rows, contentHTTPCases()...)
	return append(rows, chatHTTPCases()...)
}

func authGoOutcome(ctx context.Context, client *BackendClient, row authHTTPInput) any {
	var value any
	var err error
	switch row.Op {
	case "list_devices":
		value, err = client.Devices(ctx, row.Token)
	case "revoke_device":
		err = client.RevokeDevice(ctx, row.DeviceID, row.Token)
	case "chat_models":
		value, err = client.ChatModels(ctx, row.Token)
	case "chat_models_detailed":
		value, err = client.ChatModelsDetailed(ctx, row.Token)
	case "chat", "chat_detailed":
		messages := row.Messages
		if row.LargeChat {
			messages = make([]ChatMessage, 16)
			for i := range messages {
				messages[i] = ChatMessage{Role: "user", Content: "x" + strings.Repeat("\t", maxChatReplyBytes-1)}
			}
		}
		if row.Op == "chat" {
			value, err = client.Chat(ctx, messages, row.Model, row.Token)
		} else {
			value, err = client.ChatDetailed(ctx, messages, row.Model, row.Token)
		}
	case "phrases":
		value, err = client.Phrases(ctx, row.Token)
	case "put_phrases":
		var input Phrases
		if parseError := serde.Parse([]byte(row.Phrases), &input); parseError != nil {
			panic(parseError)
		}
		if row.LargePhrases {
			input.Phrases = make([]Phrase, 200)
			for i := range input.Phrases {
				input.Phrases[i] = Phrase{ID: strconv.Itoa(i), Text: strings.Repeat("长", 2000)}
			}
		}
		value, err = client.PutPhrases(ctx, input, row.Token)
	case "download_link":
		value, err = client.DownloadLink(ctx, row.Platform, row.Token)
	case "clipboard_e2e":
		value, err = client.ClipboardE2E(ctx, *row.ClipboardRequest, row.Token)
	case "set_clipboard_enabled":
		err = client.SetClipboardEnabled(ctx, row.Enabled, row.Token)
	case "delete_clipboard":
		err = client.DeleteClipboard(ctx, row.ClipboardID, row.Token)
	case "pin_clipboard":
		id := ""
		if row.ClipboardID != nil {
			id = *row.ClipboardID
		}
		err = client.PinClipboard(ctx, id, row.Pinned, row.Token)
	case "set_clipboard_retention":
		err = client.SetClipboardRetention(ctx, row.Days, row.Token)
	case "preference_schema":
		value, err = client.PreferenceSchema(ctx, row.Token)
	case "preference_schema_detailed":
		value, err = client.PreferenceSchemaDetailed(ctx, row.Token)
	case "preferences":
		value, err = client.Preferences(ctx, row.Token)
	case "preferences_detailed":
		value, err = client.PreferencesDetailed(ctx, row.Token)
	case "put_preferences", "put_preferences_detailed":
		var input Preferences
		if parseError := serde.Parse([]byte(row.Preferences), &input); parseError != nil {
			panic(parseError)
		}
		if row.LargePreferences {
			input.Settings["padding"] = prefs.AccountString(strings.Repeat("x", maxJSONBytes))
		}
		if row.Op == "put_preferences" {
			value, err = client.PutPreferences(ctx, input, row.Token)
		} else {
			value, err = client.PutPreferencesDetailed(ctx, input, row.Token)
		}
	case "upload_avatar":
		image := make([]byte, len(row.Image))
		for i, v := range row.Image {
			image[i] = byte(v)
		}
		err = client.UploadAvatar(ctx, AvatarImage{ContentType: row.ImageType, Bytes: image}, row.Token)
	case "delete_avatar":
		err = client.DeleteAvatar(ctx, row.Token)
	case "providers":
		value, err = client.Providers(ctx)
	case "challenge":
		value, err = client.Challenge(ctx, row.Provider, row.Target)
	case "challenge_detailed":
		value, err = client.ChallengeDetailed(ctx, row.Provider, row.Target)
	case "login":
		value, err = client.Login(ctx, row.Challenge, row.Credential)
	case "refresh":
		value, err = client.Refresh(ctx, row.Token)
	case "apple_web_challenge":
		value, err = client.AppleWebChallenge(ctx, row.CodeChallenge, row.App)
	case "apple_web_login":
		value, err = client.AppleWebLogin(ctx, row.Grant, row.Verifier)
	case "link_challenge":
		value, err = client.LinkChallenge(ctx, row.Provider, row.Target, row.Token)
	case "link_login":
		value, err = client.LinkLogin(ctx, row.Challenge, row.Credential, row.Token)
	case "apple_web_link_challenge":
		value, err = client.AppleWebLinkChallenge(ctx, row.CodeChallenge, row.App, row.Token)
	case "apple_web_link_login":
		value, err = client.AppleWebLinkLogin(ctx, row.Grant, row.Verifier, row.Token)
	case "profile":
		value, err = client.Profile(ctx, row.Token)
	case "rename":
		err = client.Rename(ctx, row.Name, row.Token)
	case "logout":
		err = client.Logout(ctx, row.Token, row.All)
	case "delete":
		err = client.DeleteAccount(ctx, row.Token)
	case "delete_detailed":
		err = client.DeleteAccountDetailed(ctx, row.Token)
	default:
		panic("unknown account operation")
	}
	if failure, ok := err.(Failure); ok {
		return map[string]any{"error": failure.Code(), "kind": failure.Err.Code(), "status": failure.Status, "server": failure.ServerCode, "retry": failure.RetryAfterSeconds, "network": failure.NetworkFailure}
	}
	if err != nil {
		return map[string]any{"error": err.(Error).Code()}
	}
	return map[string]any{"value": value}
}

func runAuthHTTP(t *testing.T, row authHTTPInput, oracle string) authHTTPResult {
	t.Helper()
	result := authHTTPResult{Requests: []authHTTPRequest{}}
	var mu sync.Mutex
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBytes+1))
		if err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		host := strings.ReplaceAll(r.Host, strings.TrimPrefix(server.URL, "http://"), "$LOOPBACK_AUTHORITY")
		request := authHTTPRequest{Method: r.Method, Host: host, Target: r.RequestURI, Headers: r.Header.Clone(), Body: string(body), TransferEncoding: r.TransferEncoding}
		if !utf8.Valid(body) {
			request.BodyBase64 = base64.StdEncoding.EncodeToString(body)
		}
		result.Requests = append(result.Requests, request)
		requestNumber := len(result.Requests)
		mu.Unlock()
		if row.Retry != "" {
			w.Header().Set("Retry-After", row.Retry)
		}
		status, bodyText, contentType := row.Status, row.Body, row.ContentType
		if requestNumber > 1 && row.FollowupStatus != 0 {
			status, bodyText, contentType = row.FollowupStatus, row.FollowupBody, row.FollowupType
		}
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		if status == 302 {
			w.Header().Set("Location", "/v1/redirected")
		}
		w.WriteHeader(status)
		if row.Large {
			bodyText = strings.Repeat("x", maxJSONBytes+1)
		}
		if row.ResponseBytes != 0 {
			bodyText = strings.Repeat("x", row.ResponseBytes)
		}
		if row.StreamComments {
			bodyText = strings.Repeat(":\n", (row.ResponseBytes+1)/2)[:row.ResponseBytes]
		}
		if len(row.StreamDataParts) > 0 {
			var stream strings.Builder
			for _, size := range row.StreamDataParts {
				stream.WriteString("data: ")
				stream.WriteString(strings.Repeat("x", size))
				stream.WriteByte('\n')
			}
			stream.WriteByte('\n')
			bodyText = stream.String()
		}
		if row.ResponseBase64 != "" {
			data, err := base64.StdEncoding.DecodeString(row.ResponseBase64)
			if err != nil {
				t.Error(err)
				return
			}
			bodyText = string(data)
		}
		if row.InvalidUTF8 {
			bodyText = "\xff\xfe"
		}
		_, _ = io.WriteString(w, bodyText)
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if oracle == "" {
		network := netx.NewService(netx.Options{})
		defer network.Close()
		client, err := newClient(network, server.URL, true, DefaultUserAgent)
		if err != nil {
			t.Fatal(err)
		}
		outcome, err := sjson.Marshal(authGoOutcome(ctx, client, row))
		if err != nil {
			t.Fatal(err)
		}
		result.Outcome = outcome
	} else {
		row.Origin = server.URL
		input, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(ctx, oracle)
		command.Env = []string{"PATH=" + os.Getenv("PATH")}
		command.Stdin = bytes.NewReader(input)
		var stderr bytes.Buffer
		command.Stderr = &stderr
		result.Outcome, err = command.Output()
		if err != nil {
			t.Fatalf("original account HTTP: %v: %s", err, stderr.Bytes())
		}
	}
	mu.Lock()
	defer mu.Unlock()
	return result
}

var authHTTPSources = []string{"crates/client-services/src/account.rs", "crates/client-services/src/account/client.rs", "crates/client-services/src/account/validate.rs", "crates/client-services/src/account/apple_web.rs", "crates/client-services/src/account/avatar.rs", "crates/client-services/src/account/phrases.rs", "crates/client-services/src/account/download_link.rs", "tools/netx-golden/account_client.rs"}

func TestAccountHTTPMatchesRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/auth-http.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden authHTTPGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if golden.Format != 1 || !reflect.DeepEqual(golden.Inputs, authHTTPCases()) || len(golden.Results) != len(golden.Inputs) {
		t.Fatal("original account HTTP corpus changed or incomplete")
	}
	for _, source := range authHTTPSources {
		if got := accountFileHash(t, "../../"+source); golden.SHA256[source] != got {
			t.Fatalf("original account source changed: %s", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "services_rlib"} {
			if digest, err := hex.DecodeString(golden.NativeConfirmations[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatalf("missing original native HTTP provenance: %s %s", platform, artifact)
			}
		}
	}
	for i, row := range golden.Inputs {
		t.Run(row.ID, func(t *testing.T) {
			got := runAuthHTTP(t, row, "")
			actual, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			want, err := json.Marshal(golden.Results[i])
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, want)) {
				t.Fatalf("Go: %s\nRust: %s", actual, want)
			}
		})
	}
}

func accountFileHash(t *testing.T, path string) string {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func TestRecordLegacyAccountHTTP(t *testing.T) {
	oracle, output, library := os.Getenv("MSIME_ACCOUNT_HTTP_ORACLE"), os.Getenv("MSIME_ACCOUNT_HTTP_OUTPUT"), os.Getenv("MSIME_ACCOUNT_HTTP_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit frozen original account client, library and output required")
	}
	golden := authHTTPGolden{Format: 1, SHA256: make(map[string]string), Inputs: authHTTPCases()}
	for _, row := range golden.Inputs {
		t.Run(row.ID, func(t *testing.T) { golden.Results = append(golden.Results, runAuthHTTP(t, row, oracle)) })
	}
	for _, source := range authHTTPSources {
		golden.SHA256[source] = accountFileHash(t, "../../"+source)
	}
	golden.NativeConfirmations = map[string]map[string]string{runtime.GOOS: {"oracle": accountFileHash(t, oracle), "services_rlib": accountFileHash(t, library)}}
	data, err := json.MarshalIndent(golden, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(golden.Results) != len(golden.Inputs) || t.Failed() {
		t.Fatal("incomplete account HTTP recording")
	}
	if err := os.WriteFile(output, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded %d original account HTTP cases", len(golden.Inputs))
}
