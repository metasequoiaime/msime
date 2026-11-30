package account

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSessionNonceChallengeRequiresTheBackendNonce(t *testing.T) {
	for _, nonce := range []string{``, `,"nonce":null`, `,"nonce":""`, `,"nonce":"synthetic-nonce"`, `,"nonce":123`} {
		session, _ := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/auth/challenges" {
				t.Error("unexpected nonce endpoint")
			}
			_, _ = io.WriteString(w, `{"challenge_id":"synthetic-challenge","expires_in":300`+nonce+`}`)
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, call := range []func(context.Context) (Challenge, error){session.AppleChallenge, session.GoogleIDTokenChallenge} {
			challenge, err := call(ctx)
			if nonce == `,"nonce":"synthetic-nonce"` {
				if err != nil || challenge.Nonce == nil || *challenge.Nonce != "synthetic-nonce" {
					t.Fatalf("valid nonce lost: %v", err)
				}
			} else if err != Unavailable {
				t.Fatalf("unusable nonce accepted: %v", err)
			}
		}
	}
}

func TestSessionGoogleCredentialShapesBeforeNetwork(t *testing.T) {
	var requests atomic.Int32
	session, _ := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = io.WriteString(w, syntheticTokensJSON())
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, credential := range []string{"", "contains space", "code\n", "合成授权码", strings.Repeat("a", 2049)} {
		if _, err := session.SignInGoogle(ctx, "synthetic-challenge", credential); err != Invalid {
			t.Fatalf("invalid Google code reached the backend: %v", err)
		}
	}
	for _, credential := range []string{"", "one", "one.two", "one.two.three.four", ".two.three", "one..three", "one.two.", "one.two.three=", "one.合成.three", strings.Repeat("a", 12000) + ".a.a"} {
		if _, err := session.SignInGoogleIDToken(ctx, "synthetic-challenge", credential); err != Invalid {
			t.Fatalf("invalid Google ID token reached the backend: %v", err)
		}
	}
	if requests.Load() != 0 {
		t.Fatal("invalid credentials sent a request")
	}
	for _, credential := range []string{"synthetic-code~._-", strings.Repeat("a", 2048)} {
		if _, err := session.SignInGoogle(ctx, "synthetic-challenge", credential); err != nil {
			t.Fatal(err)
		}
	}
	// 原合同只检查字符形状，不要求每一段单独是规范 base64；不能在迁移时额外解码拒绝。
	for _, credential := range []string{"a.b.c", "A_-._b-.c_", strings.Repeat("a", 11996) + ".b.c"} {
		if _, err := session.SignInGoogleIDToken(ctx, "synthetic-challenge", credential); err != nil {
			t.Fatal(err)
		}
	}
	if requests.Load() != 5 {
		t.Fatal("credential limits changed")
	}
}
