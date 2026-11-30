package account

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
)

const desktopSyntheticSchema = `{"fields":{"input.schema":{"type":"string"},"input.learning":{"type":"boolean"}},"maximum_bytes":1048576,"update_mode":"replace","revision_required":true}`

func TestPreferenceDesktopUploadFiltersMergesAndGuardsLogin(t *testing.T) {
	for _, mode := range []string{"full", "single-scheme", "empty-schema", "conflict", "same-user-relogin", "other-user-login"} {
		t.Run(mode, func(t *testing.T) {
			var writes atomic.Int32
			var storage *FileSessionStorage
			session, actualStorage := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/v1/users/me/preferences/schema":
					if mode == "empty-schema" {
						_, _ = io.WriteString(w, `{"fields":{},"maximum_bytes":1048576,"update_mode":"replace","revision_required":true}`)
					} else {
						_, _ = io.WriteString(w, desktopSyntheticSchema)
					}
				case r.URL.Path == "/v1/users/me/preferences" && r.Method == "GET":
					if mode == "same-user-relogin" || mode == "other-user-login" {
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
					_, _ = io.WriteString(w, `{"revision":7,"settings":{"platform.ios.nine_key":true,"future.remote.setting":"preserved","input.schema":"wubi"}}`)
				case r.URL.Path == "/v1/users/me/preferences" && r.Method == "PUT":
					writes.Add(1)
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
					}
					var value Preferences
					if serde.Parse(body, &value) != nil || value.Revision != 7 {
						t.Error("desktop upload lost cloud CAS revision")
					}
					if flag, ok := value.Settings["platform.ios.nine_key"].Bool(); !ok || !flag {
						t.Error("desktop upload lost iOS settings")
					}
					if text, _ := value.Settings["future.remote.setting"].Text(); text != "preserved" {
						t.Error("desktop upload lost future settings")
					}
					wantScheme := "quanpin"
					if mode == "single-scheme" {
						wantScheme = "wubi"
					}
					if scheme, _ := value.Settings["input.schema"].Text(); scheme != wantScheme {
						t.Error("desktop upload changed edition filtering")
					}
					if len(value.Settings) != 4 {
						t.Error("desktop upload sent keys absent from server schema")
					}
					if mode == "conflict" {
						w.WriteHeader(409)
						_, _ = io.WriteString(w, `{"error":{"code":"revision_conflict"}}`)
						return
					}
					_, _ = io.WriteString(w, `{"revision":8,"settings":{"input.learning":true}}`)
				default:
					t.Error("unexpected desktop sync operation", r.Method, r.URL.Path)
					w.WriteHeader(500)
				}
			})
			storage = actualStorage
			seedSession(t, storage, false, true)
			store := prefs.NewPreferencesStore(t.TempDir())
			product := edition.Full()
			if mode == "single-scheme" {
				product = edition.ByID("wubi")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			value, err := session.UploadDesktopSettings(ctx, store, product)
			want := error(nil)
			expectedWrites := int32(1)
			switch mode {
			case "empty-schema":
				want = Unavailable
				expectedWrites = 0
			case "same-user-relogin", "other-user-login":
				want = Cancelled
				expectedWrites = 0
			case "conflict":
				want = Conflict
			}
			if err != want || writes.Load() != expectedWrites {
				t.Fatalf("desktop upload: %v, writes=%d", err, writes.Load())
			}
			if err == nil && value.Revision != 8 {
				t.Fatal("desktop upload lost server revision")
			}
		})
	}
}

func TestPreferenceDesktopPrepareKeepsCASUnknownFieldsAndCallerCloud(t *testing.T) {
	var calls atomic.Int32
	session, storage := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/users/me/preferences/schema" || r.Method != "GET" {
			t.Error("preparation performed unexpected network operation")
		}
		_, _ = io.WriteString(w, desktopSyntheticSchema)
	})
	seedSession(t, storage, false, true)
	directory := t.TempDir()
	store := prefs.NewPreferencesStore(directory)
	initial := prefs.DefaultPreferences()
	document, err := prefs.DocumentForDisk(1, 4, initial)
	if err != nil {
		t.Fatal(err)
	}
	document["preferences"].(map[string]any)["future_synthetic_option"] = "preserved"
	before, err := sjson.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "preferences.json")
	if err := os.WriteFile(path, before, 0600); err != nil {
		t.Fatal(err)
	}
	cloud := Preferences{Revision: 7, Settings: map[string]prefs.AccountPreferenceValue{"input.learning": prefs.AccountBoolean(false), "input.schema": prefs.AccountString("wubi")}}
	copyCloud := Preferences{Revision: cloud.Revision, Settings: map[string]prefs.AccountPreferenceValue{"input.learning": prefs.AccountBoolean(false), "input.schema": prefs.AccountString("wubi")}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// 错误账号先拒绝，既不请求字段表，也不访问本地偏好目录。
	if _, _, err := session.PrepareDesktopSettingsApply(ctx, prefs.NewPreferencesStore(filepath.Join(directory, "missing")), edition.Full(), "other-synthetic-user", cloud); err != Cancelled || calls.Load() != 0 {
		t.Fatal("foreign account was not rejected before I/O", err)
	}
	revision, applied, err := session.PrepareDesktopSettingsApply(ctx, store, edition.ByID("wubi"), "synthetic-user", cloud)
	if err != nil || revision != 4 || applied.Learning || applied.Scheme != initial.Scheme {
		t.Fatal("desktop preparation lost revision, setting or edition boundary", err, revision)
	}
	if !reflect.DeepEqual(cloud, copyCloud) {
		t.Fatal("desktop preparation filtered caller-owned cloud map")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("desktop preparation wrote local preferences", err)
	}
	saved, err := store.Save(revision, applied)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Revision != 5 {
		t.Fatal("desktop CAS revision changed")
	}
	if _, err := store.Save(revision, initial); err == nil {
		t.Fatal("stale desktop CAS unexpectedly succeeded")
	}
	after, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var written map[string]any
	if err := sjson.Unmarshal(after, &written); err != nil {
		t.Fatal(err)
	}
	if written["preferences"].(map[string]any)["future_synthetic_option"] != "preserved" {
		t.Fatal("desktop CAS lost newer-version preference")
	}
}

func TestPreferenceDesktopPrepareRejectsReloginAndStorageFailures(t *testing.T) {
	for _, mode := range []string{"same-user-relogin", "other-user-login", "storage"} {
		t.Run(mode, func(t *testing.T) {
			var storage *FileSessionStorage
			session, actualStorage := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if mode != "storage" {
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
				_, _ = io.WriteString(w, desktopSyntheticSchema)
			})
			storage = actualStorage
			seedSession(t, storage, false, true)
			directory := t.TempDir()
			if mode == "storage" {
				if err := os.WriteFile(filepath.Join(directory, "preferences.json"), []byte("invalid synthetic document"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _, err := session.PrepareDesktopSettingsApply(ctx, prefs.NewPreferencesStore(directory), edition.Full(), "synthetic-user", Preferences{Settings: map[string]prefs.AccountPreferenceValue{"input.learning": prefs.AccountBoolean(false)}})
			want := error(Cancelled)
			if mode == "storage" {
				want = Storage
			}
			if err != want {
				t.Fatal("desktop preparation accepted stale login or invalid local document", err)
			}
		})
	}
}
