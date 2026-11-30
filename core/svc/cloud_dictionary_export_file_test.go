package svc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/wire"
)

func TestCloudDictionaryExportFileUsesGoAndPublishesOnlyValidatedBytes(t *testing.T) {
	const contents = "合成词条\t测试\n"
	for _, mode := range []string{"success", "bad body", "account changed", "bad destination"} {
		t.Run(mode, func(t *testing.T) {
			directory, legacy, output := t.TempDir(), t.TempDir(), t.TempDir()
			staging := filepath.Join(output, "scratch")
			destination := filepath.Join(output, "saved.tsv")
			if err := os.WriteFile(destination, []byte("existing"), 0o600); err != nil {
				t.Fatal(err)
			}
			stale := filepath.Join(output, ".msime-export-stale")
			if err := os.WriteFile(stale, []byte("stale"), 0o600); err != nil {
				t.Fatal(err)
			}
			expired := time.Now().Add(-2 * time.Hour)
			if err := os.Chtimes(stale, expired, expired); err != nil {
				t.Fatal(err)
			}
			legacyStore := account.NewFileSessionStorage(legacy, account.NativeLayout)
			if err := legacyStore.Save(account.SavedSession{
				Tokens: account.Tokens{
					AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
					User: account.User{ID: "synthetic-user"},
				},
				ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
			}); err != nil {
				t.Fatal(err)
			}
			network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
				if mode == "bad destination" || r.Method != http.MethodGet ||
					r.URL.RequestURI() != "/v1/users/me/dictionaries/wubi/export?format=windows" ||
					r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) ||
					r.Header.Get("Accept") != "text/plain" {
					t.Errorf("unexpected export request: %s %s", r.Method, r.URL.RequestURI())
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if mode == "account changed" {
					if err := account.NewFileSessionStorage(directory, account.NativeLayout).Clear(); err != nil {
						t.Error(err)
					}
				}
				body := contents
				if mode == "bad body" {
					body += "\x00"
				}
				_, _ = io.WriteString(w, body)
			})
			fallback := &remainingRustFake{}
			c := wire.New(wire.Options{})
			defer c.Close()
			cloudDictionaryRegister(c, &Deps{Network: network, Rust: fallback})
			target := destination
			if mode == "bad destination" {
				target = filepath.Join(output, "missing", "saved.tsv")
			}
			params := fmt.Appendf(nil, `{"directory":%q,"legacy_directory":%q,"snapshot_directory":%q,"options":null,"action":{"operation":"export_file","kind":"wubi","format":"windows","path":%q}}`, directory, legacy, staging, target)
			raw, err := c.Call(context.Background(), "cloud_dictionary", params)
			if err != nil || fallback.called("cloud_dictionary") {
				t.Fatalf("export response=%s, err=%v, Rust=%t", raw, err, fallback.called("cloud_dictionary"))
			}
			envelope, err := wire.ParseEnvelope(raw)
			if err != nil {
				t.Fatal(err)
			}
			expected := "existing"
			if mode == "success" {
				var result account.CloudDictionaryExport
				if !envelope.OK || json.Unmarshal(envelope.Value, &result) != nil ||
					result.Path != destination || result.Filename != "dictionary-wubi.tsv" || result.Bytes != int64(len(contents)) {
					t.Fatalf("wrong export receipt: %s", raw)
				}
				expected = contents
				if _, err := os.Stat(stale); !os.IsNotExist(err) {
					t.Fatalf("stale export remains: %v", err)
				}
			} else {
				want := map[string]string{"bad body": "account_unavailable", "account changed": "account_cancelled", "bad destination": "account_invalid"}[mode]
				if envelope.Err == nil || envelope.Err.Code != want {
					t.Fatalf("expected %s, got %s", want, raw)
				}
			}
			actual, err := os.ReadFile(destination)
			if err != nil || string(actual) != expected {
				t.Fatalf("wrong destination contents: %q, err=%v", actual, err)
			}
			if files, err := os.ReadDir(staging); !os.IsNotExist(err) && (err != nil || len(files) != 0) {
				t.Fatalf("staging files were left behind: %v, err=%v", files, err)
			}
		})
	}
}

func TestCloudDictionaryExportFileRejectsMissingStageAndExtraFields(t *testing.T) {
	directory := t.TempDir()
	destination := filepath.Join(directory, "saved.tsv")
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Rust: fallback})
	for _, input := range []string{
		fmt.Sprintf(`{"directory":%q,"action":{"operation":"export_file","kind":"pinyin","format":"standard","path":%q}}`, directory, destination),
		fmt.Sprintf(`{"directory":%q,"snapshot_directory":%q,"action":{"operation":"export_file","kind":"pinyin","format":"standard","path":%q,"extra":true}}`, directory, directory, destination),
	} {
		raw, err := c.Call(context.Background(), "cloud_dictionary", []byte(input))
		if fallback.called("cloud_dictionary") || string(raw) != `{"error":"invalid_cloud_dictionary","ok":false}` || err != nil {
			t.Fatalf("invalid request response=%s, err=%v", raw, err)
		}
	}
}
