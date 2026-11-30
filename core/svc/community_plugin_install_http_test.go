package svc

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/netx"
	"msime/core/plugins"
	"msime/core/router"
	"uuid"
)

func pluginInstallTestNetwork(t *testing.T, handler http.HandlerFunc) *netx.Service {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Synthetic plugin root"}, DNSNames: []string{"api.msime.app"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, public, private)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	leaf := *certificate
	leaf.SerialNumber = big.NewInt(2)
	leaf.Subject = pkix.Name{CommonName: "Synthetic plugin server"}
	leaf.IsCA = false
	leaf.KeyUsage = x509.KeyUsageDigitalSignature
	leafPublic, leafPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, &leaf, parsed, leafPublic, private)
	if err != nil {
		t.Fatal(err)
	}
	leafCertificate, err := x509.ParseCertificate(leafDER)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := leafCertificate.Verify(x509.VerifyOptions{Roots: roots, DNSName: "api.msime.app"}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leafDER, der}, PrivateKey: leafPrivate}}}
	server.StartTLS()
	t.Cleanup(server.Close)
	network := netx.NewService(netx.Options{RootCAs: roots, LookupEnv: func(string) (string, bool) { return "", false }, SystemProxy: func() (string, string, string) { return "", "", "" }, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "api.msime.app:443" {
			return nil, fmt.Errorf("unexpected synthetic target")
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}})
	t.Cleanup(func() { _ = network.Close() })
	return network
}

func seedPluginInstallAccount(t *testing.T, directory string) {
	t.Helper()
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	saved := account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "synthetic-user", DisplayName: "合成用户", CreatedAt: "2026-01-01T00:00:00Z"}}}
	if err := account.NewFileSessionStorage(directory, account.NativeLayout).Save(saved); err != nil {
		t.Fatal(err)
	}
}

func pluginInstallHTTPCall(t *testing.T, download plugins.CommunityDownload, rust router.Caller) ([]byte, int32, string) {
	t.Helper()
	var calls atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != "{}" || r.Method != http.MethodPost || r.URL.Path != "/v1/community/plugins/"+download.ID+"/download" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected download request: method=%s path=%s body=%q err=%v", r.Method, r.URL.Path, body, err)
		}
		_ = json.NewEncoder(w).Encode(download)
	})
	directory, state := t.TempDir(), t.TempDir()
	seedPluginInstallAccount(t, directory)
	action := map[string]any{"operation": "plugin_install", "id": download.ID, "kind": download.Kind, "plugin_id": download.PluginID}
	response := communityPluginCall(t, &Deps{Network: network, Rust: rust}, directory, state, action)
	return response, calls.Load(), filepath.Join(state, "plugins", string(download.Kind), download.PluginID)
}

func TestCommunityPluginInstallDownloadsOnceAndChecksArchive(t *testing.T) {
	download := pluginDownloadFixture(t, plugins.Effect)
	response, calls, installed := pluginInstallHTTPCall(t, download, skinResourcesRustMustNotRun{})
	if calls != 1 || !strings.Contains(string(response), `"ok":true`) {
		t.Fatalf("download install: %s calls=%d", response, calls)
	}
	if _, err := plugins.ReadDirectory(installed); err != nil {
		t.Fatal(err)
	}
	download.SHA256 = strings.Repeat("a", 64)
	response, calls, _ = pluginInstallHTTPCall(t, download, skinResourcesRustMustNotRun{})
	if calls != 1 || string(response) != string(Err("plugin_community_checksum", nil)) {
		t.Fatalf("checksum replayed download: %s calls=%d", response, calls)
	}
}
