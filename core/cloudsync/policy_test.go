package cloudsync

import (
	"fmt"
	"strings"
	"testing"

	"msime/core/account"
	"msime/core/prefs"
)

func failureWith(status uint16, code string) account.Failure {
	return account.Failure{Err: account.Unavailable, Status: &status, ServerCode: &code}
}

func TestPolicyModes(t *testing.T) {
	merge := ChoiceMerge
	useCloud := ChoiceUseCloud
	if mode, ok := FirstRun(false, nil); !ok || mode != ModeUpload {
		t.Fatalf("empty cloud first run = %q, %v", mode, ok)
	}
	if mode, ok := FirstRun(true, nil); ok || mode != ModeNone {
		t.Fatalf("cloud first run without choice = %q, %v", mode, ok)
	}
	if mode, _ := FirstRun(true, &merge); mode != ModeMerge {
		t.Fatalf("merge first run = %q", mode)
	}
	if mode, _ := FirstRun(true, &useCloud); mode != ModeDownload {
		t.Fatalf("use cloud first run = %q", mode)
	}
	for _, test := range []struct {
		cloud, local bool
		want         Mode
	}{
		{false, false, ModeNone}, {false, true, ModeUpload}, {true, false, ModeDownload}, {true, true, ModeMerge},
	} {
		if got := Incremental(test.cloud, test.local); got != test.want {
			t.Fatalf("incremental(%v,%v) = %q, want %q", test.cloud, test.local, got, test.want)
		}
	}
	if mode, _ := DictionaryFirstRun(true, false, &merge); mode != ModeDownload {
		t.Fatalf("empty local dictionary first run = %q", mode)
	}
}

func TestPolicyTimingAndProtection(t *testing.T) {
	last := uint64(1_000_000)
	if Due(last+DirtyDebounceMillis-1, &last, true) || !Due(last+DirtyDebounceMillis, &last, true) {
		t.Fatal("dirty debounce boundary")
	}
	if Due(last+ThrottleMillis-1, &last, false) || !Due(last+ThrottleMillis, &last, false) {
		t.Fatal("throttle boundary")
	}
	if !Due(last-1, &last, false) || !Due(last+1, nil, false) {
		t.Fatal("clock rewind and missing attempt")
	}
	if !PromptDue(last+ThrottleMillis, &last, false) || !PromptDue(last, &last, true) {
		t.Fatal("prompt due")
	}
	if !UseCloudProtected(0, false, true) || UseCloudProtected(3, true, true) {
		t.Fatal("use-cloud protection")
	}
	cursor := int64(7)
	if !CloudChanged(&cursor, 8) || CloudChanged(&cursor, 7) || !CloudChanged(nil, 7) {
		t.Fatal("cloud revision change")
	}
	if !CloudCleared(true, &cursor, 8, true) || CloudCleared(false, &cursor, 8, true) {
		t.Fatal("cloud cleared")
	}
	if !UploadBlocked(1, false) || !UploadBlocked(0, true) || UploadBlocked(0, false) {
		t.Fatal("upload blocked")
	}
}

func TestGateMatchesCloudSyncMachine(t *testing.T) {
	now := uint64(1_700_000_000_000)
	if ok, reason := Gate(GateState{}, now, "manual", false, nil); ok || reason != SkipSignedOut {
		t.Fatalf("signed-out gate = %v, %q", ok, reason)
	}
	state := GateState{AccountID: "synthetic-user", Enabled: true}
	last := now - ThrottleMillis + 1
	state.LastAttempt = &last
	if ok, reason := Gate(state, now, "active", false, nil); ok || reason != SkipThrottled {
		t.Fatalf("throttled gate = %v, %q", ok, reason)
	}
	last = now - DirtyDebounceMillis
	state.LastAttempt = &last
	if ok, reason := Gate(state, now, "active", true, nil); !ok || reason != "" {
		t.Fatalf("forced gate = %v, %q", ok, reason)
	}
	lease := now - 1
	state.LeaseStarted = &lease
	if ok, reason := Gate(state, now, "manual", false, nil); ok || reason != SkipBusy {
		t.Fatalf("busy gate = %v, %q", ok, reason)
	}
	if ok, reason := DisableGate(state); ok || reason != SkipNotCloudCleared {
		t.Fatalf("disable gate without clear = %v, %q", ok, reason)
	}
	state.CloudCleared = true
	if ok, reason := DisableGate(state); !ok || reason != "" {
		t.Fatalf("disable gate = %v, %q", ok, reason)
	}
}

func TestDecideSectionMatchesCloudSyncMachine(t *testing.T) {
	cursor := int64(3)
	choice := ChoiceMerge
	decision, complete := DecideSection(SectionInput{Section: SectionPhrases, Cursor: &cursor, Dirty: true}, CloudProbe{Revision: 3, HasData: true}, LocalProbe{})
	if !complete || decision.Mode != ModeUpload {
		t.Fatalf("incremental upload = %#v complete=%v", decision, complete)
	}
	decision, complete = DecideSection(SectionInput{Section: SectionPhrases, BasePresent: true, Cursor: &cursor}, CloudProbe{Revision: 4, HasData: false}, LocalProbe{HasData: true})
	if complete || decision.ChoiceReason == nil || *decision.ChoiceReason != ChoiceCloudCleared {
		t.Fatalf("cloud-cleared choice = %#v complete=%v", decision, complete)
	}
	decision, complete = DecideSection(SectionInput{Section: SectionPhrases, BasePresent: true, Cursor: &cursor, Choice: &choice}, CloudProbe{Revision: 4, HasData: false}, LocalProbe{HasData: true})
	if !complete || decision.Mode != ModeMerge || !decision.AwaitingChoice {
		t.Fatalf("cloud-cleared merge = %#v complete=%v", decision, complete)
	}
	decision, complete = DecideSection(SectionInput{Section: SectionDictionary, Cursor: &cursor}, CloudProbe{Revision: 4, HasData: true}, LocalProbe{Activation: SnapshotLost, HasData: true})
	if !complete || decision.Mode != ModeMerge {
		t.Fatalf("lost snapshot merge = %#v complete=%v", decision, complete)
	}
	decision, complete = DecideSection(SectionInput{Section: SectionSettings, BasePresent: true}, CloudProbe{Revision: 4, HasData: true}, LocalProbe{})
	if complete || decision.ChoiceReason == nil || *decision.ChoiceReason != ChoiceFirstRun {
		t.Fatalf("first-run choice = %#v complete=%v", decision, complete)
	}
}

func TestCommitDecisionAndConflictRetry(t *testing.T) {
	flags := CommitDecisionFor(SectionDictionary, ModeDownload, false, SnapshotIdle)
	if flags.ClearDirty || flags.MarkDirty || flags.ClearActivation || flags.ResetCleared {
		t.Fatalf("download flags = %#v", flags)
	}
	flags = CommitDecisionFor(SectionDictionary, ModeMerge, true, SnapshotWaiting)
	if flags.ClearDirty || !flags.MarkDirty || !flags.ResetCleared || flags.ClearActivation {
		t.Fatalf("merge flags = %#v", flags)
	}
	flags = CommitDecisionFor(SectionPhrases, ModeMerge, false, SnapshotIdle)
	if !flags.ClearDirty || flags.MarkDirty || flags.ClearActivation {
		t.Fatalf("phrase flags = %#v", flags)
	}
	status := uint16(409)
	code := "revision_conflict"
	if !ConflictRetry(0, &status, &code) || !ConflictRetry(1, &status, &code) || ConflictRetry(2, &status, &code) {
		t.Fatal("conflict retry limit mismatch")
	}
}

func TestSettingsFiltersMatchCloudSyncPolicy(t *testing.T) {
	if !IsLocalOnly("platform.incognito.enabled") || !IsLocalOnly("platform.update_channel") || IsLocalOnly("input.schema") {
		t.Fatal("local-only key detection mismatch")
	}
	settings := map[string]prefs.AccountPreferenceValue{
		"platform.incognito.enabled": prefs.AccountBoolean(true),
		"input.enabled":              prefs.AccountBoolean(true),
		"future.value":               prefs.AccountString("合成"),
	}
	FilterLocalOnly(settings)
	if _, ok := settings["platform.incognito.enabled"]; ok {
		t.Fatal("local-only setting survived filtering")
	}
	schema := account.PreferenceSchema{Fields: map[string]account.PreferenceField{
		"input.enabled": {ValueType: "boolean"},
	}}
	FilterWithinSchema(settings, schema)
	if len(settings) != 1 {
		t.Fatalf("schema-filtered settings = %#v", settings)
	}
	if SettingsTypeMismatch(settings, schema) {
		t.Fatal("matching setting reported as mismatch")
	}
	settings["input.enabled"] = prefs.AccountString("错误类型")
	if !SettingsTypeMismatch(settings, schema) {
		t.Fatal("mismatched setting was accepted")
	}
	numberSchema := account.PreferenceSchema{Fields: map[string]account.PreferenceField{
		"input.limit": {ValueType: "number"},
	}}
	if SettingsTypeMismatch(map[string]prefs.AccountPreferenceValue{"input.limit": prefs.AccountInteger(2)}, numberSchema) {
		t.Fatal("integer was rejected for number field")
	}
}

func TestPolicyValidationAndStall(t *testing.T) {
	for _, value := range []string{"active", "enable", "choice", "manual"} {
		if !ValidTrigger(value) {
			t.Fatalf("trigger %q rejected", value)
		}
	}
	for _, value := range []string{"merge", "use_cloud", "disable"} {
		if !ValidChoice(value) {
			t.Fatalf("choice %q rejected", value)
		}
	}
	if ValidTrigger("other") || ValidChoice("other") {
		t.Fatal("unknown policy value accepted")
	}
	if StallDuration(0) != StallDuration(1) || StallDuration(2) <= StallDuration(1) || StallDuration(100) != StallDuration(20) {
		t.Fatal("stall duration boundaries")
	}
}

func TestPreferenceMergeUsesCloudAsBaseAndLocalChangesAsOverride(t *testing.T) {
	cloud := map[string]prefs.AccountPreferenceValue{
		"unchanged":  prefs.AccountString("cloud"),
		"cloud_only": prefs.AccountBoolean(true),
		"changed":    prefs.AccountString("cloud"),
	}
	local := map[string]prefs.AccountPreferenceValue{
		"unchanged":  prefs.AccountString("local-old"),
		"changed":    prefs.AccountString("local-new"),
		"local_only": prefs.AccountInteger(3),
	}
	base := PreferenceDigests(map[string]prefs.AccountPreferenceValue{
		"unchanged": prefs.AccountString("local-old"),
		"changed":   prefs.AccountString("old"),
	})
	merged := MergeSettings(cloud, local, base)
	if text, _ := merged["unchanged"].Text(); text != "cloud" {
		t.Fatalf("unchanged = %q", text)
	}
	if text, _ := merged["changed"].Text(); text != "local-new" {
		t.Fatalf("changed = %q", text)
	}
	if value, ok := merged["local_only"].Integer(); !ok || value != 3 {
		t.Fatalf("local-only = %#v", merged["local_only"])
	}
	if text, _ := merged["cloud_only"].Bool(); !text {
		t.Fatal("cloud-only value was lost")
	}
}

func TestPhraseMergeAndLocalPlanUseTextIdentity(t *testing.T) {
	local := []LocalPhrase{{ID: "local-new", Text: "新词"}, {ID: "local-old", Text: "旧词"}}
	cloud := []account.Phrase{{ID: "cloud-old", Text: "旧词", Group: "g", Position: 4}, {ID: "cloud-only", Text: "云端词", Position: 2}}
	base := TextDigests([]string{"旧词"})
	merged := MergePhrases(local, cloud, base, nil)
	if len(merged) != 3 || merged[0].Text != "新词" || merged[1].ID != "cloud-old" || merged[2].Text != "云端词" {
		t.Fatalf("merged=%#v", merged)
	}
	plan := PhraseLocalPlanFor([]LocalPhrase{{ID: "local-old", Text: "旧词"}, {ID: "remove", Text: "删掉"}}, merged)
	if len(plan.Add) != 2 || plan.Add[0] != "新词" || plan.Add[1] != "云端词" || len(plan.Remove) != 1 || plan.Remove[0] != "remove" {
		t.Fatalf("plan=%#v", plan)
	}
	if !PhrasesContentDirty(local, cloud, base, nil) {
		t.Fatal("new local phrase should mark content dirty")
	}
	if PhraseTextValid("") || PhraseTextValid(string(make([]rune, 2001))) {
		t.Fatal("invalid phrase text accepted")
	}
}

func TestRepairPhrasesSanitizesMergedValues(t *testing.T) {
	ids := []string{"generated-one", "generated-two"}
	nextID := func() string {
		value := ids[0]
		ids = ids[1:]
		return value
	}
	phrases, err := RepairPhrases([]account.Phrase{
		{ID: "bad id", Text: "保留", Group: "正常", Position: 99},
		{ID: "duplicate", Text: "保留", Group: "重复正文", Position: 98},
		{ID: "generated-one", Text: "第二条", Group: "有\x00控制符", Position: 97},
		{ID: "valid", Text: "", Group: "空正文"},
	}, 7, nextID)
	if err != nil || len(phrases) != 2 {
		t.Fatalf("phrases=%#v err=%v", phrases, err)
	}
	if phrases[0].ID != "generated-one" || phrases[0].Position != 0 || phrases[1].ID != "generated-two" || phrases[1].Group != "" || phrases[1].Position != 1 {
		t.Fatalf("repaired phrases=%#v", phrases)
	}
	if _, err := RepairPhrases([]account.Phrase{{ID: "valid", Text: "合成"}}, 7, func() string { return "valid" }); err != nil {
		t.Fatalf("valid phrase repair failed: %v", err)
	}
}

func TestRepairPhrasesReportsServiceLimits(t *testing.T) {
	tooMany := make([]account.Phrase, 501)
	for index := range tooMany {
		tooMany[index] = account.Phrase{ID: "id-" + fmt.Sprint(index), Text: "词" + fmt.Sprint(index)}
	}
	if _, err := RepairPhrases(tooMany, 1, GeneratedPhraseID); err != PhraseOverLimit {
		t.Fatalf("too many phrases error = %v", err)
	}
	large := make([]account.Phrase, 500)
	for index := range large {
		large[index] = account.Phrase{ID: "large-" + fmt.Sprint(index), Text: strings.Repeat("合成", 997) + fmt.Sprint(index)}
	}
	if _, err := RepairPhrases(large, 1, GeneratedPhraseID); err != PhraseTooLarge {
		t.Fatalf("large phrases error = %v", err)
	}
}

func TestPersonalKindAndBatchWords(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
		ok    bool
	}{
		{input: "pinyin", want: "pinyin", ok: true},
		{input: "quick", want: "quickPhrase", ok: true},
		{input: "quick_phrase", want: "quickPhrase", ok: true},
		{input: "quickPhrase", want: "quickPhrase", ok: true},
		{input: "wubixsj"},
		{input: "unknown"},
	} {
		got, ok := PersonalKind(test.input)
		if got != test.want || ok != test.ok {
			t.Fatalf("PersonalKind(%q) = %q, %v", test.input, got, ok)
		}
	}
	words := []DictionaryWord{
		{Kind: "pinyin", Key: "ni", Value: "你", Weight: 1},
		{Kind: "pinyin", Key: "ni", Value: "你", Weight: 2},
		{Kind: "quick", Key: "dz", Value: "地址", Weight: 3},
		{Kind: "unknown", Key: "x", Value: "y"},
		{Kind: "pinyin", Key: "", Value: "空"},
		{Kind: "wubi", Key: "wq", Value: "你", Weight: 4},
	}
	batches := BatchWords(words, 2)
	if len(batches) != 2 || len(batches[0]) != 2 || len(batches[1]) != 1 {
		t.Fatalf("batches = %#v", batches)
	}
	if batches[0][1].Kind != "quickPhrase" || batches[1][0].Kind != "wubi" {
		t.Fatalf("normalized batches = %#v", batches)
	}
	if got := BatchWords(words, 0); len(got) != 3 || len(got[0]) != 1 {
		t.Fatalf("zero-sized batches = %#v", got)
	}
}

func TestPersonalImportWeightAndIdentity(t *testing.T) {
	if PersonalImportWeight(-3) != 1 || PersonalImportWeight(0) != 1 || PersonalImportWeight(7) != 7 || PersonalImportWeight(MaxPersonalImportWeight+1) != MaxPersonalImportWeight {
		t.Fatal("personal import weight bounds changed")
	}
	if got := PersonalWordIdentity("quickPhrase", "a:b", "合成"); got != "quickPhrase:3:a:b合成" {
		t.Fatalf("identity = %q", got)
	}
}

func TestFailureMessageMatchesCloudSyncPolicy(t *testing.T) {
	if got := FailureMessage(account.Failure{Err: account.Cancelled}); got != nil {
		t.Fatalf("cancelled failure = %q", *got)
	}
	if got := FailureMessage(account.NetworkFailure()); got == nil || *got != "网络不可用，稍后自动重试" {
		t.Fatalf("network failure = %v", got)
	}
	if got := FailureMessage(failureWith(401, "anything")); got == nil || *got != "登录已失效，请重新登录后再同步" {
		t.Fatalf("unauthorized failure = %v", got)
	}
	for _, test := range []struct {
		status uint16
		code   string
		want   string
	}{
		{503, "provider_disabled", "云同步暂时不可用"},
		{400, "invalid_dictionary_entry", "词库里有云端暂不支持的词条，词库没有同步（invalid_dictionary_entry）"},
		{400, "invalid_phrases", "常用语超出云端限制（最多 500 条，每条最多 2000 字），常用语没有同步"},
		{429, "other", "云端暂时繁忙，稍后自动重试（HTTP 429）"},
		{400, "other", "同步失败（HTTP 400 other）"},
	} {
		got := FailureMessage(failureWith(test.status, test.code))
		if got == nil || *got != test.want {
			t.Fatalf("%d/%s = %v, want %q", test.status, test.code, got, test.want)
		}
	}
	code := "revision_conflict"
	status := uint16(409)
	if !IsConflict(&status, &code) || IsConflict(&status, nil) {
		t.Fatal("conflict detection mismatch")
	}
}

func TestLocalMessageMatchesCloudSyncPolicy(t *testing.T) {
	for reason, want := range map[string]string{
		"phrases_over_limit":       "常用语超出云端限制（最多 500 条，每条最多 2000 字），常用语没有同步",
		"phrases_too_large":        "常用语超出云端 256 KiB 的大小限制，常用语没有同步",
		"dictionary_merge_pending": "云端的词还在排队导入本机，用过键盘以后会接着同步",
		"unknown":                  "同步失败，稍后自动重试",
	} {
		if got := LocalMessage(reason); got != want {
			t.Fatalf("LocalMessage(%q) = %q, want %q", reason, got, want)
		}
	}
}

func TestSkinBudgetAndReadable(t *testing.T) {
	if got := SkinBudget(0); got != SkinFieldLimitBytes {
		t.Fatalf("empty document budget = %d", got)
	}
	if got := SkinBudget(SkinDocumentLimitBytes); got != 0 {
		t.Fatalf("full document budget = %d", got)
	}
	if !SkinLibraryReadable(`[{}]`) || SkinLibraryReadable(`{}`) || SkinLibraryReadable(`invalid`) {
		t.Fatal("skin library readability mismatch")
	}
}

func TestTrimSkinLibraryKeepsNewestWithinBudget(t *testing.T) {
	library := `[{"id":"old","updated_at":1,"name":"旧"},{"id":"new","updated_at":2,"name":"新"}]`
	trimmed, total, kept, ok := TrimSkinLibrary(library, len(`[{"id":"new","name":"新","updated_at":2}]`))
	if !ok || total != 2 || kept != 1 || trimmed != `[{"id":"new","name":"新","updated_at":2}]` {
		t.Fatalf("trimmed=%q total=%d kept=%d ok=%v", trimmed, total, kept, ok)
	}
	if _, _, _, ok := TrimSkinLibrary(`{}`, 100); ok {
		t.Fatal("object accepted as skin library")
	}
}

func TestMergeSkinLibrariesUsesNewestAndKeepsLocalOrder(t *testing.T) {
	local := `[{"id":"same","updated_at":2,"name":"本机"},{"id":"local","updated_at":1},{"name":"无 id"}]`
	cloud := `[{"id":"same","updated_at":3,"name":"云端"},{"id":"cloud","updated_at":4},{"updated_at":9}]`
	merged, ok := MergeSkinLibraries(local, cloud)
	want := `[{"id":"same","name":"云端","updated_at":3},{"id":"local","updated_at":1},{"id":"cloud","updated_at":4}]`
	if !ok || merged != want {
		t.Fatalf("merged=%q want=%q ok=%v", merged, want, ok)
	}
	local = `[{"id":"same","updated_at":3,"name":"本机"}]`
	cloud = `[{"id":"same","updated_at":3,"name":"云端"}]`
	merged, ok = MergeSkinLibraries(local, cloud)
	if !ok || merged != `[{"id":"same","name":"本机","updated_at":3}]` {
		t.Fatalf("equal timestamp must keep local: %q", merged)
	}
	if _, ok := MergeSkinLibraries(`[]`, `{}`); ok {
		t.Fatal("invalid cloud library accepted")
	}
}
