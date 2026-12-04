package svc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/netx"
	"msime/core/prefs"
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

func dictionaryUpdatesLocalCall(optionsRaw, actionRaw []byte, deps ...*Deps) ([]byte, bool) {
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
	if action.Command != "status" && action.Command != "configure" && action.Command != "rollback" && action.Command != "automatic" && action.Command != "check" {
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
	if action.Command == "automatic" && !dictionaryUpdateAutomaticDue(status, uint64(time.Now().Unix())) {
		return OK(status), true
	}
	if action.Command == "automatic" && len(deps) > 0 && deps[0] != nil && deps[0].Network != nil {
		baseline, baselineErr := options.edition().ResourceSet()
		if baselineErr != nil {
			return Err("dictionary_update_invalid", nil), true
		}
		updateContext := dictionaryUpdateContext(*options.PreferencesDirectory, options, baseline)
		status.Phase = "checking"
		status.CheckedAt = uint64(time.Now().Unix())
		if err := dictionaryWriteUpdateStatus(root, status); err != nil {
			return Err("dictionary_update_storage", nil), true
		}
		go dictionaryRunAutomaticUpdate(updateContext, deps[0].Network)
		return OK(status), true
	}
	if action.Command == "check" && len(deps) > 0 && deps[0] != nil && deps[0].Network != nil {
		client, err := deps[0].Network.Client(netx.Profile{Endpoint: "https://api.github.com", UserAgent: "msime-dictionary-updater", TotalTimeout: 60 * time.Second, ConnectTimeout: 15 * time.Second, ReadIdleTimeout: 60 * time.Second, HTTPSOnly: true, RedirectLimit: 0})
		if err == nil {
			defer client.Close()
			fetch := func(ctx context.Context, url string) (io.ReadCloser, error) {
				req, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
				if requestErr != nil {
					return nil, requestErr
				}
				response, requestErr := client.Do(req)
				if requestErr != nil {
					return nil, requestErr
				}
				if response.StatusCode < 200 || response.StatusCode >= 300 {
					response.Body.Close()
					return nil, errors.New("http status")
				}
				return response.Body, nil
			}
			rangeFetch := func(ctx context.Context, url string, offset uint64) (io.ReadCloser, bool, error) {
				req, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
				if requestErr != nil {
					return nil, false, requestErr
				}
				if offset > 0 {
					req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
				}
				response, requestErr := client.Do(req)
				if requestErr != nil {
					return nil, false, requestErr
				}
				if response.StatusCode < 200 || response.StatusCode >= 300 {
					response.Body.Close()
					return nil, false, errors.New("http status")
				}
				return response.Body, response.StatusCode == http.StatusPartialContent, nil
			}
			baseline, baselineErr := options.edition().ResourceSet()
			if baselineErr == nil {
				languages := ""
				if options.LanguageDictionaries != nil {
					languages = *options.LanguageDictionaries
				}
				onDemand := resources.OnDemandArtifacts(resources.RustTargetOS(runtime.GOOS))
				var onDemandNames []string
				for _, group := range onDemand {
					onDemandNames = append(onDemandNames, group...)
				}
				result, checkErr := resources.CheckDictionaryUpdate(context.Background(), resources.DictionaryUpdateContext{StateRoot: *options.PreferencesDirectory, Resources: options.Resources, Baseline: baseline, Languages: languages, Format: 1, OnDemand: onDemandNames, Fetch: fetch, RangeFetch: rangeFetch}, false)
				if checkErr == nil {
					return OK(result), true
				}
				return Err(checkErr.Error(), nil), true
			}
		}
	}
	if action.Command == "automatic" || action.Command == "check" {
		return Err("dictionary_update_network", nil), true
	}
	return OK(status), true
}

func dictionaryUpdateContext(state string, options dictionaryHostOptions, baseline resources.ResourceSet) resources.DictionaryUpdateContext {
	languages := ""
	if options.LanguageDictionaries != nil {
		languages = *options.LanguageDictionaries
	}
	onDemand := resources.OnDemandArtifacts(resources.RustTargetOS(runtime.GOOS))
	var names []string
	for _, group := range onDemand {
		names = append(names, group...)
	}
	mirrors := []string{}
	if mirror := options.Preferences.VoiceInput.ASRModelMirror; mirror != "" && prefs.ValidModelMirror(mirror) {
		mirrors = append(mirrors, mirror)
	}
	return resources.DictionaryUpdateContext{StateRoot: state, Resources: options.Resources, Baseline: baseline, Languages: languages, Format: 1, OnDemand: names, Mirrors: mirrors}
}

func dictionaryRunAutomaticUpdate(update resources.DictionaryUpdateContext, network *netx.Service) {
	client, err := network.Client(netx.Profile{Endpoint: "https://api.github.com", UserAgent: "msime-dictionary-updater", TotalTimeout: 60 * time.Second, ConnectTimeout: 15 * time.Second, ReadIdleTimeout: 60 * time.Second, HTTPSOnly: true, RedirectLimit: 0})
	if err != nil {
		return
	}
	defer client.Close()
	update.Fetch = func(ctx context.Context, url string) (io.ReadCloser, error) {
		req, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if requestErr != nil {
			return nil, requestErr
		}
		response, requestErr := client.Do(req)
		if requestErr != nil {
			return nil, requestErr
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			response.Body.Close()
			return nil, errors.New("http status")
		}
		return response.Body, nil
	}
	update.RangeFetch = func(ctx context.Context, url string, offset uint64) (io.ReadCloser, bool, error) {
		req, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if requestErr != nil {
			return nil, false, requestErr
		}
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		response, requestErr := client.Do(req)
		if requestErr != nil {
			return nil, false, requestErr
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			response.Body.Close()
			return nil, false, errors.New("http status")
		}
		return response.Body, response.StatusCode == http.StatusPartialContent, nil
	}
	_, _ = resources.CheckDictionaryUpdate(context.Background(), update, true)
}

func dictionaryUpdateAutomaticDue(status dictionaryUpdateStatus, now uint64) bool {
	if !status.Enabled {
		return false
	}
	if now < status.CheckedAt {
		return true
	}
	return now-status.CheckedAt >= 24*60*60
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
