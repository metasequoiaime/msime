package svc

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/resources"
)

type dictionaryUpdateStatus struct {
	_               serde.Serde `serde:"UpdateStatus,deny_unknown_fields"`
	Enabled         bool        `json:"enabled" serde:"enabled"`
	Version         string      `json:"version" serde:"version"`
	Phase           string      `json:"phase" serde:"phase"`
	CheckedAt       uint64      `json:"checked_at" serde:"checked_at"`
	DownloadedBytes uint64      `json:"downloaded_bytes" serde:"downloaded_bytes"`
	TotalBytes      uint64      `json:"total_bytes" serde:"total_bytes"`
	Error           *string     `json:"error" serde:"error"`
	CanRollback     bool        `json:"can_rollback" serde:"can_rollback"`
	PendingRestart  bool        `json:"pending_restart" serde:"pending_restart"`
}

type dictionaryUpdateConfig struct {
	_       serde.Serde `serde:"Config,deny_unknown_fields"`
	Enabled bool        `json:"enabled" serde:"enabled"`
}

type dictionaryUpdatesAction struct {
	_         serde.Serde `serde:"Updates,deny_unknown_fields"`
	Operation string      `json:"operation" serde:"operation"`
	Command   string      `json:"command" serde:"command"`
	Enabled   *bool       `json:"enabled" serde:"enabled"`
}

func dictionaryUpdatesLocalCall(optionsRaw, actionRaw []byte) ([]byte, bool) {
	var operation struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal(actionRaw, &operation) != nil || operation.Operation != "updates" {
		return nil, false
	}
	var options dictionaryHostOptions
	var action dictionaryUpdatesAction
	if serde.Parse(optionsRaw, &options) != nil || serde.Parse(actionRaw, &action) != nil || options.APIVersion != 1 || options.Preferences.Validate() != nil || options.edition() == nil || options.PreferencesDirectory == nil || !pathtrust.IsAbs(*options.PreferencesDirectory) {
		return Err("dictionary_update_invalid", nil), true
	}
	if action.Command != "status" && action.Command != "configure" && action.Command != "rollback" {
		return nil, false
	}
	root := filepath.Join(*options.PreferencesDirectory, "dictionary-updates")
	if storage.RejectSymlink(root) != nil {
		return Err("dictionary_update_storage", nil), true
	}
	if action.Command == "configure" {
		if action.Enabled == nil {
			return Err("dictionary_update_invalid", nil), true
		}
		if _, err := storage.CreateDirectoryAndCheck(root); err != nil {
			return Err("dictionary_update_storage", nil), true
		}
		data, _ := sjson.Marshal(dictionaryUpdateConfig{Enabled: *action.Enabled})
		if err := storage.ReplacePrivateFile(filepath.Join(root, "config.json"), data); err != nil {
			return Err("dictionary_update_storage", nil), true
		}
	}
	if action.Command == "rollback" {
		baseline, err := options.edition().ResourceSet()
		if err != nil {
			return Err("dictionary_update_invalid", nil), true
		}
		result, err := resources.RollbackDictionaryUpdate(*options.PreferencesDirectory, baseline)
		if err != nil {
			if errors.Is(err, resources.ErrInvalidManifest) || strings.Contains(err.Error(), "invalid installed dictionary update") {
				return Err("dictionary_update_invalid", nil), true
			}
			return Err("dictionary_update_storage", nil), true
		}
		status := dictionaryReadUpdateStatus(root)
		status.Enabled = false
		status.Phase = "rolled_back"
		status.Error = nil
		status.PendingRestart = true
		status.CanRollback = result.HasActive
		if result.ActiveVersion == "" {
			status.Version = "随应用安装"
		} else {
			status.Version = result.ActiveVersion
		}
		if err := dictionaryWriteUpdateStatus(root, status); err != nil {
			return Err("dictionary_update_storage", nil), true
		}
		return OK(status), true
	}
	status := dictionaryReadUpdateStatus(root)
	if config, err := dictionaryReadUpdateConfig(root); err == nil {
		status.Enabled = config
	}
	return OK(status), true
}

func dictionaryWriteUpdateStatus(root string, status dictionaryUpdateStatus) error {
	data, err := sjson.Marshal(status)
	if err != nil {
		return err
	}
	return storage.ReplacePrivateFile(filepath.Join(root, "status.json"), data)
}

func dictionaryReadUpdateStatus(root string) dictionaryUpdateStatus {
	status := dictionaryUpdateStatus{Enabled: true, Version: "随应用安装"}
	file, err := storage.OpenPrivateFile(filepath.Join(root, "status.json"))
	if err != nil {
		return status
	}
	defer file.Close()
	var loaded dictionaryUpdateStatus
	if serde.Parse(readLimited(file), &loaded) == nil {
		status = loaded
	}
	status.Enabled = true
	if status.Version == "" {
		status.Version = "随应用安装"
	}
	return status
}

func readLimited(file io.Reader) []byte {
	data, err := io.ReadAll(io.LimitReader(file, 2*1024*1024+1))
	if err != nil || len(data) > 2*1024*1024 {
		return nil
	}
	return data
}

func dictionaryReadUpdateConfig(root string) (bool, error) {
	file, err := storage.OpenPrivateFile(filepath.Join(root, "config.json"))
	if err != nil {
		return true, err
	}
	defer file.Close()
	var value dictionaryUpdateConfig
	if err := serde.Parse(readLimited(file), &value); err != nil {
		return false, errors.New("invalid update config")
	}
	return value.Enabled, nil
}
