package svc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/base/sjson"
)

func sessionAdoptSaved(user, refresh string, expiry time.Time) account.SavedSession {
	return account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat(refresh, 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: user, DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(expiry.UnixMilli()),
	}
}

func sessionAdoptRequest(directory, path, item, from string, identityPath string) []byte {
	action := map[string]any{"operation": "session_adopt", "item": item, "from": from}
	if path != "" {
		action["path"] = path
	}
	if identityPath != "" {
		action["identity_path"] = identityPath
	}
	actionJSON, err := sjson.Marshal(action)
	if err != nil {
		panic(err)
	}
	directoryJSON, err := sjson.Marshal(directory)
	if err != nil {
		panic(err)
	}
	return []byte(`{"directory":` + string(directoryJSON) + `,"action":` + string(actionJSON) + `}`)
}

func TestAccountSessionAdoptAccountAndClearUseGo(t *testing.T) {
	root := t.TempDir()
	published := filepath.Join(root, "published")
	current := filepath.Join(root, "current")
	publishedStore := account.NewFileSessionStorage(published, account.NativeLayout)
	if err := publishedStore.Save(sessionAdoptSaved("synthetic-published", "c", time.Now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	path := filepath.Join(published, account.AccountSessionFile)
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: sessionAdoptRequest(current, path, "account", "settings", "")}, &Deps{Rust: fallback})
	if string(raw) != `{"ok":true,"value":{"outcome":"adopted"}}` || fallback.called {
		t.Fatalf("adopt response=%s rust=%v", raw, fallback.called)
	}
	if saved, err := account.NewFileSessionStorage(current, account.NativeLayout).Load(); err != nil || saved == nil || saved.Tokens.User.ID != "synthetic-published" {
		t.Fatalf("adopted session=%#v err=%v", saved, err)
	}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: sessionAdoptRequest(current, path, "account", "settings", "")}, &Deps{Rust: fallback})
	if string(raw) != `{"ok":true,"value":{"outcome":"unchanged"}}` {
		t.Fatalf("repeat response=%s", raw)
	}
	raw = accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: sessionAdoptRequest(current, "", "account", "settings", "")}, &Deps{Rust: fallback})
	if string(raw) != `{"ok":true,"value":{"outcome":"cleared"}}` {
		t.Fatalf("clear response=%s", raw)
	}
	if saved, err := account.NewFileSessionStorage(current, account.NativeLayout).Load(); err != nil || saved != nil {
		t.Fatalf("cleared session=%#v err=%v", saved, err)
	}
}

func TestAccountSessionAdoptUnreadableLocalReportsStateWithoutRust(t *testing.T) {
	root := t.TempDir()
	published := filepath.Join(root, "published")
	current := filepath.Join(root, "current")
	if err := account.NewFileSessionStorage(published, account.NativeLayout).Save(sessionAdoptSaved("synthetic-user", "c", time.Now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(current, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(current, account.AccountSessionFile)
	if err := os.WriteFile(path, []byte("not a session"), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: sessionAdoptRequest(current, filepath.Join(published, account.AccountSessionFile), "account", "keyboard", "")}, &Deps{Rust: fallback})
	if string(raw) != `{"ok":true,"value":{"local_unreadable":true,"outcome":"unchanged"}}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
}

func TestAccountSessionAdoptAnonymousIdentityFollowsSession(t *testing.T) {
	root := t.TempDir()
	published := filepath.Join(root, "published")
	current := filepath.Join(root, "current")
	if err := account.NewAnonymousSessionStorage(published).Save(sessionAdoptSaved("msime-keyboard00000000", "c", time.Now().Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	identity := account.AnonymousIdentity{Subject: "msime-keyboard00000000", Secret: strings.Repeat("k", 48)}
	identityBytes, err := sjson.Marshal(identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(published, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(published, account.AnonymousAccountFile), identityBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	localIdentity := account.AnonymousIdentity{Subject: "msime-settings00000000", Secret: strings.Repeat("s", 48)}
	localBytes, err := sjson.Marshal(localIdentity)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(current, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(current, account.AnonymousAccountFile), localBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{Ctx: context.Background(), Method: "account", Params: sessionAdoptRequest(current, filepath.Join(published, account.AnonymousSessionFile), "anonymous", "keyboard", filepath.Join(published, account.AnonymousAccountFile))}, &Deps{Rust: fallback})
	if string(raw) != `{"ok":true,"value":{"outcome":"adopted"}}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
	got, err := os.ReadFile(filepath.Join(current, account.AnonymousAccountFile))
	if err != nil || string(got) != string(identityBytes) {
		t.Fatalf("identity=%s err=%v", got, err)
	}
}
