package account

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"uuid"

	"msime/core/community/resource"
)

const resourceTestID = "c0000000-0000-4000-8000-000000000001"
const resourceTestItem = `{"id":"` + resourceTestID + `","kind":"phrase","name":"Synthetic","description":"","author":"Example","content":{"phrases":[{"text":"synthetic"}]},"revision":2,"saves":0,"saved":false,"owned":false,"rating_count":0,"rating_average":0,"my_rating":0,"moderation":"future"}`

func TestCommunityResourceReadsWithScopeAndChecksItemShape(t *testing.T) {
	var calls atomic.Int32
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method: %s", r.Method)
		}
		switch calls.Add(1) {
		case 1:
			if r.URL.RequestURI() != communityResourcePath+"?kind=phrase&scope=&q=C%2B%2B%20%E8%AF%8D&offset=7" || r.Header.Get("Authorization") != "" {
				t.Error("public list changed query or used a token")
			}
			_, _ = io.WriteString(w, `{"items":[`+resourceTestItem+`],"has_more":false}`)
		case 2:
			if r.URL.RequestURI() != communityResourcePath+"?kind=phrase&scope=mine&q=&offset=0&fields=moderation" || r.Header.Get("Authorization") == "" {
				t.Error("mine list lost credentials or moderation query")
			}
			_, _ = io.WriteString(w, `{"items":[`+resourceTestItem+`,`+resourceTestItem+`],"has_more":false}`)
		case 3:
			if r.URL.RequestURI() != communityResourcePath+"/"+resourceTestID+"?fields=moderation" {
				t.Errorf("detail: %s", r.URL.RequestURI())
			}
			_, _ = io.WriteString(w, strings.Replace(resourceTestItem, resourceTestID, "22222222-2222-4222-8222-222222222222", 1))
		case 4:
			_, _ = io.WriteString(w, strings.Replace(resourceTestItem, `"moderation":"future"`, `"moderation":{"status":"removed"}`, 1))
		default:
			t.Error("unexpected resource request")
		}
	})
	ctx := context.Background()
	page, err := session.CommunityResources(ctx, resource.KindPhrase, "", "C++ 词", 7)
	if err != nil || len(page.Items) != 1 || string(page.Items[0].Moderation) != `"unknown"` || page.Items[0].Content.Phrases[0].Group != "" {
		t.Fatalf("public resource page: %+v, %v", page, err)
	}
	if _, err := session.CommunityResources(ctx, resource.KindPhrase, "saved", "", 0); err != Unauthorized || calls.Load() != 1 {
		t.Fatalf("unauthenticated saved list: %v", err)
	}
	seedSession(t, store, false, true)
	if _, err := session.CommunityResources(ctx, resource.KindPhrase, "mine", "", 0); err != Unavailable {
		t.Fatalf("duplicate ids accepted: %v", err)
	}
	id := uuid.MustParse(resourceTestID)
	if _, err := session.CommunityResourceDetail(ctx, id); err != Unavailable {
		t.Fatalf("detail accepted another id: %v", err)
	}
	if _, err := session.CommunityResourceDetail(ctx, id); err != Unavailable {
		t.Fatalf("resource accepted object moderation from server: %v", err)
	}
}

func TestCommunityResourceApplicationReadsCatalogRevisionAgainAfterRefresh(t *testing.T) {
	var catalogs, applies, refreshes atomic.Int32
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/users/me/dictionaries/quick/catalog":
			n := catalogs.Add(1)
			if r.Method != http.MethodGet || r.URL.RawQuery != "q=&offset=0&limit=100&scheme=pinyin&profile=xiaohe" {
				t.Errorf("catalog query: %s %s", r.Method, r.URL.RequestURI())
			}
			fmt.Fprintf(w, `{"entries":[],"normalized":"","offset":0,"has_more":false,"revision":%d}`, 40+n)
		case "/v1/auth/refresh":
			refreshes.Add(1)
			_, _ = io.WriteString(w, strings.ReplaceAll(strings.ReplaceAll(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat("c", 64)), strings.Repeat("b", 64), strings.Repeat("d", 64)))
		case communityResourcePath + "/" + resourceTestID + "/apply":
			n := applies.Add(1)
			var body map[string]int
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || r.Method != http.MethodPost ||
				body["dictionary_revision"] != 40+int(n) || body["resource_revision"] != 2 {
				t.Errorf("apply did not carry fetched revision: %+v, %v", body, err)
			}
			if n == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("c", 64) {
				t.Error("apply did not retry with the refreshed login")
			}
			if n == 2 {
				_, _ = io.WriteString(w, `{"resource_revision":2,"revision":45,"imported":3}`)
			} else {
				_, _ = io.WriteString(w, `{"resource_revision":2,"revision":45,"imported":1}`)
			}
		default:
			t.Errorf("unexpected apply request: %s", r.URL.RequestURI())
		}
	})
	seedSession(t, store, false, true)
	ctx := context.Background()
	id := uuid.MustParse(resourceTestID)
	if applied, err := session.ApplyCommunityResource(ctx, id, 2); err != nil || applied.Revision != 45 ||
		applied.Imported != 3 || refreshes.Load() != 1 || catalogs.Load() != 2 || applies.Load() != 2 {
		t.Fatalf("apply: %+v, %v, calls=%d/%d/%d", applied, err, catalogs.Load(), applies.Load(), refreshes.Load())
	}
	if _, err := session.ApplyCommunityResource(ctx, id, 2); err != Unavailable {
		t.Fatalf("apply accepted an inconsistent imported count: %v", err)
	}
}

func TestCommunityResourceWritesValidatePayloadAndEcho(t *testing.T) {
	var calls atomic.Int32
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		target := r.URL.Path
		itemPath := communityResourcePath + "/" + resourceTestID
		switch {
		case r.Method == http.MethodPost && target == communityResourcePath:
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || string(body["id"]) != `"`+resourceTestID+`"` ||
				string(body["content"]) != `{"phrases":[{"text":"synthetic","group":""}]}` {
				t.Errorf("publish payload: %+v, %v", body, err)
			}
			_, _ = io.WriteString(w, `{"id":"`+resourceTestID+`","revision":3}`)
		case r.Method == http.MethodPut && target == itemPath+"/save":
			_, _ = io.WriteString(w, `{"saved":false}`)
		case r.Method == http.MethodPut && target == itemPath+"/rating":
			_, _ = io.WriteString(w, `{"stars":3}`)
		case r.Method == http.MethodDelete && target == itemPath:
			_, _ = io.WriteString(w, `{"deleted":true}`)
		default:
			t.Errorf("unexpected resource write: %s %s", r.Method, r.URL.RequestURI())
		}
	})
	seedSession(t, store, false, true)
	ctx := context.Background()
	id := uuid.MustParse(resourceTestID)
	request := CommunityResourcePublishRequest{
		Kind: resource.KindPhrase, Name: "Synthetic",
		Content: resource.Content{Entries: []resource.SharedWord{}, Phrases: []resource.SharedPhrase{{Text: "synthetic"}}},
	}
	if published, err := session.PublishCommunityResource(ctx, id, request); err != nil || published.Revision != 3 {
		t.Fatalf("resource publication: %+v, %v", published, err)
	}
	request.Content.Phrases[0].Text = strings.Repeat("🙂", 1001)
	if _, err := session.PublishCommunityResource(ctx, id, request); err != Invalid || calls.Load() != 1 {
		t.Fatalf("over-limit phrase reached the backend: %v", err)
	}
	if err := session.SaveCommunityResource(ctx, id, true); err != Unavailable {
		t.Fatalf("save accepted wrong echo: %v", err)
	}
	if err := session.RateCommunityResource(ctx, id, 5); err != Unavailable {
		t.Fatalf("rating accepted wrong echo: %v", err)
	}
	if err := session.UnpublishCommunityResource(ctx, id); err != nil {
		t.Fatal(err)
	}
}
