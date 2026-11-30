package mcp

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"msime/core/base/sjson"
)

// InstallClient 将 msime-mcp 条目写入一个助手配置文件，并保留文件中的其它成员。
func InstallClient(executable, options, client string, flags []string, replace bool, getenv func(string) string) (string, error) {
	if options == "" || !isAbsolute(options) {
		return "", errors.New("mcp_options_missing")
	}
	command := filepath.Join(filepath.Dir(executable), "msime-mcp"+exeSuffix())
	if !regularFile(command) {
		return "", errors.New("mcp_server_missing")
	}
	var target string
	for _, candidate := range clientPaths(getenv) {
		if candidate.id == client {
			target = candidate.path
			break
		}
	}
	if target == "" {
		return "", errors.New("mcp_client_missing")
	}
	resolved, err := resolveConfigTarget(target)
	if err != nil {
		return "", errors.New("storage")
	}
	parent := filepath.Dir(resolved)
	if !regularDirectory(parent) {
		return "", errors.New("mcp_client_missing")
	}
	document, mode, err := readConfigDocument(resolved)
	if err != nil {
		return "", err
	}
	name := serverNameForOptions(options)
	base := serverEntry(command, options)
	wanted := canonicalFlags(flags)
	entry := entryWithFlags(base, wanted)
	servers, ok := document["mcpServers"].(map[string]any)
	if _, exists := document["mcpServers"]; exists {
		if !ok {
			return "", errors.New("mcp_config_invalid")
		}
	} else {
		servers = map[string]any{}
		document["mcpServers"] = servers
	}
	outcome := "added"
	if existing, exists := servers[name]; exists {
		existingMap, ok := existing.(map[string]any)
		if !ok {
			if !replace {
				return "", errors.New("mcp_entry_exists")
			}
			outcome = "replaced"
		} else {
			current, same := existingEntryValue(existingMap, base)
			if same {
				if !current.stale && sameFlags(current.flags, wanted) {
					return "unchanged", nil
				}
				if !current.stale {
					if commandValue, exists := existingMap["command"]; exists {
						entry["command"] = commandValue
					}
				}
				outcome = "updated"
			} else if !replace {
				return "", errors.New("mcp_entry_exists")
			} else {
				outcome = "replaced"
			}
		}
	}
	servers[name] = entry
	if err := writeConfigDocument(resolved, document, mode); err != nil {
		return "", errors.New("storage")
	}
	return outcome, nil
}

func entryWithFlags(base map[string]any, flags []string) map[string]any {
	entry := cloneMap(base)
	args, _ := base["args"].([]any)
	for _, flag := range canonicalFlags(flags) {
		args = append(args, flag)
	}
	entry["args"] = args
	return entry
}

func sameFlags(left, right []string) bool {
	left, right = canonicalFlags(left), canonicalFlags(right)
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func existingEntryValue(existing, base map[string]any) (existingEntry, bool) {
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
	if !mapsEqual(stripped, base) {
		return existingEntry{}, false
	}
	return existingEntry{flags: canonicalFlags(flags), stale: stale}, true
}

func mapsEqual(left, right map[string]any) bool {
	leftJSON, leftErr := sjson.Marshal(left)
	rightJSON, rightErr := sjson.Marshal(right)
	return leftErr == nil && rightErr == nil && string(leftJSON) == string(rightJSON)
}

func resolveConfigTarget(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return path, nil
	}
	return "", err
}

func readConfigDocument(path string) (map[string]any, os.FileMode, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, 0o600, nil
	}
	if err != nil {
		return nil, 0, errors.New("storage")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, 0, errors.New("storage")
	}
	if info.Size() > configReadLimit {
		return nil, 0, errors.New("mcp_config_invalid")
	}
	data, err := io.ReadAll(io.LimitReader(file, configReadLimit+1))
	if err != nil || int64(len(data)) > configReadLimit {
		return nil, 0, errors.New("mcp_config_invalid")
	}
	if len(data) == 0 || isWhitespace(data) {
		return map[string]any{}, info.Mode().Perm(), nil
	}
	var document map[string]any
	if err := sjson.Unmarshal(data, &document); err != nil || document == nil {
		return nil, 0, errors.New("mcp_config_invalid")
	}
	return document, info.Mode().Perm(), nil
}

func writeConfigDocument(path string, document map[string]any, mode os.FileMode) error {
	data, err := sjson.MarshalPretty(document)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temporary, err := os.CreateTemp(filepath.Dir(path), ".msime-mcp-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(mode); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

func regularDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isAbsolute(path string) bool { return filepath.IsAbs(path) }

func isWhitespace(data []byte) bool {
	for _, value := range data {
		switch value {
		case ' ', '\t', '\r', '\n':
		default:
			return false
		}
	}
	return true
}
