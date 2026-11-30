package mcp

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/edition"
)

const (
	configReadLimit = 4 << 20
	serverName      = "msime"
)

const (
	ClientClaudeDesktop = "claude_desktop"
	ClientCursor        = "cursor"
	FlagWrite           = "--allow-write"
	FlagRead            = "--allow-dictionary-read"
)

var allFlags = []string{FlagWrite, FlagRead}

type ClientStatus struct {
	ID         string   `json:"id"`
	Path       string   `json:"path"`
	Configured bool     `json:"configured"`
	Flags      []string `json:"flags"`
	Stale      bool     `json:"stale"`
}

type Status struct {
	Command   string         `json:"command"`
	Installed bool           `json:"installed"`
	Options   *string        `json:"options"`
	Config    *string        `json:"config"`
	Clients   []ClientStatus `json:"clients"`
}

func ServerStatus(executable, options string, getenv func(string) string) (Status, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	command := filepath.Join(filepath.Dir(executable), "msime-mcp"+exeSuffix())
	status := Status{Command: command, Installed: regularFile(command)}
	if options == "" {
		status.Clients = clientStatuses(nil, command, getenv)
		return status, nil
	}
	if !pathtrust.IsAbs(options) {
		return Status{}, errors.New("mcp options must be absolute")
	}
	name := serverNameForOptions(options)
	entry := serverEntry(command, options)
	config := configSnippet(name, entry)
	status.Options = stringPtr(options)
	status.Config = &config
	status.Clients = clientStatuses(&namedEntry{name: name, entry: entry}, command, getenv)
	return status, nil
}

type namedEntry struct {
	name  string
	entry map[string]any
}

func serverEntry(command, options string) map[string]any {
	return map[string]any{"command": command, "args": []any{"--options", options}}
}

func configSnippet(name string, entry map[string]any) string {
	data, _ := sjson.Marshal(map[string]any{"mcpServers": map[string]any{name: entry}})
	return prettyJSON(data)
}

func prettyJSON(data []byte) string {
	var value any
	if sjson.Unmarshal(data, &value) != nil {
		return ""
	}
	pretty, err := sjson.MarshalPretty(value)
	if err != nil {
		return ""
	}
	return string(pretty)
}

func serverNameForOptions(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return serverName
	}
	data, err := boundedio.ReadBoundedFile(file, configReadLimit, func() error { return errors.New("options too large") })
	file.Close()
	if err != nil {
		return serverName
	}
	var document any
	if sjson.Unmarshal(data, &document) != nil {
		return serverName
	}
	if selected := edition.OfHostOptions(document); selected != nil {
		return selected.MCPServerName()
	}
	return serverName
}

func clientStatuses(expected *namedEntry, command string, getenv func(string) string) []ClientStatus {
	out := make([]ClientStatus, 0, 2)
	for _, client := range clientPaths(getenv) {
		status := ClientStatus{ID: client.id, Path: client.path, Flags: []string{}}
		if expected != nil {
			if existing, ok := configuredEntry(client.path, expected.name, expected.entry); ok {
				status.Configured, status.Flags, status.Stale = true, existing.flags, existing.stale
			}
		}
		out = append(out, status)
	}
	return out
}

type clientPath struct{ id, path string }

func clientPaths(getenv func(string) string) []clientPath {
	home := getenv("HOME")
	if runtime.GOOS == "windows" {
		home = getenv("USERPROFILE")
	}
	if !pathtrust.IsAbs(home) {
		home = ""
	}
	out := []clientPath{}
	if runtime.GOOS == "darwin" && home != "" {
		out = append(out, clientPath{ClientClaudeDesktop, filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json")})
	} else if runtime.GOOS == "windows" {
		if appData := getenv("APPDATA"); pathtrust.IsAbs(appData) {
			out = append(out, clientPath{ClientClaudeDesktop, filepath.Join(appData, "Claude", "claude_desktop_config.json")})
		}
	}
	if home != "" {
		out = append(out, clientPath{ClientCursor, filepath.Join(home, ".cursor", "mcp.json")})
	}
	return out
}

type existingEntry struct {
	flags []string
	stale bool
}

func configuredEntry(path, name string, base map[string]any) (existingEntry, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) > configReadLimit {
		return existingEntry{}, false
	}
	var root map[string]any
	if sjson.Unmarshal(data, &root) != nil {
		return existingEntry{}, false
	}
	servers, ok := root["mcpServers"].(map[string]any)
	if !ok {
		return existingEntry{}, false
	}
	existing, ok := servers[name].(map[string]any)
	if !ok {
		return existingEntry{}, false
	}
	args, ok := existing["args"].([]any)
	if !ok {
		return existingEntry{}, false
	}
	flags, rest := splitFlags(args)
	stripped := cloneMap(existing)
	stripped["args"] = rest
	stale, same := sameCommand(existing["command"], base["command"])
	if !same {
		return existingEntry{}, false
	}
	if stale {
		stripped["command"] = base["command"]
	}
	if !reflect.DeepEqual(stripped, base) {
		return existingEntry{}, false
	}
	return existingEntry{flags: canonicalFlags(flags), stale: stale}, true
}

func splitFlags(args []any) ([]string, []any) {
	flags, rest := []string{}, []any{}
	for _, arg := range args {
		value, ok := arg.(string)
		if ok && isFlag(value) {
			if !contains(flags, value) {
				flags = append(flags, value)
			}
		} else {
			rest = append(rest, arg)
		}
	}
	return flags, rest
}

func sameCommand(actual, expected any) (bool, bool) {
	got, ok1 := actual.(string)
	want, ok2 := expected.(string)
	if !ok1 || !ok2 {
		return false, false
	}
	if got == want || sameProgram(got, want) {
		return false, true
	}
	if strings.HasPrefix(got, "/nix/store/") && filepath.Base(got) == filepath.Base(want) {
		return true, true
	}
	return false, false
}

func sameProgram(a, b string) bool {
	if !pathtrust.IsAbs(a) || !pathtrust.IsAbs(b) {
		return false
	}
	left, err1 := filepath.EvalSymlinks(a)
	right, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && left == right
}

func cloneMap(value map[string]any) map[string]any {
	out := make(map[string]any, len(value))
	for key, item := range value {
		out[key] = item
	}
	return out
}

func canonicalFlags(flags []string) []string {
	out := []string{}
	for _, flag := range allFlags {
		if contains(flags, flag) {
			out = append(out, flag)
		}
	}
	return out
}

func isFlag(value string) bool { return value == allFlags[0] || value == allFlags[1] }
func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
func stringPtr(value string) *string { return &value }
func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
