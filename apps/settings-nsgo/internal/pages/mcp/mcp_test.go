package mcp_test

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/pages/ai/aitest"
	"msime/settings-nsgo/internal/pages/mcp"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func str(s string) *string { return &s }

var unix = mcp.Status{Command: "/opt/msime/bin/msime-mcp", Installed: true, Options: str("/state/runtime options.json")}

func TestCommandsQuoteForTheirShell(t *testing.T) {
	got := mcp.Text(mcp.InstallCommand(mcp.AssistantClaudeCode, unix, []string{mcp.FlagWrite}))
	want := "claude mcp add --scope user msime -- /opt/msime/bin/msime-mcp --options '/state/runtime options.json' --allow-write"
	if got != want {
		t.Fatalf("install command\n got %q\nwant %q", got, want)
	}
	windows := mcp.Status{Command: `C:\Program Files\MSIME\server\msime-mcp.exe`, Options: str(`C:\Users\a\state.json`)}
	got = mcp.Text(mcp.InstallCommand(mcp.AssistantCodex, windows, nil))
	want = `codex mcp add msime -- "C:\Program Files\MSIME\server\msime-mcp.exe" --options "C:\Users\a\state.json"`
	if got != want {
		t.Fatalf("windows command\n got %q\nwant %q", got, want)
	}
	if got := mcp.Text(mcp.RemoveCommand(mcp.AssistantClaudeCode)); got != "claude mcp remove --scope user msime" {
		t.Fatalf("remove %q", got)
	}
	quote := mcp.Status{Command: "/tmp/it's/msime-mcp"}
	if got := mcp.Text(mcp.ServerProgram(quote, nil)); got != `'/tmp/it'\''s/msime-mcp'` {
		t.Fatalf("quoted %q", got)
	}
}

func TestTheConfigGainsTheFlagsInItsOrder(t *testing.T) {
	config := "{\n  \"mcpServers\": {\n    \"msime\": {\n      \"command\": \"/opt/msime-mcp\",\n      \"args\": [\n        \"--options\",\n        \"/s/o.json\"\n      ]\n    }\n  }\n}"
	got := mcp.ConfigWithFlags(config, []string{mcp.FlagWrite, mcp.FlagRead})
	want := "{\n  \"mcpServers\": {\n    \"msime\": {\n      \"command\": \"/opt/msime-mcp\",\n      \"args\": [\n        \"--options\",\n        \"/s/o.json\",\n        \"--allow-write\",\n        \"--allow-dictionary-read\"\n      ]\n    }\n  }\n}"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if mcp.ConfigWithFlags(config, nil) != config || mcp.ConfigWithFlags("not json", []string{mcp.FlagWrite}) != "not json" {
		t.Fatal("a config is changed without flags or when it is no entry")
	}
	if got := mcp.ToggleFlag([]string{mcp.FlagRead}, mcp.FlagWrite, true); strings.Join(got, ",") != mcp.FlagWrite+","+mcp.FlagRead {
		t.Fatalf("toggle %v", got)
	}
}

type installs struct {
	mu     sync.Mutex
	params []map[string]any
	exists bool
}

func (in *installs) serve(c *rusttest.Core, clients []mcp.ClientStatus) {
	c.Handle(aitest.JSONMethod(mcp.MethodStatus, rust.JobNever), func(json.RawMessage) (any, error) {
		config := `{"mcpServers":{"msime":{"command":"/opt/msime-mcp","args":["--options","/s/o.json"]}}}`
		return map[string]any{"command": "/opt/msime-mcp", "installed": true, "options": "/s/o.json", "config": config, "clients": clients}, nil
	})
	c.HandleJob(aitest.JSONMethod(mcp.MethodInstall, rust.JobAllowed), func(_ *rusttest.Job, raw json.RawMessage) (any, error) {
		var p map[string]any
		_ = json.Unmarshal(raw, &p)
		in.mu.Lock()
		defer in.mu.Unlock()
		in.params = append(in.params, p)
		if in.exists && p["replace"] != true {
			return nil, rusttest.Failf(mcp.CodeEntryExists, nil)
		}
		return "added", nil
	})
}

func (in *installs) list() []map[string]any {
	in.mu.Lock()
	defer in.mu.Unlock()
	return append([]map[string]any(nil), in.params...)
}

func TestWritingAnAssistantAsksBeforeGrantingAndReplacing(t *testing.T) {
	in := &installs{exists: true}
	clients := []mcp.ClientStatus{{ID: mcp.ClientCursor, Path: "/home/u/.cursor/mcp.json"}}
	f := aitest.Start(t, aitest.Setup{HostOptions: "/s/o.json", Core: func(c *rusttest.Core) { in.serve(c, clients) }}, mcp.New)
	f.App.WaitFor("mcp-tab-cursor", 5*time.Second)
	f.App.Press("mcp-tab-cursor")
	f.WaitText("mcp-client-note", "/home/u/.cursor/mcp.json")
	f.App.Press("mcp-write")
	f.App.WaitFor("mcp-confirm-yes", 5*time.Second)
	if len(in.list()) != 0 {
		t.Fatal("wrote before the permissions were granted")
	}
	f.App.Press("mcp-confirm-yes")
	// Another msime entry: asked again before it is replaced.
	f.App.WaitUntil(5*time.Second, func() bool { return len(in.list()) == 1 && f.App.Exists("mcp-confirm-yes") })
	f.App.Press("mcp-confirm-yes")
	f.WaitText("mcp-result", "已写入 Cursor 的配置")
	got := in.list()
	if len(got) != 2 || got[1]["replace"] != true || got[1]["client"] != mcp.ClientCursor || got[1]["options"] != "/s/o.json" {
		t.Fatalf("installs %v", got)
	}
	flags, _ := got[1]["flags"].([]any)
	if len(flags) != 2 || flags[0] != mcp.FlagWrite || flags[1] != mcp.FlagRead {
		t.Fatalf("flags %v", flags)
	}
}

func TestPermissionsShapeTheCommandsAndAreRemembered(t *testing.T) {
	in := &installs{}
	f := aitest.Start(t, aitest.Setup{Core: func(c *rusttest.Core) { in.serve(c, nil) }}, mcp.New)
	f.WaitText("mcp-command", "--allow-write --allow-dictionary-read")
	f.App.Press("mcp-allow-write-switch")
	// The remembered choice reaches the page through the app's storage, whose change is delivered on a later frame.
	f.App.Advance(time.Second)
	f.App.WaitUntil(5*time.Second, func() bool {
		return !strings.Contains(f.App.Find("mcp-command").Text, "--allow-write ")
	})
	f.App.Press("mcp-copy-" + mcp.AssistantClaudeCode)
	if want := "claude mcp add --scope user msime -- /opt/msime-mcp --options /s/o.json --allow-dictionary-read"; f.App.Clipboard != want {
		t.Fatalf("copied %q", f.App.Clipboard)
	}
	f.App.WaitUntil(5*time.Second, func() bool {
		for _, text := range f.App.Texts() {
			if text == "已复制" {
				return true
			}
		}
		return false
	})
	if saved, _ := f.App.Storage().GetItem("msime.mcp.flags"); !strings.Contains(saved, mcp.FlagRead) || strings.Contains(saved, mcp.FlagWrite) {
		t.Fatalf("remembered %q", saved)
	}
	f.App.Press("mcp-tab-json")
	f.WaitText("mcp-json", `"--allow-dictionary-read"`)
}
