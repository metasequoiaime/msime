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
	"uuid"
)

func TestCommunityPluginDownloadAuthenticatesAndPreservesRequestOnRefresh(t *testing.T) {
	var downloads, refreshes atomic.Int32
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/refresh" {
			refreshes.Add(1)
			_, _ = io.WriteString(w, strings.ReplaceAll(strings.ReplaceAll(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat("c", 64)), strings.Repeat("b", 64), strings.Repeat("d", 64)))
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Method != http.MethodPost || r.URL.RequestURI() != communityPluginPath+"/"+pluginTestID+"/download" || string(body) != "{}" {
			t.Errorf("download request: %s %s %q %v", r.Method, r.URL.RequestURI(), body, err)
		}
		if downloads.Add(1) == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("c", 64) {
			t.Error("download changed login after refresh")
		}
		_ = json.NewEncoder(w).Encode(CommunityPluginDownload{ID: pluginTestID, Kind: plugins.Effect, PluginID: "synthetic", Version: "1", Size: 1, SHA256: strings.Repeat("a", 64), Archive: strings.Repeat("a", (1<<20)+4)})
	})
	id := uuid.MustParse(pluginTestID)
	if _, err := session.DownloadCommunityPlugin(context.Background(), id); err != Unauthorized || downloads.Load() != 0 {
		t.Fatalf("guest download: %v", err)
	}
	if _, err := session.DownloadCommunityPlugin(context.Background(), uuid.Nil()); err != Invalid {
		t.Fatalf("nil id: %v", err)
	}
	seedSession(t, store, false, true)
	pack, err := session.DownloadCommunityPlugin(context.Background(), id)
	if err != nil || len(pack.Archive) < 1<<20 || downloads.Load() != 2 || refreshes.Load() != 1 {
		t.Fatalf("download: size=%d err=%v calls=%d refreshes=%d", len(pack.Archive), err, downloads.Load(), refreshes.Load())
	}
}

func TestCommunityPluginDownloadRejectsMalformedMetadata(t *testing.T) {
	var response atomic.Value
	base := CommunityPluginDownload{ID: pluginTestID, Kind: plugins.Effect, PluginID: "synthetic", Version: "1", Size: 1, SHA256: strings.Repeat("a", 64), Archive: "eA=="}
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(response.Load().([]byte)) })
	seedSession(t, store, false, true)
	for _, edit := range []func(*CommunityPluginDownload){
		func(d *CommunityPluginDownload) { d.ID = "11111111-1111-4111-8111-111111111111" },
		func(d *CommunityPluginDownload) { d.PluginID = "../outside" },
		func(d *CommunityPluginDownload) { d.Kind = plugins.Kind("future") },
		func(d *CommunityPluginDownload) { d.Version = " " },
		func(d *CommunityPluginDownload) { d.Size = 0 },
		func(d *CommunityPluginDownload) { d.Size = plugins.MaxCommunityArchiveBytes + 1 },
		func(d *CommunityPluginDownload) { d.SHA256 = strings.Repeat("A", 64) },
		func(d *CommunityPluginDownload) { d.Archive = "" },
		func(d *CommunityPluginDownload) { d.Archive = strings.Repeat("a", 11_184_813) },
	} {
		pack := base
		edit(&pack)
		data, err := json.Marshal(pack)
		if err != nil {
			t.Fatal(err)
		}
		response.Store(data)
		if _, err := session.DownloadCommunityPlugin(context.Background(), uuid.MustParse(pluginTestID)); err != Unavailable {
			t.Fatalf("invalid metadata accepted: %v", err)
		}
	}
	data, _ := json.Marshal(base)
	response.Store(append(data[:len(data)-1], []byte(`,"extra":true}`)...))
	if _, err := session.DownloadCommunityPlugin(context.Background(), uuid.MustParse(pluginTestID)); err != Unavailable {
		t.Fatalf("unknown field: %v", err)
	}
}
