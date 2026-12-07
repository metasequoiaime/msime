package rust

import (
	"context"
	"io"
	"time"

	"msime/core/account"
	"msime/core/netx"
	"msime/core/router"
	"msime/core/svc"
)

// gocoreSetup says how routed puts the Go core in front of a fallback.
type gocoreSetup struct {
	// initialized is true when open ran svc.Init for this fallback (the desktop library, before msime_settings_host_init): dispatch.describe then reports svc's identity and the Go handlers read its params. Without it the Go core reports no identity and its handlers see no params, so a svc.Init an earlier client of the process ran never leaks into this one.
	initialized bool
	// rustHooks 表示原生设置库会为自己处理的请求执行宿主钩子，Go 钩子因此只处理 Go 请求。
	rustHooks                 bool
	wubiCodesEngine           svc.WubiCodesEngine
	personalDictionaryEngine  svc.PersonalDictionaryEngine
	personalDictionaryRequest svc.PersonalDictionaryRequestEngine
	personalDictionarySync    svc.PersonalDictionarySyncEngine
	maintenance               func(string, string, time.Duration) (io.Closer, error)
	snapshotProcessor         svc.SnapshotProcessor
	snapshotQueueEngine       svc.SnapshotQueueEngine
	snapshotVersionReader     svc.SnapshotVersionReader
	translationGlossSaver     svc.TranslationGlossSaver
	candidateGlossProcessor   svc.CandidateGlossProcessor
	emojiCatalogEngine        svc.EmojiCatalogEngine
	englishCompletionsEngine  svc.EnglishCompletionsEngine
	pronunciationEngine       svc.PronunciationEngine
	handwritingEngine         svc.HandwritingEngine
	glossBreakdownEngine      svc.GlossBreakdownEngine
	learnedTranslationEngine  svc.LearnedTranslationEngine
	localTranslationEngine    svc.LocalTranslationEngine
	sessionStoreEngine        svc.SessionStoreEngine
	dictionaryHansEngine      svc.DictionaryHansEngine
	e2eCodec                  account.E2ECodec
	voiceHotwordsEngine       svc.VoiceHotwordsEngine
	dictionaryRequestEngine   svc.DictionaryRequestEngine
	dictionaryRequestJSON     svc.DictionaryRequestJSONEngine
	dictionaryImportEntries   svc.DictionaryImportEntriesEngine
	dictionaryCollections     svc.DictionaryCollectionsEngine
	userWordsMirror           svc.UserWordsMirrorEngine
	community                 svc.CommunityEngine
	cloudDictionary           svc.CloudDictionaryEngine
	cloudSync                 svc.CloudSyncEngine
	accountGloss              svc.AccountGlossEngine
	accountName               svc.AccountNameEngine
	commonPhrases             svc.CommonPhrasesEngine
	accountIOSSettings        svc.AccountIOSSettingsEngine
	dictionaryMutationEngine  svc.DictionaryMutationEngine
	scriptModuleValidator     svc.ScriptModuleValidator
}

// gocoreOptions returns the router.Options that serve core/svc's areas in front of the fallback: svc.Register with the fallback as Deps.Rust, svc's post hooks and, after a successful svc.Init, its dispatch.describe identity (design section 6, S1).
func gocoreOptions(setup gocoreSetup) router.Options {
	d := &svc.Deps{Network: netx.NewService(netx.Options{}), PersonalDictionaryEngine: setup.personalDictionaryEngine, PersonalDictionaryRequestEngine: setup.personalDictionaryRequest, PersonalDictionarySyncEngine: setup.personalDictionarySync, DictionaryImportEntriesEngine: setup.dictionaryImportEntries, DictionaryCollectionsEngine: setup.dictionaryCollections, UserWordsMirrorEngine: setup.userWordsMirror, CommunityEngine: setup.community, CloudDictionaryEngine: setup.cloudDictionary, CloudSyncEngine: setup.cloudSync, AccountGlossEngine: setup.accountGloss, AccountNameEngine: setup.accountName, CommonPhrasesEngine: setup.commonPhrases, AccountIOSSettingsEngine: setup.accountIOSSettings, AcquireMaintenanceLease: setup.maintenance, WubiCodesEngine: setup.wubiCodesEngine, DictionaryRequestEngine: setup.dictionaryRequestEngine, DictionaryRequestJSONEngine: setup.dictionaryRequestJSON, E2ECodec: setup.e2eCodec, VoiceHotwordsEngine: setup.voiceHotwordsEngine}
	d.SnapshotProcessor = setup.snapshotProcessor
	d.SnapshotQueueEngine = setup.snapshotQueueEngine
	d.SnapshotVersionReader = setup.snapshotVersionReader
	d.DictionaryMutationEngine = setup.dictionaryMutationEngine
	if engine, ok := setup.personalDictionaryEngine.(svc.DictionaryLearningCountEngine); ok {
		d.DictionaryLearningCountEngine = engine
	}
	if engine, ok := setup.personalDictionaryEngine.(svc.DictionaryLearningHabitsEngine); ok {
		d.DictionaryLearningHabitsEngine = engine
	}
	if engine, ok := setup.personalDictionaryEngine.(svc.DictionaryStateStreamEngine); ok {
		d.DictionaryStateStreamEngine = engine
	}
	if engine, ok := setup.personalDictionaryEngine.(svc.DictionaryStateMergeEngine); ok {
		d.DictionaryStateMergeEngine = engine
	}
	if engine, ok := setup.personalDictionaryEngine.(svc.DictionaryHabitsMergeEngine); ok {
		d.DictionaryHabitsMergeEngine = engine
	}
	d.ScriptModuleValidator = setup.scriptModuleValidator
	d.TranslationGlossSaver = setup.translationGlossSaver
	d.CandidateGlossProcessor = setup.candidateGlossProcessor
	d.EmojiCatalogEngine = setup.emojiCatalogEngine
	d.EnglishCompletionsEngine = setup.englishCompletionsEngine
	d.PronunciationEngine = setup.pronunciationEngine
	d.HandwritingEngine = setup.handwritingEngine
	d.GlossBreakdownEngine = setup.glossBreakdownEngine
	d.LearnedTranslationEngine = setup.learnedTranslationEngine
	d.LocalTranslationEngine = setup.localTranslationEngine
	d.SessionStoreEngine = setup.sessionStoreEngine
	d.DictionaryHansEngine = setup.dictionaryHansEngine
	if !setup.initialized {
		d.HostParams = func() (svc.HostParams, bool) { return svc.HostParams{}, false }
	}
	opts := svc.RouterOptions(d)
	if !setup.initialized {
		opts.Identity = nil
	}
	opts.PostHooks = gocoreHookScopes(opts.PostHooks, setup.rustHooks)
	return opts
}

// gocoreSetupFor 根据进程内传输是否需要宿主初始化配置路由和钩子。
func gocoreSetupFor(initializes bool) gocoreSetup {
	return gocoreSetup{initialized: initializes, rustHooks: initializes}
}

// gocoreHookScopes returns hooks with every scope GoRouted when the fallback runs the settings host's Rust hooks itself (gocoreSetup.rustHooks), else as the areas declared them.
func gocoreHookScopes(hooks []router.Hook, rustHooks bool) []router.Hook {
	if !rustHooks {
		return hooks
	}
	out := make([]router.Hook, len(hooks))
	for i, h := range hooks {
		h.Scope = router.GoRouted
		out[i] = h
	}
	return out
}

// routed puts core/router in front of t (design section 6, S1): wire v1 methods are answered by the Go core, which holds every core/svc area (gocoreOptions), or by t, the Rust core, per the router's table, and the Go core's event ring answers events.poll. The result keeps t's optional abilities, msime_settings_host_init (initializer) and sending without waiting (graphSender), and has no others, so open treats it as it treated t. On failure t is closed.
func routed(t Transport, setup gocoreSetup) (Transport, error) {
	r, err := router.New(t, gocoreOptions(setup))
	if err != nil {
		_ = t.Close()
		return nil, err
	}
	base := routedTransport{r: r}
	in, initializes := t.(initializer)
	_, sends := t.(graphSender)
	switch {
	case initializes && sends:
		return routedInitSender{routedInit{base, in}}, nil
	case initializes:
		return routedInit{base, in}, nil
	case sends:
		return routedSender{base}, nil
	}
	return base, nil
}

// routedTransport is a Transport over the router.
type routedTransport struct {
	r *router.Router
}

func (t routedTransport) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	return t.r.Call(ctx, method, params)
}

func (t routedTransport) Close() error { return t.r.Close() }

// routedInit forwards msime_settings_host_init to the host library directly: it is not a wire method and precedes every routed call.
type routedInit struct {
	routedTransport
	in initializer
}

func (t routedInit) Init(ctx context.Context, params []byte) ([]byte, error) {
	return t.in.Init(ctx, params)
}

// routedSender hands a call over without waiting, routed as Call routes it; the fallback's part goes through the fallback's own Send.
type routedSender struct {
	routedTransport
}

func (t routedSender) Send(method string, params []byte) { t.r.Send(method, params) }

type routedInitSender struct {
	routedInit
}

func (t routedInitSender) Send(method string, params []byte) { t.r.Send(method, params) }
