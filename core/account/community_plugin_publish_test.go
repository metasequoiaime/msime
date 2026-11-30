package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"msime/core/plugins"
)

func pluginPublishRequest() CommunityPluginPublishRequest {
	return CommunityPluginPublishRequest{ID: pluginTestID, Kind: plugins.Effect, PluginID: "synthetic-effect", Name: "Synthetic", Version: "1", Archive: "c3ludGhldGlj"}
}

func TestCommunityPluginPublishRequiresLoginAndPreservesBodyOnRefresh(t *testing.T) {
	var publishes, refreshes atomic.Int32
	var first atomic.Value
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/refresh" {
			refreshes.Add(1)
			_, _ = io.WriteString(w, strings.ReplaceAll(strings.ReplaceAll(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat("c", 64)), strings.Repeat("b", 64), strings.Repeat("d", 64)))
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != communityPluginPath {
			t.Errorf("unexpected publish target: %s %s", r.Method, r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		n := publishes.Add(1)
		if n == 1 {
			first.Store(body)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if string(first.Load().([]byte)) != string(body) || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("c", 64) {
			t.Error("refresh changed the publication or account")
		}
		var request CommunityPluginPublishRequest
		if json.Unmarshal(body, &request) != nil || request.ID != pluginTestID || request.PluginID != "synthetic-effect" || len(request.Archive) <= 1024*1024 {
			t.Error("publish request body was truncated or changed")
		}
		_, _ = io.WriteString(w, pluginTestItem)
	})
	request := pluginPublishRequest()
	request.Archive = strings.Repeat("a", 1024*1024+64)
	if _, err := session.PublishCommunityPlugin(context.Background(), request); err != Unauthorized || publishes.Load() != 0 {
		t.Fatalf("guest publication: %v", err)
	}
	seedSession(t, store, false, true)
	item, err := session.PublishCommunityPlugin(context.Background(), request)
	if err != nil || item.ID != pluginTestID || publishes.Load() != 2 || refreshes.Load() != 1 {
		t.Fatalf("publication retry: %+v %v", item, err)
	}
}

func TestCommunityPluginPublishValidatesBeforeSendingAndChecksEcho(t *testing.T) {
	var calls atomic.Int32
	var response atomic.Value
	response.Store(pluginTestItem)
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, response.Load().(string))
	})
	seedSession(t, store, false, true)
	ctx := context.Background()
	for _, change := range []func(*CommunityPluginPublishRequest){
		func(r *CommunityPluginPublishRequest) { r.ID = "invalid" },
		func(r *CommunityPluginPublishRequest) { r.Name = " Synthetic" },
		func(r *CommunityPluginPublishRequest) { r.Description = "bad\x00description" },
		func(r *CommunityPluginPublishRequest) { r.PluginID = "../outside" },
		func(r *CommunityPluginPublishRequest) { r.Kind = plugins.Kind("future") },
		func(r *CommunityPluginPublishRequest) { r.Version = " " },
		func(r *CommunityPluginPublishRequest) { r.Archive = "" },
		func(r *CommunityPluginPublishRequest) { r.Archive = strings.Repeat("a", 11_184_813) },
	} {
		request := pluginPublishRequest()
		change(&request)
		if _, err := session.PublishCommunityPlugin(ctx, request); err != Invalid {
			t.Fatalf("invalid publication accepted: %v", err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid publication made a network request")
	}
	for _, raw := range []string{
		strings.Replace(pluginTestItem, pluginTestID, "11111111-1111-4111-8111-111111111111", 1),
		strings.Replace(pluginTestItem, `"kind":"effect"`, `"kind":"sound"`, 1),
		strings.Replace(pluginTestItem, "synthetic-effect", "other", 1),
	} {
		response.Store(raw)
		if _, err := session.PublishCommunityPlugin(ctx, pluginPublishRequest()); err != Unavailable {
			t.Fatalf("wrong publication echo accepted: %v", err)
		}
	}
}
