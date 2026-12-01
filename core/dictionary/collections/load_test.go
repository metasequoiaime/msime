package collections

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/dictionary/personal"
)

func TestLoadEmptyDirectoryMatchesCollectionView(t *testing.T) {
	view, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Collections) != 0 || view.OutboxPending != 0 || len(view.Formats) != len(formats) {
		t.Fatalf("view = %#v", view)
	}
}

func TestLoadReadsCollectionAndOutboxPending(t *testing.T) {
	root := filepath.Join(t.TempDir(), DirectoryName)
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	collectionID := "123e4567-e89b-12d3-a456-426614174000"
	index := `{"version":1,"collections":[{"id":"` + collectionID + `","name":"合成词库","kind":"pinyin","source":{"type":"import","format":"standard"},"enabled":true,"entry_count":1}]}`
	collection := `{"id":"` + collectionID + `","kind":"pinyin","entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":1}]}`
	outbox := `{"operations":[{"op":"add","collection":"` + collectionID + `","word":{"kind":"pinyin","key":"shi'jie","value":"世界","weight":1}}]}`
	for name, data := range map[string]string{
		"index.json":           index,
		collectionID + ".json": collection,
		"outbox.json":          outbox,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	view, err := Load(filepath.Dir(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Collections) != 1 || view.Collections[0].Pending != 1 || view.OutboxPending != 1 || view.Collections[0].Name != "合成词库" {
		t.Fatalf("view = %#v", view)
	}
	if _, err := json.Marshal(view); err != nil {
		t.Fatal(err)
	}
}

func TestThirdPartyMatchesNormalizesCodeAndKind(t *testing.T) {
	root := filepath.Join(t.TempDir(), DirectoryName)
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	id := "123e4567-e89b-12d3-a456-426614174001"
	files := map[string]string{
		"index.json": `{"version":1,"collections":[{"id":"` + id + `","name":"第三方","kind":"wubi98","source":{"type":"import","format":"scel"},"enabled":true,"entry_count":1}]}`,
		id + ".json": `{"id":"` + id + `","kind":"wubi98","entries":[{"kind":"wubi98","key":"Ab-c","value":"合成","weight":1}]}`,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	view, err := ThirdPartyMatches(filepath.Dir(root), []Word{{Kind: "wubi", Key: "a b c", Value: "合成", Weight: 1}})
	if err != nil || view.ThirdPartyMatches == nil || len(*view.ThirdPartyMatches) != 1 || (*view.ThirdPartyMatches)[0] != 0 {
		t.Fatalf("view = %#v, err=%v", view, err)
	}
}

func TestCreateWritesEnabledEmptyUserCollection(t *testing.T) {
	directory := t.TempDir()
	view, err := Create(directory, "合成词库", "pinyin")
	if err != nil || len(view.Collections) != 1 {
		t.Fatalf("view = %#v, err=%v", view, err)
	}
	if !view.Collections[0].Enabled || view.Collections[0].EntryCount != 0 || view.Collections[0].Source.Type != "user" {
		t.Fatalf("collection = %#v", view.Collections[0])
	}
	renamed, err := Rename(directory, view.Collections[0].ID.String(), "新名称")
	if err != nil || renamed.Collections[0].Name != "新名称" {
		t.Fatalf("renamed = %#v, err=%v", renamed, err)
	}
	deleted, err := Delete(directory, renamed.Collections[0].ID.String())
	if err != nil || len(deleted.Collections) != 0 {
		t.Fatalf("deleted = %#v, err=%v", deleted, err)
	}
	second, err := Create(directory, "切换", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	toggled, err := SetEnabled(directory, second.Collections[0].ID.String(), false)
	if err != nil || toggled.Collections[0].Enabled {
		t.Fatalf("toggled = %#v, err=%v", toggled, err)
	}
	added, err := AddWords(directory, second.Collections[0].ID.String(), []Word{{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}})
	if err != nil || added.Collections[0].EntryCount != 1 {
		t.Fatalf("added = %#v, err=%v", added, err)
	}
	removed, err := RemoveWords(directory, second.Collections[0].ID.String(), []Word{{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}})
	if err != nil || removed.Collections[0].EntryCount != 0 {
		t.Fatalf("removed = %#v, err=%v", removed, err)
	}
}

func TestQueueWordsPersistsUnownedAdditionsAndSkipsInvalidWords(t *testing.T) {
	directory := t.TempDir()
	view, err := QueueWords(directory, []Word{
		{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1},
		{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 2},
		{Kind: "pinyin", Key: "", Value: "无效", Weight: 1},
		{Kind: "pinyin", Key: "NI", Value: "无效", Weight: 1},
	})
	if err != nil || view.Queued == nil || *view.Queued != 1 || view.OutboxPending != 1 {
		t.Fatalf("view = %#v, err=%v", view, err)
	}
	data, err := os.ReadFile(filepath.Join(directory, DirectoryName, "outbox.json"))
	if err != nil || !json.Valid(data) {
		t.Fatalf("outbox = %s, err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(directory, DirectoryName, "index.json")); err != nil {
		t.Fatalf("index file = %v", err)
	}
	var file outboxFile
	if err := json.Unmarshal(data, &file); err != nil || len(file.Operations) != 1 || file.Operations[0].Op != "add" || file.Operations[0].Collection != unownedWordsCollection || file.Operations[0].Word.Weight != 2 {
		t.Fatalf("outbox file = %#v, err=%v", file, err)
	}
}

func TestQueueWordsCancelsPendingRemoval(t *testing.T) {
	directory := t.TempDir()
	root := filepath.Join(directory, DirectoryName)
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	word := Word{Kind: "pinyin", Key: "shi'jie", Value: "世界", Weight: 1}
	data, err := json.Marshal(outboxFile{Operations: []outboxOperation{{Op: "remove", Collection: unownedWordsCollection, Word: word}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "outbox.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	view, err := QueueWords(directory, []Word{word})
	if err != nil || view.Queued == nil || *view.Queued != 0 || view.OutboxPending != 0 {
		t.Fatalf("view = %#v, err=%v", view, err)
	}
}

func TestFlushSendsPersonalQueueAndClearsOutbox(t *testing.T) {
	directory := t.TempDir()
	if _, err := QueueWords(directory, []Word{{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}}); err != nil {
		t.Fatal(err)
	}
	view, err := Flush(directory)
	if err != nil || view.Sent == nil || *view.Sent != 1 || view.OutboxPending != 0 {
		t.Fatalf("view = %#v, err=%v", view, err)
	}
	state, err := personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 1 || state.Requests[0].Replacement == nil || state.Requests[0].Replacement.Value != "你好" {
		t.Fatalf("personal state = %#v, err=%v", state, err)
	}
}

func TestFlushSendsCollectionAddAndRemove(t *testing.T) {
	directory := t.TempDir()
	view, err := Create(directory, "集合", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	item := view.Collections[0]
	word := Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}
	writeOutboxForTest(t, directory, outboxFile{Operations: []outboxOperation{{Op: "add", Collection: item.ID, Word: word}}})
	flushed, err := Flush(directory)
	if err != nil || flushed.Sent == nil || *flushed.Sent != 1 || flushed.OutboxPending != 0 {
		t.Fatalf("add flush = %#v, err=%v", flushed, err)
	}
	state, err := personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 1 || state.Requests[0].Replacement == nil {
		t.Fatalf("add state = %#v, err=%v", state, err)
	}

	state.Requests[0].Status = "applied"
	writePersonalStateForTest(t, directory, state)
	writeOutboxForTest(t, directory, outboxFile{Operations: []outboxOperation{{Op: "remove", Collection: item.ID, Word: word}}})
	removed, err := Flush(directory)
	if err != nil || removed.Sent == nil || *removed.Sent != 1 || removed.OutboxPending != 0 {
		t.Fatalf("remove flush = %#v, err=%v", removed, err)
	}
	state, err = personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 2 || state.Requests[1].Previous == nil || state.Requests[1].Replacement != nil {
		t.Fatalf("remove state = %#v, err=%v", state, err)
	}
}

func TestFlushAcknowledgesAlreadyPresentAndProtectsRemoval(t *testing.T) {
	directory := t.TempDir()
	view, err := Create(directory, "集合", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	item := view.Collections[0]
	word := Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}
	if _, err := SetEnabled(directory, item.ID.String(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := AddWords(directory, item.ID.String(), []Word{word}); err != nil {
		t.Fatal(err)
	}
	identity := wordIdentity(word)
	state := personal.State{Version: 1, Requests: []personal.Request{}, Entries: []personal.Word{}, RefreshID: "refresh", AlreadyPresent: []string{identity}}
	writePersonalStateForTest(t, directory, state)
	writeOutboxForTest(t, directory, outboxFile{Operations: []outboxOperation{{Op: "remove", Collection: item.ID, Word: word}}})
	flushed, err := Flush(directory)
	if err != nil || flushed.Sent == nil || *flushed.Sent != 0 || flushed.OutboxPending != 0 {
		t.Fatalf("receipt flush = %#v, err=%v", flushed, err)
	}
	data, err := os.ReadFile(filepath.Join(directory, DirectoryName, "preexisting.json"))
	if err != nil || !bytes.Contains(data, []byte(identity)) {
		t.Fatalf("preexisting = %s, err=%v", data, err)
	}
	state, err = personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.AlreadyPresent) != 0 {
		t.Fatalf("acknowledged state = %#v, err=%v", state, err)
	}
}

func TestFlushRetriesFailedRemovalAndSkipsPending(t *testing.T) {
	directory := t.TempDir()
	view, err := Create(directory, "集合", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	word := Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}
	store := personal.New(filepath.Join(directory, "PersonalDictionary"))
	if err := store.Enqueue(&personal.Word{Kind: word.Kind, Key: word.Key, Value: word.Value, Weight: word.Weight}, nil, "pending"); err != nil {
		t.Fatal(err)
	}
	if err := store.Enqueue(&personal.Word{Kind: "pinyin", Key: "shi'jie", Value: "世界", Weight: 1}, nil, "failed"); err != nil {
		t.Fatal(err)
	}
	state, err := store.Read()
	if err != nil {
		t.Fatal(err)
	}
	state.Requests[1].Status = "failed"
	writePersonalStateForTest(t, directory, state)
	writeOutboxForTest(t, directory, outboxFile{Operations: []outboxOperation{{Op: "remove", Collection: view.Collections[0].ID, Word: word}, {Op: "remove", Collection: view.Collections[0].ID, Word: Word{Kind: "pinyin", Key: "shi'jie", Value: "世界", Weight: 1}}}})
	flushed, err := Flush(directory)
	if err != nil || flushed.Sent == nil || *flushed.Sent != 1 || flushed.OutboxPending != 1 {
		t.Fatalf("retry flush = %#v, err=%v", flushed, err)
	}
}

func writeOutboxForTest(t *testing.T, directory string, outbox outboxFile) {
	t.Helper()
	data, err := json.Marshal(outbox)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, DirectoryName, "outbox.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func writePersonalStateForTest(t *testing.T, directory string, state personal.State) {
	t.Helper()
	personalDirectory := filepath.Join(directory, "PersonalDictionary")
	if err := os.MkdirAll(personalDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(personalDirectory, "sync.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestImportTextFormatsWritesCollectionAndReport(t *testing.T) {
	directory := t.TempDir()
	view, err := Import(directory, nil, "导入词库", "pinyin", "standard", "你好\tni'hao\t100\n坏行\n世界\tshi'jie\n你好\tni'hao\n")
	if err != nil {
		t.Fatal(err)
	}
	if view.Import == nil || view.Import.Imported != 2 || view.Import.Duplicates != 1 || view.Import.Failed != 1 || view.Import.FirstFailures[0].Line != 2 || view.Collections[0].Source.Format != "standard" {
		t.Fatalf("view = %#v", view)
	}
	state, err := personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 2 {
		t.Fatalf("personal state = %#v, err=%v", state, err)
	}

	swapped, err := Import(directory, nil, "反列", "pinyin", "txt", "ni'hao\t你好\n")
	if err != nil || swapped.Import == nil || !swapped.Import.Swapped || swapped.Import.Imported != 1 {
		t.Fatalf("swapped = %#v, err=%v", swapped, err)
	}
}

func TestImportIntoExistingCollectionAndRejectsUnsupportedText(t *testing.T) {
	directory := t.TempDir()
	created, err := Create(directory, "集合", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	id := created.Collections[0].ID.String()
	view, err := Import(directory, &id, "", "pinyin", "rime", "# header\n---\nname: synthetic\n...\n你好\tni hao\n")
	if err != nil || view.Import == nil || view.Import.Imported != 1 || view.Collections[0].EntryCount != 1 {
		t.Fatalf("existing = %#v, err=%v", view, err)
	}
	if _, err := Import(directory, nil, "新集合", "pinyin", "hans", "你好\n"); err != ErrUnsupportedFormat {
		t.Fatalf("hans error = %v", err)
	}
	if _, err := Import(directory, nil, "空集合", "pinyin", "standard", "# only comment\n"); err != ErrImportNoUsable {
		t.Fatalf("empty report error = %v", err)
	}
}

func TestRequeueEnabledAfterResetQueuesCollectionWords(t *testing.T) {
	directory := t.TempDir()
	view, err := Create(directory, "集合", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	id := view.Collections[0].ID.String()
	if _, err := SetEnabled(directory, id, false); err != nil {
		t.Fatal(err)
	}
	word := Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}
	if _, err := AddWords(directory, id, []Word{word}); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(directory, DirectoryName)
	indexData, err := os.ReadFile(filepath.Join(root, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var index indexFile
	if err := json.Unmarshal(indexData, &index); err != nil {
		t.Fatal(err)
	}
	index.Collections[0].Enabled = true
	indexData, err = json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "index.json"), indexData, 0o600); err != nil {
		t.Fatal(err)
	}
	flushed, err := RequeueEnabledAfterReset(directory)
	if err != nil || flushed.Queued == nil || *flushed.Queued != 1 || flushed.OutboxPending != 0 {
		t.Fatalf("requeue = %#v, err=%v", flushed, err)
	}
	state, err := personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 1 || state.Requests[0].Replacement == nil {
		t.Fatalf("personal state = %#v, err=%v", state, err)
	}
}

func TestRequeueEnabledAfterResetDoesNotCreateMissingDirectory(t *testing.T) {
	directory := t.TempDir()
	view, err := RequeueEnabledAfterReset(directory)
	if err != nil || view.Queued == nil || *view.Queued != 0 {
		t.Fatalf("missing directory = %#v, err=%v", view, err)
	}
	if _, err := os.Stat(filepath.Join(directory, DirectoryName)); !os.IsNotExist(err) {
		t.Fatalf("directory was created: %v", err)
	}
}

func TestEnabledCollectionMutationsUseGoQueue(t *testing.T) {
	directory := t.TempDir()
	view, err := Create(directory, "集合", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	id := view.Collections[0].ID.String()
	word := Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}
	added, err := AddWords(directory, id, []Word{word})
	if err != nil || added.Collections[0].EntryCount != 1 || added.OutboxPending != 0 {
		t.Fatalf("enabled add = %#v, err=%v", added, err)
	}
	state, err := personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 1 {
		t.Fatalf("add state = %#v, err=%v", state, err)
	}
	state.Requests[0].Status = "applied"
	writePersonalStateForTest(t, directory, state)
	removed, err := RemoveWords(directory, id, []Word{word})
	if err != nil || removed.Collections[0].EntryCount != 0 || removed.OutboxPending != 0 {
		t.Fatalf("enabled remove = %#v, err=%v", removed, err)
	}
	state, err = personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 2 || state.Requests[1].Previous == nil {
		t.Fatalf("remove state = %#v, err=%v", state, err)
	}
}

func TestDeleteEnabledCollectionUsesGoQueue(t *testing.T) {
	directory := t.TempDir()
	view, err := Create(directory, "集合", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	id := view.Collections[0].ID.String()
	word := Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}
	if _, err := AddWords(directory, id, []Word{word}); err != nil {
		t.Fatal(err)
	}
	state, err := personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil {
		t.Fatal(err)
	}
	state.Requests[0].Status = "applied"
	writePersonalStateForTest(t, directory, state)
	deleted, err := Delete(directory, id)
	if err != nil || len(deleted.Collections) != 0 || deleted.OutboxPending != 0 {
		t.Fatalf("delete = %#v, err=%v", deleted, err)
	}
	state, err = personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 2 || state.Requests[1].Previous == nil {
		t.Fatalf("delete state = %#v, err=%v", state, err)
	}
}

func TestEnabledCollectionsShareWordOwnership(t *testing.T) {
	directory := t.TempDir()
	first, err := Create(directory, "第一个", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Create(directory, "第二个", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	word := Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}
	if _, err := AddWords(directory, first.Collections[0].ID.String(), []Word{word}); err != nil {
		t.Fatal(err)
	}
	state, err := personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 1 {
		t.Fatalf("first add state = %#v, err=%v", state, err)
	}
	state.Requests[0].Status = "applied"
	writePersonalStateForTest(t, directory, state)
	added, err := AddWords(directory, second.Collections[1].ID.String(), []Word{word})
	if err != nil || added.Collections[1].EntryCount != 1 {
		t.Fatalf("second add = %#v, err=%v", added, err)
	}
	state, err = personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 1 {
		t.Fatalf("duplicate owner state = %#v, err=%v", state, err)
	}
	if _, err := RemoveWords(directory, first.Collections[0].ID.String(), []Word{word}); err != nil {
		t.Fatal(err)
	}
	state, err = personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 1 {
		t.Fatalf("first removal state = %#v, err=%v", state, err)
	}
	if _, err := RemoveWords(directory, second.Collections[1].ID.String(), []Word{word}); err != nil {
		t.Fatal(err)
	}
	state, err = personal.New(filepath.Join(directory, "PersonalDictionary")).Read()
	if err != nil || len(state.Requests) != 2 || state.Requests[1].Previous == nil {
		t.Fatalf("last removal state = %#v, err=%v", state, err)
	}
}

func TestRemoveWordsIgnoresValidWordsFromAnotherKind(t *testing.T) {
	directory := t.TempDir()
	view, err := Create(directory, "集合", "pinyin")
	if err != nil {
		t.Fatal(err)
	}
	word := Word{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 1}
	if _, err := AddWords(directory, view.Collections[0].ID.String(), []Word{word}); err != nil {
		t.Fatal(err)
	}
	removed, err := RemoveWords(directory, view.Collections[0].ID.String(), []Word{{Kind: "english", Key: "hello", Value: "你好", Weight: 1}})
	if err != nil || removed.Collections[0].EntryCount != 1 {
		t.Fatalf("wrong-kind removal = %#v, err=%v", removed, err)
	}
}
