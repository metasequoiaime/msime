package svc

import (
	"errors"
	"os"
	"sort"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/plugins"
	"uuid"
)

func pluginsImportGo(request *pluginsRequest, source string, validator ScriptModuleValidator) ([]byte, bool) {
	if validator == nil && request.ScriptPage {
		return Err("engine_unavailable", nil), true
	}
	pack, err := (plugins.Reader{ScriptValidator: validator}).ReadSource(source)
	if errors.Is(err, plugins.ErrNeedsNative) {
		return Err("engine_unavailable", nil), true
	}
	if err == nil && pack.Kind == plugins.Script && !request.ScriptPage {
		policy, ok := validator.(plugins.ScriptImportPolicy)
		if !ok {
			return Err("engine_unavailable", nil), true
		}
		allow, known, policyErr := policy.ScriptImportWithoutPage()
		if policyErr != nil {
			return Err("engine_error", nil), true
		}
		if !known {
			return Err("engine_unavailable", nil), true
		}
		if !allow {
			return Err("plugin_invalid", map[string]string{"detail": "kind 不是已知的插件类型"}), true
		}
	}
	if err == nil {
		err = pluginsInstallPackage(pathtrust.Join(request.StateRoot, "plugins"), pack)
	}
	if err == nil {
		return OK(pack.Summary), true
	}
	return pluginsError(err), true
}

func pluginsError(err error) []byte {
	var failure *plugins.Error
	if errors.As(err, &failure) {
		if failure.Detail != "" {
			return Err(failure.Code, map[string]string{"detail": failure.Detail})
		}
		return Err(failure.Code, nil)
	}
	return Err("storage", nil)
}

func pluginsInstallPackage(root string, pack *plugins.Package) error {
	return pluginsWithRootWrite(root, func(directory *storage.Directory) error { return pluginsInstallPrepared(directory, pack, true) })
}

func pluginsWithRootWrite(root string, operation func(*storage.Directory) error) error {
	if created, err := storage.CreateDirectoryAndCheck(root); err != nil || !created {
		return &plugins.Error{Code: "plugin_storage"}
	}
	return pluginsWithExistingRootWrite(root, func(directory *storage.Directory) error {
		pluginsSweepLeftovers(directory, time.Now())
		return operation(directory)
	})
}

func pluginsWithExistingRootWrite(root string, operation func(*storage.Directory) error) error {
	write, err := plugins.LockRootWrite(root)
	if err != nil {
		return err
	}
	defer write.Close()
	directory := write.Directory
	return operation(directory)
}

// pluginsInstallPrepared 的调用方已持有根目录锁，并已校验包的完整字节。
func pluginsInstallPrepared(directory *storage.Directory, pack *plugins.Package, replace bool) error {
	return pluginsInstallWithBuilder(directory, replace, func() (*plugins.Package, error) { return pack, nil })
}

// 暂存目录先于编辑器渲染建立，保留存储失败与内容错误的先后顺序。
func pluginsInstallWithBuilder(directory *storage.Directory, replace bool, build func() (*plugins.Package, error)) error {
	stagingName := ".staging-" + uuid.New().String()
	if err := directory.CreateDirectory(stagingName); err != nil {
		return err
	}
	defer directory.RemoveTree(stagingName)
	staging, err := directory.OpenDirectory(stagingName)
	if err != nil {
		return err
	}
	pack, err := build()
	if err != nil {
		staging.Close()
		return err
	}
	names := make([]string, 0, len(pack.Files))
	for name := range pack.Files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		created, writeErr := staging.WriteFileNoClobber(name, pack.Files[name])
		if writeErr != nil || !created {
			staging.Close()
			if writeErr != nil {
				return writeErr
			}
			return &plugins.Error{Code: "plugin_storage"}
		}
	}
	if err := staging.Close(); err != nil {
		return err
	}
	kind := string(pack.Kind)
	if err := directory.CreateDirectory(kind); err != nil && !errors.Is(err, os.ErrExist) {
		return &plugins.Error{Code: "plugin_storage"}
	}
	kindDirectory, err := directory.OpenDirectory(kind)
	if err != nil {
		return &plugins.Error{Code: "plugin_storage"}
	}
	defer kindDirectory.Close()
	if !replace {
		if info, err := kindDirectory.StatEntry(pack.ID); err == nil && info.Type.IsDir() {
			return &plugins.Error{Code: "plugin_exists"}
		}
	}
	if pack.Kind == plugins.Script {
		info, err := kindDirectory.StatEntry(pack.ID)
		replacesInstalled := err == nil && info.Type.IsDir()
		if err == nil && !replacesInstalled {
			if err := kindDirectory.RemoveFile(pack.ID); err != nil {
				return err
			}
		}
		if err := plugins.InstallScriptGrant(directory, pack.ID, pack.Summary["content_hash"].(string), replacesInstalled); err != nil {
			return err
		}
	}
	return pluginsReplaceStaging(directory, stagingName, kindDirectory, pack.ID)
}

func pluginsReplaceStaging(directory *storage.Directory, stagingName string, kindDirectory *storage.Directory, id string) error {
	backup := ""
	if info, err := kindDirectory.StatEntry(id); err == nil && info.Type.IsDir() {
		backup = ".replaced-" + id + "-" + uuid.New().String()
		if err := storage.Rename(kindDirectory, id, kindDirectory, backup); err != nil {
			return &plugins.Error{Code: "plugin_storage"}
		}
	} else if err == nil {
		// 散落的文件或链接可以替换，包目录的链接不会被跟随。
		if err := kindDirectory.RemoveFile(id); err != nil {
			return err
		}
	}
	if err := storage.Rename(directory, stagingName, kindDirectory, id); err != nil {
		if backup != "" {
			_ = storage.Rename(kindDirectory, backup, kindDirectory, id)
		}
		return &plugins.Error{Code: "plugin_storage"}
	}
	if backup != "" {
		_ = kindDirectory.RemoveTree(backup)
	}
	return nil
}

func pluginsSweepLeftovers(root *storage.Directory, now time.Time) {
	sweep := func(directory *storage.Directory) {
		names, err := directory.ReadNames()
		if err != nil {
			return
		}
		for _, name := range names {
			if !strings.HasPrefix(name, ".staging-") && !strings.HasPrefix(name, ".replaced-") && !strings.HasPrefix(name, ".old-") {
				continue
			}
			child, err := directory.OpenDirectory(name)
			if err != nil {
				continue
			}
			info, err := child.Stat()
			child.Close()
			if err == nil && now.Sub(info.ModTime()) >= time.Hour {
				_ = directory.RemoveTree(name)
			}
		}
	}
	sweep(root)
	for _, kind := range plugins.Kind("").SerdeVariants() {
		if directory, err := root.OpenDirectory(kind); err == nil {
			sweep(directory)
			directory.Close()
		}
	}
}
