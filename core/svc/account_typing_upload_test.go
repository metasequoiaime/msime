package svc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/netx"
	"uuid"
)

func TestAccountTypingUploadStatusUsesGoWithoutNetwork(t *testing.T) {
	accountDirectory := t.TempDir()
	statisticsDirectory := t.TempDir()
	if response := typingStatisticsSetUploadEnabled(statisticsDirectory, true); string(response) != `{"ok":true,"value":{"enabled":true,"lastUploadMs":null}}` {
		t.Fatalf("enable upload = %s", response)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + accountDirectory + `","action":{"operation":"typing_upload_status","statistics_directory":"` + statisticsDirectory + `"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":{"enabled":true,"last_upload_ms":null,"signed_in":false}}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountTypingUploadStatusReportsSignedInSession(t *testing.T) {
	accountDirectory := t.TempDir()
	statisticsDirectory := t.TempDir()
	if err := account.NewFileSessionStorage(accountDirectory, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + accountDirectory + `","action":{"operation":"typing_upload_status","statistics_directory":"` + statisticsDirectory + `"}}`),
	}, &Deps{})
	if string(raw) != `{"ok":true,"value":{"enabled":false,"last_upload_ms":null,"signed_in":true}}` {
		t.Fatalf("response=%s", raw)
	}
}

func TestAccountTypingUploadStatusUsesGoWithNetwork(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	statisticsDirectory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"typing_upload_status","statistics_directory":"` + statisticsDirectory + `"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":{"enabled":false,"last_upload_ms":null,"signed_in":false}}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountTypingUploadStatusRejectsInvalidStatisticsDirectory(t *testing.T) {
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"typing_upload_status","statistics_directory":"relative"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountTypingUploadStatusUsesGoForSessionStore(t *testing.T) {
	statisticsDirectory := t.TempDir()
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), fallback, 7)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{
		SessionID:       &id,
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    900,
			User:         account.User{ID: "synthetic-user"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"session_store":7,"action":{"operation":"typing_upload_status","statistics_directory":"` + statisticsDirectory + `"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":{"enabled":false,"last_upload_ms":null,"signed_in":true}}` || !fallback.called("session_store") || fallback.called("account_access_token") || fallback.called("account") {
		t.Fatalf("response=%s, rust=%v", raw, fallback.calls)
	}
}

func TestAccountTypingUploadWithoutLoginUsesGoState(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	statisticsDirectory := t.TempDir()
	if response := typingStatisticsSetUploadEnabled(statisticsDirectory, true); string(response) != `{"ok":true,"value":{"enabled":true,"lastUploadMs":null}}` {
		t.Fatalf("enable upload = %s", response)
	}
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"typing_upload","statistics_directory":"` + statisticsDirectory + `","day":"2026-11-30","platform":"macos"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":{"enabled":true,"last_upload_ms":null,"signed_in":false}}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountTypingUploadSetRequiresLoginBeforeChangingState(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	statisticsDirectory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"typing_upload_set","statistics_directory":"` + statisticsDirectory + `","enabled":true,"day":"2026-11-30","platform":"macos"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unauthorized","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(statisticsDirectory, typingStatisticsUploadStateFile)); !os.IsNotExist(err) {
		t.Fatalf("state changed before login check: %v", err)
	}
}

func TestAccountTypingUploadSetWithoutNetworkDoesNotCallRust(t *testing.T) {
	statisticsDirectory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"typing_upload_set","statistics_directory":"` + statisticsDirectory + `","enabled":true,"day":"2026-11-30","platform":"macos"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountTypingUploadWithoutNetworkDoesNotCallRust(t *testing.T) {
	statisticsDirectory := t.TempDir()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","action":{"operation":"typing_upload","statistics_directory":"` + statisticsDirectory + `","day":"2026-11-30","platform":"macos"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyTypingUploadStatusUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	statisticsDirectory := t.TempDir()
	network := netx.NewService(netx.Options{})
	defer network.Close()
	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"typing_upload_status","statistics_directory":"` + statisticsDirectory + `"}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"ok":true,"value":{"enabled":false,"last_upload_ms":null,"signed_in":false}}` || fallback.called {
		t.Fatalf("legacy typing upload status = %s, rust=%v", raw, fallback.called)
	}
}

func TestAccountLegacyTypingUploadWithoutNetworkUsesGoBoundaries(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	seedPluginInstallAccount(t, legacy)
	statisticsDirectory := t.TempDir()
	for _, test := range []struct {
		action string
		want   string
	}{
		{action: `{"operation":"typing_upload_status","statistics_directory":"` + statisticsDirectory + `"}`, want: `{"ok":true,"value":{"enabled":false,"last_upload_ms":null,"signed_in":true}}`},
		{action: `{"operation":"typing_upload_set","statistics_directory":"` + statisticsDirectory + `","enabled":false,"day":"2026-11-30","platform":"macos"}`, want: `{"error":"account_unavailable","ok":false}`},
		{action: `{"operation":"typing_upload","statistics_directory":"` + statisticsDirectory + `","day":"2026-11-30","platform":"macos"}`, want: `{"error":"account_unavailable","ok":false}`},
	} {
		fallback := &accountRustRecorder{}
		raw := accountRequestCall(&Request{
			Ctx:    context.Background(),
			Method: "account",
			Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":` + test.action + `}`),
		}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		if string(raw) != test.want || fallback.called {
			t.Fatalf("action=%s response=%s want=%s rust=%v", test.action, raw, test.want, fallback.called)
		}
	}
	if _, err := account.NewFileSessionStorage(directory, account.NativeLayout).Load(); err != nil {
		t.Fatalf("adopted session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy session remains: %v", err)
	}

	fallback := &accountRustRecorder{}
	raw := accountRequestCall(&Request{
		Ctx:    context.Background(),
		Method: "account",
		Params: []byte(`{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","action":{"operation":"typing_upload_set","statistics_directory":"` + statisticsDirectory + `","enabled":true,"day":"bad","platform":"macos"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	if string(raw) != `{"error":"account_invalid","ok":false}` || fallback.called {
		t.Fatalf("invalid response=%s rust=%v", raw, fallback.called)
	}
}
