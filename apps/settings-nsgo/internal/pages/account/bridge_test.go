//go:build bridge

package account_test

// The account, community resource and blocked author pages against the real Rust core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it). Only what needs no network runs here: the methods are described as the pages call them, the nickname rule and the User-Agent are the core's pure functions, a fresh account directory is signed out, the blocked authors refuse an anonymous device, and the reply library reads an absent file as empty. HOME and the directories are temporary, so nothing of the user's is read or written.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/account"
	"msime/settings-nsgo/internal/pages/community/resources"
	"msime/settings-nsgo/internal/rust"
)

type bridge struct {
	t  *testing.T
	tr rust.Transport
}

func openBridge(t *testing.T) *bridge {
	t.Helper()
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of msime-host-bridge", hostenv.EnvBridge)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "LocalAppData"))
	tr, err := rust.OpenBridge(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return &bridge{t: t, tr: tr}
}

// call calls method and decodes the envelope's value into out, returning a failed envelope as *rust.Error.
func (b *bridge) call(method string, params, out any) error {
	b.t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		b.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	reply, err := b.tr.Call(ctx, method, raw)
	if err != nil {
		b.t.Fatal(err)
	}
	var env struct {
		OK    bool            `json:"ok"`
		Error string          `json:"error"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(reply, &env); err != nil {
		b.t.Fatal(err)
	}
	if !env.OK {
		return &rust.Error{Code: env.Error}
	}
	if out != nil {
		return json.Unmarshal(env.Value, out)
	}
	return nil
}

func TestBridgeTheAccountAndCommunityMethodsAreDescribedAsThePagesCallThem(t *testing.T) {
	b := openBridge(t)
	var d rust.Describe
	if err := b.call("dispatch.describe", nil, &d); err != nil {
		t.Fatal(err)
	}
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	if err := rust.CheckMethods(d,
		rust.Spec{Name: account.MethodAccount, Args: request, Job: rust.JobAllowed},
		rust.Spec{Name: account.MethodAccountName, Args: request, Job: rust.JobNever},
		rust.Spec{Name: account.MethodClientAgent, Args: request, Job: rust.JobNever},
		rust.Spec{Name: resources.MethodCommunity, Args: request, Job: rust.JobAllowed},
		rust.Spec{Name: resources.MethodLibrary, Args: request, Job: rust.JobNever},
		rust.Spec{Name: resources.MethodDictionarySetting},
	); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{account.MethodAccount, resources.MethodCommunity} {
		m, _ := d.Lookup(name)
		if !m.Store {
			t.Errorf("%s does not take the injected session store", name)
		}
	}
	m, _ := d.Lookup(account.MethodAccount)
	if c := string(m.Cancel); c == "" || c == "null" {
		t.Errorf("account has no cancel for the Google sign-in: %+v", m)
	}
}

func TestBridgeTheNicknameRuleIsTheCores(t *testing.T) {
	b := openBridge(t)
	var n account.NamePresentation
	if err := b.call(account.MethodAccountName, map[string]string{"name": "  小鹿 ", "id": ""}, &n); err != nil {
		t.Fatal(err)
	}
	if n.Normalized != "小鹿" || !n.Valid || n.MaximumChars <= 0 || n.MaximumUTF16Units < n.MaximumChars {
		t.Errorf("presentation %+v", n)
	}
	if err := b.call(account.MethodAccountName, map[string]string{"name": "a\nb", "id": ""}, &n); err != nil || n.Valid {
		t.Errorf("a name with a line break: %+v, %v", n, err)
	}
}

func TestBridgeTheUserAgentIsAssembledByTheCore(t *testing.T) {
	b := openBridge(t)
	var agent string
	if err := b.call(account.MethodClientAgent, map[string]any{"platform": "macos", "version": "0.1.0", "system": "macOS 15.1", "edition": "full"}, &agent); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(agent, "msime-macos/0.1.0 (") || !strings.Contains(agent, "macOS 15.1") || !strings.HasSuffix(agent, "edition=full)") {
		t.Errorf("agent %q", agent)
	}
}

func TestBridgeAFreshAccountDirectoryIsSignedOutAndHasNoBlocks(t *testing.T) {
	b := openBridge(t)
	dir := t.TempDir()
	var status struct {
		User *account.User `json:"user"`
	}
	if err := b.call(account.MethodAccount, map[string]any{"directory": dir, "action": map[string]any{"operation": "status"}}, &status); err != nil {
		t.Fatal(err)
	}
	if status.User != nil {
		t.Errorf("a fresh directory is signed in as %+v", status.User)
	}
	err := b.call(resources.MethodCommunity, map[string]any{"directory": dir, "action": map[string]any{"operation": "block_list"}}, nil)
	if !rust.IsCode(err, "community_unauthorized") {
		t.Errorf("block_list without a sign-in: %v", err)
	}
	var library []json.RawMessage
	file := filepath.Join(t.TempDir(), "CommunityLibrary.json")
	if err := b.call(resources.MethodLibrary, map[string]any{"file": file, "action": map[string]any{"operation": "load"}}, &library); err != nil {
		t.Fatal(err)
	}
	if len(library) != 0 {
		t.Errorf("an absent library holds %d items", len(library))
	}
}
