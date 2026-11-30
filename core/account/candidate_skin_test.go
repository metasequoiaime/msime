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

const candidateTestID = "aaaabbbb-1234-4321-aaaa-123456789abc"

const candidateTestItem = `{"id":"aaaabbbb-1234-4321-aaaa-123456789abc","package_id":"synthetic-skin","name":"合成","description":"合成\n样本","author":"作者","version":"1.0","license":{"code":"","assets":"CC-BY-4.0","source":""},"size":70,"file_count":1,"downloads":0,"rating_count":0,"rating_average":0,"owned":false,"my_rating":0,"created_at":"synthetic"}`

func TestCandidateSkinPublicQueriesAndValidation(t *testing.T) {
	ctx := context.Background()
	id := uuid.MustParse(candidateTestID)
	var response atomic.Value
	response.Store(`{"skins":[` + candidateTestItem + `],"has_more":false}`)
	var calls atomic.Int32
	var expectedURI atomic.Value
	expectedURI.Store(candidateSkinPath + "?offset=20&q=%E5%90%88%20%2B%26%23&fields=sync&category=other&" + candidateSkinFields)
	session, _ := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.URL.RequestURI() != expectedURI.Load().(string) {
			t.Errorf("unexpected anonymous request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, response.Load().(string))
	})
	category := "unreleased"
	page, err := session.CandidateSkins(ctx, 20, "合 +&#", false, &category)
	if err != nil || page.HasMore || len(page.Skins) != 1 || page.Skins[0].Visibility != "public" || page.Skins[0].Category != nil {
		t.Fatalf("public page: %+v, %v", page, err)
	}
	if _, err := session.CandidateSkins(ctx, 20, "合 +&#", true, &category); err != Unauthorized || calls.Load() != 1 {
		t.Fatalf("mine without login: %v, calls=%d", err, calls.Load())
	}
	for _, body := range []string{
		`{"skins":[],"has_more":true}`,
		`{"skins":[` + candidateTestItem + "," + candidateTestItem + `],"has_more":false}`,
		`{"skins":null,"has_more":false}`,
		`{"skins":[` + strings.Replace(candidateTestItem, `"owned":false,`, "", 1) + `],"has_more":false}`,
	} {
		response.Store(body)
		if _, err := session.CandidateSkins(ctx, 20, "合 +&#", false, &category); err != Unavailable {
			t.Fatalf("malformed page accepted: %v", err)
		}
	}
	response.Store(`{"skins":[],"has_more":false}`)
	empty, err := session.CandidateSkins(ctx, 20, "合 +&#", false, &category)
	if got, marshalErr := json.Marshal(empty); err != nil || marshalErr != nil || string(got) != `{"skins":[],"has_more":false}` {
		t.Fatalf("empty page: %s, %v, %v", got, err, marshalErr)
	}

	expectedURI.Store(candidateSkinPath + "/" + id.String() + "?fields=sync&fields=moderation&" + candidateSkinFields)
	response.Store(strings.TrimSuffix(candidateTestItem, "}") + `,"category":"future","moderation":"future"}`)
	detail, err := session.CandidateSkinDetail(ctx, id)
	if err != nil || detail.Category == nil || *detail.Category != "other" || detail.Moderation == nil || *detail.Moderation != "unknown" {
		t.Fatalf("future listing enums: %+v, %v", detail, err)
	}
	response.Store(strings.Replace(candidateTestItem, candidateTestID, "01010101-1111-4444-9999-222222222222", 1))
	if _, err := session.CandidateSkinDetail(ctx, id); err != Unavailable {
		t.Fatalf("wrong detail id: %v", err)
	}
	expectedURI.Store(candidateSkinPath + "/" + id.String() + "/preview")
	response.Store(`{"path":"folder/thumb.PNG","content_type":"image/png","data":"iVBORw0KGgo="}`)
	if result, err := session.CandidateSkinPreview(ctx, id); err != nil || result != "data:image/png;base64,iVBORw0KGgo=" {
		t.Fatalf("preview data URL: %q, %v", result, err)
	}
	for _, body := range []string{
		`{"path":"../thumb.png","content_type":"image/png","data":"iVBORw0KGgo="}`,
		`{"path":"thumb.svg","content_type":"image/png","data":"iVBORw0KGgo="}`,
		`{"path":"thumb.png","content_type":"image/png","data":"iVBORw0KGgo=\n"}`,
		`{"path":"thumb.jpeg","content_type":"image/jpeg","data":"iVBORw0KGgo="}`,
		`{"path":"thumb.png","content_type":"image/png","data":"` + strings.Repeat("a", (512<<10)) + `"}`,
	} {
		response.Store(body)
		if _, err := session.CandidateSkinPreview(ctx, id); err != Unavailable {
			t.Fatalf("malformed preview accepted: %v", err)
		}
	}
}

func TestCandidateSkinSignedInRequestsAndRefresh(t *testing.T) {
	ctx := context.Background()
	id := uuid.MustParse(candidateTestID)
	var refreshes, ratings atomic.Int32
	oldToken, newToken := strings.Repeat("a", 64), strings.Repeat("c", 64)
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/refresh" {
			refreshes.Add(1)
			_, _ = io.WriteString(w, strings.ReplaceAll(syntheticTokensJSON(), oldToken, newToken))
			return
		}
		auth := r.Header.Get("Authorization")
		target := candidateSkinPath + "/" + id.String()
		switch r.Method + " " + r.URL.Path {
		case http.MethodPut + " " + target + "/rating":
			n := ratings.Add(1)
			body, _ := io.ReadAll(r.Body)
			if string(body) != `{"stars":4}` {
				t.Errorf("wrong rating payload: %s", body)
			}
			if n == 1 && auth == "Bearer "+oldToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, `{"stars":4}`)
		case http.MethodGet + " " + candidateSkinPath:
			if r.URL.RawQuery != "offset=0&q=&scope=mine&fields=sync&fields=moderation&category=minimal&"+candidateSkinFields {
				t.Errorf("mine query = %s", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `{"skins":[],"has_more":false}`)
		case http.MethodPatch + " " + target:
			if r.URL.RawQuery != candidateSkinFields {
				t.Errorf("patch query = %s", r.URL.RawQuery)
			}
			body, _ := io.ReadAll(r.Body)
			switch string(body) {
			case `{"category":"minimal"}`:
				_, _ = io.WriteString(w, strings.TrimSuffix(candidateTestItem, "}")+`,"category":"minimal"}`)
			case `{"visibility":"private"}`:
				_, _ = io.WriteString(w, strings.TrimSuffix(candidateTestItem, "}")+`,"visibility":"public"}`)
			default:
				t.Errorf("unexpected patch body: %s", body)
				w.WriteHeader(http.StatusBadRequest)
			}
		case http.MethodPost + " " + target + "/download":
			if r.URL.RawQuery != "resources=canvas-v1" {
				t.Errorf("download query = %s", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `{"id":"`+id.String()+`","package_id":"synthetic-skin","manifest":"id='synthetic-skin'","files":{"preview.png":"iVBORw0KGgo="}}`)
		case http.MethodDelete + " " + target:
			_, _ = io.WriteString(w, `{"deleted":true}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusBadRequest)
		}
		if auth != "Bearer "+newToken {
			t.Error("protected request did not follow the refreshed login")
		}
	})
	seedSession(t, store, false, true)
	if err := session.RateCandidateSkin(ctx, id, 4); err != nil || ratings.Load() != 2 || refreshes.Load() != 1 {
		t.Fatalf("rating retry: %v, rating=%d refresh=%d", err, ratings.Load(), refreshes.Load())
	}
	category := "minimal"
	if _, err := session.CandidateSkins(ctx, 0, "", true, &category); err != nil {
		t.Fatal(err)
	}
	if _, err := session.SetCandidateSkinCategory(ctx, id, category); err != nil {
		t.Fatal(err)
	}
	if _, err := session.SetCandidateSkinVisibility(ctx, id, "private"); err != Unavailable {
		t.Fatalf("wrong visibility echo: %v", err)
	}
	if pack, err := session.DownloadCandidateSkin(ctx, id); err != nil || pack.ID != id.String() || len(pack.Files) != 1 {
		t.Fatalf("download: %+v, %v", pack, err)
	}
	if err := session.UnpublishCandidateSkin(ctx, id); err != nil {
		t.Fatal(err)
	}
}
