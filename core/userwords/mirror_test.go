package userwords

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

type mirrorLocal struct {
	words   map[WordKey]int64
	changes []Change
	busy    bool
}

func (local *mirrorLocal) Words() (map[WordKey]int64, error) {
	copy := make(map[WordKey]int64, len(local.words))
	for key, weight := range local.words {
		copy[key] = weight
	}
	return copy, nil
}

func (local *mirrorLocal) Apply(changes []Change) ([]Outcome, error) {
	if local.busy {
		return nil, ErrBusy
	}
	result := make([]Outcome, len(changes))
	local.changes = append(local.changes, changes...)
	for index, change := range changes {
		if change.Add {
			local.words[change.Key] = change.Weight
		} else {
			delete(local.words, change.Key)
		}
		result[index] = Applied
	}
	return result, nil
}

func TestRunnerMergeCarriesLocalWeightForDeletion(t *testing.T) {
	root := t.TempDir()
	publish := filepath.Join(root, "shared", "words.json")
	key, ok := Canonical("pinyin", "ni'hao", "你好")
	if !ok {
		t.Fatal("key")
	}
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }
	settings := &mirrorLocal{words: map[WordKey]int64{key: 42}}
	settingsRunner := Runner{Local: settings, Now: clock}
	if _, err := settingsRunner.Execute(mirrorRequest(t, "publish", Settings, filepath.Join(root, "settings"), publish, "")); err != nil {
		t.Fatal(err)
	}
	keyboard := &mirrorLocal{words: map[WordKey]int64{key: 42}}
	keyboardRunner := Runner{Local: keyboard, Now: clock}
	if _, err := keyboardRunner.Execute(mirrorRequest(t, "sync", Keyboard, filepath.Join(root, "keyboard"), "", publish)); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Millisecond)
	settings.words = map[WordKey]int64{}
	if _, err := settingsRunner.Execute(mirrorRequest(t, "publish", Settings, filepath.Join(root, "settings"), publish, "")); err != nil {
		t.Fatal(err)
	}
	keyboard.changes = nil
	if _, err := keyboardRunner.Execute(mirrorRequest(t, "sync", Keyboard, filepath.Join(root, "keyboard"), "", publish)); err != nil {
		t.Fatal(err)
	}
	if len(keyboard.changes) != 1 || keyboard.changes[0].Add || keyboard.changes[0].Weight != 42 {
		t.Fatalf("changes=%+v", keyboard.changes)
	}
}
func (local *mirrorLocal) Release() {}

func mirrorOptions() []byte {
	value, _ := json.Marshal(map[string]any{"api_version": 1, "resources": "/resources", "user_data": "/user", "cache": "/cache", "dictionaries": "/dictionaries"})
	return value
}

func mirrorRequest(t *testing.T, operation string, side Side, directory, publish, theirs string) []byte {
	t.Helper()
	value := map[string]any{"operation": operation, "side": side, "options": json.RawMessage(mirrorOptions()), "directory": directory, "max_changes": 128}
	if publish != "" {
		value["publish"] = publish
	}
	if theirs != "" {
		value["theirs"] = theirs
	}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestRunnerFirstSyncUnionsTheTwoLocalWordSets(t *testing.T) {
	root := t.TempDir()
	settingsDir := filepath.Join(root, "settings")
	keyboardDir := filepath.Join(root, "keyboard")
	settingsPublish := filepath.Join(root, "shared", "settings.json")
	keyboardPublish := filepath.Join(root, "shared", "keyboard.json")
	settingsKey, ok := Canonical("pinyin", "ni'hao", "你好")
	if !ok {
		t.Fatal("settings key")
	}
	keyboardKey, ok := Canonical("quick", "addr", "地址")
	if !ok {
		t.Fatal("keyboard key")
	}
	settings := &mirrorLocal{words: map[WordKey]int64{settingsKey: 11}}
	keyboard := &mirrorLocal{words: map[WordKey]int64{keyboardKey: 17}}
	settingsRun := Runner{Local: settings}
	if report, err := settingsRun.Execute(mirrorRequest(t, "publish", Settings, settingsDir, settingsPublish, "")); err != nil || report.Captured != 1 || !report.Published {
		t.Fatalf("settings publish report=%+v err=%v", report, err)
	}
	keyboardRun := Runner{Local: keyboard}
	report, err := keyboardRun.Execute(mirrorRequest(t, "sync", Keyboard, keyboardDir, keyboardPublish, settingsPublish))
	if err != nil || report.Captured != 1 || report.Applied != 1 || report.Words != 2 || report.Theirs != "read" {
		t.Fatalf("keyboard sync report=%+v err=%v", report, err)
	}
	if _, ok := keyboard.words[settingsKey]; !ok {
		t.Fatal("settings word was not applied")
	}
	if _, ok := keyboard.words[keyboardKey]; !ok {
		t.Fatal("keyboard word disappeared")
	}
}

func TestRunnerKeyboardHoldsAPathologicalMassDeletion(t *testing.T) {
	root := t.TempDir()
	local := &mirrorLocal{words: make(map[WordKey]int64)}
	for i := 0; i < HeldDeletionMinimum; i++ {
		key, ok := Canonical("quick", "k"+string(rune('a'+i%26))+string(rune('0'+i/26)), "词"+strconv.Itoa(i))
		if !ok {
			t.Fatal("key")
		}
		local.words[key] = int64(i + 1)
	}
	runner := Runner{Local: local}
	if _, err := runner.Execute(mirrorRequest(t, "publish", Keyboard, filepath.Join(root, "state"), filepath.Join(root, "shared", "pub.json"), "")); err != nil {
		t.Fatal(err)
	}
	local.words = map[WordKey]int64{}
	report, err := runner.Execute(mirrorRequest(t, "publish", Keyboard, filepath.Join(root, "state"), filepath.Join(root, "shared", "pub.json"), ""))
	if err != nil || report.HeldDeletions != HeldDeletionMinimum || report.Captured != 0 {
		t.Fatalf("report=%+v err=%v", report, err)
	}
}

func TestMergeAndCollectReleasesAcknowledgedDeletion(t *testing.T) {
	key := WordKey{Kind: "quick", Code: "example", Word: "合成词"}
	initialStamp := uint64(MinHLC + 1)
	local := &mirrorLocal{words: map[WordKey]int64{key: 42}}
	state := State{Registers: map[WordKey]Register{
		key: {Stamp: initialStamp, Exists: true, Applied: true},
	}}
	deletion := Publication{Revision: initialStamp + 1, Entries: map[WordKey]Register{
		key: {Stamp: initialStamp + 1},
	}}
	var report Report
	if err := merge(&state, local, local.words, deletion, 1, &report); err != nil || report.Applied != 1 {
		t.Fatalf("merge report=%+v, err=%v", report, err)
	}
	if register := state.Registers[key]; register.Applied || register.Exists {
		t.Fatalf("deleted word is still marked present: %+v", register)
	}
	collect(&state, &Publication{Merged: initialStamp + 1})
	if len(state.Registers) != 0 {
		t.Fatal("acknowledged deletion remained in local state")
	}
}

func TestCollectKeepsNewestTombstonesWithinIndependentCap(t *testing.T) {
	state := State{Registers: make(map[WordKey]Register)}
	for index := range MaxTombstones + 2 {
		key := WordKey{Kind: "quick", Code: "example", Word: strconv.Itoa(index)}
		state.Registers[key] = Register{Stamp: uint64(MinHLC + index)}
	}
	retained := WordKey{Kind: "quick", Code: "example", Word: "retained"}
	state.Registers[retained] = Register{Stamp: MinHLC, Applied: true}

	collect(&state, nil)
	if len(state.Registers) != MaxTombstones+1 || !state.Registers[retained].Applied {
		t.Fatalf("wrong tombstone count or live word lost: %d", len(state.Registers))
	}
	for _, name := range []string{"0", "1"} {
		if _, ok := state.Registers[WordKey{Kind: "quick", Code: "example", Word: name}]; ok {
			t.Fatalf("old tombstone %s remains", name)
		}
	}
}
