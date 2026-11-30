package collections

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/dictionary/personal"
	"uuid"
)

var (
	ErrPersonalBusy   = errors.New("personal_dictionary_busy")
	ErrPersonalFailed = errors.New("personal_dictionary_failed")
)

const personalQueueCapacity = 128

// Flush 把集合待发送队列按 Rust DictionaryCollectionsStore::flush 的规则送入个人词库队列。
func Flush(preferencesDirectory string) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) {
		return View{}, ErrInvalid
	}
	directory := filepath.Join(preferencesDirectory, DirectoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return View{}, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return View{}, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("index.json.lock")
	if err != nil {
		return View{}, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return View{}, ErrStorage
	}
	locked := true
	defer func() {
		if locked {
			_ = lock.Release()
		}
	}()

	index, collections, err := readFlushCollections(private)
	if err != nil {
		return View{}, err
	}
	outbox, err := readOutboxFile(private)
	if err != nil {
		return View{}, err
	}
	if len(outbox.Operations) == 0 {
		return flushView(preferencesDirectory, 0, lock, &locked)
	}
	preexisting, err := readJSON[preexistingFile](private, "preexisting.json", maxOutboxBytes)
	if err != nil {
		return View{}, err
	}
	if preexisting == nil {
		preexisting = &preexistingFile{}
	}
	for _, identity := range preexisting.Identities {
		if identity == "" {
			return View{}, ErrCorrupt
		}
	}

	store := personal.New(filepath.Join(preferencesDirectory, "PersonalDictionary"))
	state, err := store.Read()
	if err != nil {
		return View{}, mapPersonalReadError(err)
	}

	preexistingSet := make(map[string]struct{}, len(preexisting.Identities))
	for _, identity := range preexisting.Identities {
		preexistingSet[identity] = struct{}{}
	}
	// 与 Rust 的 `State::preexisting_dirty` 一样：`preexisting.json` 只在这次真的改了它时才写，否则一份空表也会在文件树里留下 Rust 没有的痕迹。
	preexistingDirty := false
	outboxDirty := false
	if len(state.AlreadyPresent) > 0 {
		for _, identity := range state.AlreadyPresent {
			if _, exists := preexistingSet[identity]; !exists {
				preexistingSet[identity] = struct{}{}
				preexistingDirty = true
			}
		}
		if preexistingDirty {
			if err := writePreexisting(private, preexistingSet); err != nil {
				return View{}, err
			}
		}
		receipts := make(map[string]struct{}, len(state.AlreadyPresent))
		for _, identity := range state.AlreadyPresent {
			receipts[identity] = struct{}{}
		}
		if err := store.AcknowledgeAlreadyPresent(receipts); err != nil && !isTransientPersonal(err) {
			return View{}, mapPersonalWriteError(err)
		}
	}

	kept := outbox.Operations[:0]
	for _, operation := range outbox.Operations {
		if operation.Op == "remove" {
			if _, exists := preexistingSet[wordIdentity(operation.Word)]; exists {
				outboxDirty = true
				continue
			}
		}
		kept = append(kept, operation)
	}
	outbox.Operations = kept

	pending, failed := state.PendingIdentities()
	capacity := personalQueueCapacity - state.ActiveCount()
	sent := 0
	additionBlocked := false
	if capacity > 0 {
		additions := make([]personal.Word, 0, capacity)
		additionIDs := make([]string, 0, capacity)
		for _, operation := range outbox.Operations {
			if operation.Op != "add" {
				continue
			}
			identity := wordIdentity(operation.Word)
			if _, exists := pending[identity]; exists {
				continue
			}
			if _, exists := failed[identity]; exists {
				continue
			}
			additions = append(additions, personal.Word{Kind: operation.Word.Kind, Key: operation.Word.Key, Value: operation.Word.Value, Weight: operation.Word.Weight})
			additionIDs = append(additionIDs, identity)
			if len(additions) == capacity {
				break
			}
		}
		if len(additions) > 0 {
			err := store.EnqueueImport(additions, "collections-"+simpleUUID())
			if err == nil {
				outbox.Operations = removeIdentities(outbox.Operations, additionIDs)
				for _, identity := range additionIDs {
					if _, exists := preexistingSet[identity]; exists {
						delete(preexistingSet, identity)
						preexistingDirty = true
					}
				}
				sent += len(additions)
				capacity -= len(additions)
			} else if isTransientPersonal(err) {
				additionBlocked = true
			} else {
				return View{}, mapPersonalWriteError(err)
			}
		}
	}

	if capacity > 0 && !additionBlocked {
		for _, operation := range append([]outboxOperation(nil), outbox.Operations...) {
			if operation.Op != "remove" || capacity == 0 {
				continue
			}
			identity := wordIdentity(operation.Word)
			if _, exists := pending[identity]; exists {
				continue
			}
			err := store.Enqueue(
				&personal.Word{Kind: operation.Word.Kind, Key: operation.Word.Key, Value: operation.Word.Value, Weight: operation.Word.Weight},
				nil,
				"collections-"+simpleUUID(),
			)
			if err == nil {
				outbox.Operations = removeIdentities(outbox.Operations, []string{identity})
				sent++
				capacity--
				continue
			}
			if isTransientPersonal(err) {
				break
			}
			return View{}, mapPersonalWriteError(err)
		}
	}

	pruned, err := prunePreexistingSet(index, collections, preexistingSet)
	if err != nil {
		return View{}, err
	}
	if pruned {
		preexistingDirty = true
	}
	if preexistingDirty {
		if err := writePreexisting(private, preexistingSet); err != nil {
			return View{}, err
		}
	}
	if outboxDirty || sent > 0 {
		if err := writeOutbox(private, outbox); err != nil {
			return View{}, err
		}
	}
	return flushView(preferencesDirectory, sent, lock, &locked)
}

func readFlushCollections(private *storage.Directory) (indexFile, map[uuid.UUID]collectionFile, error) {
	index, err := readJSON[indexFile](private, "index.json", maxIndexBytes)
	if err != nil {
		return indexFile{}, nil, ErrCorrupt
	}
	if index == nil {
		index = &indexFile{Version: 1, Collections: []metadata{}}
	}
	if err := validateIndex(*index); err != nil {
		return indexFile{}, nil, err
	}
	collections := make(map[uuid.UUID]collectionFile, len(index.Collections))
	for _, item := range index.Collections {
		collection, err := readJSON[collectionFile](private, item.ID.String()+".json", maxCollectionBytes)
		if err != nil || collection == nil || !validCollection(item, *collection) {
			return indexFile{}, nil, ErrCorrupt
		}
		collections[item.ID] = *collection
	}
	return *index, collections, nil
}

func flushView(preferencesDirectory string, sent int, lock *filelock.Scoped, locked *bool) (View, error) {
	*locked = false
	_ = lock.Release()
	view, err := Load(preferencesDirectory)
	if err != nil {
		return View{}, err
	}
	view.Sent = &sent
	return view, nil
}

func removeIdentities(operations []outboxOperation, identities []string) []outboxOperation {
	removed := make(map[string]struct{}, len(identities))
	for _, identity := range identities {
		removed[identity] = struct{}{}
	}
	kept := operations[:0]
	for _, operation := range operations {
		if _, ok := removed[wordIdentity(operation.Word)]; !ok {
			kept = append(kept, operation)
		}
	}
	return kept
}

func writeOutbox(directory *storage.Directory, outbox *outboxFile) error {
	data, err := sjson.Marshal(*outbox)
	if err != nil || len(data) > maxOutboxBytes {
		return ErrStorage
	}
	if err := directory.WriteFile("outbox.json", data); err != nil {
		return ErrStorage
	}
	return nil
}

func writePreexisting(directory *storage.Directory, identities map[string]struct{}) error {
	values := make([]string, 0, len(identities))
	for identity := range identities {
		values = append(values, identity)
	}
	sort.Strings(values)
	data, err := sjson.Marshal(preexistingFile{Identities: values})
	if err != nil || len(data) > maxOutboxBytes {
		return ErrStorage
	}
	if err := directory.WriteFile("preexisting.json", data); err != nil {
		return ErrStorage
	}
	return nil
}

func prunePreexistingSet(index indexFile, files map[uuid.UUID]collectionFile, identities map[string]struct{}) (bool, error) {
	held := make(map[string]struct{})
	for _, item := range index.Collections {
		file, ok := files[item.ID]
		if !ok || !validCollection(item, file) {
			return false, ErrCorrupt
		}
		for _, entry := range file.Entries {
			held[wordIdentity(entry)] = struct{}{}
		}
	}
	changed := false
	for identity := range identities {
		if _, ok := held[identity]; !ok {
			delete(identities, identity)
			changed = true
		}
	}
	return changed, nil
}

// simpleUUID 是 Rust `Uuid::new_v4().simple()` 的 32 位小写十六进制形式，个人词库请求 id 的格式与它保持一致。
func simpleUUID() string {
	return strings.ReplaceAll(uuid.New().String(), "-", "")
}

func isTransientPersonal(err error) bool {
	return errors.Is(err, personal.ErrBusy) || errors.Is(err, personal.ErrTooMany) || errors.Is(err, personal.ErrConflict)
}

func mapPersonalReadError(err error) error {
	if errors.Is(err, personal.ErrBusy) {
		return ErrPersonalBusy
	}
	return ErrPersonalFailed
}

func mapPersonalWriteError(err error) error {
	if errors.Is(err, personal.ErrBusy) {
		return ErrPersonalBusy
	}
	return ErrPersonalFailed
}

// FlushUnowned 保留旧入口，调用完整集合刷新逻辑。
func FlushUnowned(preferencesDirectory string) (View, error) {
	return Flush(preferencesDirectory)
}
