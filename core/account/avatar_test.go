package account

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"msime/core/netx"
)

var avatarURLCases = []struct {
	value             string
	allowed, uploaded bool
}{
	{"https://media.msime.app/avatars/synthetic.jpg", true, true},
	{"https://lh3.googleusercontent.com/a/synthetic=s96-c", true, false},
	{"https://googleusercontent.com/a", true, false},
	{"https://media.msime.app:443/a", true, true},
	{"HTTPS://MEDIA.MSIME.APP/a#fragment", true, true},
	{" https://media.msime.app/a\n", true, true},
	{"https://media.msime.app/a%ZZb^c", true, true},
	{"https://media.msime.app./a", false, false},
	{"http://media.msime.app/a", false, false},
	{"https://media.msime.app:8443/a", false, false},
	{"https://user@media.msime.app/a", false, false},
	{"https://:password@media.msime.app/a", false, false},
	{"https://evilgoogleusercontent.com/a", false, false},
	{"https://googleusercontent.com.evil.example/a", false, false},
	{"https://example.test/a.png", false, false},
	{"not a url", false, false},
}

func TestAvatarURLBoundaries(t *testing.T) {
	for _, row := range avatarURLCases {
		if AvatarURLAllowed(row.value) != row.allowed || AvatarIsUploaded(row.value) != row.uploaded {
			t.Errorf("avatar URL boundary: %q", row.value)
		}
	}
}

func avatarUploadFixtures(t *testing.T) []string {
	t.Helper()
	directory := t.TempDir()
	paths := []string{directory, "relative.png", filepath.Join(directory, "missing.png")}
	for _, row := range []struct {
		name string
		data []byte
	}{
		{"png", []byte("\x89PNG\r\n\x1a\nsynthetic")},
		{"jpeg-named-png", []byte{255, 216, 255}},
		{"webp", []byte("RIFF\x00\x00\x00\x00WEBP")},
		{"gif", []byte("GIF89a")},
		{"empty", nil},
		{"truncated-png", []byte("\x89PNG")},
		{"maximum", append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, MaxAvatarUploadBytes-8)...)},
		{"oversized", append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, MaxAvatarUploadBytes-7)...)},
	} {
		path := filepath.Join(directory, row.name)
		if err := os.WriteFile(path, row.data, 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(directory, "symlink.png")
		if err := os.Symlink(filepath.Join(directory, "png"), link); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, link)
		ancestor := filepath.Join(directory, "linked-directory")
		if err := os.Symlink(directory, ancestor); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, filepath.Join(ancestor, "png"))
	}
	return paths
}

func avatarUploadOutcome(path string) any {
	image, err := ReadAvatarUpload(path)
	if err != nil {
		return map[string]any{"error": err.(Error).Code()}
	}
	return map[string]any{"type": image.ContentType, "data_url": image.DataURL()}
}

func TestAvatarUploadReadBoundaries(t *testing.T) {
	paths := avatarUploadFixtures(t)
	for _, path := range paths {
		image, err := ReadAvatarUpload(path)
		name := filepath.Base(path)
		valid := filepath.Dir(path) == paths[0] && (name == "png" || name == "jpeg-named-png" || name == "maximum")
		if valid {
			if err != nil || len(image.Bytes) == 0 {
				t.Fatalf("valid avatar %s: %v", name, err)
			}
		} else if err != Invalid {
			t.Fatalf("invalid avatar %s accepted: %v", name, err)
		}
	}
}

func TestAvatarMatchesOriginalNativeURLAndFileChecks(t *testing.T) {
	oracle := os.Getenv("MSIME_AVATAR_ORACLE")
	if oracle == "" {
		t.Skip("explicit frozen original Rust avatar oracle required")
	}
	run := func(input any) any {
		t.Helper()
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, oracle)
		command.Stdin = bytes.NewReader(data)
		output, err := command.Output()
		if err != nil {
			t.Fatal(err)
		}
		return goldenJSONValue(t, output)
	}
	var urls []string
	var expected []map[string]bool
	for _, row := range avatarURLCases {
		urls = append(urls, row.value)
		expected = append(expected, map[string]bool{"allowed": AvatarURLAllowed(row.value), "uploaded": AvatarIsUploaded(row.value)})
	}
	encoded, _ := json.Marshal(expected)
	if !reflect.DeepEqual(run(map[string]any{"urls": urls}), goldenJSONValue(t, encoded)) {
		t.Fatal("avatar URL checks differ from original Rust")
	}
	for _, path := range avatarUploadFixtures(t) {
		encoded, _ := json.Marshal(avatarUploadOutcome(path))
		if !reflect.DeepEqual(run(map[string]any{"path": path}), goldenJSONValue(t, encoded)) {
			t.Fatalf("avatar file differs from original Rust: %s", filepath.Base(path))
		}
	}
}

func TestAvatarHTTPMatchesOriginalNativeClient(t *testing.T) {
	oracle := os.Getenv("MSIME_ACCOUNT_HTTP_ORACLE")
	if oracle == "" {
		t.Skip("explicit frozen original Rust HTTP client required")
	}
	for _, row := range authHTTPCases() {
		if row.Op != "upload_avatar" && row.Op != "delete_avatar" {
			continue
		}
		t.Run(row.ID, func(t *testing.T) {
			goResult := runAuthHTTP(t, row, "")
			rustResult := runAuthHTTP(t, row, oracle)
			goBytes, _ := json.Marshal(goResult)
			rustBytes, _ := json.Marshal(rustResult)
			if !reflect.DeepEqual(goldenJSONValue(t, goBytes), goldenJSONValue(t, rustBytes)) {
				t.Fatalf("avatar HTTP differs\nGo: %s\nRust: %s", goBytes, rustBytes)
			}
		})
	}
}

func avatarTLSService(t *testing.T, handler http.HandlerFunc) (*netx.Service, *atomic.Int32) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "synthetic avatar root"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	rootBytes, err := x509.CreateCertificate(rand.Reader, root, root, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	root, err = x509.ParseCertificate(rootBytes)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: []string{"media.msime.app", "lh3.googleusercontent.com"}, NotBefore: root.NotBefore, NotAfter: root.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	leafBytes, err := x509.CreateCertificate(rand.Reader, leaf, root, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leafBytes, rootBytes}, PrivateKey: key}}}
	server.StartTLS()
	t.Cleanup(server.Close)
	pool := x509.NewCertPool()
	pool.AddCert(root)
	dials := new(atomic.Int32)
	network := netx.NewService(netx.Options{RootCAs: pool, LookupEnv: func(string) (string, bool) { return "", false }, SystemProxy: func() (string, string, string) { return "", "", "" }, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "media.msime.app:443" && address != "lh3.googleusercontent.com:443" {
			t.Error("avatar dial escaped allowed host", address)
		}
		dials.Add(1)
		return new(net.Dialer).DialContext(ctx, network, server.Listener.Addr().String())
	}})
	t.Cleanup(func() { _ = network.Close() })
	return network, dials
}

func TestAvatarFetchUsesBoundedTLSWithoutTokensOrRedirects(t *testing.T) {
	network, dials := avatarTLSService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "image/png, image/jpeg, image/webp" || r.Header.Get("Authorization") != "" || r.Header.Get("User-Agent") != "" || r.Header.Get("Cookie") != "" {
			t.Error("avatar request metadata changed or leaked credentials")
		}
		w.Header().Set("Content-Type", "text/plain")
		switch r.URL.Path {
		case "/png":
			_, _ = io.WriteString(w, "\x89PNG\r\n\x1a\nsynthetic")
		case "/jpeg":
			_, _ = w.Write([]byte{255, 216, 255})
		case "/webp":
			_, _ = io.WriteString(w, "RIFF\x00\x00\x00\x00WEBP")
		case "/redirect":
			w.Header().Set("Location", "https://other.example/avatar")
			w.WriteHeader(302)
		case "/forbidden":
			w.WriteHeader(403)
			_, _ = io.WriteString(w, `{"error":{"code":"account_banned"}}`)
		case "/oversized":
			w.Header().Set("Content-Length", "2097153")
			_, _ = io.WriteString(w, strings.Repeat("x", maxAvatarFetchBytes+1))
		case "/chunked-oversized":
			w.(http.Flusher).Flush()
			_, _ = io.WriteString(w, strings.Repeat("x", maxAvatarFetchBytes+1))
		case "/a^b":
			_, _ = w.Write([]byte{255, 216, 255})
		default:
			_, _ = io.WriteString(w, "not an image")
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, row := range []struct {
		path, kind string
		err        error
	}{
		{"/png", "image/png", nil}, {"/jpeg", "image/jpeg", nil}, {"/webp", "image/webp", nil}, {"/png#never-sent", "image/png", nil}, {"/a^b", "image/jpeg", nil},
		// WHATWG 保留无效百分号；标准服务端对此返回 400，客户端不能把它重编码成另一个可接受的目标。
		{"/a%ZZb^c", "", Invalid},
		{"/redirect", "", Unavailable}, {"/forbidden", "", Banned}, {"/oversized", "", Unavailable}, {"/chunked-oversized", "", Unavailable}, {"/unknown", "", Unavailable},
	} {
		image, err := FetchAvatar(ctx, network, "https://media.msime.app"+row.path)
		if err != row.err || image.ContentType != row.kind {
			t.Fatalf("avatar fetch %s: %s, %v", row.path, image.ContentType, err)
		}
	}
	before := dials.Load()
	if _, err := FetchAvatar(ctx, network, "https://other.example/avatar"); err != Invalid || dials.Load() != before {
		t.Fatal("untrusted avatar reached a socket")
	}
}

func TestAvatarSessionRetriesOnceAndRefreshesOnlySameLogin(t *testing.T) {
	for _, mode := range []string{"upload", "remove", "foreign-login"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			var profiles atomic.Int32
			var store *FileSessionStorage
			session, storage := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/users/me/avatar":
					if mode == "upload" {
						body, _ := io.ReadAll(r.Body)
						if r.Method != "PUT" || r.Header.Get("Content-Type") != "image/png" || !bytes.Equal(body, []byte("\x89PNG\r\n\x1a\nsynthetic")) {
							t.Error("avatar upload body or method changed")
						}
					} else if r.Method != "DELETE" {
						t.Error("avatar removal method changed")
					}
					if calls.Add(1) == 1 {
						w.WriteHeader(401)
						return
					}
					if mode == "foreign-login" {
						saved := syntheticSavedSession(t)
						id := uuid.NewV4()
						saved.SessionID = &id
						if err := store.Save(saved); err != nil {
							t.Error(err)
						}
					}
					w.WriteHeader(204)
				case "/v1/auth/refresh":
					_, _ = io.WriteString(w, syntheticTokensJSON())
				case "/v1/users/me":
					profiles.Add(1)
					_, _ = io.WriteString(w, strings.Replace(syntheticProfileJSON(), `"created_at":`, `"avatar_url":"https://media.msime.app/avatar","created_at":`, 1))
				default:
					t.Error("unexpected avatar session request", r.URL.Path)
					w.WriteHeader(500)
				}
			})
			store = storage
			seedSession(t, store, false, true)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var err error
			if mode == "upload" {
				path := filepath.Join(t.TempDir(), "picked.png")
				if err := os.WriteFile(path, []byte("\x89PNG\r\n\x1a\nsynthetic"), 0600); err != nil {
					t.Fatal(err)
				}
				_, err = session.UploadAvatar(ctx, path)
			} else {
				_, err = session.RemoveAvatar(ctx)
			}
			want := error(nil)
			if mode == "foreign-login" {
				want = Cancelled
			}
			if err != want || calls.Load() != 2 {
				t.Fatalf("avatar session %s: %v, requests=%d", mode, err, calls.Load())
			}
			wantProfiles := int32(1)
			if mode == "foreign-login" {
				wantProfiles = 0
			}
			if profiles.Load() != wantProfiles {
				t.Fatal("avatar follow-up escaped its login generation")
			}
			if mode != "foreign-login" {
				saved, err := store.Load()
				if err != nil || saved == nil || saved.Tokens.User.AvatarURL == nil || *saved.Tokens.User.AvatarURL != "https://media.msime.app/avatar" {
					t.Fatalf("avatar profile was not saved: %v", err)
				}
			}
		})
	}
}

func TestAvatarReadUsesSavedUserWithoutRefreshingCredentials(t *testing.T) {
	var requests atomic.Int32
	network, _ := avatarTLSService(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); _, _ = w.Write([]byte{255, 216, 255}) })
	api, err := NewClient(network)
	if err != nil {
		t.Fatal(err)
	}
	store := NewFileSessionStorage(t.TempDir(), NativeLayout)
	session := NewSession(api, store)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if image, err := session.Avatar(ctx); err != nil || image != nil || requests.Load() != 0 {
		t.Fatal("signed-out avatar performed a request", err)
	}
	saved := seedSession(t, store, true, true)
	if image, err := session.Avatar(ctx); err != nil || image != nil || requests.Load() != 0 {
		t.Fatal("absent avatar performed a request", err)
	}
	value := "https://media.msime.app/synthetic-avatar"
	saved.Tokens.User.AvatarURL = &value
	if err := store.Save(saved); err != nil {
		t.Fatal(err)
	}
	image, err := session.Avatar(ctx)
	if err != nil || image == nil || image.ContentType != "image/jpeg" || requests.Load() != 1 {
		t.Fatal("saved avatar required credentials or lost its image", err)
	}
}

func TestAvatarUploadRejectsOversizeBeforeHTTPAndAcceptsExactLimit(t *testing.T) {
	var calls atomic.Int32
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil || len(body) != MaxAvatarUploadBytes || r.Header.Get("Content-Type") != "image/png" {
			t.Error("exact-limit avatar changed in transport")
		}
		w.WriteHeader(204)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, image := range []AvatarImage{{ContentType: "image/png", Bytes: make([]byte, MaxAvatarUploadBytes+1)}, {ContentType: "image/webp", Bytes: []byte("RIFFsyntheticWEBP")}, {ContentType: "image/png"}} {
		if err := client.UploadAvatar(ctx, image, strings.Repeat("a", 64)); err != Invalid || calls.Load() != 0 {
			t.Fatal("invalid avatar reached backend", err)
		}
	}
	if err := client.UploadAvatar(ctx, AvatarImage{ContentType: "image/png", Bytes: make([]byte, MaxAvatarUploadBytes)}, strings.Repeat("a", 64)); err != nil || calls.Load() != 1 {
		t.Fatal("exact-limit avatar rejected", err)
	}
}
