package account

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"uuid"

	"msime/core/base/serde"
	"msime/core/base/sjson"
)

func TestPhrasesUTF16UniquenessAndRequestByteLimit(t *testing.T) {
	valid := Phrase{ID: "synthetic-1", Text: strings.Repeat("😀", 1000), Group: strings.Repeat("😀", 16), Position: 1_000_000}
	if !ValidPhrases([]Phrase{valid}) || !ValidPhrases([]Phrase{{ID: "a", Text: " \t\n\a"}}) {
		t.Fatal("valid UTF-16 or whitespace/control text rejected")
	}
	for _, bad := range []Phrase{
		{ID: "", Text: "a"}, {ID: "bad id", Text: "a"}, {ID: "a", Text: ""}, {ID: "a", Text: "\x00"},
		{ID: "a", Text: strings.Repeat("😀", 1001)}, {ID: "a", Text: "a", Group: "bad\u0085group"},
		{ID: "a", Text: "a", Position: -1}, {ID: "a", Text: "a", Position: 1_000_001},
	} {
		if ValidPhrases([]Phrase{bad}) {
			t.Fatal("invalid phrase accepted")
		}
	}
	if ValidPhrases([]Phrase{valid, valid}) {
		t.Fatal("duplicate phrase ID accepted")
	}
	many := make([]Phrase, 501)
	for i := range many {
		many[i] = Phrase{ID: strconv.Itoa(i), Text: "a"}
	}
	if !ValidPhrases(many[:500]) || ValidPhrases(many) {
		t.Fatal("phrase count boundary changed")
	}
	value := Phrases{Revision: 7, Phrases: make([]Phrase, 129)}
	for i := range value.Phrases {
		value.Phrases[i] = Phrase{ID: strconv.Itoa(i), Text: strings.Repeat("a", 2000)}
	}
	body, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	last := &value.Phrases[len(value.Phrases)-1]
	remaining := 2000 + maxPhrasesBytes - len(body)
	if remaining < 1 || remaining >= 2000 {
		t.Fatal("synthetic boundary fixture does not fit")
	}
	last.Text = strings.Repeat("a", remaining)
	if body, err := PhrasesRequestBody(value); err != nil || len(body) != maxPhrasesBytes {
		t.Fatal("exact request byte limit rejected", err)
	}
	last.Text += "a"
	if _, err := PhrasesRequestBody(value); err == nil || err.(Failure).Code() != "account_too_large" {
		t.Fatal("request byte overflow accepted", err)
	}
}

func TestPhrasesAndDownloadLinkPreflightBeforeAuthentication(t *testing.T) {
	session, _ := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid or unsigned operation sent HTTP")
		w.WriteHeader(500)
	})
	ctx := context.Background()
	if _, err := session.PutPhrases(ctx, Phrases{Revision: -1}); err == nil || err.(Failure).Err != Invalid {
		t.Fatal(err)
	}
	if _, err := session.DownloadLink(ctx, "Android"); err == nil || err.(Failure).Err != Invalid {
		t.Fatal(err)
	}
	if _, err := session.PutPhrases(ctx, Phrases{}); err == nil || err.(Failure).Err != Unauthorized {
		t.Fatal(err)
	}
	if _, err := session.DownloadLink(ctx, "android"); err == nil || err.(Failure).Err != Unauthorized {
		t.Fatal(err)
	}
}

func TestPhrasesAndDownloadLinkSessionRefreshCASAndLoginGuard(t *testing.T) {
	for _, operation := range []string{"read", "write", "download"} {
		for _, mode := range []string{"refresh", "twice-unauthorized", "conflict", "same-user-relogin", "other-user-login"} {
			t.Run(operation+"/"+mode, func(t *testing.T) {
				var calls, refreshes atomic.Int32
				var storage *FileSessionStorage
				session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/v1/auth/refresh" {
						refreshes.Add(1)
						_, _ = io.WriteString(w, syntheticTokensJSON())
						return
					}
					wantMethod, wantPath := http.MethodGet, "/v1/users/me/phrases"
					if operation == "write" {
						wantMethod = http.MethodPut
					}
					if operation == "download" {
						wantMethod, wantPath = http.MethodPost, "/v1/users/me/download-link"
					}
					if r.Method != wantMethod || r.URL.Path != wantPath {
						t.Error("wrong account request", r.Method, r.URL.Path)
						w.WriteHeader(500)
						return
					}
					call := calls.Add(1)
					if mode == "twice-unauthorized" || mode == "refresh" && call == 1 {
						w.WriteHeader(401)
						return
					}
					if mode == "conflict" {
						w.WriteHeader(409)
						_, _ = io.WriteString(w, `{"error":{"code":"revision_conflict"}}`)
						return
					}
					if strings.HasSuffix(mode, "login") {
						saved := syntheticSavedSession(t)
						id := uuid.NewV4()
						saved.SessionID = &id
						if mode == "other-user-login" {
							saved.Tokens.User.ID = "other-synthetic-user"
						}
						if err := storage.Save(saved); err != nil {
							t.Error(err)
						}
					}
					if operation == "write" {
						body, err := io.ReadAll(r.Body)
						if err != nil || string(body) != syntheticPhrases {
							t.Error("CAS request bytes changed", err, string(body))
						}
					}
					if operation == "download" {
						w.WriteHeader(202)
						_, _ = io.WriteString(w, `{}`)
					} else {
						_, _ = io.WriteString(w, syntheticPhrases)
					}
				})
				storage = store
				seedSession(t, store, false, true)
				var err error
				switch operation {
				case "read":
					_, err = session.Phrases(context.Background())
				case "write":
					var value Phrases
					if err := serde.Parse([]byte(syntheticPhrases), &value); err != nil {
						t.Fatal(err)
					}
					_, err = session.PutPhrases(context.Background(), value)
				case "download":
					var result DownloadLink
					result, err = session.DownloadLink(context.Background(), "android")
					if err == nil && result.SentTo != nil {
						t.Fatal("missing address changed success semantics")
					}
				}
				if mode == "refresh" {
					if err != nil || calls.Load() != 2 || refreshes.Load() != 1 {
						t.Fatal("single refresh failed", err, calls.Load(), refreshes.Load())
					}
					return
				}
				want := map[string]Error{"twice-unauthorized": Unauthorized, "conflict": Conflict, "same-user-relogin": Cancelled, "other-user-login": Cancelled}[mode]
				failure, ok := err.(Failure)
				if !ok || failure.Err != want {
					t.Fatal("account failure changed", err, want)
				}
				if mode == "twice-unauthorized" {
					if calls.Load() != 2 || refreshes.Load() != 1 {
						t.Fatal("unauthorized retry count changed")
					}
				} else if calls.Load() != 1 || refreshes.Load() != 0 {
					t.Fatal("conflict or foreign login retried")
				}
			})
		}
	}
}
