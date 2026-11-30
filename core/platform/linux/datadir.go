//go:build linux && !android

package linux

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/edition"
)

const (
	DataDirMarker         = ".metasequoiaime-data"
	datadirOptions        = "runtime-options.json"
	datadirMaxOptions     = 1024 * 1024
	datadirStagingPrefix  = ".msime-data-migration-"
	datadirMarkerContents = "Metasequoia IME user data directory.\n"
)

type DataDirMoveError uint8

const (
	DataDirInvalidSource DataDirMoveError = iota
	DataDirInvalidTarget
	DataDirTargetNotEmpty
	DataDirBusy
	DataDirCopy
	DataDirPublish
)

func (failure DataDirMoveError) Error() string { return failure.Code() }
func (failure DataDirMoveError) Code() string {
	switch failure {
	case DataDirInvalidSource:
		return "data_directory_unavailable"
	case DataDirInvalidTarget:
		return "data_directory_invalid"
	case DataDirTargetNotEmpty:
		return "data_directory_not_empty"
	case DataDirBusy:
		return "data_directory_busy"
	default:
		return "data_directory_move_failed"
	}
}

func DataDirErrorCode(err error) string {
	var failure DataDirMoveError
	if errors.As(err, &failure) {
		return failure.Code()
	}
	return DataDirCopy.Code()
}

type DataDirStatusResult struct {
	IsDefault bool   `json:"isDefault"`
	Path      string `json:"path"`
}

type DataDirMoveResult struct {
	InputMethodRestarted bool   `json:"inputMethodRestarted"`
	IsDefault            bool   `json:"isDefault"`
	Path                 string `json:"path"`
	RetainedOldData      bool   `json:"retainedOldData"`
}

type DataDirMoveOutcome struct{ RetainedOldData bool }

type datadirLocatorBackup struct {
	path      string
	contents  []byte
	rewritten []byte
}

// DataDirMovePlan 不写盘也不中断宿主：先验证目录、空目标及所有定位器，再允许取得双租约。
type DataDirMovePlan struct {
	source, target, defaultRoot string
	rewrites                    []datadirLocatorBackup
}

func datadirCanonicalize(path string) (string, error) {
	if path == "" {
		return "", os.ErrNotExist
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(resolved)
}

func DataDirDefaultRoot(getenv func(string) string) (string, bool) {
	base, ok := SetupConfigHome(getenv("XDG_CONFIG_HOME"), getenv("HOME"))
	if !ok {
		return "", false
	}
	return pathtrust.Join(base, edition.LinuxPackageIdentityOrFull().ClientDirectory), true
}

func datadirPinned(name string) bool {
	if !utf8.ValidString(name) {
		return false
	}
	for _, pinned := range []string{datadirOptions, "ai-provider.json", "tencent-provider.json", "voice-provider.json"} {
		if name == pinned || strings.TrimSuffix(name, ".new") == pinned {
			return true
		}
	}
	return false
}

func datadirStaging(name string) bool {
	return utf8.ValidString(name) && strings.HasPrefix(name, datadirStagingPrefix)
}

func datadirStateEntries(source string) ([]string, error) {
	entries, err := os.ReadDir(source)
	if err != nil {
		return nil, DataDirInvalidSource
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !datadirPinned(name) && name != DataDirMarker && !datadirStaging(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

func datadirTargetEmpty(target, defaultRoot string) (bool, error) {
	directory, err := os.Open(target)
	if err != nil {
		return false, DataDirInvalidTarget
	}
	defer directory.Close()
	// Rust 的 read_dir 按原目录顺序遇到第一个拒绝项便返回，不能用 os.ReadDir 的名称排序改变错误优先级。
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return false, DataDirInvalidTarget
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			return false, DataDirInvalidTarget
		}
		name := entry.Name()
		if name == DataDirMarker || datadirStaging(name) || (pathtrust.Same(target, defaultRoot) && datadirPinned(name)) {
			continue
		}
		return false, nil
	}
	return true, nil
}

func datadirRebase(value any, source, target string) any {
	switch value := value.(type) {
	case string:
		if pathtrust.IsAbs(value) {
			if rest, ok := pathtrust.StripPrefix(value, source); ok {
				if rest == "" {
					return target
				}
				return pathtrust.Join(target, rest)
			}
		}
	case []any:
		for i, item := range value {
			value[i] = datadirRebase(item, source, target)
		}
	case map[string]any:
		for key, item := range value {
			value[key] = datadirRebase(item, source, target)
		}
	}
	return value
}

func datadirReadLocator(path, source, writtenSource, target string) (datadirLocatorBackup, error) {
	parent, hasParent := pathtrust.Parent(path)
	name, hasName := pathtrust.FileName(path)
	if !hasParent || !hasName {
		return datadirLocatorBackup{}, DataDirPublish
	}
	if err := pathtrust.RejectSymlinkedComponents(parent); err != nil {
		return datadirLocatorBackup{}, DataDirPublish
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return datadirLocatorBackup{}, DataDirPublish
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return datadirLocatorBackup{}, DataDirPublish
	}
	defer directory.Close()
	file, err := directory.OpenFile(name)
	if err != nil {
		return datadirLocatorBackup{}, DataDirPublish
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, datadirMaxOptions+1))
	if err != nil || len(contents) > datadirMaxOptions {
		return datadirLocatorBackup{}, DataDirPublish
	}
	document, err := serde.ParseValue(contents)
	if err != nil {
		return datadirLocatorBackup{}, DataDirPublish
	}
	if _, ok := document.(map[string]any); !ok {
		return datadirLocatorBackup{}, DataDirPublish
	}
	document = datadirRebase(document, writtenSource, target)
	if !pathtrust.Same(writtenSource, source) {
		document = datadirRebase(document, source, target)
	}
	rewritten, err := sjson.MarshalPretty(document)
	if err != nil {
		return datadirLocatorBackup{}, DataDirPublish
	}
	return datadirLocatorBackup{path: path, contents: contents, rewritten: rewritten}, nil
}

func datadirAtomicWriteAt(directory *storage.Directory, name string, contents []byte, mode fs.FileMode) error {
	return directory.WriteFileWithMode(name, contents, mode)
}

func datadirAtomicWrite(path string, contents []byte) error {
	parent, hasParent := pathtrust.Parent(path)
	name, hasName := pathtrust.FileName(path)
	if !hasParent || !hasName {
		return os.ErrInvalid
	}
	if err := pathtrust.RejectSymlinkedComponents(parent); err != nil {
		return err
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return err
	}
	defer directory.Close()
	file, err := directory.OpenFile(name)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return datadirAtomicWriteAt(directory, name, contents, info.Mode())
}

func datadirValidateDirectory(path string, failure DataDirMoveError) (string, error) {
	if !pathtrust.IsAbs(path) {
		return "", failure
	}
	if err := pathtrust.RejectSymlinkedComponents(path); err != nil {
		return "", failure
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", failure
	}
	canonical, err := datadirCanonicalize(path)
	if err != nil {
		return "", failure
	}
	return canonical, nil
}

func datadirHasMarker(directory string) bool {
	info, err := os.Lstat(pathtrust.Join(directory, DataDirMarker))
	return err == nil && info.Mode().IsRegular()
}

func datadirWriteMarker(path string) error {
	if err := pathtrust.RejectSymlinkedComponents(path); err != nil {
		return err
	}
	directory, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.WriteFile(DataDirMarker, []byte(datadirMarkerContents))
}

func DataDirPlanMove(source, writtenSource, target, defaultRoot string, locators []string) (*DataDirMovePlan, error) {
	var err error
	if source, err = datadirValidateDirectory(source, DataDirInvalidSource); err != nil {
		return nil, err
	}
	if target, err = datadirValidateDirectory(target, DataDirInvalidTarget); err != nil {
		return nil, err
	}
	if defaultRoot, err = datadirCanonicalize(defaultRoot); err != nil {
		return nil, DataDirInvalidSource
	}
	if pathtrust.Same(source, target) {
		return nil, nil
	}
	_, underSource := pathtrust.StripPrefix(target, source)
	_, containsSource := pathtrust.StripPrefix(source, target)
	_, underDefault := pathtrust.StripPrefix(target, defaultRoot)
	if _, ok := pathtrust.Parent(target); !ok || underSource || containsSource || (!pathtrust.Same(target, defaultRoot) && underDefault) {
		return nil, DataDirInvalidTarget
	}
	empty, err := datadirTargetEmpty(target, defaultRoot)
	if err != nil {
		return nil, err
	}
	if !empty {
		return nil, DataDirTargetNotEmpty
	}
	seen := map[string]bool{}
	plan := &DataDirMovePlan{source: source, target: target, defaultRoot: defaultRoot}
	for _, locator := range locators {
		canonical, err := datadirCanonicalize(locator)
		if err != nil {
			canonical = locator
		}
		if seen[canonical] {
			continue
		}
		seen[canonical] = true
		backup, err := datadirReadLocator(locator, source, writtenSource, target)
		if err != nil {
			return nil, err
		}
		plan.rewrites = append(plan.rewrites, backup)
	}
	return plan, nil
}

func datadirAbsoluteOption(document map[string]any, key string) (string, bool) {
	value, ok := document[key].(string)
	return value, ok && pathtrust.IsAbs(value)
}
func datadirSameDirectory(first, second string) bool {
	left, le := datadirCanonicalize(first)
	right, re := datadirCanonicalize(second)
	if le != nil || re != nil {
		return le != nil && re != nil
	}
	return pathtrust.Same(left, right)
}

func DataDirStatus(document map[string]any, defaultRoot string) (DataDirStatusResult, error) {
	path, ok := datadirAbsoluteOption(document, "preferences_directory")
	if !ok {
		return DataDirStatusResult{}, DataDirInvalidSource
	}
	return DataDirStatusResult{Path: SetupLossy(path), IsDefault: datadirSameDirectory(path, defaultRoot)}, nil
}

func DataDirMove(document map[string]any, options, target, defaultRoot string, hold func(string, string) (io.Closer, error), restart func() bool) (DataDirMoveResult, error) {
	source, ok := datadirAbsoluteOption(document, "preferences_directory")
	if !ok {
		return DataDirMoveResult{}, DataDirInvalidSource
	}
	userData, ok := datadirAbsoluteOption(document, "user_data")
	if !ok {
		return DataDirMoveResult{}, DataDirInvalidSource
	}
	dictionaries, ok := datadirAbsoluteOption(document, "dictionaries")
	if info, err := os.Stat(dictionaries); !ok || err != nil || !info.IsDir() {
		dictionaries = userData
	}
	if !pathtrust.IsAbs(target) {
		return DataDirMoveResult{}, DataDirInvalidTarget
	}
	var locators []string
	if options != "" {
		locators = append(locators, options)
	}
	locator := pathtrust.Join(defaultRoot, datadirOptions)
	if info, err := os.Stat(locator); err == nil && info.Mode().IsRegular() {
		locators = append(locators, locator)
	}
	if len(locators) == 0 {
		return DataDirMoveResult{}, DataDirInvalidSource
	}
	isDefault := datadirSameDirectory(target, defaultRoot)
	plan, err := DataDirPlanMove(source, source, target, defaultRoot, locators)
	if err != nil {
		return DataDirMoveResult{}, err
	}
	outcome, restarted, err := DataDirMoveHoldingHosts(plan, func() (io.Closer, error) { return hold(userData, dictionaries) }, restart)
	if err != nil {
		return DataDirMoveResult{}, err
	}
	path, err := datadirCanonicalize(target)
	if err != nil {
		path = target
	}
	return DataDirMoveResult{Path: SetupLossy(path), IsDefault: isDefault, RetainedOldData: outcome.RetainedOldData, InputMethodRestarted: restarted}, nil
}
