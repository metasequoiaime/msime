// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package msimeengine is a Go binding of msime-engine-capi, the C library of the 水杉输入法 (Metasequoia IME) input engine.
//
// It has two variants with the same API, selected at build time. The purego variant (load_unix.go, load_windows.go) loads the shared library at run time with dlopen or LoadLibrary and needs no cgo; darwin, linux and windows builds get it, with or without cgo, unless the static variant is selected. The static variant (load_cgo.go) is built when cgo && (msime_engine_static || ios): the program links the C library (-lmsime_engine) and Open only names the image the functions are linked into. Android's :core c-shared library selects it with -tags msime_engine_static; every iOS build with cgo, which is every GOOS=ios build and the Mac Catalyst slices of nsgo build -embed -target ios, selects it through the ios build tag, because an iOS app cannot dlopen the engine and nsgo does not pass an app's build tags to go build. Function calls go through purego.RegisterFunc in both variants.
//
// The contracts are the ones of crates/engine-capi/README.md and include/msime_engine.h: one Library per process (the C library keeps process-wide caches and threads and must not be unloaded, so Library has no Close), Sessions that are not safe for overlapping calls (Session serializes them with a mutex), strings the library lends copied into Go strings before the call returns, and msime_engine_last_error read on the same OS thread as the failing call.
package msimeengine

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Error is a failed msime_engine_* call: the function, its status and the msime_engine_last_error text of the thread that made the call.
type Error struct {
	Function string
	Status   Status
	Message  string
}

func (e *Error) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("%s: %s (%d)", e.Function, e.Status, int32(e.Status))
	}
	return fmt.Sprintf("%s: %s (%d): %s", e.Function, e.Status, int32(e.Status), e.Message)
}

// Is makes errors.Is(err, StatusStale) and the like match the status.
func (e *Error) Is(target error) bool {
	status, ok := target.(Status)
	return ok && status == e.Status
}

// ErrClosed is returned by every Session method after Close.
var ErrClosed = errors.New("msimeengine: session is closed")

// Library is the loaded C library with all 38 functions of ABI 1.1 bound, plus the function groups of later ABI minor versions the library has (groups.go). Its methods are the process-level functions and may be called from any goroutine at the same time.
type Library struct {
	path string
	// abi is msime_engine_abi_version, read once by Open.
	abi uint32
	// groupTables holds the function table of each bound group at the group's index, nil for a group the library is too old for; Open fills it and nothing changes it afterwards.
	groupTables []any

	abiVersion        func() uint32
	version           func() string
	lastError         func() string
	stringFree        func(text *byte)
	setLogCallback    func(callback uintptr, userData uintptr) int32
	prepareRuntime    func(paths *cPaths, contentID *byte, contentIDLen uintptr, dictionaries **byte) int32
	prepareRuntimeFor func(paths *cPaths, contentID *byte, contentIDLen uintptr, schemes uint32, dictionaries **byte) int32
	flushLearning     func(flags uint32) int32
	releaseCaches     func() int32
	closeDatabases    func() int32
	preloadModel      func(kind uint32, path *byte, pathLen uintptr, bytes *byte, bytesLen uintptr) int32
	userDictList      func(paths *cPaths, offset, limit, flags uint32, json **byte) int32
	userDictValidate  func(entry *byte, entryLen uintptr, normalized **byte) int32
	userDictEdit      func(paths *cPaths, edit *byte, editLen uintptr) int32
	resetLearning     func(paths *cPaths) int32
	resetLearningFor  func(paths *cPaths, schemes uint32) int32
	sessionNew        func(options *byte, optionsLen uintptr, session *uintptr) int32
	sessionFree       func(session uintptr) int32
	switchScheme      func(session uintptr, scheme uint32) int32
	setInt            func(session uintptr, option uint32, value int64) int32
	setString         func(session uintptr, option uint32, value *byte, valueLen uintptr) int32
	resetContext      func(session uintptr) int32
	keyChar           func(session uintptr, character uint8, flags uint32, result *cResult) int32
	candidateKey      func(session uintptr, digit uint8, result *cResult) int32
	keyPunct          func(session uintptr, character uint8, result *cResult) int32
	command           func(session uintptr, command uint32, result *cResult) int32
	setCaret          func(session uintptr, caretByte int64) int32
	stateGet          func(session uintptr, state *cState) int32
	candidateGet      func(session uintptr, revision uint64, index uint32, candidate *cCandidate) int32
	expandCandidates  func(session uintptr, grew *uint32) int32
	stateJSON         func(session uintptr, json **byte) int32
	selectCandidate   func(session uintptr, revision uint64, index uint32, result *cResult) int32
	selectEdge        func(session uintptr, revision uint64, index uint32, edge uint32, result *cResult) int32
	finish            func(session uintptr, revision uint64, firstIndex uint32, result *cResult) int32
	pin               func(session uintptr, revision uint64, index uint32, result *cResult) int32
	remove            func(session uintptr, revision uint64, index uint32, result *cResult) int32
	fixPosition       func(session uintptr, revision uint64, index uint32, position int32, result *cResult) int32
	clearPosition     func(session uintptr, revision uint64, index uint32, result *cResult) int32

	// logMu serializes SetLogCallback; logID is the registry key of the handler currently registered with the library, 0 for none.
	logMu sync.Mutex
	logID uintptr
}

// staticVariant is true in the static variant, whose load_cgo.go sets it during package initialization.
var staticVariant bool

// Open loads the C library from an explicit absolute path (libmsime_engine.1.dylib, libmsime_engine.so.1, msime_engine.dll, or the libmsime_engine_capi.* that a plain cargo build produces) and binds every function: the 38 of ABI 1.1, then each registered group whose ABI minor version the library has. It fails when the library's ABI major version is not ABIMajor or its minor version is older than ABIMinor. The library stays loaded for the life of the process.
func Open(path string) (*Library, error) {
	return open(path, registeredGroups())
}

// open is Open with the groups to bind given explicitly.
func open(path string, list []*group) (*Library, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("msimeengine: library path %q is not absolute", path)
	}
	handle, err := loadLibrary(path)
	if err != nil {
		return nil, fmt.Errorf("msimeengine: load %s: %w", path, err)
	}
	l := &Library{path: path}
	if err := l.bind(handle, "msime_engine_abi_version", &l.abiVersion); err != nil {
		return nil, err
	}
	abi := l.abiVersion()
	l.abi = abi
	if major, minor := abi>>16, abi&0xffff; major != ABIMajor || minor < ABIMinor {
		return nil, fmt.Errorf("msimeengine: %s has ABI %d.%d, this binding needs %d.%d or a later %d.x", path, major, minor, ABIMajor, ABIMinor, ABIMajor)
	}
	symbols := []struct {
		name string
		fptr any
	}{
		{"msime_engine_version", &l.version},
		{"msime_engine_last_error", &l.lastError},
		{"msime_engine_string_free", &l.stringFree},
		{"msime_engine_set_log_callback", &l.setLogCallback},
		{"msime_engine_prepare_runtime", &l.prepareRuntime},
		{"msime_engine_prepare_runtime_for", &l.prepareRuntimeFor},
		{"msime_engine_flush_learning", &l.flushLearning},
		{"msime_engine_release_caches", &l.releaseCaches},
		{"msime_engine_close_databases", &l.closeDatabases},
		{"msime_engine_preload_model", &l.preloadModel},
		{"msime_engine_user_dict_list", &l.userDictList},
		{"msime_engine_user_dict_validate", &l.userDictValidate},
		{"msime_engine_user_dict_edit", &l.userDictEdit},
		{"msime_engine_reset_learning", &l.resetLearning},
		{"msime_engine_reset_learning_for", &l.resetLearningFor},
		{"msime_engine_session_new", &l.sessionNew},
		{"msime_engine_session_free", &l.sessionFree},
		{"msime_engine_switch_scheme", &l.switchScheme},
		{"msime_engine_set_int", &l.setInt},
		{"msime_engine_set_string", &l.setString},
		{"msime_engine_reset_context", &l.resetContext},
		{"msime_engine_key_char", &l.keyChar},
		{"msime_engine_candidate_key", &l.candidateKey},
		{"msime_engine_key_punct", &l.keyPunct},
		{"msime_engine_command", &l.command},
		{"msime_engine_set_caret", &l.setCaret},
		{"msime_engine_state_get", &l.stateGet},
		{"msime_engine_candidate_get", &l.candidateGet},
		{"msime_engine_expand_candidates", &l.expandCandidates},
		{"msime_engine_state_json", &l.stateJSON},
		{"msime_engine_select", &l.selectCandidate},
		{"msime_engine_select_edge", &l.selectEdge},
		{"msime_engine_finish", &l.finish},
		{"msime_engine_pin", &l.pin},
		{"msime_engine_remove", &l.remove},
		{"msime_engine_fix_position", &l.fixPosition},
		{"msime_engine_clear_position", &l.clearPosition},
	}
	for _, symbol := range symbols {
		if err := l.bind(handle, symbol.name, symbol.fptr); err != nil {
			return nil, err
		}
	}
	if err := l.bindGroups(handle, list); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Library) bind(handle uintptr, name string, fptr any) error {
	symbol, err := lookupSymbol(handle, name)
	if err != nil {
		return fmt.Errorf("msimeengine: %s has no %s: %w", l.path, name, err)
	}
	purego.RegisterFunc(fptr, symbol)
	return nil
}

// call runs one library call and turns a non-zero status into an *Error. msime_engine_last_error is thread-local, so the goroutine stays on one OS thread from the call until the message is copied.
func (l *Library) call(function string, body func() int32) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	status := Status(body())
	if status == StatusOK {
		return nil
	}
	return &Error{Function: function, Status: status, Message: l.lastError()}
}

// takeString copies a string the library allocated and frees it with msime_engine_string_free.
func (l *Library) takeString(text *byte) string {
	value := cString(text)
	l.stringFree(text)
	return value
}

// Path is the path Open loaded.
func (l *Library) Path() string { return l.path }

// ABIVersion is msime_engine_abi_version: (major << 16) | minor.
func (l *Library) ABIVersion() uint32 { return l.abiVersion() }

// Version is msime_engine_version, the library's release version.
func (l *Library) Version() string { return l.version() }

// PrepareRuntime is msime_engine_prepare_runtime: it prepares the generation user_data/dictionaries/<contentID> for every scheme and returns that directory, the Dictionaries of later Paths and Options. paths.Dictionaries is not read.
func (l *Library) PrepareRuntime(paths Paths, contentID string) (string, error) {
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	var out *byte
	err := l.call("msime_engine_prepare_runtime", func() int32 {
		return l.prepareRuntime(&c, stringData(contentID), uintptr(len(contentID)), &out)
	})
	if err != nil {
		return "", err
	}
	return l.takeString(out), nil
}

// PrepareRuntimeFor is msime_engine_prepare_runtime_for: PrepareRuntime for the given schemes only, which must equal the session's enabled_schemes.
func (l *Library) PrepareRuntimeFor(paths Paths, contentID string, schemes SchemeSet) (string, error) {
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	var out *byte
	err := l.call("msime_engine_prepare_runtime_for", func() int32 {
		return l.prepareRuntimeFor(&c, stringData(contentID), uintptr(len(contentID)), uint32(schemes), &out)
	})
	if err != nil {
		return "", err
	}
	return l.takeString(out), nil
}

// FlushLearning is msime_engine_flush_learning. With FlushStopThread it also stops the background writer; call it after every session is closed and before the process exits.
func (l *Library) FlushLearning(flags FlushFlags) error {
	return l.call("msime_engine_flush_learning", func() int32 { return l.flushLearning(uint32(flags)) })
}

// ReleaseCaches is msime_engine_release_caches.
func (l *Library) ReleaseCaches() error {
	return l.call("msime_engine_release_caches", l.releaseCaches)
}

// CloseDatabases is msime_engine_close_databases; call it before deleting or replacing a data directory.
func (l *Library) CloseDatabases() error {
	return l.call("msime_engine_close_databases", l.closeDatabases)
}

// PreloadModel is msime_engine_preload_model. path is where sessions read the model (absolute); the library copies data. A nil or empty data withdraws the model given earlier for path.
func (l *Library) PreloadModel(kind ModelKind, path string, data []byte) error {
	var bytes *byte
	if len(data) > 0 {
		bytes = unsafe.SliceData(data)
	}
	return l.call("msime_engine_preload_model", func() int32 {
		return l.preloadModel(uint32(kind), stringData(path), uintptr(len(path)), bytes, uintptr(len(data)))
	})
}

// UserDictList is msime_engine_user_dict_list: up to limit entries (0 means 100) from offset, ordered by kind, key and value.
func (l *Library) UserDictList(paths Paths, offset, limit uint32, flags UserDictFlags) (UserDictPage, error) {
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	var out *byte
	err := l.call("msime_engine_user_dict_list", func() int32 {
		return l.userDictList(&c, offset, limit, uint32(flags), &out)
	})
	if err != nil {
		return UserDictPage{}, err
	}
	var page UserDictPage
	if err := json.Unmarshal([]byte(l.takeString(out)), &page); err != nil {
		return UserDictPage{}, fmt.Errorf("msimeengine: msime_engine_user_dict_list returned unreadable JSON: %w", err)
	}
	return page, nil
}

// UserDictValidate is msime_engine_user_dict_validate: the entry normalized the way UserDictEdit would store it, or an *Error with StatusInvalidArgument whose Message is the engine's English reason, suitable for the user.
func (l *Library) UserDictValidate(entry Entry) (Entry, error) {
	text, err := json.Marshal(entry)
	if err != nil {
		return Entry{}, err
	}
	input := string(text)
	var out *byte
	err = l.call("msime_engine_user_dict_validate", func() int32 {
		return l.userDictValidate(stringData(input), uintptr(len(input)), &out)
	})
	if err != nil {
		return Entry{}, err
	}
	var normalized Entry
	if err := json.Unmarshal([]byte(l.takeString(out)), &normalized); err != nil {
		return Entry{}, fmt.Errorf("msimeengine: msime_engine_user_dict_validate returned unreadable JSON: %w", err)
	}
	return normalized, nil
}

// UserDictEdit is msime_engine_user_dict_edit. It fails with StatusBusy while any session (in any process) is open on these paths.
func (l *Library) UserDictEdit(paths Paths, edit UserDictEdit) error {
	text, err := json.Marshal(edit)
	if err != nil {
		return err
	}
	input := string(text)
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	return l.call("msime_engine_user_dict_edit", func() int32 {
		return l.userDictEdit(&c, stringData(input), uintptr(len(input)))
	})
}

// ResetLearning is msime_engine_reset_learning. It fails with StatusBusy while any session is open on these paths.
func (l *Library) ResetLearning(paths Paths) error {
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	return l.call("msime_engine_reset_learning", func() int32 { return l.resetLearning(&c) })
}

// ResetLearningFor is msime_engine_reset_learning_for, for a generation prepared with PrepareRuntimeFor and the same schemes.
func (l *Library) ResetLearningFor(paths Paths, schemes SchemeSet) error {
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	return l.call("msime_engine_reset_learning_for", func() int32 { return l.resetLearningFor(&c, uint32(schemes)) })
}

// The log bridge: one purego callback for the whole process (purego callbacks are never freed and their number is limited), dispatching on the user_data the library hands back, which is a key into logHandlers rather than a Go pointer, so C never holds Go memory.
var (
	logBridgeOnce sync.Once
	logBridge     uintptr
	logHandlers   sync.Map
	logNextID     atomic.Uintptr
)

// deliverLog runs on whatever thread the library logs from, possibly several at once and possibly a library thread Go did not create. The uintptr result is unused by C; Windows callbacks must have one.
func deliverLog(userData uintptr, message *byte, length uintptr) uintptr {
	if handler, ok := logHandlers.Load(userData); ok {
		handler.(func(string))(string(unsafe.Slice(message, length)))
	}
	return 0
}

// SetLogCallback is msime_engine_set_log_callback: engine warnings go to handler instead of standard error; nil restores standard error. The registration is process-wide and replaces the previous one; once SetLogCallback returns the previous handler is never called again.
//
// handler may run on any thread, including the library's own background threads, and on several at once, so it must be safe for concurrent use. It must return quickly, must not panic (a panic cannot unwind through the C library and ends the process), and must not call into the library: from inside it the library rejects SetLogCallback with StatusBusy and drops lines logged on that thread, and a Session method would wait forever for the session that is logging.
func (l *Library) SetLogCallback(handler func(message string)) error {
	l.logMu.Lock()
	defer l.logMu.Unlock()
	previous := l.logID
	if handler == nil {
		err := l.call("msime_engine_set_log_callback", func() int32 { return l.setLogCallback(0, 0) })
		if err != nil {
			return err
		}
		l.logID = 0
		logHandlers.Delete(previous)
		return nil
	}
	logBridgeOnce.Do(func() { logBridge = purego.NewCallback(deliverLog) })
	id := logNextID.Add(1)
	logHandlers.Store(id, handler)
	err := l.call("msime_engine_set_log_callback", func() int32 { return l.setLogCallback(logBridge, id) })
	if err != nil {
		logHandlers.Delete(id)
		return err
	}
	l.logID = id
	logHandlers.Delete(previous)
	return nil
}

// NewSession is msime_engine_session_new with typed options (version 1 is filled in).
func (l *Library) NewSession(options Options) (*Session, error) {
	text, err := json.Marshal(optionsV1{Version: 1, Options: options})
	if err != nil {
		return nil, err
	}
	return l.NewSessionJSON(text)
}

// NewSessionJSON is msime_engine_session_new with the options JSON as given, for keys this binding does not type.
func (l *Library) NewSessionJSON(options []byte) (*Session, error) {
	input := string(options)
	var handle uintptr
	err := l.call("msime_engine_session_new", func() int32 {
		return l.sessionNew(stringData(input), uintptr(len(input)), &handle)
	})
	if err != nil {
		return nil, err
	}
	return &Session{lib: l, handle: handle}, nil
}
