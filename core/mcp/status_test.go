package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestServerStatusBuildsEntryAndRecognizesFlags(t *testing.T) {
	home := t.TempDir()
	configPath := filepath.Join(home, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(t.TempDir(), "settings")
	command := filepath.Join(filepath.Dir(executable), "msime-mcp"+exeSuffix())
	if err := os.WriteFile(command, []byte("synthetic"), 0o700); err != nil {
		t.Fatal(err)
	}
	entry := map[string]any{"command": command, "args": []any{"--options", "/options"}}
	document := map[string]any{"mcpServers": map[string]any{"msime": entry}}
	data, _ := json.Marshal(document)
	if err := os.WriteFile(configPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	status, err := ServerStatus(executable, "/options", func(name string) string {
		if name == "HOME" {
			return home
		}
		return ""
	})
	if err != nil || !status.Installed || status.Config == nil {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	for _, client := range status.Clients {
		if client.ID == "cursor" && (!client.Configured || client.Stale || len(client.Flags) != 0) {
			t.Fatalf("cursor=%+v", client)
		}
	}
	if runtime.GOOS == "windows" {
		t.Skip("synthetic HOME config is not a Windows path contract")
	}
}

func TestServerStatusRejectsMalformedOptionsDocumentWithoutFailingStatus(t *testing.T) {
	options := filepath.Join(t.TempDir(), "options.json")
	if err := os.WriteFile(options, []byte(`{"edition":"future"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	status, err := ServerStatus(filepath.Join(t.TempDir(), "settings"), options, func(string) string { return "" })
	if err != nil || status.Options == nil || status.Config == nil {
		t.Fatalf("status=%+v err=%v", status, err)
	}
}

func TestInstallClientAddsUpdatesAndRejectsConflicts(t *testing.T) {
	home := t.TempDir()
	cursor := filepath.Join(home, ".cursor")
	if err := os.MkdirAll(cursor, 0o700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(t.TempDir(), "settings")
	command := filepath.Join(filepath.Dir(executable), "msime-mcp"+exeSuffix())
	if err := os.WriteFile(command, []byte("synthetic"), 0o700); err != nil {
		t.Fatal(err)
	}
	env := func(name string) string {
		if name == "HOME" {
			return home
		}
		return ""
	}
	outcome, err := InstallClient(executable, "/options", ClientCursor, []string{FlagRead, FlagWrite, FlagWrite}, false, env)
	if err != nil || outcome != "added" {
		t.Fatalf("add outcome=%q err=%v", outcome, err)
	}
	path := filepath.Join(cursor, "mcp.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	entry := document["mcpServers"].(map[string]any)["msime"].(map[string]any)
	args := entry["args"].([]any)
	if len(args) != 4 || args[2] != FlagWrite || args[3] != FlagRead {
		t.Fatalf("entry args=%v", args)
	}
	outcome, err = InstallClient(executable, "/options", ClientCursor, []string{FlagWrite}, false, env)
	if err != nil || outcome != "updated" {
		t.Fatalf("update outcome=%q err=%v", outcome, err)
	}
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"msime":{"command":"other","args":[]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallClient(executable, "/options", ClientCursor, nil, false, env); err == nil || err.Error() != "mcp_entry_exists" {
		t.Fatalf("conflict err=%v", err)
	}
	outcome, err = InstallClient(executable, "/options", ClientCursor, nil, true, env)
	if err != nil || outcome != "replaced" {
		t.Fatalf("replace outcome=%q err=%v", outcome, err)
	}
}
