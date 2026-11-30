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
)

func TestCandidateSkinPublishRequiresExplicitServerCapabilities(t *testing.T) {
	ctx := context.Background()
	id := uuid.MustParse(candidateTestID)
	content := CandidateSkinContent{
		Name: "Synthetic", Description: "example",
		Manifest: "base='canvas'\n[toolbar]\nmode='image'\n",
		Files:    map[string]string{"preview.png": "iVBORw0KGgo="},
	}
	var writes, probes atomic.Int32
	var advertiseToolbar, advertiseResources atomic.Bool
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			t.Error("publish request omitted the login")
		}
		if r.Method == http.MethodGet {
			probes.Add(1)
			if r.URL.RequestURI() != candidateSkinPath+"?resources=canvas-v1" {
				t.Errorf("capability probe = %s", r.URL.RequestURI())
			}
			if advertiseToolbar.Load() {
				w.Header().Set("X-MSIME-Candidate-Toolbar", "image-v1")
			}
			if advertiseResources.Load() {
				w.Header().Set("X-MSIME-Candidate-Resources", "canvas-v1")
			}
			_, _ = io.WriteString(w, `{}`)
			return
		}
		writes.Add(1)
		if r.Method != http.MethodPost || r.URL.RequestURI() != candidateSkinPath+"?"+candidateSkinFields {
			t.Errorf("publish request = %s %s", r.Method, r.URL.RequestURI())
		}
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		for key, expected := range map[string]string{
			"id": candidateTestID, "name": content.Name, "description": content.Description,
			"manifest": content.Manifest, "category": "other", "visibility": "public",
		} {
			var actual string
			if err := json.Unmarshal(body[key], &actual); err != nil || actual != expected {
				t.Errorf("publish %s did not match: %v", key, err)
			}
		}
		if string(body["files"]) != `{"preview.png":"iVBORw0KGgo="}` {
			t.Error("publish did not keep the original image encoding")
		}
		_, _ = io.WriteString(w, candidateTestItem)
	})
	seedSession(t, store, false, true)
	library, err := session.CandidateSkinLibrary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	category := "future"
	for _, tc := range []struct {
		toolbar, resources bool
		probes, writes     int32
		want               error
	}{
		{false, false, 1, 0, Invalid},
		{true, false, 3, 0, Invalid},
		{true, true, 5, 1, nil},
	} {
		advertiseToolbar.Store(tc.toolbar)
		advertiseResources.Store(tc.resources)
		_, err := library.Publish(ctx, id, content, "public", &category)
		if err != tc.want || probes.Load() != tc.probes || writes.Load() != tc.writes {
			t.Fatalf("pub err=%v probes=%d writes=%d", err, probes.Load(), writes.Load())
		}
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := library.Publish(ctx, id, content, "public", nil); err != Cancelled || writes.Load() != 1 {
		t.Fatalf("publish from old login: %v, writes=%d", err, writes.Load())
	}
}

func TestCandidateSkinLibraryReadsRowsWithRequiredFields(t *testing.T) {
	var body atomic.Value
	row := `{"id":"` + candidateTestID + `","package_id":"synthetic-skin","request_sha256":"` + strings.Repeat("a", 64) + `","updated_at":"synthetic","visibility":"private"}`
	body.Store(`{"skins":[` + row + `]}`)
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != candidateSkinPath+"/sync?resources=canvas-v1" || r.Header.Get("Authorization") == "" {
			t.Errorf("library request = %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, body.Load().(string))
	})
	seedSession(t, store, false, true)
	ctx := context.Background()
	library, err := session.CandidateSkinLibrary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := library.List(ctx); err != nil || len(rows) != 1 || rows[0].ID != candidateTestID {
		t.Fatalf("library listing: %+v, %v", rows, err)
	}
	body.Store(`{"skins":[` + row + "," + row + `]}`)
	if _, err := library.List(ctx); err != Unavailable {
		t.Fatalf("duplicate publication id: %v", err)
	}
}
