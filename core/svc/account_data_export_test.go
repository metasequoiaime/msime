package svc

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/account"
	"msime/core/base/sjson"
)

func TestAccountDataExportPublishesOnlyCompleteArchive(t *testing.T) {
	var archive bytes.Buffer
	zipWriter := zip.NewWriter(&archive)
	entry, err := zipWriter.Create("phrases.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(entry, "[]"); err != nil {
		t.Fatal(err)
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		body        []byte
		disposition string
		filename    string
		failure     string
		signOut     bool
	}{
		{name: "valid", body: archive.Bytes(), disposition: `attachment; filename="account-2026.zip"`, filename: "account-2026.zip"},
		{name: "suggested-name", body: archive.Bytes(), disposition: `attachment; filename="../other.zip"`, filename: "msime-data.zip"},
		{name: "truncated", body: archive.Bytes()[:archive.Len()-10], failure: "account_unavailable"},
		{name: "signed-out-during-export", body: archive.Bytes(), failure: "account_cancelled", signOut: true},
		{name: "rate-limited", failure: "account_rate_limited"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory, output := t.TempDir(), t.TempDir()
			seedPluginInstallAccount(t, directory)
			destination := filepath.Join(output, "导出")
			if err := os.WriteFile(destination, []byte("existing"), 0o600); err != nil {
				t.Fatal(err)
			}
			network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/data/export" ||
					r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) || r.Header.Get("Accept") != "application/zip" {
					t.Error("unexpected export request")
				}
				if tc.failure == "account_rate_limited" {
					w.Header().Set("Retry-After", "42")
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				if tc.signOut {
					if err := account.NewFileSessionStorage(directory, account.NativeLayout).Clear(); err != nil {
						t.Error(err)
					}
				}
				w.Header().Set("Content-Type", "Application/ZIP; version=1")
				w.Header().Set("Content-Disposition", tc.disposition)
				_, _ = w.Write(tc.body)
			})
			params, err := sjson.Marshal(map[string]any{
				"directory": directory, "action": map[string]string{"operation": "data_export", "destination": destination},
			})
			if err != nil {
				t.Fatal(err)
			}
			fallback := &accountRustRecorder{}
			response := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params},
				&Deps{Network: network, Rust: fallback})
			want := OK(map[string]any{"bytes": archive.Len(), "filename": tc.filename, "path": destination})
			contents := archive.Bytes()
			if tc.failure != "" {
				want = Err(tc.failure, nil)
				contents = []byte("existing")
			}
			if tc.failure == "account_rate_limited" {
				want = Err(tc.failure, map[string]int{"retry_after_seconds": 42})
			}
			if fallback.called || !bytes.Equal(response, want) {
				t.Fatalf("response=%s, want=%s, rust=%v", response, want, fallback.called)
			}
			data, err := os.ReadFile(destination)
			if err != nil || !bytes.Equal(data, contents) {
				t.Fatalf("unexpected export file, bytes=%d, err=%v", len(data), err)
			}
			files, err := os.ReadDir(output)
			if err != nil || len(files) != 1 {
				t.Fatalf("staged export remains, entries=%d, err=%v", len(files), err)
			}
		})
	}
}

func TestAccountDataExportWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := &accountRustRecorder{}
	params, err := sjson.Marshal(map[string]any{
		"directory": t.TempDir(),
		"action":    map[string]string{"operation": "data_export", "destination": filepath.Join(t.TempDir(), "export.zip")},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: params}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}
