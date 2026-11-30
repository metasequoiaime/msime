package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"msime/core/base/serde"
	"msime/core/prefs"
)

func TestPreferenceClientMatchesOriginalNativeHTTP(t *testing.T) {
	oracle := os.Getenv("MSIME_ACCOUNT_HTTP_ORACLE")
	if oracle == "" {
		t.Skip("explicit original preference HTTP client required")
	}
	for _, row := range authHTTPCases() {
		if !strings.HasPrefix(row.Op, "preference") && !strings.HasPrefix(row.Op, "put_preference") {
			continue
		}
		t.Run(row.ID, func(t *testing.T) {
			actual := runAuthHTTP(t, row, "")
			original := runAuthHTTP(t, row, oracle)
			goBytes, _ := json.Marshal(actual)
			rustBytes, _ := json.Marshal(original)
			if !reflect.DeepEqual(goldenJSONValue(t, goBytes), goldenJSONValue(t, rustBytes)) {
				t.Fatalf("preference HTTP differs\nGo: %s\nRust: %s", goBytes, rustBytes)
			}
		})
	}
}

func TestPreferenceSessionRefreshesOnlyOnceAndRejectsForeignResults(t *testing.T) {
	for _, mode := range []string{"schema", "read", "write", "twice-unauthorized", "foreign-login"} {
		t.Run(mode, func(t *testing.T) {
			var calls, refreshes atomic.Int32
			var store *FileSessionStorage
			session, storage := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/auth/refresh" {
					refreshes.Add(1)
					_, _ = io.WriteString(w, syntheticTokensJSON())
					return
				}
				if !strings.HasPrefix(r.URL.Path, "/v1/users/me/preferences") {
					t.Error("unexpected preference request", r.URL.Path)
					w.WriteHeader(500)
					return
				}
				if calls.Add(1) == 1 || mode == "twice-unauthorized" {
					w.WriteHeader(401)
					return
				}
				if mode == "foreign-login" {
					saved := syntheticSavedSession(t)
					id := uuid.NewV4()
					saved.SessionID = &id
					if err := store.Save(saved); err != nil {
						t.Error(err)
					}
				}
				if mode == "schema" {
					_, _ = io.WriteString(w, syntheticPreferenceSchema)
					return
				}
				if mode == "write" {
					if r.Method != "PUT" {
						t.Error("preference write lost PUT")
					}
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
					}
					var wire Preferences
					if serde.Parse(body, &wire) != nil || wire.Revision != 3 {
						t.Error("preference write lost its CAS revision")
					}
				}
				_, _ = io.WriteString(w, `{"revision":4,"settings":{"input.enabled":true}}`)
			})
			store = storage
			seedSession(t, store, false, true)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var err error
			switch mode {
			case "schema":
				var schema PreferenceSchema
				schema, err = session.PreferenceSchema(ctx)
				if err == nil && schema.MaximumBytes != maxJSONBytes {
					t.Error("schema changed")
				}
			case "write":
				_, err = session.PutPreferences(ctx, Preferences{Revision: 3, Settings: map[string]prefs.AccountPreferenceValue{"input.enabled": prefs.AccountBoolean(true)}})
			default:
				_, err = session.Preferences(ctx)
			}
			want := error(nil)
			if mode == "twice-unauthorized" {
				want = Unauthorized
			}
			if mode == "foreign-login" {
				want = Cancelled
			}
			if err != want || calls.Load() != 2 || refreshes.Load() != 1 {
				t.Fatalf("preferences %s: %v, calls=%d refreshes=%d", mode, err, calls.Load(), refreshes.Load())
			}
		})
	}
}

func TestPreferenceCheckedWritesNeverRetryConflictsOrChangeIdentity(t *testing.T) {
	for _, mode := range []string{"conflict", "foreign-user", "same-user-relogin", "wrong-expected-user"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			var store *FileSessionStorage
			session, storage := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.URL.Path != "/v1/users/me/preferences" || r.Method != "PUT" {
					t.Error("checked preferences performed an extra operation")
				}
				if mode == "conflict" {
					w.Header().Set("Retry-After", "7")
					w.WriteHeader(409)
					_, _ = io.WriteString(w, `{"error":{"code":"revision_conflict"}}`)
					return
				}
				saved := syntheticSavedSession(t)
				id := uuid.NewV4()
				saved.SessionID = &id
				if mode == "foreign-user" {
					saved.Tokens.User.ID = "other-synthetic-user"
				}
				if err := store.Save(saved); err != nil {
					t.Error(err)
				}
				_, _ = io.WriteString(w, `{"revision":4,"settings":{}}`)
			})
			store = storage
			seedSession(t, store, false, true)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			user := "synthetic-user"
			if mode == "wrong-expected-user" {
				user = "other-synthetic-user"
			}
			_, err := session.PutPreferencesChecked(ctx, Preferences{Revision: 3, Settings: map[string]prefs.AccountPreferenceValue{}}, &user)
			failure, ok := err.(Failure)
			want := Cancelled
			if mode == "conflict" {
				want = Conflict
			}
			wantCalls := int32(1)
			if mode == "wrong-expected-user" {
				wantCalls = 0
			}
			if !ok || failure.Err != want || calls.Load() != wantCalls {
				t.Fatalf("checked write %s: %v, calls=%d", mode, err, calls.Load())
			}
			if mode == "conflict" && (failure.Status == nil || *failure.Status != 409 || failure.RetryAfterSeconds == nil || *failure.RetryAfterSeconds != 7) {
				t.Fatal("checked preference write lost detailed conflict metadata")
			}
		})
	}
}

func TestPreferenceWritesValidateBeforeCredentialsAndKeepGeneration(t *testing.T) {
	var calls atomic.Int32
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		t.Error("invalid or stale preference write reached HTTP")
		w.WriteHeader(500)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := session.PutPreferencesChecked(ctx, Preferences{Revision: -1}, nil)
	if failure, ok := err.(Failure); !ok || failure.Err != Invalid {
		t.Fatal("checked write requested credentials before validating", err)
	}
	_, err = session.PutPreferencesChecked(ctx, Preferences{Revision: 0, Settings: map[string]prefs.AccountPreferenceValue{"padding": prefs.AccountString(strings.Repeat("x", maxJSONBytes))}}, nil)
	if failure, ok := err.(Failure); !ok || failure.Code() != "account_too_large" {
		t.Fatal("checked write did not bound serialization before credentials", err)
	}
	original := seedSession(t, store, false, true)
	user, _, generation, err := session.CredentialsWithGeneration(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	saved := cloneSaved(original)
	id := uuid.NewV4()
	saved.SessionID = &id
	if err := store.Save(saved); err != nil {
		t.Fatal(err)
	}
	if _, err := session.PutPreferencesWithGeneration(ctx, Preferences{Revision: 3}, generation, user); err != Cancelled {
		t.Fatal("old preference merge survived same-user relogin", err)
	}
	if calls.Load() != 0 {
		t.Fatal("invalid preference write performed HTTP")
	}
}
