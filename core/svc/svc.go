package svc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"sync"
	"time"

	"msime/core/account"
	"msime/core/dictionary/mutate"
	"msime/core/dictionary/query"
	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/router"
	"msime/core/wire"
)

// Deps 是区域处理器除参数以外的依赖；Register 补齐可默认的成员。
type Deps struct {
	// Network 由启动入口显式创建，偏好安装与 HTTP 客户端共用此拥有者；Register 将其关闭绑定到同一个 Core。
	Network *netx.Service
	// InstallNetwork 是 Store 和监视器使用的内存安装端口。提供 Network 时始终从该拥有者派生；仅注册底层区域时也可直接注入安装端口，不创建另一个 HTTP 服务。
	InstallNetwork func(prefs.NetworkPreferences)
	// E2ECodec 是进程唯一引擎提供的端到端驱动；账号层只使用无 I/O 的数据接口。
	E2ECodec account.E2ECodec
	// VoiceHotwordsEngine 为离线语音热词读取用户词库分页；未注入时返回 engine_unavailable。
	VoiceHotwordsEngine VoiceHotwordsEngine
	// AcquireMaintenanceLease 由同一已选引擎提供两个绝对目录的维护租约；未配置时为 nil，不把原生加载器带进平台业务或移动客户端。
	AcquireMaintenanceLease func(userData, dictionaries string, timeout time.Duration) (io.Closer, error)
	// SnapshotProcessor 提供快照 process 的 Engine 准备与激活适配器；未注入时保留 Rust 的完整处理路径。
	SnapshotProcessor SnapshotProcessor
	// SnapshotQueueEngine 提供宿主原生快照队列的完整 process 请求；用于无法在 Go 中承载 native 回调的移动宿主。
	SnapshotQueueEngine SnapshotQueueEngine
	// SnapshotVersionReader 提供不需要完整 process 适配器的本机版本读取；未注入时由 SnapshotProcessor 或 Rust 处理。
	SnapshotVersionReader SnapshotVersionReader
	// TranslationGlossSaver 提供桌面释义缓存写入适配器。
	TranslationGlossSaver TranslationGlossSaver
	// CandidateGlossProcessor 提供桌面候选释义查询适配器。
	CandidateGlossProcessor CandidateGlossProcessor
	// EmojiCatalogEngine 提供 Engine 所有的本地表情目录查询；插件符号组仍由 Rust 回退。
	EmojiCatalogEngine EmojiCatalogEngine
	// EnglishCompletionsEngine 提供 Engine 所有的本地英文补全与纠错查询。
	EnglishCompletionsEngine EnglishCompletionsEngine
	// PronunciationEngine 提供 Engine 所有的离线读音查询。
	PronunciationEngine PronunciationEngine
	// HandwritingEngine 提供 Engine 的单字离线手写识别；分格和候选组合留在 Go 宿主。
	HandwritingEngine HandwritingEngine
	// GlossBreakdownEngine 提供 Engine 的离线中文候选逐词英文释义。
	GlossBreakdownEngine GlossBreakdownEngine
	// LearnedTranslationEngine 提供 Engine 的私有已学习释义查询与写入。
	LearnedTranslationEngine LearnedTranslationEngine
	// LocalTranslationEngine 提供本地翻译任务的宿主推理边界。
	LocalTranslationEngine LocalTranslationEngine
	// SessionStoreEngine 提供宿主注入会话存储的读写和锁边界。生产实现应实现 SessionStoreEngine，测试可注入兼容 Call 夹具。
	SessionStoreEngine any
	// DictionaryHansEngine 提供 Engine 的只读汉字导入拼音预览。
	DictionaryHansEngine DictionaryHansEngine
	// DictionaryImportEntriesEngine 提供移动宿主的词库导入预览 ABI。
	DictionaryImportEntriesEngine DictionaryImportEntriesEngine
	// DictionaryCollectionsEngine 提供移动宿主的词库集合完整请求 ABI。
	DictionaryCollectionsEngine DictionaryCollectionsEngine
	// UserWordsMirrorEngine 提供移动宿主的个人词条镜像 ABI。
	UserWordsMirrorEngine UserWordsMirrorEngine
	// CommunityEngine 提供移动宿主的社区完整请求 ABI。
	CommunityEngine CommunityEngine
	// CloudDictionaryEngine 提供移动宿主的云词库原生边界 ABI。
	CloudDictionaryEngine CloudDictionaryEngine
	// CloudSyncEngine 提供移动宿主的云同步编排原生边界 ABI。
	CloudSyncEngine CloudSyncEngine
	// AccountGlossEngine 提供移动宿主的账号释义请求与解析原生边界 ABI。
	AccountGlossEngine AccountGlossEngine
	// AccountNameEngine 提供移动宿主的昵称规范化原生边界 ABI。
	AccountNameEngine AccountNameEngine
	// CommonPhrasesEngine 提供移动宿主的常用语存储原生边界 ABI。
	CommonPhrasesEngine CommonPhrasesEngine
	// AccountIOSSettingsEngine 提供移动宿主设置同步的原生边界 ABI。
	AccountIOSSettingsEngine AccountIOSSettingsEngine
	// WubiCodesEngine 提供 Engine 的只读五笔查码。
	WubiCodesEngine WubiCodesEngine
	// DictionaryRequestEngine 提供 dictionary 读取原语与请求范围的共享租约。
	DictionaryRequestEngine DictionaryRequestEngine
	// DictionaryRequestJSONEngine 提供移动宿主的完整 dictionary 读取请求 ABI。
	DictionaryRequestJSONEngine DictionaryRequestJSONEngine
	// DictionaryMutationEngine 提供同一 Engine 的维护窗口和校验原语。
	DictionaryMutationEngine DictionaryMutationEngine
	// DictionaryLearningCountEngine 提供 Engine 的只读学习记录计数原语。
	DictionaryLearningCountEngine DictionaryLearningCountEngine
	// DictionaryLearningHabitsEngine 提供 Engine 的输入习惯导出原语。
	DictionaryLearningHabitsEngine DictionaryLearningHabitsEngine
	// DictionaryStateStreamEngine 提供 Engine 的词库学习状态流原语。
	DictionaryStateStreamEngine DictionaryStateStreamEngine
	DictionaryStateMergeEngine  DictionaryStateMergeEngine
	DictionaryHabitsMergeEngine DictionaryHabitsMergeEngine
	// ScriptModuleValidator 复用进程唯一 Engine 的模块校验，授权事务由 Go 持有。
	ScriptModuleValidator ScriptModuleValidator
	// PersonalDictionaryEngine 提供桌面个人词库的 Engine-owned list/edit/reset 子集。
	PersonalDictionaryEngine PersonalDictionaryEngine
	// PersonalDictionaryRequestEngine 提供移动宿主的个人词库完整请求 ABI。
	PersonalDictionaryRequestEngine PersonalDictionaryRequestEngine
	// PersonalDictionarySyncEngine 提供移动宿主的个人词库队列同步 ABI。
	PersonalDictionarySyncEngine PersonalDictionarySyncEngine
	// Rust calls the Rust core directly, past routing and post hooks (router.Options.RegisterWithRust). RouterOptions sets it before Register runs; it is nil when Register is called without a Rust core.
	Rust router.Caller
	// HostParams returns the params of the last successful Init; Params when nil.
	HostParams func() (HostParams, bool)
	// Getenv reads the process environment; os.Getenv when nil.
	Getenv func(string) string
	// Now is the clock; time.Now when nil.
	Now func() time.Time
}

// VoiceHotwordsEngine 是 voice_hotwords 所需的窄引擎边界。
type VoiceHotwordsEngine interface {
	UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]VoiceDictionaryEntry, bool, error)
}

// VoiceDictionaryEntry 是引擎返回的一条用户词库记录。
type VoiceDictionaryEntry struct {
	Kind   string
	Key    string
	Value  string
	Weight int64
}

// DictionaryValidationEntry 是引擎规范化个人词条的窄数据边界。
type DictionaryValidationEntry struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
}

// SnapshotPrepareRequest 是 Go worker 交给 Engine 适配器的准备参数。
type SnapshotPrepareRequest struct {
	Options           []byte
	StagingRoot       string
	SnapshotPath      string
	SnapshotSHA256    string
	ExpectedDigest    string
	EngineRecords     int
	ActivationID      string
	KeepLocalLearning bool
}

// PreparedSnapshot 是一次尚未发布的 Engine 准备结果。
type PreparedSnapshot struct {
	Activate func(expectedDigest string) (nextVersion string, err error)
	Discard  func() error
}

// SnapshotProcessor 是 snapshot_queue process 的 Engine 边界。准备可以在 worker 锁外执行，Activate 由队列状态事务调用。
type SnapshotProcessor interface {
	PreviewLocalVersion(options []byte) (string, error)
	DurableLocalVersion(options []byte) (string, error)
	PrepareSnapshot(ctx context.Context, request SnapshotPrepareRequest) (PreparedSnapshot, error)
}

// SnapshotQueueEngine 是快照队列 native process 的完整请求边界。
type SnapshotQueueEngine interface {
	SnapshotQueue(request []byte) ([]byte, error)
}

// SnapshotVersionReader 是 snapshot_version 与快照队列活动 state 的 Engine 版本读取边界。
type SnapshotVersionReader interface {
	PreviewLocalVersion(options []byte) (string, error)
}

// TranslationGlossSaver 是桌面释义持久化所需的窄宿主边界。
type TranslationGlossSaver interface {
	SaveTranslationGloss(request []byte, userData string) ([]byte, error)
}

// CandidateGlossProcessor 是桌面候选释义查询所需的窄宿主边界。
type CandidateGlossProcessor interface {
	ProcessCandidateGloss(request []byte, resources string) ([]byte, error)
}

// EmojiCatalogEngine 是本地表情、颜文字和符号目录的 Engine 边界。
type EmojiCatalogEngine interface {
	EmojiCatalog(request []byte, resources string) (json.RawMessage, error)
}

// EnglishCompletionsEngine 是本地英文补全与纠错的 Engine 边界。
type EnglishCompletionsEngine interface {
	EnglishCompletions(request []byte, resources string) (json.RawMessage, error)
}

// PronunciationEngine 是离线读音查询的 Engine 边界。
type PronunciationEngine interface {
	Pronunciation(request []byte, resources string) (json.RawMessage, error)
}

// HandwritingEngine 是离线手写单字识别的 Engine 边界。
type HandwritingEngine interface {
	HandwritingLocal(model string, strokes [][]HandwritingPoint) ([]string, error)
}

// HandwritingPoint 是 420×420 手写画布上的一个点。
type HandwritingPoint struct {
	X float32
	Y float32
}

// GlossBreakdownEngine 是离线中文候选拆词释义的 Engine 边界。
type GlossBreakdownEngine interface {
	GlossBreakdown(request []byte, resources string) (json.RawMessage, error)
}

// LearnedTranslationEngine 是私有已学习释义的 Engine 边界。
type LearnedTranslationEngine interface {
	LearnedTranslation(request []byte) (json.RawMessage, error)
}

// LocalTranslationEngine 是本地翻译任务的宿主引擎边界。
type LocalTranslationEngine interface {
	LocalTranslation(ctx context.Context, method string, request []byte) ([]byte, error)
}

// SessionStoreEngine 是宿主注入会话存储的窄边界。
type SessionStoreEngine interface {
	SessionStore(ctx context.Context, request []byte) ([]byte, error)
}

// DictionaryHansEngine 是汉字导入拼音预览的 Engine 边界。
type DictionaryHansEngine interface {
	DictionaryHansEntries(text []byte, resources string) (json.RawMessage, error)
}

// DictionaryImportEntriesEngine 是宿主对完整导入预览请求的窄 ABI。
type DictionaryImportEntriesEngine interface {
	DictionaryImportEntries(request, resources []byte) ([]byte, error)
}

// DictionaryCollectionsEngine 是宿主对词库集合请求的窄 ABI。
type DictionaryCollectionsEngine interface {
	DictionaryCollections(request []byte) ([]byte, error)
}

// UserWordsMirrorEngine 是宿主对个人词条镜像请求的窄 ABI。
type UserWordsMirrorEngine interface {
	UserWordsMirror(request []byte) ([]byte, error)
}

// CommunityEngine 是宿主对社区请求的窄 ABI。
type CommunityEngine interface {
	Community(request []byte) ([]byte, error)
}

// CloudDictionaryEngine 是宿主对云词库请求的窄 ABI。
type CloudDictionaryEngine interface {
	CloudDictionary(request []byte) ([]byte, error)
}

// CloudSyncEngine 是宿主对云同步运行与提交请求的窄 ABI。
type CloudSyncEngine interface {
	CloudSync(request []byte) ([]byte, error)
}

// AccountGlossEngine 是宿主对账号释义请求的窄 ABI。
type AccountGlossEngine interface {
	AccountGloss(request []byte) ([]byte, error)
}

// AccountNameEngine 是宿主对昵称草稿纯计算的窄 ABI。
type AccountNameEngine interface {
	AccountName(request []byte) ([]byte, error)
}

// CommonPhrasesEngine 是宿主对常用语请求的窄 ABI。
type CommonPhrasesEngine interface {
	CommonPhrases(request []byte) ([]byte, error)
}

// AccountIOSSettingsEngine 是宿主对 iOS 设置同步导出和应用的窄 ABI。
type AccountIOSSettingsEngine interface {
	AccountIOSSettingsExport(request []byte) ([]byte, error)
	AccountIOSSettingsApply(request []byte) ([]byte, error)
}

// WubiCodesEngine 是 settings_dictionary 的 Engine 五笔查码边界。
type WubiCodesEngine interface {
	WubiCodes(resources, userData, cache, dictionaries, text string) (json.RawMessage, error)
}

// DictionaryRequestEngine 的读取会话由 Go 查询业务持有，跨页不释放共享租约。
type DictionaryRequestEngine = query.Engine

// DictionaryRequestJSONEngine 是宿主对 dictionary 读取请求的窄 ABI。完整请求保持
// Host API 的原始 JSON，避免 Go 重建 HostOptions 或复制 Engine 的读取规则。
type DictionaryRequestJSONEngine interface {
	DictionaryRequest(request []byte) ([]byte, error)
}

type DictionaryMutationEngine = mutate.Engine

// DictionaryLearningCountEngine 是学习记录和输入习惯计数的窄 Engine 边界。
type DictionaryLearningCountEngine interface {
	DictionaryLearningCount(resources, userData, cache, dictionaries string) (uint64, *uint64, error)
}

// DictionaryLearningHabitsEngine 是输入习惯导出的窄 Engine 边界。
type DictionaryLearningHabitsEngine interface {
	DictionaryLearningHabits(resources, userData, cache, dictionaries string, stream func([]byte) bool) (uint64, error)
}

// DictionaryStateStreamEngine 是词库快照导出的状态流边界。
type DictionaryStateStreamEngine interface {
	DictionaryStateStream(resources, userData, cache, dictionaries string, stream func([]byte) bool) error
}

type DictionaryStateMergeEngine interface {
	DictionaryStateMerge(resources, userData, cache, dictionaries string, mainDictionary bool, maximumRecords uint32, stream func([]byte) int64) (string, error)
}

type DictionaryHabitsMergeEngine interface {
	DictionaryHabitsMerge(resources, userData, cache, dictionaries string, maximumRecords uint32, stream func([]byte) int64) (string, error)
}

type PersonalDictionaryEntry struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
}

// PersonalDictionaryEngine 是桌面个人词库直接操作的 Engine 边界。
type PersonalDictionaryEngine interface {
	UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]PersonalDictionaryEntry, bool, error)
	UserDictionaryEdit(resources, userData, cache, dictionaries string, previous, replacement *PersonalDictionaryEntry, requestID string) error
	UserDictionaryReset(resources, userData, cache, dictionaries string) error
}

// PersonalDictionaryRequestEngine 是宿主对完整个人词库请求的窄 ABI。
type PersonalDictionaryRequestEngine interface {
	PersonalDictionaryRequest(request []byte) ([]byte, error)
}

// PersonalDictionarySyncEngine 是宿主对完整个人词库同步请求的窄 ABI。
type PersonalDictionarySyncEngine interface {
	PersonalDictionarySync(request []byte) ([]byte, error)
}

func (d *Deps) preferencesStore(directory string) *prefs.PreferencesStore {
	return prefs.NewPreferencesStore(directory).WithNetworkInstaller(d.InstallNetwork)
}

// fill sets the defaults of the members left nil.
func (d *Deps) fill() {
	if d.Network != nil {
		d.InstallNetwork = d.Network.Install
	}
	if d.HostParams == nil {
		d.HostParams = Params
	}
	if d.Getenv == nil {
		d.Getenv = os.Getenv
	}
	if d.Now == nil {
		d.Now = time.Now
	}
}

// area is one registered area: its methods and the post hooks it declares.
type area struct {
	name     string
	register func(c *wire.Core, d *Deps)
	hooks    func(d *Deps) []router.Hook
}

var (
	areasMu sync.Mutex
	areas   = map[string]*area{}
)

// addArea registers an area's methods under name; an area file calls it from init. Two areas of one name is a programming error.
func addArea(name string, register func(c *wire.Core, d *Deps)) {
	areaEntry(name, func(a *area) bool { return a.register == nil }, func(a *area) { a.register = register })
}

// addPostHooks registers the post hooks an area declares, run after the method they follow whether Rust or Go answered it as their Scope says; an area file calls it from init. Their Fn may use d, which is filled by the time a call reaches them.
func addPostHooks(name string, hooks func(d *Deps) []router.Hook) {
	areaEntry(name, func(a *area) bool { return a.hooks == nil }, func(a *area) { a.hooks = hooks })
}

func areaEntry(name string, free func(*area) bool, set func(*area)) {
	if name == "" {
		panic("svc: an area needs a name")
	}
	areasMu.Lock()
	defer areasMu.Unlock()
	a := areas[name]
	if a == nil {
		a = &area{name: name}
		areas[name] = a
	}
	if !free(a) {
		panic(fmt.Sprintf("svc: area %s registered twice", name))
	}
	set(a)
}

// sortedAreas returns the areas by name, so registration and hook order do not depend on init order.
func sortedAreas() []*area {
	areasMu.Lock()
	defer areasMu.Unlock()
	out := make([]*area, 0, len(areas))
	for _, a := range areas {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// Areas returns the names of the registered areas, sorted.
func Areas() []string {
	var names []string
	for _, a := range sortedAreas() {
		names = append(names, a.name)
	}
	return names
}

// Register adds every area's methods to c, in area name order, after filling d's defaults.
func Register(c *wire.Core, d *Deps) {
	d.fill()
	if network := d.Network; network != nil {
		c.OnClose(func() { _ = network.Close() })
	}
	for _, a := range sortedAreas() {
		if a.register != nil {
			a.register(c, d)
		}
	}
}

// PostHooks returns the post hooks every area declares, in area name order and each area's in the order it lists them, after filling d's defaults.
func PostHooks(d *Deps) []router.Hook {
	d.fill()
	var out []router.Hook
	for _, a := range sortedAreas() {
		if a.hooks != nil {
			out = append(out, a.hooks(d)...)
		}
	}
	return out
}

// RouterOptions returns the router.Options that serve the Go areas in front of the Rust core: RegisterWithRust sets d.Rust and runs Register, PostHooks are every area's, and Identity is Init's (nil before a successful Init, which leaves dispatch.describe's identity to the Rust core). Callers that set other members (Routes, OnMismatch, RingCapacity) set them on the result.
func RouterOptions(d *Deps) router.Options {
	d.fill()
	return router.Options{
		RegisterWithRust: func(c *wire.Core, rust router.Caller) {
			d.Rust = rust
			Register(c, d)
		},
		PostHooks: PostHooks(d),
		Identity:  Identity(),
	}
}

// Request is one call of a Go method, as the Rust handler's Request (crates/host-api/src/dispatch/mod.rs:143-155).
type Request struct {
	// Ctx ends when the caller gives up, or for a job when job.cancel reaches a cooperative one.
	Ctx context.Context
	// Method is the name the method was called by.
	Method string
	// Params is the params as UTF-8 JSON; never empty (an empty buffer arrives as null).
	Params []byte
	// Job 是通过 job.start 运行时对应的任务，直接调用时为 nil。
	Job *wire.Job
}

// Parse decodes the params into v as Request::parse does with serde_json; it returns nil, or the dispatch_invalid_params envelope to answer with.
func (r *Request) Parse(v any) []byte {
	if err := Parse(r.Params, v); err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	return nil
}

// HandlerFunc answers one call with an envelope, as a Rust Handler does.
type HandlerFunc func(r *Request) []byte

// Handle registers the method spec describes on c with h. A spec with FlagCancellable runs as a cooperative job (wire.Core.HandleJob): its Request carries the Job and its Ctx ends at job.cancel; any other spec is a plain method (wire.Core.Handle), started with job.start on a goroutine of its own when its job mode allows it. A spec wire cannot describe as written panics: a programming error, which the describe tests catch.
func Handle(c *wire.Core, spec Spec, h HandlerFunc) {
	desc := spec.Describe()
	desc.CancelPolicy = spec.CancelPolicy
	if spec.Flags&FlagCancellable != 0 {
		if desc.Job == wire.JobNever {
			panic("svc: " + spec.Name + " is cancellable but never runs as a job")
		}
		c.HandleJob(desc, func(job *wire.Job, params json.RawMessage) (any, error) {
			r := &Request{Ctx: job.Context(), Method: spec.Name, Params: params}
			if job.ID != 0 {
				r.Job = job
			}
			return Result(h(r))
		})
	} else {
		c.Handle(desc, func(ctx context.Context, params json.RawMessage) (any, error) {
			r := &Request{Ctx: ctx, Method: spec.Name, Params: params, Job: wire.JobOf(ctx)}
			return Result(h(r))
		})
	}
	desc.CancelPolicy = nil
	if got, _ := c.Lookup(spec.Name); !reflect.DeepEqual(got, desc) {
		panic(fmt.Sprintf("svc: wire describes %s as %+v, its spec as %+v", spec.Name, got, desc))
	}
}
