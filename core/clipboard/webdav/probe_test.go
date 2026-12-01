package webdav

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"testing"

	"msime/core/netx"
)

type probeDAV struct {
	mu           sync.Mutex
	directories  map[string]bool
	files        map[string][]byte
	unauthorized bool
	brokenMKCOL  bool
}

func newProbeDAV() *probeDAV {
	return &probeDAV{directories: map[string]bool{"": true}, files: map[string][]byte{}}
}

func (d *probeDAV) handler(w http.ResponseWriter, r *http.Request) {
	if d.unauthorized {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	relative := strings.TrimPrefix(r.URL.Path, "/dav/")
	relative = strings.TrimPrefix(relative, "/")
	relative = strings.TrimSuffix(relative, "/")
	switch r.Method {
	case "MKCOL":
		if d.brokenMKCOL {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.directories[relative] {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		d.directories[relative] = true
		w.WriteHeader(http.StatusCreated)
	case http.MethodPut:
		data, _ := io.ReadAll(r.Body)
		d.mu.Lock()
		d.files[relative] = data
		d.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	case "MOVE":
		destination, err := url.Parse(r.Header.Get("Destination"))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		target := strings.TrimPrefix(destination.Path, "/dav/")
		target = strings.Trim(target, "/")
		d.mu.Lock()
		defer d.mu.Unlock()
		if _, exists := d.files[target]; exists {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		data, exists := d.files[relative]
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		d.files[target] = data
		delete(d.files, relative)
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet:
		d.mu.Lock()
		data, exists := d.files[relative]
		d.mu.Unlock()
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	case "PROPFIND":
		d.mu.Lock()
		defer d.mu.Unlock()
		if !d.directories[relative] {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>http://synthetic.invalid/dav/%s/</d:href></d:response>`, relative)
		prefix := relative
		if prefix != "" {
			prefix += "/"
		}
		for name := range d.files {
			if strings.HasPrefix(name, prefix) && !strings.Contains(strings.TrimPrefix(name, prefix), "/") {
				_, _ = fmt.Fprintf(w, `<d:response><d:href>http://synthetic.invalid/dav/%s</d:href></d:response>`, name)
			}
		}
		_, _ = ioWriteString(w, `</d:multistatus>`)
	case http.MethodDelete:
		d.mu.Lock()
		for name := range d.files {
			if name == relative || strings.HasPrefix(name, relative+"/") {
				delete(d.files, name)
			}
		}
		delete(d.directories, relative)
		d.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func ioWriteString(w http.ResponseWriter, value string) (int, error) {
	return w.Write([]byte(value))
}

func probeServer(t *testing.T, dav *probeDAV) (*httptest.Server, *netx.Service) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(dav.handler))
	t.Cleanup(server.Close)
	return server, netx.NewService(netx.Options{})
}

func TestProbeChecksExclusiveCreationAndTrustsCurrentState(t *testing.T) {
	dav := newProbeDAV()
	server, network := probeServer(t, dav)
	defer network.Close()
	directory := t.TempDir()
	if err := os.WriteFile(path.Join(directory, stateFile), []byte(`synthetic-state`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Probe(context.Background(), network, server.URL+"/dav/", "synthetic-user", "synthetic-password", directory); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path.Join(directory, stateFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state file still exists, err=%v", err)
	}
}

func TestProbeDictionaryUsesItsOwnKeyringRoot(t *testing.T) {
	dav := newProbeDAV()
	server, network := probeServer(t, dav)
	defer network.Close()
	if err := ProbeDictionary(context.Background(), network, server.URL+"/dav/", "synthetic-user", "synthetic-password"); err != nil {
		t.Fatal(err)
	}
	dav.mu.Lock()
	defer dav.mu.Unlock()
	if !dav.directories["msime-dictionary"] || !dav.directories["msime-dictionary/keyring"] {
		t.Fatalf("dictionary probe roots = %#v", dav.directories)
	}
	for name := range dav.files {
		if !strings.HasPrefix(name, "msime-dictionary/keyring/") {
			t.Fatalf("probe wrote outside dictionary keyring: %s", name)
		}
	}
}

func TestProbeMapsConfigurationAndServerFailures(t *testing.T) {
	if err := Probe(context.Background(), netx.NewService(netx.Options{}), "http://dav.example.test/dav", "synthetic-user", "synthetic-password", ""); err == nil || err.(*CodeError).Code != "relay_not_configured" {
		t.Fatalf("remote HTTP config = %v", err)
	}
	dav := newProbeDAV()
	dav.unauthorized = true
	server, network := probeServer(t, dav)
	defer network.Close()
	if err := Probe(context.Background(), network, server.URL+"/dav/", "synthetic-user", "synthetic-password", ""); err == nil || err.(*CodeError).Code != "relay_unauthorized" {
		t.Fatalf("unauthorized = %v", err)
	}
	dav = newProbeDAV()
	dav.brokenMKCOL = true
	server, network = probeServer(t, dav)
	defer network.Close()
	if err := Probe(context.Background(), network, server.URL+"/dav/", "synthetic-user", "synthetic-password", ""); err == nil || err.(*CodeError).Code != "webdav_unsupported" {
		t.Fatalf("unsupported = %v", err)
	}
}
