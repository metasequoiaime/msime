package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"uuid"

	"msime/core/plugins"
)

const pluginTestID = "d0000000-0000-4000-8000-000000000001"
const pluginTestItem = `{"id":"` + pluginTestID + `","kind":"effect","plugin_id":"synthetic-effect","name":"Synthetic","description":"","author":"Example","version":"1","license":"MIT","size":128,"sha256":"` + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + `","downloads":0,"rating_count":0,"rating_average":0,"owned":false,"my_rating":0,"created_at":"2026-11-22T00:00:00Z"}`

func TestCommunityPluginsKeepUnknownKindsInPagination(t *testing.T) {
	var body atomic.Value
	body.Store(`{"plugins":[{"kind":"future","unrecognized":true},` + pluginTestItem + `],"has_more":true}`)
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		expected := communityPluginPath + "?offset=7&q=C%2B%2B%20%E8%AF%8D&" + plugins.CommunityKindsDeclaration()
		if r.Header.Get("Authorization") != "" {
			expected = communityPluginPath + "?offset=7&q=C%2B%2B%20%E8%AF%8D&kind=effect&scope=mine&fields=moderation&" + plugins.CommunityKindsDeclaration()
		}
		if r.Method != http.MethodGet || r.URL.RequestURI() != expected {
			t.Errorf("community plugin query: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, body.Load().(string))
	})
	ctx := context.Background()
	page, err := session.CommunityPlugins(ctx, 7, "C++ 词", nil, false)
	if err != nil || !page.HasMore || page.Skipped != 1 || len(page.Plugins) != 1 || page.Plugins[0].ID != pluginTestID {
		t.Fatalf("mixed plugin page: %+v, %v", page, err)
	}
	seedSession(t, store, false, true)
	kind := plugins.Effect
	for _, tc := range []struct {
		name, response string
		want           error
		skipped        int
	}{
		{"all-unknown", `{"plugins":[{"kind":"future"}],"has_more":true}`, nil, 1},
		{"duplicate", `{"plugins":[` + pluginTestItem + `,` + strings.Replace(pluginTestItem, pluginTestID, strings.ToUpper(pluginTestID), 1) + `],"has_more":false}`, Unavailable, 0},
		{"extra-field", `{"plugins":[` + strings.TrimSuffix(pluginTestItem, "}") + `,"new_field":true}],"has_more":false}`, Unavailable, 0},
		{"server-skipped", `{"plugins":[],"has_more":false,"skipped":3}`, Unavailable, 0},
		{"empty-more", `{"plugins":[],"has_more":true}`, Unavailable, 0},
		{"malformed-kind", `{"plugins":[{"kind":3}],"has_more":false}`, Unavailable, 0},
		{"too-many-skipped", `{"plugins":[` + strings.Repeat(`{"kind":"future"},`, 20) + `{"kind":"future"}],"has_more":true}`, Unavailable, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body.Store(tc.response)
			page, err := session.CommunityPlugins(ctx, 7, "C++ 词", &kind, true)
			if err != tc.want || err == nil && (page.Skipped != tc.skipped || page.Plugins == nil) {
				t.Fatalf("plugin page: %+v, %v", page, err)
			}
		})
	}
}

func TestCommunityPluginDetailChecksIDAndPermissions(t *testing.T) {
	var body atomic.Value
	body.Store(pluginTestItem)
	session, _ := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		expected := communityPluginPath + "/" + pluginTestID + "?fields=moderation&" + plugins.CommunityKindsDeclaration()
		if r.Method != http.MethodGet || r.URL.RequestURI() != expected || r.Header.Get("Authorization") != "" {
			t.Errorf("plugin detail: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, body.Load().(string))
	})
	ctx := context.Background()
	id := uuid.MustParse(pluginTestID)
	if _, err := session.CommunityPluginDetail(ctx, id); err != nil {
		t.Fatal(err)
	}
	responses := []string{
		strings.Replace(pluginTestItem, pluginTestID, "11111111-1111-4111-8111-111111111111", 1),
		strings.Replace(strings.Replace(pluginTestItem, `"kind":"effect"`, `"kind":"phrase_table"`, 1), "synthetic-effect", "latex-symbols", 1),
		strings.TrimSuffix(pluginTestItem, "}") + `,"permissions":["persist_data"]}`,
		strings.Replace(pluginTestItem, `"size":128`, `"size":0`, 1),
	}
	for _, response := range responses {
		body.Store(response)
		if _, err := session.CommunityPluginDetail(ctx, id); err != Unavailable {
			t.Fatalf("invalid plugin detail accepted: %v", err)
		}
	}
	if !plugins.Script.Supported() {
		return
	}
	script := strings.Replace(pluginTestItem, `"kind":"effect"`, `"kind":"script"`, 1)
	script = strings.TrimSuffix(script, "}") + `,"moderation":"future","permissions":["future_capability"]}`
	body.Store(script)
	if item, err := session.CommunityPluginDetail(ctx, id); err != nil || item.Moderation == nil || *item.Moderation != "unknown" {
		t.Fatalf("new script metadata: %+v, %v", item, err)
	}
	body.Store(strings.Replace(script, `["future_capability"]`, `["persist_data","persist_data"]`, 1))
	if _, err := session.CommunityPluginDetail(ctx, id); err != Unavailable {
		t.Fatalf("duplicate script permissions: %v", err)
	}
}

func TestCommunityPluginWritesAuthenticateAndCheckEcho(t *testing.T) {
	var reads, writes, refreshes atomic.Int32
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/refresh" {
			refreshes.Add(1)
			_, _ = io.WriteString(w, strings.ReplaceAll(strings.ReplaceAll(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat("c", 64)), strings.Repeat("b", 64), strings.Repeat("d", 64)))
			return
		}
		if r.Method == http.MethodGet {
			reads.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		n := writes.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("c", 64) {
			t.Error("plugin write did not use the refreshed login")
		}
		switch r.Method {
		case http.MethodPut:
			var body map[string]uint8
			if r.URL.Path != communityPluginPath+"/"+pluginTestID+"/rating" || json.NewDecoder(r.Body).Decode(&body) != nil || body["stars"] != 5 {
				t.Error("plugin rating changed its request")
			}
			if n == 2 {
				_, _ = io.WriteString(w, `{"stars":5}`)
			} else {
				_, _ = io.WriteString(w, `{"stars":3}`)
			}
		case http.MethodDelete:
			if r.URL.Path != communityPluginPath+"/"+pluginTestID {
				t.Errorf("plugin delete path: %s", r.URL.Path)
			}
			_, _ = io.WriteString(w, `{"deleted":true}`)
		default:
			t.Errorf("unexpected plugin write: %s", r.Method)
		}
	})
	ctx := context.Background()
	id := uuid.MustParse(pluginTestID)
	if _, err := session.CommunityPlugins(ctx, 0, "", nil, true); err != Unauthorized {
		t.Fatalf("anonymous mine: %v", err)
	}
	if err := session.RateCommunityPlugin(ctx, id, 5); err != Unauthorized || writes.Load() != 0 {
		t.Fatalf("anonymous rating: %v", err)
	}
	if _, err := session.CommunityPlugins(ctx, 0, strings.Repeat("词", 43), nil, false); err != Invalid || reads.Load() != 0 {
		t.Fatalf("plugin search byte limit: %v", err)
	}
	seedSession(t, store, false, true)
	if err := session.RateCommunityPlugin(ctx, id, 5); err != nil || refreshes.Load() != 1 {
		t.Fatalf("plugin rating retry: %v", err)
	}
	if err := session.RateCommunityPlugin(ctx, id, 5); err != Unavailable {
		t.Fatalf("plugin rating accepted another value: %v", err)
	}
	if err := session.DeleteCommunityPlugin(ctx, id); err != nil {
		t.Fatal(err)
	}
}
