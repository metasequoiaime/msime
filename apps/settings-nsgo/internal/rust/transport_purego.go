//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
	"github.com/nsgo-dev/nsgo/core"

	"msime/core/account"
	"msime/core/dictionary/query"
	"msime/core/engine"
	"msime/core/svc"
	"msime/settings-nsgo/internal/hostenv"
)

// settingsHostABI is the msime_settings_host_abi value this client speaks.
const settingsHostABI = 1

// library is a loaded host library: symbol lookup and unloading, implemented per OS by open_unix.go and open_windows.go.
type library interface {
	lookup(name string) (uintptr, error)
	close() error
}

// puregoTransport 调用过渡期的 libmsime_settings_host。每个绑定函数都返回 *byte，避免把 uintptr 转回指针。
type puregoTransport struct {
	lib  library
	abi  func() int32
	init func(*byte, uintptr) *byte
	call func(*byte, uintptr, *byte, uintptr) *byte
	free func(*byte)

	closed atomic.Bool
}

// hostAPITransport 调用最终的 libmsime_host_api，并把同一份库交给 Go Engine 绑定。
type hostAPITransport struct {
	lib                   library
	abi                   func() uint32
	call                  func(*byte, uintptr, *byte, uintptr) *byte
	free                  func(*byte)
	snapshotVersion       func(*byte, uintptr) *byte
	snapshotPrepare       func(*byte, uintptr, uintptr, uintptr) *byte
	snapshotDiscard       func(uint64) *byte
	snapshotActivate      func(uint64, *byte, uintptr) *byte
	translationGlossSave  func(*byte, uintptr, *byte, uintptr) *byte
	candidateGlossRequest func(*byte, uintptr, *byte, uintptr) *byte
	engine                *engine.Engine
	closed                atomic.Bool
}

// openPurego 优先打开 host-api。旧 settings-host 仍保留为迁移期间的回退。
func openPurego(path string) (Transport, error) {
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("rust: host library path %q is not absolute", path)
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("rust: host library: %w", err)
	}
	lib, err := openLibrary(path)
	if err != nil {
		return nil, err
	}
	if _, err := lib.lookup("msime_client_abi_version"); err == nil {
		return openHostAPI(path, lib)
	}
	return openSettingsHost(lib)
}

func openHostAPI(path string, lib library) (Transport, error) {
	t := &hostAPITransport{lib: lib}
	bind := func(fptr any, name string) error {
		addr, err := lib.lookup(name)
		if err != nil {
			return fmt.Errorf("rust: %s: %w", name, err)
		}
		purego.RegisterFunc(fptr, addr)
		return nil
	}
	for _, b := range []struct {
		fptr any
		name string
	}{
		{&t.abi, "msime_client_abi_version"},
		{&t.call, "msime_client_call"},
		{&t.free, "msime_client_string_free"},
		{&t.snapshotVersion, "msime_client_snapshot_version"},
		{&t.snapshotPrepare, "msime_client_snapshot_prepare"},
		{&t.snapshotDiscard, "msime_client_snapshot_discard"},
		{&t.snapshotActivate, "msime_client_snapshot_activate"},
		{&t.translationGlossSave, "msime_client_translation_gloss_save"},
		{&t.candidateGlossRequest, "msime_client_candidate_gloss_request"},
	} {
		if err := bind(b.fptr, b.name); err != nil {
			_ = lib.close()
			return nil, err
		}
	}
	if got := t.abi(); got != 3 {
		_ = lib.close()
		return nil, fmt.Errorf("rust: msime_client_abi_version is %d, want 3", got)
	}
	selected, err := engine.Open(path)
	if err != nil {
		_ = lib.close()
		return nil, fmt.Errorf("rust: open Engine from host-api: %w", err)
	}
	t.engine = selected
	return t, nil
}

func openSettingsHost(lib library) (Transport, error) {
	t := &puregoTransport{lib: lib}
	bind := func(fptr any, name string) error {
		addr, err := lib.lookup(name)
		if err != nil {
			return fmt.Errorf("rust: %s: %w", name, err)
		}
		purego.RegisterFunc(fptr, addr)
		return nil
	}
	for _, b := range []struct {
		fptr any
		name string
	}{
		{&t.abi, "msime_settings_host_abi"},
		{&t.init, "msime_settings_host_init"},
		{&t.call, "msime_settings_host_call"},
		{&t.free, "msime_settings_host_string_free"},
	} {
		if err := bind(b.fptr, b.name); err != nil {
			_ = lib.close()
			return nil, err
		}
	}
	if got := t.abi(); got != settingsHostABI {
		_ = lib.close()
		return nil, fmt.Errorf("rust: msime_settings_host_abi is %d, want %d", got, settingsHostABI)
	}
	return t, nil
}

// WubiCodesEngine 返回同一份 host-api 镜像的五笔查码适配器。
func (t *hostAPITransport) WubiCodesEngine() svc.WubiCodesEngine {
	return hostAPIDictionary{engine: t.engine}
}

// PersonalDictionaryEngine 返回用户词条镜像和设置页共用的个人词库适配器。
func (t *hostAPITransport) PersonalDictionaryEngine() svc.PersonalDictionaryEngine {
	return hostAPIPersonalDictionary{engine: t.engine}
}

// AcquireMaintenanceLease 返回同一份 Engine 的词库维护租约。
func (t *hostAPITransport) AcquireMaintenanceLease(userData, dictionaries string, timeout time.Duration) (io.Closer, error) {
	return t.engine.AcquireMaintenanceLease(userData, dictionaries, timeout)
}

// E2EEngine 返回同一份 host-api 镜像的端到端驱动，账号层只调用其纯数据接口。
func (t *hostAPITransport) E2EEngine() account.E2ECodec { return t.engine }

// VoiceHotwordsEngine 返回同一份 host-api 镜像的用户词库读取适配器。
func (t *hostAPITransport) VoiceHotwordsEngine() svc.VoiceHotwordsEngine {
	return hostAPIDictionary{engine: t.engine}
}

// DictionaryRequestEngine 返回同一份 host-api 镜像的词库读取会话适配器。
func (t *hostAPITransport) DictionaryRequestEngine() svc.DictionaryRequestEngine {
	return hostAPIDictionary{engine: t.engine}
}

// DictionaryMutationEngine 与读取端共用同一份 Engine 镜像和维护租约。
func (t *hostAPITransport) DictionaryMutationEngine() svc.DictionaryMutationEngine { return t.engine }

// DictionaryLearningCountEngine 返回同一份 Engine 的只读学习记录计数原语。
func (t *hostAPITransport) DictionaryLearningCountEngine() svc.DictionaryLearningCountEngine {
	return t.engine
}

// ScriptModuleValidator 返回同一份 host-api 镜像的纯模块校验器。
func (t *hostAPITransport) ScriptModuleValidator() svc.ScriptModuleValidator {
	return t.engine
}

// SnapshotProcessor 返回同一份 host-api 镜像的快照准备与激活适配器。
func (t *hostAPITransport) SnapshotProcessor() svc.SnapshotProcessor {
	return &hostSnapshotProcessor{host: t}
}

// TranslationGlossSaver 返回同一份 host-api 镜像的释义持久化适配器。
func (t *hostAPITransport) TranslationGlossSaver() svc.TranslationGlossSaver {
	return hostAPITranslationGlossSaver{host: t}
}

// CandidateGlossProcessor 返回同一份 host-api 镜像的候选释义适配器。
func (t *hostAPITransport) CandidateGlossProcessor() svc.CandidateGlossProcessor {
	return hostAPICandidateGlossProcessor{host: t}
}

// EmojiCatalogEngine 返回同一份 host-api 镜像的本地表情目录适配器。
func (t *hostAPITransport) EmojiCatalogEngine() svc.EmojiCatalogEngine {
	return hostAPIEmojiCatalog{engine: t.engine}
}

// EnglishCompletionsEngine 返回同一份 host-api 镜像的英文补全适配器。
func (t *hostAPITransport) EnglishCompletionsEngine() svc.EnglishCompletionsEngine {
	return hostAPIEnglishCompletions{engine: t.engine}
}

// PronunciationEngine 返回同一份 host-api 镜像的离线读音适配器。
func (t *hostAPITransport) PronunciationEngine() svc.PronunciationEngine {
	return hostAPIPronunciation{engine: t.engine}
}

// HandwritingEngine 返回同一份 host-api 镜像的离线手写适配器。
func (t *hostAPITransport) HandwritingEngine() svc.HandwritingEngine {
	return hostAPIHandwriting{engine: t.engine}
}

// GlossBreakdownEngine 返回同一份 host-api 镜像的离线拆词适配器。
func (t *hostAPITransport) GlossBreakdownEngine() svc.GlossBreakdownEngine {
	return hostAPIGlossBreakdown{engine: t.engine}
}

// LearnedTranslationEngine 返回同一份 host-api 镜像的已学习释义适配器。
func (t *hostAPITransport) LearnedTranslationEngine() svc.LearnedTranslationEngine {
	return hostAPILearnedTranslation{engine: t.engine}
}

// LocalTranslationEngine 让 Go 路由通过同一份宿主库执行本地翻译任务。
func (t *hostAPITransport) LocalTranslationEngine() svc.LocalTranslationEngine { return t }

var _ svc.LocalTranslationEngine = (*hostAPITransport)(nil)

func (t *hostAPITransport) LocalTranslation(ctx context.Context, method string, request []byte) ([]byte, error) {
	return t.Call(ctx, method, request)
}

func (t *hostAPITransport) SessionStoreEngine() svc.SessionStoreEngine { return t }

var _ svc.SessionStoreEngine = (*hostAPITransport)(nil)

func (t *hostAPITransport) SessionStore(ctx context.Context, request []byte) ([]byte, error) {
	return t.Call(ctx, "session_store", request)
}

// DictionaryHansEngine 返回同一份 host-api 镜像的汉字导入适配器。
func (t *hostAPITransport) DictionaryHansEngine() svc.DictionaryHansEngine {
	return hostAPIDictionaryHans{engine: t.engine}
}

// RustHooks 表示 host-api 不携带 settings-host 的 Rust post hook。
func (t *hostAPITransport) RustHooks() bool { return false }

type hostAPIDictionary struct{ engine *engine.Engine }

type hostAPIPersonalDictionary struct{ engine *engine.Engine }

func (adapter hostAPIPersonalDictionary) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]svc.PersonalDictionaryEntry, bool, error) {
	entries, more, err := adapter.engine.UserDictionaryList(resources, userData, cache, dictionaries, offset, limit)
	if err != nil {
		return nil, false, err
	}
	result := make([]svc.PersonalDictionaryEntry, len(entries))
	for i, entry := range entries {
		result[i] = svc.PersonalDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return result, more, nil
}

func (adapter hostAPIPersonalDictionary) UserDictionaryEdit(resources, userData, cache, dictionaries string, previous, replacement *svc.PersonalDictionaryEntry, requestID string) error {
	convert := func(entry *svc.PersonalDictionaryEntry) *engine.UserDictionaryEntry {
		if entry == nil {
			return nil
		}
		return &engine.UserDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return adapter.engine.UserDictionaryEdit(resources, userData, cache, dictionaries, convert(previous), convert(replacement), requestID)
}

func (adapter hostAPIPersonalDictionary) UserDictionaryReset(resources, userData, cache, dictionaries string) error {
	return adapter.engine.UserDictionaryReset(resources, userData, cache, dictionaries)
}

func (adapter hostAPIPersonalDictionary) DictionaryLearningCount(resources, userData, cache, dictionaries string) (uint64, *uint64, error) {
	return adapter.engine.DictionaryLearningCount(resources, userData, cache, dictionaries)
}

func (adapter hostAPIPersonalDictionary) DictionaryLearningHabits(resources, userData, cache, dictionaries string, stream func([]byte) bool) (uint64, error) {
	return adapter.engine.DictionaryLearningHabits(resources, userData, cache, dictionaries, stream)
}

func (adapter hostAPIPersonalDictionary) DictionaryStateStream(resources, userData, cache, dictionaries string, stream func([]byte) bool) error {
	return adapter.engine.DictionaryStateStream(resources, userData, cache, dictionaries, stream)
}

func (adapter hostAPIPersonalDictionary) DictionaryStateMerge(resources, userData, cache, dictionaries string, mainDictionary bool, maximumRecords uint32, stream func([]byte) int64) (string, error) {
	return adapter.engine.DictionaryStateMerge(resources, userData, cache, dictionaries, mainDictionary, maximumRecords, stream)
}

func (adapter hostAPIPersonalDictionary) DictionaryHabitsMerge(resources, userData, cache, dictionaries string, maximumRecords uint32, stream func([]byte) int64) (string, error) {
	return adapter.engine.DictionaryHabitsMerge(resources, userData, cache, dictionaries, maximumRecords, stream)
}

func (adapter hostAPIDictionary) OpenDictionaryReader(paths query.Paths) (query.Reader, error) {
	return adapter.engine.OpenDictionaryReader(paths)
}

type hostAPITranslationGlossSaver struct{ host *hostAPITransport }

type hostAPICandidateGlossProcessor struct{ host *hostAPITransport }

type hostAPIEmojiCatalog struct{ engine *engine.Engine }

type hostAPIEnglishCompletions struct{ engine *engine.Engine }

type hostAPIPronunciation struct{ engine *engine.Engine }

type hostAPIHandwriting struct{ engine *engine.Engine }

type hostAPIGlossBreakdown struct{ engine *engine.Engine }

type hostAPILearnedTranslation struct{ engine *engine.Engine }

type hostAPIDictionaryHans struct{ engine *engine.Engine }

func (e hostAPIEmojiCatalog) EmojiCatalog(request []byte, resources string) (json.RawMessage, error) {
	return e.engine.EmojiCatalog(request, resources)
}

func (e hostAPIEnglishCompletions) EnglishCompletions(request []byte, resources string) (json.RawMessage, error) {
	return e.engine.EnglishCompletions(request, resources)
}

func (e hostAPIPronunciation) Pronunciation(request []byte, resources string) (json.RawMessage, error) {
	return e.engine.Pronunciation(request, resources)
}

func (e hostAPIHandwriting) HandwritingLocal(model string, strokes [][]svc.HandwritingPoint) ([]string, error) {
	converted := make([][]engine.HandwritingPoint, len(strokes))
	for i, stroke := range strokes {
		converted[i] = make([]engine.HandwritingPoint, len(stroke))
		for j, point := range stroke {
			converted[i][j] = engine.HandwritingPoint{X: point.X, Y: point.Y}
		}
	}
	return e.engine.HandwritingLocal(model, converted)
}

func (e hostAPIGlossBreakdown) GlossBreakdown(request []byte, resources string) (json.RawMessage, error) {
	return e.engine.GlossBreakdown(request, resources)
}

func (e hostAPILearnedTranslation) LearnedTranslation(request []byte) (json.RawMessage, error) {
	return e.engine.LearnedTranslation(request)
}

func (e hostAPIDictionaryHans) DictionaryHansEntries(text []byte, resources string) (json.RawMessage, error) {
	return e.engine.DictionaryHansEntries(text, resources)
}

func (s hostAPIDictionary) WubiCodes(resources, userData, cache, dictionaries, text string) (json.RawMessage, error) {
	return s.engine.WubiCodes(resources, userData, cache, dictionaries, text)
}

func (s hostAPITranslationGlossSaver) SaveTranslationGloss(request []byte, userData string) ([]byte, error) {
	requestPointer, requestLength := bytesArg(request)
	userDataBytes := []byte(userData)
	userDataPointer, userDataLength := bytesArg(userDataBytes)
	out := s.host.translationGlossSave(requestPointer, requestLength, userDataPointer, userDataLength)
	runtime.KeepAlive(request)
	runtime.KeepAlive(userDataBytes)
	return takeCString(out, s.host.free)
}

func (s hostAPICandidateGlossProcessor) ProcessCandidateGloss(request []byte, resources string) ([]byte, error) {
	requestPointer, requestLength := bytesArg(request)
	resourcesBytes := []byte(resources)
	resourcesPointer, resourcesLength := bytesArg(resourcesBytes)
	out := s.host.candidateGlossRequest(requestPointer, requestLength, resourcesPointer, resourcesLength)
	runtime.KeepAlive(request)
	runtime.KeepAlive(resourcesBytes)
	return takeCString(out, s.host.free)
}

func (s hostAPIDictionary) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]svc.VoiceDictionaryEntry, bool, error) {
	entries, more, err := s.engine.UserDictionaryList(resources, userData, cache, dictionaries, offset, limit)
	if err != nil {
		return nil, false, err
	}
	result := make([]svc.VoiceDictionaryEntry, len(entries))
	for i, entry := range entries {
		result[i] = svc.VoiceDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return result, more, nil
}

// Init 校验并记录旧宿主库接受的同一组设置参数。
func (t *hostAPITransport) Init(_ context.Context, params []byte) ([]byte, error) {
	if t.closed.Load() {
		return nil, ErrClosed
	}
	return svc.Init(params), nil
}

// Call 转发到 msime_client_call。C 调用无法中断，所以只在开始前检查 ctx。
func (t *hostAPITransport) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if t.closed.Load() {
		return nil, ErrClosed
	}
	m := []byte(method)
	mp, mn := bytesArg(m)
	pp, pn := bytesArg(params)
	out := t.call(mp, mn, pp, pn)
	runtime.KeepAlive(m)
	runtime.KeepAlive(params)
	return takeCString(out, t.free)
}

// Close 阻止新调用。Engine 和 Rust worker 线程仍在使用 host-api 镜像，因此保持映射。
func (t *hostAPITransport) Close() error {
	t.closed.Store(true)
	return nil
}

// Init calls msime_settings_host_init with params ({platform, edition, host_options_path}).
func (t *puregoTransport) Init(_ context.Context, params []byte) ([]byte, error) {
	if t.closed.Load() {
		return nil, ErrClosed
	}
	p, n := bytesArg(params)
	out := t.init(p, n)
	runtime.KeepAlive(params)
	return takeCString(out, t.free)
}

// Call forwards to msime_settings_host_call. The C call cannot be interrupted, so ctx is only checked before it starts.
func (t *puregoTransport) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if t.closed.Load() {
		return nil, ErrClosed
	}
	m := []byte(method)
	mp, mn := bytesArg(m)
	pp, pn := bytesArg(params)
	out := t.call(mp, mn, pp, pn)
	runtime.KeepAlive(m)
	runtime.KeepAlive(params)
	return takeCString(out, t.free)
}

// Close makes later calls fail with ErrClosed; calls already in the library finish normally. The library stays mapped: worker threads the Rust side started may still be running its code, and unloading under them would crash the process.
func (t *puregoTransport) Close() error {
	t.closed.Store(true)
	return nil
}

// LocalTranslationEngine 让旧 settings-host 也通过窄边界承载本地翻译，避免 Go 路由直接依赖总 Rust caller。
func (t *puregoTransport) LocalTranslationEngine() svc.LocalTranslationEngine { return t }

var _ svc.LocalTranslationEngine = (*puregoTransport)(nil)

func (t *puregoTransport) LocalTranslation(ctx context.Context, method string, request []byte) ([]byte, error) {
	return t.Call(ctx, method, request)
}

func (t *puregoTransport) SessionStoreEngine() svc.SessionStoreEngine { return t }

var _ svc.SessionStoreEngine = (*puregoTransport)(nil)

func (t *puregoTransport) SessionStore(ctx context.Context, request []byte) ([]byte, error) {
	return t.Call(ctx, "session_store", request)
}

// platformTransport opens the desktop host library named by env.
func platformTransport(env hostenv.Env, _ *core.Scope) (Transport, error) {
	path, err := env.LibraryPath()
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, errors.New("rust: no host library: set MSIME_HOST_LIBRARY")
	}
	return openPurego(path)
}
