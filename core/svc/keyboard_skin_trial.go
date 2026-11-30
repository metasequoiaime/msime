package svc

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/rivo/uniseg"
	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/prefs"
	"msime/core/theme"
	"msime/core/wire"
	"uuid"
)

const (
	keyboardSkinTrialRequestLimit = 16 * 1024
	keyboardSkinTrialRecordLimit  = 2_000_000
	keyboardSkinTrialMaxName      = 32
)

func init() { addArea("keyboard_skin_trial", keyboardSkinTrialRegister) }

type keyboardSkinTrialRequest struct {
	sjson.DenyUnknownFields
	Directory string                  `json:"directory"`
	Action    keyboardSkinTrialAction `json:"action"`
}

type keyboardSkinTrialAction struct {
	sjson.DenyUnknownFields
	Operation string `json:"operation"`
	ID        string `json:"id"`
	Keep      bool   `json:"keep"`
}

type keyboardSkinTrialRecord struct {
	sjson.DenyUnknownFields
	ID                        string                         `json:"id"`
	Name                      string                         `json:"name"`
	PreviousTheme             theme.GlobalTheme              `json:"previous_theme"`
	PreviousBase              theme.GlobalTheme              `json:"previous_base"`
	PreviousCandidateSkin     *string                        `json:"previous_candidate_skin"`
	PreviousCandidateSkinDark *string                        `json:"previous_candidate_skin_dark,omitzero"`
	PreviousDesign            *prefs.TouchKeyboardSkinDesign `json:"previous_design"`
	Design                    prefs.TouchKeyboardSkinDesign  `json:"design"`
}

func keyboardSkinTrialRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "keyboard_skin_trial",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, keyboardSkinTrial)
}

func keyboardSkinTrial(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > keyboardSkinTrialRequestLimit {
		return Err("community_storage", nil)
	}
	var request keyboardSkinTrialRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("community_invalid", nil)
	}
	if !pathtrust.IsAbs(request.Directory) {
		return Err("community_storage", nil)
	}
	if request.Action.Operation != "finish" && request.Action.Operation != "restore_pending" {
		return Err("community_invalid", nil)
	}
	if request.Action.Operation == "finish" && !keyboardSkinTrialUUID(request.Action.ID) {
		return Err("community_invalid", nil)
	}
	revision, code := keyboardSkinTrialApply(request.Directory, request.Action)
	if code != "" {
		return Err(code, nil)
	}
	return OK(map[string]uint64{"revision": revision})
}

func keyboardSkinTrialApply(directory string, action keyboardSkinTrialAction) (uint64, string) {
	if err := storage.RejectSymlink(directory); err != nil {
		return 0, "community_storage"
	}
	real, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !real {
		return 0, "community_storage"
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return 0, "community_storage"
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("KeyboardSkinTrial.lock")
	if err != nil {
		return 0, "community_storage"
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return 0, "community_storage"
	}
	defer lock.Release()
	record, present, code := keyboardSkinTrialRead(private)
	if code != "" {
		return 0, code
	}
	store := prefs.NewPreferencesStore(directory)
	current, err := store.Load()
	if err != nil {
		return 0, "community_storage"
	}
	if !present {
		return current.Revision, ""
	}
	if action.Operation == "finish" && record.ID != action.ID {
		return current.Revision, ""
	}
	if action.Operation == "finish" && action.Keep {
		if err := private.RemoveFile("KeyboardSkinTrial.json"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, "community_storage"
		}
		return current.Revision, ""
	}
	if current.Preferences.GlobalTheme != theme.Custom || current.Preferences.CustomTheme.Keyboard == nil || *current.Preferences.CustomTheme.Keyboard != record.Design {
		if err := private.RemoveFile("KeyboardSkinTrial.json"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, "community_storage"
		}
		return current.Revision, ""
	}
	preferences := current.Preferences
	if record.PreviousTheme != theme.Custom {
		preferences.CustomTheme.Base = record.PreviousBase
		preferences.CustomTheme.CandidateSkin = record.PreviousCandidateSkin
		preferences.CustomTheme.CandidateSkinDark = record.PreviousCandidateSkinDark
	}
	preferences.GlobalTheme = record.PreviousTheme
	preferences.CustomTheme.Keyboard = record.PreviousDesign
	updated, err := store.Save(current.Revision, preferences)
	if err != nil {
		return 0, "community_storage"
	}
	if err := private.RemoveFile("KeyboardSkinTrial.json"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, "community_storage"
	}
	return updated.Revision, ""
}

// keyboardSkinTrialBegin 应用下载的设计，并记录足够的状态，以便命名库导入失败时恢复原主题。
func keyboardSkinTrialBegin(directory, name string, design prefs.TouchKeyboardSkinDesign) (keyboardSkinTrialRecord, string) {
	if err := storage.RejectSymlink(directory); err != nil {
		return keyboardSkinTrialRecord{}, "community_storage"
	}
	real, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !real {
		return keyboardSkinTrialRecord{}, "community_storage"
	}
	name = strings.TrimSpace(name)
	if name == "" || uniseg.GraphemeClusterCount(name) > keyboardSkinTrialMaxName || text.HasDisallowedControlWithOptions(name, false) || !design.Validate() {
		return keyboardSkinTrialRecord{}, "community_trial_format"
	}
	normalized := design.Normalized()
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return keyboardSkinTrialRecord{}, "community_storage"
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("KeyboardSkinTrial.lock")
	if err != nil {
		return keyboardSkinTrialRecord{}, "community_storage"
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return keyboardSkinTrialRecord{}, "community_storage"
	}
	defer lock.Release()
	store := prefs.NewPreferencesStore(directory)
	pending, present, code := keyboardSkinTrialRead(private)
	if code != "" {
		return keyboardSkinTrialRecord{}, code
	}
	if present {
		snapshot, err := store.Load()
		if err != nil {
			return keyboardSkinTrialRecord{}, "community_storage"
		}
		if snapshot.Preferences.GlobalTheme != theme.Custom || snapshot.Preferences.CustomTheme.Keyboard == nil || *snapshot.Preferences.CustomTheme.Keyboard != pending.Design {
			if err := private.RemoveFile("KeyboardSkinTrial.json"); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return keyboardSkinTrialRecord{}, "community_storage"
			}
		} else {
			preferences := snapshot.Preferences
			if pending.PreviousTheme != theme.Custom {
				preferences.CustomTheme.Base = pending.PreviousBase
				preferences.CustomTheme.CandidateSkin = pending.PreviousCandidateSkin
				preferences.CustomTheme.CandidateSkinDark = pending.PreviousCandidateSkinDark
			}
			preferences.GlobalTheme = pending.PreviousTheme
			preferences.CustomTheme.Keyboard = pending.PreviousDesign
			if _, err := store.Save(snapshot.Revision, preferences); err != nil {
				return keyboardSkinTrialRecord{}, "community_storage"
			}
			if err := private.RemoveFile("KeyboardSkinTrial.json"); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return keyboardSkinTrialRecord{}, "community_storage"
			}
		}
	}
	snapshot, err := store.Load()
	if err != nil {
		return keyboardSkinTrialRecord{}, "community_storage"
	}
	record := keyboardSkinTrialRecord{
		ID:                        uuid.New().String(),
		Name:                      name,
		PreviousTheme:             snapshot.Preferences.GlobalTheme,
		PreviousBase:              snapshot.Preferences.CustomTheme.Base,
		PreviousCandidateSkin:     snapshot.Preferences.CustomTheme.CandidateSkin,
		PreviousCandidateSkinDark: snapshot.Preferences.CustomTheme.CandidateSkinDark,
		PreviousDesign:            snapshot.Preferences.CustomTheme.Keyboard,
		Design:                    normalized,
	}
	bytes, err := sjson.Marshal(record)
	if err != nil || len(bytes) > keyboardSkinTrialRecordLimit {
		return keyboardSkinTrialRecord{}, "community_trial_format"
	}
	if err := private.WriteFileWithMode("KeyboardSkinTrial.json", bytes, 0o600); err != nil {
		return keyboardSkinTrialRecord{}, "community_storage"
	}
	preferences := snapshot.Preferences
	if preferences.GlobalTheme != theme.Custom {
		preferences.CustomTheme.Base = preferences.GlobalTheme
		if !preferences.CustomTheme.Base.IsBase() {
			preferences.CustomTheme.Base = theme.System
		}
		preferences.CustomTheme.CandidateSkin = nil
		preferences.CustomTheme.CandidateSkinDark = nil
	}
	preferences.GlobalTheme = theme.Custom
	preferences.CustomTheme.Keyboard = &normalized
	if _, err := store.Save(snapshot.Revision, preferences); err != nil {
		_ = private.RemoveFile("KeyboardSkinTrial.json")
		return keyboardSkinTrialRecord{}, "community_storage"
	}
	return record, ""
}

func keyboardSkinTrialRead(directory *storage.Directory) (keyboardSkinTrialRecord, bool, string) {
	file, err := directory.OpenFile("KeyboardSkinTrial.json")
	if errors.Is(err, fs.ErrNotExist) {
		return keyboardSkinTrialRecord{}, false, ""
	}
	if err != nil {
		return keyboardSkinTrialRecord{}, false, "community_trial_format"
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFileWith(file, keyboardSkinTrialRecordLimit, func() error { return errors.New("trial record too large") }, func(error) error { return errors.New("trial record unreadable") })
	if err != nil {
		return keyboardSkinTrialRecord{}, false, "community_trial_format"
	}
	var record keyboardSkinTrialRecord
	if err := sjson.Unmarshal(data, &record); err != nil || !keyboardSkinTrialValid(record) {
		return keyboardSkinTrialRecord{}, false, "community_trial_format"
	}
	return record, true, ""
}

func keyboardSkinTrialValid(record keyboardSkinTrialRecord) bool {
	return keyboardSkinTrialUUID(record.ID) && strings.TrimSpace(record.Name) == record.Name && record.Name != "" && uniseg.GraphemeClusterCount(record.Name) <= keyboardSkinTrialMaxName && !strings.ContainsAny(record.Name, "\x00\r\n") && record.PreviousTheme != theme.Custom && record.Design.Validate() && (record.PreviousDesign == nil || record.PreviousDesign.Validate())
}

func keyboardSkinTrialUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, character := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if character != '-' {
				return false
			}
			continue
		}
		if !((character >= '0' && character <= '9') || (character >= 'a' && character <= 'f') || (character >= 'A' && character <= 'F')) {
			return false
		}
	}
	return true
}
