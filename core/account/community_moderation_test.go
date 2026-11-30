package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

const reportTestItem = "a0000000-0000-4000-8000-000000000001"
const blockTestID = "b0000000-0000-4000-8000-000000000001"

func TestCommunityReportUsesExistingIdentityAndRetriesWithinIt(t *testing.T) {
	var reports, refreshes atomic.Int32
	session, anonymous, store, anonymousStore := sharedTokenSessions(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/refresh" {
			refreshes.Add(1)
			_, _ = io.WriteString(w, strings.ReplaceAll(strings.ReplaceAll(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat("c", 64)), strings.Repeat("b", 64), strings.Repeat("d", 64)))
			return
		}
		if r.Method != http.MethodPost || r.URL.RequestURI() != CommunityReportPath {
			t.Errorf("unexpected community report target: %s %s", r.Method, r.URL.RequestURI())
		}
		n := reports.Add(1)
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["item_id"] != reportTestItem ||
			body["kind"] != "candidate-skins" || body["reason"] != "其他" {
			t.Errorf("invalid report request body: %v", err)
		}
		switch n {
		case 1:
			if _, ok := body["detail"]; ok || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("e", 64) {
				t.Error("anonymous report used the wrong session or sent a blank detail")
			}
		case 2:
			if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
				t.Error("signed-in report did not use the signed-in account")
			}
			w.WriteHeader(http.StatusUnauthorized)
			return
		case 3:
			if body["detail"] != "synthetic\nreport" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("c", 64) {
				t.Error("report retry changed identity or detail")
			}
		default:
			t.Error("report unexpectedly reached the backend")
		}
		_, _ = io.WriteString(w, `{"reported":true}`)
	})
	ctx := context.Background()
	send := func(detail string) error {
		return session.ReportCommunityItem(ctx, anonymous, "candidate-skins", strings.ToUpper(reportTestItem), "其他", detail)
	}
	if err := send("  "); err != nil {
		t.Fatal(err)
	}
	seedSession(t, store, false, true)
	if err := send("  synthetic\nreport  "); err != nil {
		t.Fatal(err)
	}
	if err := send("synthetic\rreport"); err != Invalid {
		t.Fatalf("report with interior control character: %v", err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if err := anonymousStore.Clear(); err != nil {
		t.Fatal(err)
	}
	if err := send(""); err != Unauthorized || reports.Load() != 3 || refreshes.Load() != 1 {
		t.Fatalf("report with no session: %v, reports=%d refreshes=%d", err, reports.Load(), refreshes.Load())
	}
}

func TestCommunityBlocksRequireLoginAndValidateResponse(t *testing.T) {
	const entry = `{"id":"` + blockTestID + `","created_at":"2026-11-22T00:00:00Z","name":"Synthetic"}`
	var mode, calls atomic.Int32
	session, _, store, _ := sharedTokenSessions(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Error("block operation used an unexpected identity")
		}
		switch r.Method {
		case http.MethodPost:
			if r.URL.Path != communityBlocksPath {
				t.Errorf("block path: %s", r.URL.Path)
			}
			var args map[string]string
			if err := json.NewDecoder(r.Body).Decode(&args); err != nil || args["kind"] != "phrases" || args["item_id"] != reportTestItem {
				t.Errorf("invalid block request: %v", err)
			}
			_, _ = io.WriteString(w, `{"block":`+entry+`}`)
		case http.MethodGet:
			if r.URL.Path != communityBlocksPath {
				t.Errorf("block list path: %s", r.URL.Path)
			}
			switch mode.Load() {
			case 1:
				_, _ = io.WriteString(w, `{"items":[`+strings.Repeat(entry+",", 500)+entry+`]}`)
			case 2:
				_, _ = io.WriteString(w, `{"items":[{"id":"`+blockTestID+`","created_at":"synthetic","name":"Synthetic","author_id":"private"}]}`)
			default:
				_, _ = io.WriteString(w, `{"items":[`+entry+`]}`)
			}
		case http.MethodDelete:
			if r.URL.Path != communityBlocksPath+"/"+blockTestID {
				t.Errorf("unblock path: %s", r.URL.Path)
			}
			if mode.Load() == 3 {
				_, _ = io.WriteString(w, `{"blocked":true}`)
			} else {
				_, _ = io.WriteString(w, `{"blocked":false}`)
			}
		default:
			t.Errorf("unexpected block method: %s", r.Method)
		}
	})
	ctx := context.Background()
	if _, err := session.BlockCommunityAuthor(ctx, "phrases", reportTestItem); err != Unauthorized {
		t.Fatalf("anonymous block creation: %v", err)
	}
	if _, err := session.CommunityBlocks(ctx); err != Unauthorized {
		t.Fatalf("anonymous block list: %v", err)
	}
	if err := session.UnblockCommunityAuthor(ctx, blockTestID); err != Unauthorized || calls.Load() != 0 {
		t.Fatalf("anonymous unblock: %v, requests=%d", err, calls.Load())
	}
	seedSession(t, store, false, true)
	block, err := session.BlockCommunityAuthor(ctx, "phrases", strings.ToUpper(reportTestItem))
	if err != nil || block.ID != blockTestID {
		t.Fatalf("block: %+v, %v", block, err)
	}
	if list, err := session.CommunityBlocks(ctx); err != nil || len(list) != 1 || list[0] != block {
		t.Fatalf("block list did not preserve the block: %v", err)
	}
	for _, invalid := range []int32{1, 2} {
		mode.Store(invalid)
		if _, err := session.CommunityBlocks(ctx); err != Unavailable {
			t.Fatalf("invalid block list %d: %v", invalid, err)
		}
	}
	mode.Store(3)
	if err := session.UnblockCommunityAuthor(ctx, blockTestID); err != Unavailable {
		t.Fatalf("server still considers the author blocked: %v", err)
	}
	mode.Store(0)
	if err := session.UnblockCommunityAuthor(ctx, strings.ToUpper(blockTestID)); err != nil {
		t.Fatal(err)
	}
}
