package cloudsync

import (
	"context"
	"time"

	"msime/core/account"
	"msime/core/base/sjson"
	"msime/core/ioskeyboard"
	"msime/core/prefs"
)

type IOSRunAction struct {
	Trigger        string
	Choice         string
	Capabilities   map[string]bool
	Native         ioskeyboard.Preferences
	SettingsLocked bool
}

// IOSRun 执行 iOS 设置与常用语同步，并把需要键盘扩展保存的原生设置交给宿主。
func IOSRun(ctx context.Context, stateDirectory, preferencesDirectory string, session *account.Session, action IOSRunAction, now time.Time) (map[string]any, error) {
	if session == nil || !action.Native.IsValid() || stateDirectory == "" || preferencesDirectory == "" || action.Capabilities["skins_library"] || action.Capabilities["dictionary"] {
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
	runID, err := BeginRun(stateDirectory, identity.ID, action.Choice, now)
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
	store := prefs.NewPreferencesStore(preferencesDirectory)
	local, err := store.Load()
	if err != nil {
		return nil, ErrStorage
	}
	progress := map[string]any{"sections": map[string]any{}, "synced": true}
	outcomes := map[string]any{}
	needsChoice := ""
	var hostNative *ioskeyboard.Preferences
	var settingsDocument *account.Preferences
	var settingsRevision uint64
	if action.Capabilities["settings"] && !action.SettingsLocked {
		schema, err := session.PreferenceSchema(ctx)
		if err != nil {
			return nil, err
		}
		cloud, err := session.Preferences(ctx)
		if err != nil {
			return nil, err
		}
		values, err := account.LocalIOSAccountPreferences(action.Native, local.Preferences, nil)
		if err != nil {
			return nil, err
		}
		FilterLocalOnly(values)
		FilterWithinSchema(values, schema)
		section := desktopStateSection(state, "settings")
		base := desktopStringMap(section["base"])
		sectionChoice := desktopChoice(section["choice"])
		if sectionChoice == nil {
			sectionChoice = desktopRunChoice(state)
		}
		input := SectionInput{Section: SectionSettings, Cursor: desktopCursor(section["cursor"]), Dirty: desktopDirty(section), BasePresent: base != nil, Cleared: boolValue(section["cleared"]), Choice: sectionChoice}
		decision, complete := DecideSection(input, CloudProbe{Revision: cloud.Revision, HasData: len(cloud.Settings) > 0}, LocalProbe{HasData: len(values) > 0})
		if !complete {
			sections := progress["sections"].(map[string]any)
			change := map[string]any{"outcome": map[string]any{"outcome": string(OutcomeNeedsChoice)}}
			if decision.AwaitingChoice {
				change["cleared"] = true
				change["base"] = "clear"
			}
			sections["settings"] = change
			needsChoice = string(*decision.ChoiceReason)
		} else {
			target := cloud
			if decision.Mode == ModeUpload {
				target.Settings = clonePreferenceValues(cloud.Settings)
				for key, value := range values {
					target.Settings[key] = value
				}
			} else if decision.Mode == ModeMerge {
				target.Settings = MergeSettings(cloud.Settings, values, base)
			}
			if decision.Mode == ModeUpload || decision.Mode == ModeMerge {
				target, err = session.PutPreferences(ctx, target)
				if err != nil {
					return nil, err
				}
			}
			if decision.Mode == ModeDownload || decision.Mode == ModeMerge {
				plan, planErr := account.IOSPreferencePlanFromCloud(target)
				if planErr != nil {
					return nil, planErr
				}
				requested, requestErr := plan.RequestedNative(action.Native)
				if requestErr != nil {
					return nil, requestErr
				}
				if !iosPreferencesEqual(requested, action.Native) {
					hostNative = &requested
					settingsDocument = &target
					settingsRevision = local.Revision
				} else {
					updated := local.Preferences
					if err := plan.ApplyShared(action.Native, &updated); err != nil {
						return nil, err
					}
					if _, err := store.Save(local.Revision, updated); err != nil {
						return nil, err
					}
				}
			}
			baseValues := map[string]any{}
			for key, value := range target.Settings {
				baseValues[key] = PreferenceValueDigest(value)
			}
			sections := progress["sections"].(map[string]any)
			sections["settings"] = map[string]any{"cursor": target.Revision, "clean_to": numberValue(section["generation"]), "base": baseValues, "outcome": map[string]any{"outcome": string(outcomeForMode(decision.Mode))}}
			outcomes["settings"] = map[string]any{"outcome": string(outcomeForMode(decision.Mode))}
		}
	} else if action.Capabilities["settings"] {
		outcomes["settings"] = map[string]any{"outcome": string(OutcomeSkipped), "reason": "settings_locked"}
	}
	if action.Capabilities["phrases"] {
		phrasesRound, phraseErr := readDesktopPhrases(ctx, session, preferencesDirectory, state)
		if phraseErr != nil {
			return nil, phraseErr
		}
		outcome, reason, phraseErr := phrasesRound.apply(ctx, session, preferencesDirectory, state, action.Choice, progress)
		if phraseErr != nil {
			return nil, phraseErr
		}
		outcomes["phrases"] = outcome
		if reason != "" && (needsChoice == "" || reason == string(ChoiceCloudCleared)) {
			needsChoice = reason
		}
	}
	if needsChoice != "" {
		progress["synced"] = false
		progress["prompted"] = true
	}
	if settingsDocument != nil && hostNative != nil {
		pending := map[string]any{"run_id": runID, "progress": progress, "settings_document": settingsDocument, "settings_revision": settingsRevision}
		if err := WritePending(stateDirectory, pending); err != nil {
			return nil, err
		}
		status, err := Status(stateDirectory, &identity.ID, now)
		if err != nil {
			return nil, err
		}
		abort = false
		return map[string]any{"outcome": "pending_commit", "run_id": runID, "host_writes": map[string]any{"ios_native": hostNative}, "sections": outcomes, "status": status}, nil
	}
	if err := WritePending(stateDirectory, map[string]any{"run_id": runID, "progress": progress}); err != nil {
		return nil, err
	}
	status, err := CommitPending(stateDirectory, identity.ID, runID, now)
	if err != nil {
		return nil, err
	}
	abort = false
	if needsChoice != "" {
		return map[string]any{"outcome": "needs_choice", "reason": needsChoice, "sections": outcomes, "status": status}, nil
	}
	return map[string]any{"outcome": "done", "sections": outcomes, "status": status}, nil
}

func iosPreferencesEqual(left, right ioskeyboard.Preferences) bool {
	leftData, leftErr := sjson.Marshal(left)
	rightData, rightErr := sjson.Marshal(right)
	return leftErr == nil && rightErr == nil && string(leftData) == string(rightData)
}
