package account

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/base/weburl"
)

type googleTestBackend struct {
	challenges    atomic.Int32
	logins        atomic.Int32
	codes         chan string
	authorization func(string, string) string
	expires       uint64
}

func googleSessionFixture(t *testing.T, customize func(*googleTestBackend)) (*Session, *FileSessionStorage, *googleTestBackend) {
	t.Helper()
	backend := &googleTestBackend{codes: make(chan string, 8), expires: 600}
	backend.authorization = func(target, state string) string {
		return "https://accounts.google.com/o/oauth2/v2/auth?" + url.Values{"redirect_uri": {target}, "state": {state}}.Encode()
	}
	if customize != nil {
		customize(backend)
	}
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		var fields map[string]string
		if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		switch r.URL.Path {
		case "/v1/auth/challenges":
			number := backend.challenges.Add(1)
			if fields["provider"] != "google" || !validGoogleLoopbackTarget(fields["target"]) || fields["purpose"] != "login" {
				t.Error("Google browser challenge changed its target or provider")
			}
			state := fmt.Sprintf("synthetic-state-%d", number)
			_ = json.NewEncoder(w).Encode(map[string]any{"challenge_id": "synthetic-challenge", "expires_in": backend.expires, "authorization_url": backend.authorization(fields["target"], state)})
		case "/v1/auth/login":
			backend.logins.Add(1)
			if fields["challenge_id"] != "synthetic-challenge" {
				t.Error("Google callback lost its backend challenge")
			}
			backend.codes <- fields["credential"]
			_, _ = io.WriteString(w, syntheticTokensJSON())
		default:
			t.Error("unexpected Google sign-in request")
			w.WriteHeader(500)
		}
	})
	return session, store, backend
}

func googleBrowserParameters(value string) (string, string, error) {
	parsed, err := weburl.Parse(value)
	if err != nil {
		return "", "", err
	}
	targets, states := parsed.QueryValues("redirect_uri"), parsed.QueryValues("state")
	if len(targets) != 1 || len(states) != 1 {
		return "", "", Unavailable
	}
	return targets[0], states[0], nil
}

func googleBrowserRequest(t *testing.T, target, path string) (*http.Response, string, error) {
	t.Helper()
	transport := &http.Transport{Proxy: nil, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	response, err := client.Get(strings.TrimSuffix(target, "/callback") + path)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 32*1024))
	return response, string(body), err
}

func TestGoogleBrowserSignInWaitsForMatchingStateAndPersists(t *testing.T) {
	session, store, backend := googleSessionFixture(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var callbackTarget string
	user, err := session.SignInGoogleWithBrowser(ctx, func(value string) error {
		target, state, err := googleBrowserParameters(value)
		if err != nil {
			return err
		}
		callbackTarget = target
		for _, path := range []string{"/favicon.ico", "/callback?state=forged&code=discarded", "/callback?state=" + state + "&state=" + state + "&code=discarded"} {
			response, _, err := googleBrowserRequest(t, target, path)
			if err != nil || response.StatusCode != 404 {
				t.Errorf("stray callback was not ignored: %v", err)
				return Unavailable
			}
		}
		response, body, err := googleBrowserRequest(t, target, "/callback?state="+state+"&code=4%2F0Asynthetic-code")
		if err != nil {
			return err
		}
		if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/html; charset=utf-8" || response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("Referrer-Policy") != "no-referrer" || response.Header.Get("X-Content-Type-Options") != "nosniff" || response.Header.Get("Date") != "" {
			t.Error("callback response metadata changed")
		}
		if !strings.Contains(response.Header.Get("Content-Security-Policy"), "default-src 'none';") || !strings.Contains(body, "已收到 Google 授权") || strings.Contains(body, "{{") || strings.Contains(body, "<script") || strings.Contains(body, "4/0Asynthetic-code") || strings.Contains(body, "登录已完成") {
			t.Error("callback page changed or claimed an exchange that has not happened")
		}
		return nil
	})
	if err != nil || user.ID != "synthetic-user" || backend.logins.Load() != 1 {
		t.Fatalf("Google browser login: %v", err)
	}
	if code := <-backend.codes; code != "4/0Asynthetic-code" {
		t.Fatal("callback code was changed before the exchange")
	}
	if saved, err := store.Load(); err != nil || saved == nil || saved.SessionID == nil {
		t.Fatalf("Google browser login did not save its session: %v", err)
	}
	assertGoogleListenerClosed(t, callbackTarget)
}

func assertGoogleListenerClosed(t *testing.T, target string) {
	t.Helper()
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	connection, err := net.DialTimeout("tcp4", parsed.Host, 200*time.Millisecond)
	if err == nil {
		connection.Close()
		t.Fatal("Google callback listener survived its flow")
	}
}

func TestGoogleBrowserDenialAndMalformedCodeDoNotLogin(t *testing.T) {
	for _, suffix := range []string{"&error=access_denied", "&code=bad%20code", ""} {
		session, _, backend := googleSessionFixture(t, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := session.SignInGoogleWithBrowser(ctx, func(value string) error {
			target, state, err := googleBrowserParameters(value)
			if err != nil {
				return err
			}
			response, _, err := googleBrowserRequest(t, target, "/callback?state="+state+suffix)
			if err != nil || response.StatusCode != 200 {
				return Unavailable
			}
			return nil
		})
		want := error(Unavailable)
		if strings.Contains(suffix, "error=") {
			want = Cancelled
		}
		if err != want || backend.logins.Load() != 0 {
			t.Fatalf("invalid callback reached login: %v", err)
		}
	}
}

func TestGoogleBrowserCancellationReplacementAndTimeoutCloseListeners(t *testing.T) {
	session, _, backend := googleSessionFixture(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, replacement := range []bool{false, true} {
		opened := make(chan string, 1)
		finished := make(chan error, 1)
		go func() {
			_, err := session.SignInGoogleWithBrowser(ctx, func(value string) error { opened <- value; return nil })
			finished <- err
		}()
		var value string
		select {
		case value = <-opened:
		case <-ctx.Done():
			t.Fatal("Google flow did not open")
		}
		if replacement {
			_, err := session.signInGoogleWithTimeout(ctx, func(string) error { return nil }, 40*time.Millisecond)
			if err != Cancelled {
				t.Fatalf("replacement Google flow did not time out: %v", err)
			}
		} else {
			session.CancelGoogleSignIn()
		}
		if err := <-finished; err != Cancelled {
			t.Fatalf("previous Google flow survived cancellation/replacement: %v", err)
		}
		target, _, err := googleBrowserParameters(value)
		if err != nil {
			t.Fatal(err)
		}
		assertGoogleListenerClosed(t, target)
	}
	session.CancelGoogleSignIn()
	if backend.logins.Load() != 0 {
		t.Fatal("cancelled Google flow exchanged a code")
	}
}

func TestGoogleBrowserRejectsUntrustedOrExpiredChallengesBeforeOpening(t *testing.T) {
	for _, mode := range []string{"foreign", "fragment", "redirect", "duplicate-state", "short-lived"} {
		session, _, backend := googleSessionFixture(t, func(b *googleTestBackend) {
			original := b.authorization
			b.authorization = func(target, state string) string {
				value := original(target, state)
				switch mode {
				case "foreign":
					return strings.Replace(value, "accounts.google.com", "other.example", 1)
				case "fragment":
					return value + "#"
				case "redirect":
					return original("http://127.0.0.1:1024/callback", state)
				case "duplicate-state":
					return value + "&state=second"
				}
				return value
			}
			if mode == "short-lived" {
				b.expires = 30
			}
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := session.SignInGoogleWithBrowser(ctx, func(string) error { t.Error("untrusted challenge opened a browser"); return nil })
		if err != Unavailable || backend.logins.Load() != 0 {
			t.Fatalf("untrusted browser challenge accepted: %v", err)
		}
	}
}

func TestGoogleCallbackWindowNeverOverflowsAndReservesExchangeTime(t *testing.T) {
	for _, row := range []struct {
		expires   uint64
		cap, want time.Duration
	}{
		{300, GoogleSignInTimeout, 270 * time.Second},
		{3600, GoogleSignInTimeout, GoogleSignInTimeout},
		{300, 200 * time.Millisecond, 200 * time.Millisecond},
		{math.MaxUint64, GoogleSignInTimeout, GoogleSignInTimeout},
		{3600, 400 * time.Second, 400 * time.Second},
		{31, time.Nanosecond, time.Nanosecond},
	} {
		if got, err := googleCallbackWindow(row.expires, row.cap); err != nil || got != row.want {
			t.Fatalf("callback lifetime %d: %s, %v", row.expires, got, err)
		}
	}
	for _, expires := range []uint64{0, 1, 30} {
		if _, err := googleCallbackWindow(expires, GoogleSignInTimeout); err != Unavailable {
			t.Fatal("short-lived challenge opened a window")
		}
	}
}

func TestGoogleCallbackTricklingConnectionCannotOutliveItsWindow(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var workers sync.WaitGroup
	var connection net.Conn
	started := time.Now()
	_, err = receiveGoogleCallback(ctx, listener, "synthetic-state", started.Add(200*time.Millisecond), func() error {
		var err error
		connection, err = net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
		if err != nil {
			return err
		}
		workers.Go(func() {
			ticker := time.NewTicker(20 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if _, err := connection.Write([]byte("G")); err != nil {
						return
					}
				}
			}
		})
		return nil
	})
	if connection != nil {
		connection.Close()
	}
	cancel()
	workers.Wait()
	if err != Cancelled || time.Since(started) > time.Second {
		t.Fatalf("trickling callback escaped its total budget: %v", err)
	}
}

func TestGoogleCallbackRawByteBudgetAndHeaderCount(t *testing.T) {
	for _, mode := range []string{"exact-limit", "over-limit", "many-headers"} {
		t.Run(mode, func(t *testing.T) {
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			code, err := receiveGoogleCallback(ctx, listener, "synthetic-state", time.Now().Add(3*time.Second), func() error {
				head := "GET /callback?state=synthetic-state&code=synthetic-code HTTP/1.1\r\nHost: 127.0.0.1\r\n"
				if mode == "many-headers" {
					head += strings.Repeat("X: a\r\n", 600) + "\r\n"
				} else {
					padding := googleCallbackMaxBytes - len(head) - len("X: \r\n\r\n")
					if mode == "over-limit" {
						padding++
					}
					head += "X: " + strings.Repeat("a", padding) + "\r\n\r\n"
				}
				connection, err := net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
				if err != nil {
					return err
				}
				defer connection.Close()
				if err := connection.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
					return err
				}
				if _, err := io.WriteString(connection, head); err != nil {
					return err
				}
				response, err := http.ReadResponse(bufio.NewReader(connection), nil)
				if mode == "over-limit" {
					if err == nil {
						response.Body.Close()
						if response.StatusCode == 200 {
							t.Error("oversize callback reached the handler")
						}
					}
					// 被拒绝的连接不得消费 challenge；后续合法回跳仍能完成。
					response, _, err = googleBrowserRequest(t, "http://"+listener.Addr().String()+"/callback", "/callback?state=synthetic-state&code=synthetic-code")
					if err != nil {
						return err
					}
					if response.StatusCode != 200 {
						return Unavailable
					}
					return nil
				} else if err != nil {
					return err
				}
				defer response.Body.Close()
				if response.StatusCode != 200 {
					return Unavailable
				}
				_, err = io.Copy(io.Discard, response.Body)
				return err
			})
			if err != nil || code != "synthetic-code" {
				t.Fatalf("callback byte/header boundary: %q, %v", code, err)
			}
		})
	}
}

func TestGoogleBrowserOpenFailureClosesListenerWithoutLogin(t *testing.T) {
	session, _, backend := googleSessionFixture(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var target string
	_, err := session.SignInGoogleWithBrowser(ctx, func(value string) error {
		var err error
		target, _, err = googleBrowserParameters(value)
		if err != nil {
			return err
		}
		return Unavailable
	})
	if err != Unavailable || backend.logins.Load() != 0 {
		t.Fatalf("failed browser launch reached login: %v", err)
	}
	assertGoogleListenerClosed(t, target)
}
