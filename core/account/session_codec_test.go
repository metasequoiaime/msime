package account

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestFileSessionStoreEmptyUserStringsRemainDistinctFromMissing(t *testing.T) {
	for _, layout := range []SessionFileLayout{NativeLayout, AppleLayout} {
		for _, present := range []bool{false, true} {
			store := NewFileSessionStorage(t.TempDir(), layout)
			saved := syntheticSavedSession(t)
			saved.Tokens.User.Email, saved.Tokens.User.AvatarURL = nil, nil
			empty := ""
			if present {
				saved.Tokens.User.Email, saved.Tokens.User.AvatarURL = &empty, &empty
			}
			if err := store.Save(saved); err != nil {
				t.Fatal(err)
			}
			loaded, err := store.Load()
			if err != nil || loaded == nil {
				t.Fatal("optional user fields did not reload", err)
			}
			for _, value := range []*string{loaded.Tokens.User.Email, loaded.Tokens.User.AvatarURL} {
				if (value != nil) != present || value != nil && *value != "" {
					t.Fatal("empty optional string became missing, or the reverse")
				}
			}
			encoded, err := encodeSession(layout, saved)
			if err != nil {
				t.Fatal(err)
			}
			user := goldenJSONValue(t, encoded).(map[string]any)["tokens"].(map[string]any)["user"].(map[string]any)
			for _, key := range []string{"email", "avatar_url"} {
				value, exists := user[key]
				if exists != present || exists && value != "" {
					t.Fatal("optional user string wire presence changed", key)
				}
			}
		}
	}
}

func TestSessionLayoutsSharedContract(t *testing.T) {
	data, err := os.ReadFile("../../shared/contracts/account-session-layouts/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Cases []struct {
			Name, Layout, Document, Error string
			RustWrites                    bool   `json:"rust_writes"`
			NowUnixMS                     uint64 `json:"now_unix_ms"`
			Session                       json.RawMessage
			ExpiresInAt                   []struct {
				NowUnixMS uint64 `json:"now_unix_ms"`
				ExpiresIn uint64 `json:"expires_in"`
			} `json:"expires_in_at"`
		}
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	if len(contract.Cases) != 8 {
		t.Fatalf("incomplete session contract: %d", len(contract.Cases))
	}
	for _, c := range contract.Cases {
		t.Run(c.Name, func(t *testing.T) {
			saved, err := decodeSessionAt([]byte(c.Document), c.NowUnixMS)
			if c.Error != "" {
				if err != Storage || Storage.Code() != c.Error {
					t.Fatalf("expected storage refusal: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := validateTokens(saved.Tokens); err != nil {
				t.Fatal(err)
			}
			encoded, err := encodeSession(NativeLayout, saved)
			if err != nil {
				t.Fatal(err)
			}
			want := goldenJSONValue(t, c.Session).(map[string]any)
			if want["session_id"] == nil {
				delete(want, "session_id")
			}
			if !reflect.DeepEqual(goldenJSONValue(t, encoded), want) {
				t.Fatalf("got %s; want %s", encoded, c.Session)
			}
			for _, later := range c.ExpiresInAt {
				saved, err := decodeSessionAt([]byte(c.Document), later.NowUnixMS)
				if err != nil || saved.Tokens.ExpiresIn != later.ExpiresIn {
					t.Fatalf("remaining expiry: %v, %d", err, saved.Tokens.ExpiresIn)
				}
			}
			if c.RustWrites {
				layout := NativeLayout
				if c.Layout == "apple" {
					layout = AppleLayout
				}
				encoded, err := encodeSession(layout, saved)
				if err != nil || string(encoded) != c.Document {
					t.Fatalf("storage bytes differ: %v\nGo: %s\nRust: %s", err, encoded, c.Document)
				}
			}
		})
	}
}

func TestStoredSessionDecodingAndUUIDForms(t *testing.T) {
	const id = "0f8fad5b-d9cb-469f-a165-70867728950e"
	for _, encodedID := range []string{`"` + id + `"`, `"` + strings.ToUpper(id) + `"`, `"{` + id + `}"`, `"urn:uuid:` + id + `"`, `"UrN:UuId:` + id + `"`, `"` + strings.ReplaceAll(id, "-", "") + `"`} {
		body := `{"tokens":` + syntheticTokensJSON() + `,"expires_at_unix_ms":1,"session_id":` + encodedID + `}`
		saved, err := decodeSessionAt([]byte(body), 0)
		if err != nil || saved.SessionID == nil || saved.SessionID.String() != id {
			t.Errorf("%s: %v", encodedID, err)
		}
	}
	for _, encodedID := range []string{`"bad"`, `0`, `{}`, `[]`, `[15,143,173,91,217,203,70,159,161,101,112,134,119,40,149,14]`, `[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,256]`, `[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0]`} {
		body := `{"tokens":` + syntheticTokensJSON() + `,"expires_at_unix_ms":1,"session_id":` + encodedID + `}`
		if _, err := decodeSessionAt([]byte(body), 0); err != Storage {
			t.Errorf("accepted ID %s: %v", encodedID, err)
		}
	}
	// 存储先读 Value，重复的已知字段也保留最后一个；HTTP 合同仍拒绝同样的重复字段。
	body := `{"tokens":` + strings.Replace(syntheticTokensJSON(), `"token_type":"Bearer"`, `"token_type":"bad","token_type":"Bearer"`, 1) + `,"expires_at_unix_ms":0,"expires_at_unix_ms":1}`
	saved, err := decodeSessionAt([]byte(body), 0)
	if err != nil || saved.ExpiresAtUnixMS != 1 || validateTokens(saved.Tokens) != nil {
		t.Fatalf("Value duplicate semantics: %v", err)
	}
	for _, body := range []string{`{"tokens":null,"access_token":"x","expires_at":1}`, `{"tokens":` + syntheticTokensJSON() + `,"expires_at_unix_ms":1,"expiresAt":null}`, `{"tokens":` + syntheticTokensJSON() + `,"expiresAt":-978307201}`, `{"tokens":` + syntheticTokensJSON() + `,"expiresAt":1e308}`} {
		if _, err := decodeSessionAt([]byte(body), 0); err != Storage {
			t.Errorf("accepted invalid layout: %v", err)
		}
	}
	if flatExpiresIn(math.MaxUint64, 0) != math.MaxUint64/1000 || flatExpiresIn(0, math.MaxUint64) != 1 {
		t.Fatal("flat session saturating expiry changed")
	}
}
