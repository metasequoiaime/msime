package account

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/base/sjson"
)

var _ SessionStorage = (*AnonymousSessionStorage)(nil)

func TestAnonymousIdentityConcurrentPublication(t *testing.T) {
	for _, host := range []bool{false, true} {
		source := AnonymousIdentityInDirectory(filepath.Join(t.TempDir(), "account"))
		if host {
			backend, _, _ := hostStores(t, true, NativeLayout)
			source = AnonymousIdentityInStore(backend)
		}
		if exists, err := source.HasSaved(); err != nil || exists {
			t.Fatalf("read-only check created an identity: %v", err)
		}
		var workers sync.WaitGroup
		identities := make(chan AnonymousIdentity, 32)
		for range 32 {
			workers.Go(func() {
				identity, err := source.Ensure()
				if err != nil {
					t.Error(err)
				}
				identities <- identity
			})
		}
		workers.Wait()
		first := <-identities
		if !first.valid() {
			t.Fatal("generated identity violates the shared alphabet/length")
		}
		for range 31 {
			if identity := <-identities; identity.Subject != first.Subject || identity.Secret != first.Secret {
				t.Fatal("concurrent publishers created different identities")
			}
		}
		if saved, err := source.Saved(); err != nil || saved == nil || !reflect.DeepEqual(*saved, first) {
			t.Fatalf("winner was not preserved: %v", err)
		}
	}
}

func TestAnonymousCorruptIdentityIsNeverReplaced(t *testing.T) {
	valid := `{"subject":"msime-abcdefghijklmnop","secret":"` + strings.Repeat("a", 48) + `"}`
	for _, data := range []string{`{`, `{}`, strings.Replace(valid, "msime-", "other-", 1), strings.Replace(valid, "abcdefghijklmnop", "ABCDEFGHIJKLMNOP", 1), strings.Replace(valid, `"subject":`, `"subject":"discarded","subject":`, 1), strings.Repeat("x", maxSessionBytes+1)} {
		for _, host := range []bool{false, true} {
			directory := t.TempDir()
			files := NewFileSessionStorage(directory, NativeLayout)
			source := AnonymousIdentityInDirectory(directory)
			name := AnonymousAccountFile
			if host {
				backend, _, _ := hostStores(t, true, NativeLayout)
				files, name = backend.files, hostItemFile(StoreAnonymousIdentity)
				source = AnonymousIdentityInStore(backend)
			}
			if err := files.writePrivate(name, []byte(data)); err != nil {
				t.Fatal(err)
			}
			if _, err := source.Ensure(); err != Storage {
				t.Fatalf("corrupt identity silently replaced: %v", err)
			}
			if saved, err := os.ReadFile(filepath.Join(files.Directory(), name)); err != nil || string(saved) != data {
				t.Fatal("refusal changed the saved identity bytes")
			}
		}
	}
}

func TestAnonymousRegistrationKeepsIdentityAcrossFailure(t *testing.T) {
	for _, host := range []bool{false, true} {
		directory := t.TempDir()
		source := AnonymousIdentityInDirectory(directory)
		var sessionStore SessionStorage = NewAnonymousSessionStorage(directory)
		var backend *hostSessionFiles
		if host {
			var anonymous *HostSessionStorage
			backend, _, anonymous = hostStores(t, false, NativeLayout)
			source, sessionStore = AnonymousIdentityInStore(backend), anonymous
		}
		var requests atomic.Int32
		var reject atomic.Bool
		reject.Store(true)
		api, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			identity, err := source.Saved()
			if err != nil || identity == nil {
				t.Error("registration sent before identity publication")
				w.WriteHeader(500)
				return
			}
			data, _ := io.ReadAll(r.Body)
			var fields map[string]string
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Error(err)
			}
			switch r.URL.Path {
			case "/v1/auth/challenges":
				if fields["provider"] != "anonymous" || fields["target"] != identity.Subject || fields["purpose"] != "login" {
					t.Error("anonymous challenge lost the published subject")
				}
				_, _ = io.WriteString(w, `{"challenge_id":"synthetic-challenge","expires_in":300}`)
			case "/v1/auth/login":
				if fields["challenge_id"] != "synthetic-challenge" || fields["credential"] != identity.Secret {
					t.Error("anonymous login changed the published identity")
				}
				if reject.Load() {
					w.WriteHeader(503)
					return
				}
				_, _ = io.WriteString(w, syntheticTokensJSON())
			default:
				t.Error("unexpected anonymous registration request")
				w.WriteHeader(500)
			}
		})
		session := NewSession(api, sessionStore)
		if user, err := session.Status(); err != nil || user != nil {
			t.Fatal("unregistered anonymous session had a user")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ensure := func() error {
			if host {
				return EnsureAnonymousAccountIn(ctx, session, backend)
			}
			return EnsureAnonymousAccountWith(ctx, api, directory)
		}
		if err := ensure(); err != Unavailable {
			t.Fatalf("failed anonymous login: %v", err)
		}
		first, err := source.Saved()
		if err != nil || first == nil {
			t.Fatal("failed registration lost its identity")
		}
		reject.Store(false)
		if err := ensure(); err != nil {
			t.Fatal(err)
		}
		if saved, err := source.Saved(); err != nil || !reflect.DeepEqual(saved, first) {
			t.Fatal("retry registered a different identity")
		}
		if user, err := session.Status(); err != nil || user == nil || user.ID != "synthetic-user" {
			t.Fatalf("cached session did not observe registration: %v", err)
		}
		if err := ensure(); err != nil || requests.Load() != 4 {
			t.Fatalf("registered session still contacted the backend: %v, requests=%d", err, requests.Load())
		}
		if err := session.Forget(ctx); err != nil {
			t.Fatal(err)
		}
		if saved, err := source.Saved(); err != nil || !reflect.DeepEqual(saved, first) {
			t.Fatal("forget removed the reusable anonymous identity")
		}
		invalid := syntheticSavedSession(t)
		invalid.Tokens.TokenType = "invalid"
		if err := sessionStore.Save(invalid); err != nil {
			t.Fatal(err)
		}
		if err := ensure(); err != nil || requests.Load() != 6 {
			t.Fatalf("invalid saved session did not reauthenticate the same identity: %v", err)
		}
		if saved, err := source.Saved(); err != nil || !reflect.DeepEqual(saved, first) {
			t.Fatal("invalid-session recovery replaced the identity")
		}
	}
}

func TestAnonymousSessionKeepsItsStrictNativeDocument(t *testing.T) {
	store := NewAnonymousSessionStorage(t.TempDir())
	saved := syntheticSavedSession(t)
	if err := store.Save(saved); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(store.files.Directory(), AnonymousSessionFile))
	want, encodeError := encodeSession(NativeLayout, saved)
	if err != nil || encodeError != nil || !bytes.Equal(data, want) {
		t.Fatal("anonymous session changed its native bytes")
	}
	for _, body := range []string{
		strings.Replace(string(want), `"tokens":`, `"tokens":null,"tokens":`, 1),
		strings.Replace(string(want), `"expires_at_unix_ms":`, `"expires_at_unix_ms":0,"expires_at_unix_ms":`, 1),
		`{"tokens":` + syntheticTokensJSON() + `,"expiresAt":1}`,
	} {
		if err := store.files.writePrivate(AnonymousSessionFile, []byte(body)); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Load(); err != Storage {
			t.Fatalf("anonymous file adopted the login file's broader decoder: %v", err)
		}
	}
}

func TestAnonymousRegistrationDoesNotOverwriteAnAdoptedIdentity(t *testing.T) {
	directory := t.TempDir()
	store := NewAnonymousSessionStorage(directory)
	source := AnonymousIdentityInDirectory(directory)
	replacement := AnonymousIdentity{Subject: "msime-0123456789abcdef", Secret: strings.Repeat("b", 48)}
	replacementSession := syntheticSavedSession(t)
	replacementSession.ExpiresAtUnixMS = uint64(time.Now().UnixMilli()) + 900000
	replacementSession.Tokens.User.ID = "adopted-anonymous-user"
	api, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/challenges" {
			_, _ = io.WriteString(w, `{"challenge_id":"synthetic-challenge","expires_in":300}`)
			return
		}
		data, err := sjson.Marshal(replacement)
		if err != nil || store.files.writePrivate(AnonymousAccountFile, data) != nil || store.Save(replacementSession) != nil {
			t.Error("could not publish the competing synthetic identity/session")
			w.WriteHeader(500)
			return
		}
		_, _ = io.WriteString(w, syntheticTokensJSON())
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := EnsureAnonymousAccountWith(ctx, api, directory); err != nil {
		t.Fatal(err)
	}
	if current, err := source.Saved(); err != nil || current == nil || current.Subject != replacement.Subject || current.Secret != replacement.Secret {
		t.Fatal("registration replaced the adopted identity")
	}
	if current, err := store.Load(); err != nil || current == nil || current.Tokens.User.ID != replacementSession.Tokens.User.ID {
		t.Fatal("registration replaced the adopted session")
	}
}
