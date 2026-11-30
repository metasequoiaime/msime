package svc

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/wire"
)

func TestCloudDictionarySnapshotExportFile(t *testing.T) {
	header := `{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":7}` + "\n"
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(header)))
	backup := header + fmt.Sprintf(`{"type":"footer","records":1,"sha256":%q}`+"\n", hash)
	for _, test := range []struct {
		name string
		code string
	}{
		{name: "有效备份"},
		{name: "摘要不符", code: "account_invalid"},
		{name: "下载截断", code: "account_unavailable"},
		{name: "超过上限", code: "account_unavailable"},
		{name: "下载途中退出", code: "account_cancelled"},
		{name: "未登录", code: "account_unauthorized"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			directory, staging := filepath.Join(root, "account"), filepath.Join(root, "staging")
			destination := filepath.Join(root, "backup.ndjson")
			if err := os.WriteFile(destination, []byte("original"), 0o600); err != nil {
				t.Fatal(err)
			}
			store := account.NewFileSessionStorage(directory, account.NativeLayout)
			if test.name != "未登录" {
				if err := store.Save(account.SavedSession{
					Tokens: account.Tokens{
						AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600,
						User: account.User{ID: "synthetic-user"},
					},
					ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
				}); err != nil {
					t.Fatal(err)
				}
			}
			network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
				if test.name == "未登录" || r.Method != http.MethodGet || r.URL.RequestURI() != "/v1/users/me/dictionary/snapshot" ||
					r.Header.Get("Accept") != "application/x-ndjson" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
					t.Errorf("unexpected snapshot request: %s %s", r.Method, r.URL.RequestURI())
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				switch test.name {
				case "摘要不符":
					_, _ = io.WriteString(w, strings.Replace(backup, `"revision":7`, `"revision":8`, 1))
				case "下载截断":
					w.Header().Set("Content-Length", strconv.Itoa(len(backup)+1))
					_, _ = io.WriteString(w, backup)
				case "超过上限":
					w.Header().Set("Content-Length", strconv.Itoa(account.MaxDictionarySnapshotBytes+1))
					w.WriteHeader(http.StatusOK)
				case "下载途中退出":
					if err := store.Clear(); err != nil {
						t.Error(err)
					}
					_, _ = io.WriteString(w, backup)
				default:
					_, _ = io.WriteString(w, backup)
				}
			})
			fallback := &remainingRustFake{}
			c := wire.New(wire.Options{})
			defer c.Close()
			cloudDictionaryRegister(c, &Deps{Network: network, Rust: fallback})
			params := fmt.Appendf(nil, `{"directory":%q,"snapshot_directory":%q,"options":null,"action":{"operation":"snapshot_export_file","path":%q}}`, directory, staging, destination)
			raw, err := c.Call(context.Background(), "cloud_dictionary", params)
			if err != nil || fallback.called("cloud_dictionary") {
				t.Fatalf("export response=%s, err=%v, Rust=%t", raw, err, fallback.called("cloud_dictionary"))
			}
			envelope, err := wire.ParseEnvelope(raw)
			if err != nil {
				t.Fatal(err)
			}
			wantContents := "original"
			if test.code != "" {
				if envelope.Err == nil || envelope.Err.Code != test.code {
					t.Fatalf("expected %s, got %s", test.code, raw)
				}
			} else {
				wantContents = backup
				value, err := json.Marshal(map[string]any{
					"path": destination, "filename": "msime-dictionary-snapshot.ndjson",
					"snapshot": map[string]any{
						"cloudRevision": 7, "sha256": hash, "bytes": len(backup), "records": 1,
						"entries": 0, "overlays": 0, "positions": 0, "selections": 0,
					},
				})
				if err != nil || !envelope.OK || string(envelope.Value) != string(value) {
					t.Fatalf("wrong receipt: %s, expected %s, err=%v", raw, value, err)
				}
			}
			actual, err := os.ReadFile(destination)
			if err != nil || string(actual) != wantContents {
				t.Fatalf("wrong contents: %q, err=%v", actual, err)
			}
			if files, err := os.ReadDir(staging); err != nil || len(files) != 0 {
				t.Fatalf("staging files left behind: %v, err=%v", files, err)
			}
		})
	}
}

func TestCloudDictionarySnapshotExportFileRejectsInvalidActionWithoutRust(t *testing.T) {
	directory := t.TempDir()
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Rust: fallback})
	for _, input := range []string{
		fmt.Sprintf(`{"directory":%q,"action":{"operation":"snapshot_export_file","path":%q}}`, directory, filepath.Join(directory, "backup.ndjson")),
		fmt.Sprintf(`{"directory":%q,"snapshot_directory":%q,"action":{"operation":"snapshot_export_file","path":"relative"}}`, directory, directory),
		fmt.Sprintf(`{"directory":%q,"snapshot_directory":%q,"action":{"operation":"snapshot_export_file","path":%q,"format":"standard"}}`, directory, directory, filepath.Join(directory, "backup.ndjson")),
	} {
		raw, err := c.Call(context.Background(), "cloud_dictionary", []byte(input))
		if fallback.called("cloud_dictionary") || string(raw) != `{"error":"invalid_cloud_dictionary","ok":false}` || err != nil {
			t.Fatalf("invalid request response=%s, err=%v", raw, err)
		}
	}
}
