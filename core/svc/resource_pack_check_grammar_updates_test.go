package svc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/netx"
	"msime/core/resources"
	"msime/core/wire"
)

func TestFetchGrammarCatalogUsesBoundedValidatedResponse(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "resources", "grammar-models.catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	}))
	defer server.Close()
	network := netx.NewService(netx.Options{SystemProxy: func() (string, string, string) { return "", "", "" }})
	defer network.Close()
	catalog, err := fetchGrammarCatalog(context.Background(), network, server.URL)
	if err != nil || len(resources.CheckGrammarUpdates(t.TempDir(), "stable", catalog)) != 3 {
		t.Fatalf("catalog err=%v", err)
	}

	large := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", resourcePackGrammarCatalogLimit+1)))
	}))
	defer large.Close()
	if _, err := fetchGrammarCatalog(context.Background(), network, large.URL); err == nil || !strings.Contains(err.Error(), "grammar catalog too large") {
		t.Fatalf("large catalog error = %v", err)
	}
}

func TestResourcePackCheckGrammarUpdatesRejectsInvalidRequest(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	resourcePackCheckGrammarUpdatesRegister(core, &Deps{})
	for _, test := range []struct {
		params string
		want   string
	}{
		{`{"state_root":"relative"}`, `{"error":"invalid state root","ok":false}`},
		{`{"state_root":"/state","channel":"canary"}`, `{"error":"invalid resource pack request","ok":false}`},
	} {
		raw, err := core.Call(context.Background(), "resource_pack_check_grammar_updates", []byte(test.params))
		if err != nil || string(raw) != test.want {
			t.Fatalf("params %s = %s err=%v", test.params, raw, err)
		}
	}
}

func TestResourcePackCheckGrammarUpdatesWithoutNetworkDoesNotCallRustFallback(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	resourcePackCheckGrammarUpdatesRegister(core, &Deps{Rust: resourcePackGrammarRustMustNotRun{}})
	raw, err := core.Call(context.Background(), "resource_pack_check_grammar_updates", []byte(`{"state_root":"/synthetic"}`))
	if err != nil || string(raw) != `{"error":"local_model_network: network unavailable","ok":false}` {
		t.Fatalf("response = %s err=%v", raw, err)
	}
}

type resourcePackGrammarRustMustNotRun struct{}

func (resourcePackGrammarRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	panic("Rust fallback called")
}
