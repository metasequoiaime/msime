package cloudsync

import (
	"context"
	"errors"
	"time"
	"uuid"

	"msime/core/account"
	"msime/core/edition"
	"msime/core/phrases"
	"msime/core/prefs"
)

// DesktopRunAction 是桌面 Go 驱动在不涉及宿主设置或词库快照时执行的云同步部分。
type DesktopRunAction struct {
	Trigger      string
	Choice       string
	Capabilities map[string]bool
}

// DesktopRun 执行设置和常用语同步。移动宿主输入、皮肤库和词库快照在对应存储适配器迁到 Go 前继续由原生驱动处理。
func DesktopRun(ctx context.Context, stateDirectory, preferencesDirectory string, session *account.Session, action DesktopRunAction, now time.Time) (map[string]any, error) {
	if session == nil || stateDirectory == "" || preferencesDirectory == "" || action.Capabilities["skins_library"] || action.Capabilities["dictionary"] {
		return nil, ErrUnsupported
	}
	if !action.Capabilities["settings"] && !action.Capabilities["phrases"] {
		return nil, ErrUnsupported
	}
	identity, err := session.Status()
	if err != nil || identity == nil {
		return nil, ErrSignedOut
	}
	if _, err := Status(stateDirectory, &identity.ID, now); err != nil {
		return nil, err
	}
	choice := action.Choice
	if choice != "" && choice != string(ChoiceMerge) && choice != string(ChoiceUseCloud) {
		return nil, ErrInvalid
	}
	runID, err := BeginRun(stateDirectory, identity.ID, choice, now)
	if err != nil {
		return nil, err
	}
	abort := true
	defer func() {
		if abort {
			_ = ReleaseRun(stateDirectory, identity.ID, runID)
		}
	}()
	state, err := ReadState(stateDirectory)
	if err != nil {
		return nil, err
	}
	var (
		settings     *desktopSettingsRound
		phrasesRound *desktopPhrasesRound
	)
	if action.Capabilities["settings"] {
		settings, err = readDesktopSettings(ctx, session, preferencesDirectory, state)
		if err != nil {
			return nil, err
		}
	}
	if action.Capabilities["phrases"] {
		phrasesRound, err = readDesktopPhrases(ctx, session, preferencesDirectory, state)
		if err != nil {
			return nil, err
		}
	}
	progress := map[string]any{"sections": map[string]any{}, "synced": true}
	outcomes := map[string]any{}
	needsChoice := ""
	if settings != nil {
		outcome, reason, err := settings.apply(ctx, session, preferencesDirectory, state, choice, progress)
		if err != nil {
			return nil, err
		}
		outcomes["settings"] = outcome
		if reason != "" {
			needsChoice = reason
		}
	}
	if phrasesRound != nil {
		outcome, reason, err := phrasesRound.apply(ctx, session, preferencesDirectory, state, choice, progress)
		if err != nil {
			return nil, err
		}
		outcomes["phrases"] = outcome
		if reason != "" && (needsChoice == "" || reason == string(ChoiceCloudCleared)) {
			needsChoice = reason
		}
	}
	if needsChoice != "" {
		progress["synced"] = false
		progress["prompted"] = true
		if err := WritePending(stateDirectory, map[string]any{"run_id": runID, "progress": progress}); err != nil {
			return nil, err
		}
		status, err := CommitPending(stateDirectory, identity.ID, runID, now)
		if err != nil {
			return nil, err
		}
		abort = false
		return map[string]any{"outcome": "needs_choice", "reason": needsChoice, "sections": outcomes, "status": status}, nil
	}
	if err := WritePending(stateDirectory, map[string]any{"run_id": runID, "progress": progress}); err != nil {
		return nil, err
	}
	status, err := CommitPending(stateDirectory, identity.ID, runID, now)
	if err != nil {
		return nil, err
	}
	abort = false
	return map[string]any{"outcome": "done", "sections": outcomes, "status": status}, nil
}

var ErrUnsupported = errors.New("cloud_sync_native_required")

type desktopSettingsRound struct {
	local       prefs.PreferencesSnapshot
	localValues map[string]prefs.AccountPreferenceValue
	cloud       account.Preferences
	schema      account.PreferenceSchema
	input       SectionInput
	base        map[string]string
}

func readDesktopSettings(ctx context.Context, session *account.Session, directory string, state map[string]any) (*desktopSettingsRound, error) {
	store := prefs.NewPreferencesStore(directory)
	local, err := store.Load()
	if err != nil {
		return nil, ErrStorage
	}
	schema, err := session.PreferenceSchema(ctx)
	if err != nil {
		return nil, err
	}
	cloud, err := session.Preferences(ctx)
	if err != nil {
		return nil, err
	}
	values := account.ExportDesktopSettings(local.Preferences)
	account.FilterUploadedSettings(edition.Full(), values)
	FilterLocalOnly(values)
	FilterWithinSchema(values, schema)
	section := desktopStateSection(state, "settings")
	cursor := desktopCursor(section["cursor"])
	base := desktopStringMap(section["base"])
	sectionChoice := desktopChoice(section["choice"])
	if sectionChoice == nil {
		sectionChoice = desktopRunChoice(state)
	}
	return &desktopSettingsRound{local: local, localValues: values, cloud: cloud, schema: schema, base: base,
		input: SectionInput{Section: SectionSettings, Cursor: cursor, Dirty: desktopDirty(section), BasePresent: base != nil, Cleared: boolValue(section["cleared"]), Choice: sectionChoice}}, nil
}

func (r *desktopSettingsRound) apply(ctx context.Context, session *account.Session, directory string, state map[string]any, choice string, progress map[string]any) (map[string]any, string, error) {
	cloudProbe := CloudProbe{Revision: r.cloud.Revision, HasData: len(r.cloud.Settings) > 0}
	localProbe := LocalProbe{HasData: len(r.localValues) > 0}
	decision, complete := DecideSection(r.input, cloudProbe, localProbe)
	if !complete {
		sections := progress["sections"].(map[string]any)
		change := map[string]any{"outcome": map[string]any{"outcome": string(OutcomeNeedsChoice)}}
		if decision.AwaitingChoice {
			change["cleared"] = true
			change["base"] = "clear"
		}
		sections["settings"] = change
		return map[string]any{"outcome": string(OutcomeNeedsChoice)}, string(*decision.ChoiceReason), nil
	}
	mode := decision.Mode
	target := r.cloud
	if mode == ModeUpload {
		target.Settings = clonePreferenceValues(r.cloud.Settings)
		for key, value := range r.localValues {
			target.Settings[key] = value
		}
	} else if mode == ModeMerge {
		target.Settings = MergeSettings(r.cloud.Settings, r.localValues, r.base)
	}
	if mode == ModeUpload || mode == ModeMerge {
		var err error
		target, err = session.PutPreferences(ctx, target)
		if err != nil {
			return nil, "", err
		}
	} else if mode == ModeDownload {
		applied, err := account.ApplyDesktopSettingsFor(account.CurrentDesktopHost(), r.local.Preferences, r.cloud, r.schema)
		if err != nil {
			return nil, "", err
		}
		if _, err := prefs.NewPreferencesStore(directory).Save(r.local.Revision, applied.Preferences); err != nil {
			return nil, "", err
		}
	}
	base := map[string]any{}
	for key, value := range target.Settings {
		base[key] = PreferenceValueDigest(value)
	}
	clean := desktopStateSection(state, "settings")
	sections := progress["sections"].(map[string]any)
	sections["settings"] = map[string]any{"cursor": target.Revision, "clean_to": numberValue(clean["generation"]), "base": base, "outcome": map[string]any{"outcome": string(outcomeForMode(mode))}}
	return map[string]any{"outcome": string(outcomeForMode(mode))}, "", nil
}

type desktopPhrasesRound struct {
	local []LocalPhrase
	cloud account.Phrases
	input SectionInput
	base  map[string]struct{}
}

func readDesktopPhrases(ctx context.Context, session *account.Session, directory string, state map[string]any) (*desktopPhrasesRound, error) {
	localDocument, err := phrases.Open(directory).Load()
	if err != nil {
		return nil, ErrStorage
	}
	local := make([]LocalPhrase, 0, len(localDocument.Phrases))
	for _, phrase := range localDocument.Phrases {
		if phrase.Pack == nil {
			local = append(local, LocalPhrase{ID: phrase.ID.String(), Text: phrase.Text})
		}
	}
	cloud, err := session.Phrases(ctx)
	if err != nil {
		return nil, err
	}
	section := desktopStateSection(state, "phrases")
	base := desktopTextSet(section["base"])
	sectionChoice := desktopChoice(section["choice"])
	if sectionChoice == nil {
		sectionChoice = desktopRunChoice(state)
	}
	return &desktopPhrasesRound{local: local, cloud: cloud, base: base,
		input: SectionInput{Section: SectionPhrases, Cursor: desktopCursor(section["cursor"]), Dirty: desktopDirty(section), BasePresent: base != nil, Cleared: boolValue(section["cleared"]), Choice: sectionChoice}}, nil
}

func (r *desktopPhrasesRound) apply(ctx context.Context, session *account.Session, directory string, state map[string]any, choice string, progress map[string]any) (map[string]any, string, error) {
	cloudProbe := CloudProbe{Revision: r.cloud.Revision, HasData: len(r.cloud.Phrases) > 0}
	localProbe := LocalProbe{HasData: len(r.local) > 0, ContentDirty: PhrasesContentDirty(r.local, r.cloud.Phrases, r.base, nil)}
	decision, complete := DecideSection(r.input, cloudProbe, localProbe)
	if !complete {
		sections := progress["sections"].(map[string]any)
		change := map[string]any{"outcome": map[string]any{"outcome": string(OutcomeNeedsChoice)}}
		if decision.AwaitingChoice {
			change["cleared"] = true
			change["base"] = "clear"
		}
		sections["phrases"] = change
		return map[string]any{"outcome": string(OutcomeNeedsChoice)}, string(*decision.ChoiceReason), nil
	}
	target := r.cloud
	if decision.Mode == ModeUpload {
		target.Phrases = desktopAccountPhrases(r.local)
	} else if decision.Mode == ModeMerge {
		merged := MergePhrases(r.local, r.cloud.Phrases, r.base, nil)
		repaired, err := RepairPhrases(merged, r.cloud.Revision, nil)
		if err != nil {
			return nil, "", err
		}
		target.Phrases = repaired
	}
	if decision.Mode == ModeUpload || decision.Mode == ModeMerge {
		repaired, err := RepairPhrases(target.Phrases, target.Revision, nil)
		if err != nil {
			return nil, "", err
		}
		target.Phrases = repaired
		saved, err := session.PutPhrases(ctx, target)
		if err != nil {
			return nil, "", err
		}
		target = saved
	}
	if decision.Mode == ModeDownload || decision.Mode == ModeMerge {
		plan := PhraseLocalPlanFor(r.local, target.Phrases)
		store := phrases.Open(directory)
		for _, id := range plan.Remove {
			parsed, err := uuid.Parse(id)
			if err == nil {
				if _, err := store.Remove(parsed); err != nil && !errors.Is(err, phrases.ErrNotFound) {
					return nil, "", err
				}
			}
		}
		for _, textValue := range plan.Add {
			if _, err := store.Add(textValue, ""); err != nil {
				return nil, "", err
			}
		}
	}
	base := make([]any, 0, len(target.Phrases))
	for _, phrase := range target.Phrases {
		base = append(base, TextDigest(phrase.Text))
	}
	section := desktopStateSection(state, "phrases")
	sections := progress["sections"].(map[string]any)
	sections["phrases"] = map[string]any{"cursor": target.Revision, "clean_to": numberValue(section["generation"]), "base": base, "outcome": map[string]any{"outcome": string(outcomeForMode(decision.Mode))}}
	return map[string]any{"outcome": string(outcomeForMode(decision.Mode))}, "", nil
}

func desktopAccountPhrases(local []LocalPhrase) []account.Phrase {
	result := make([]account.Phrase, 0, len(local))
	for index, phrase := range local {
		result = append(result, account.Phrase{ID: phrase.ID, Text: phrase.Text, Position: int64(index)})
	}
	return result
}

func clonePreferenceValues(values map[string]prefs.AccountPreferenceValue) map[string]prefs.AccountPreferenceValue {
	result := make(map[string]prefs.AccountPreferenceValue, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

func outcomeForMode(mode Mode) OutcomeKind {
	if mode == ModeNone {
		return OutcomeUnchanged
	}
	return OutcomeSynced
}

func desktopStateSection(state map[string]any, name string) map[string]any {
	sections, _ := state["sections"].(map[string]any)
	section, _ := sections[name].(map[string]any)
	if section == nil {
		section = map[string]any{}
	}
	return section
}

func desktopDirty(section map[string]any) bool {
	return numberValue(section["generation"]) != numberValue(section["clean"])
}

func desktopCursor(value any) *int64 {
	if value == nil {
		return nil
	}
	parsed := int64(numberValue(value))
	return &parsed
}

func desktopChoice(value any) *Choice {
	text, _ := value.(string)
	choice := Choice(text)
	if choice != ChoiceMerge && choice != ChoiceUseCloud {
		return nil
	}
	return &choice
}

func desktopRunChoice(state map[string]any) *Choice {
	run, _ := state["run"].(map[string]any)
	if run == nil {
		return nil
	}
	return desktopChoice(run["choice"])
}

func desktopStringMap(value any) map[string]string {
	items, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	result := make(map[string]string, len(items))
	for key, value := range items {
		if text, ok := value.(string); ok {
			result[key] = text
		}
	}
	return result
}

func desktopTextSet(value any) map[string]struct{} {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make(map[string]struct{}, len(items))
	for _, value := range items {
		if text, ok := value.(string); ok {
			result[text] = struct{}{}
		}
	}
	return result
}
