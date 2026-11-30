package account

import (
	"context"
	"io"
	"math"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestSessionCurrentIdentityTracksSameUserRelogin(t *testing.T) {
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, syntheticTokensJSON()) })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	identity := func() *SessionIdentity {
		var saved *SessionIdentity
		if err := session.WithCurrentIdentity(func(current *SessionIdentity) error { saved = current; return nil }); err != nil {
			t.Fatal(err)
		}
		return saved
	}
	if identity() != nil {
		t.Fatal("new session had an identity")
	}
	seedSession(t, store, false, true)
	before := identity()
	if before == nil || before.UserID != "synthetic-user" {
		t.Fatal("current identity lost the stored user")
	}
	if _, err := session.SignIn(ctx, "synthetic-challenge", "123456"); err != nil {
		t.Fatal(err)
	}
	after := identity()
	if after == nil || after.UserID != before.UserID || after.Generation == before.Generation {
		t.Fatal("same-user login did not change its identity generation")
	}
	if err := session.Forget(ctx); err != nil || identity() != nil {
		t.Fatalf("forget retained the current identity: %v", err)
	}
}

func TestSessionTerminalGenerationRefusesLoginButAllowsForget(t *testing.T) {
	var requests atomic.Int32
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(500) })
	seedSession(t, store, false, true)
	if _, err := session.Status(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	session.state.generation = math.MaxUint64 - 1
	if _, err := session.SignIn(ctx, "synthetic-challenge", "123456"); err != Unavailable {
		t.Fatal("exhausted generation issued another login")
	}
	session.state.generation = math.MaxUint64
	rejected := syntheticSavedSession(t).Tokens.AccessToken
	if _, err := session.AccessToken(ctx, &rejected); err != Unavailable || requests.Load() != 0 {
		t.Fatal("terminal generation issued a refresh")
	}
	if err := session.Forget(ctx); err != nil || session.state.generation != math.MaxUint64 {
		t.Fatalf("terminal generation prevented logout or wrapped: %v", err)
	}
	if saved, err := store.Load(); err != nil || saved != nil {
		t.Fatal("terminal forget retained the session")
	}
}

func TestSessionDeleteCleanupRunsAfterLocalRemoval(t *testing.T) {
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	seedSession(t, store, false, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	called := false
	if err := session.DeleteAccountWithCleanup(ctx, func(owner *string) {
		called = true
		if owner == nil || *owner != "synthetic-user" {
			t.Error("delete cleanup lost the previous owner")
		}
		if saved, err := store.Load(); err != nil || saved != nil {
			t.Error("delete cleanup ran before removing the local session")
		}
	}); err != nil || !called {
		t.Fatalf("delete cleanup: %v", err)
	}
}
