package collections

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"uuid"
)

func deleteCollection(preferencesDirectory, idText string) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) {
		return View{}, ErrInvalid
	}
	id, err := parseCollectionID(idText)
	if err != nil {
		return View{}, err
	}
	private, lock, locked, index, files, outbox, preexisting, err := openMutation(preferencesDirectory)
	if err != nil {
		return View{}, err
	}
	defer releaseMutation(private, lock, &locked)
	position := collectionPosition(index, id)
	if position < 0 {
		return View{}, ErrNotFound
	}
	item := index.Collections[position]
	file := files[id]
	if item.Enabled {
		elsewhere := enabledIdentities(index, files, id)
		for _, entry := range file.Entries {
			identity := wordIdentity(entry)
			if _, held := elsewhere[identity]; held {
				continue
			}
			if _, protected := preexisting[identity]; protected {
				outbox.Operations = removeIdentities(outbox.Operations, []string{identity})
			} else {
				queueOutboxOperation(outbox, outboxOperation{Op: "remove", Collection: id, Word: entry})
			}
		}
	}
	index.Collections = append(index.Collections[:position], index.Collections[position+1:]...)
	delete(files, id)
	if err := writeMutation(private, index, files, outbox, preexisting, id, true); err != nil {
		return View{}, err
	}
	locked = false
	_ = lock.Release()
	return finishMutation(preferencesDirectory)
}

func setEnabledCollection(preferencesDirectory, idText string, enabled bool) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) {
		return View{}, ErrInvalid
	}
	id, err := parseCollectionID(idText)
	if err != nil {
		return View{}, err
	}
	private, lock, locked, index, files, outbox, preexisting, err := openMutation(preferencesDirectory)
	if err != nil {
		return View{}, err
	}
	defer releaseMutation(private, lock, &locked)
	position := collectionPosition(index, id)
	if position < 0 {
		return View{}, ErrNotFound
	}
	item := index.Collections[position]
	if item.Enabled == enabled {
		if err := writeMutation(private, index, files, outbox, preexisting, uuid.Nil(), false); err != nil {
			return View{}, err
		}
		locked = false
		_ = lock.Release()
		return finishMutation(preferencesDirectory)
	}
	file := files[id]
	if enabled {
		elsewhere := enabledIdentities(index, files, id)
		for _, entry := range file.Entries {
			if _, held := elsewhere[wordIdentity(entry)]; !held {
				queueOutboxOperation(outbox, outboxOperation{Op: "add", Collection: id, Word: entry})
			}
		}
	} else {
		elsewhere := enabledIdentities(index, files, id)
		for _, entry := range file.Entries {
			identity := wordIdentity(entry)
			if _, held := elsewhere[identity]; held {
				continue
			}
			if _, protected := preexisting[identity]; protected {
				outbox.Operations = removeIdentities(outbox.Operations, []string{identity})
			} else {
				queueOutboxOperation(outbox, outboxOperation{Op: "remove", Collection: id, Word: entry})
			}
		}
	}
	item.Enabled = enabled
	index.Collections[position] = item
	if err := writeMutation(private, index, files, outbox, preexisting, uuid.Nil(), false); err != nil {
		return View{}, err
	}
	locked = false
	_ = lock.Release()
	return finishMutation(preferencesDirectory)
}

func mutateCollection(preferencesDirectory, idText string, entries []Word, remove bool) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) {
		return View{}, ErrInvalid
	}
	id, err := parseCollectionID(idText)
	if err != nil {
		return View{}, err
	}
	private, lock, locked, index, files, outbox, preexisting, err := openMutation(preferencesDirectory)
	if err != nil {
		return View{}, err
	}
	defer releaseMutation(private, lock, &locked)
	position := collectionPosition(index, id)
	if position < 0 {
		return View{}, ErrNotFound
	}
	item := index.Collections[position]
	file := files[id]
	if len(entries) > maxCollectionEntries {
		return View{}, ErrLimit
	}
	if remove {
		removeSet := make(map[string]struct{}, len(entries))
		for _, entry := range entries {
			if !validWord(entry) {
				return View{}, ErrInvalid
			}
			removeSet[wordIdentity(entry)] = struct{}{}
		}
		elsewhere := enabledIdentities(index, files, id)
		kept := file.Entries[:0]
		for _, entry := range file.Entries {
			identity := wordIdentity(entry)
			if _, removing := removeSet[identity]; !removing {
				kept = append(kept, entry)
				continue
			}
			if item.Enabled {
				if _, held := elsewhere[identity]; !held {
					if _, protected := preexisting[identity]; protected {
						outbox.Operations = removeIdentities(outbox.Operations, []string{identity})
					} else {
						queueOutboxOperation(outbox, outboxOperation{Op: "remove", Collection: id, Word: entry})
					}
				}
			}
		}
		file.Entries = kept
	} else {
		seen := wordIdentities(file.Entries)
		elsewhere := enabledIdentities(index, files, id)
		for _, entry := range entries {
			if !validNewWord(entry) || entry.Kind != item.Kind {
				return View{}, ErrInvalid
			}
			identity := wordIdentity(entry)
			if _, exists := seen[identity]; exists {
				continue
			}
			if len(file.Entries) >= maxCollectionEntries {
				return View{}, ErrLimit
			}
			if item.Enabled {
				if _, held := elsewhere[identity]; !held {
					queueOutboxOperation(outbox, outboxOperation{Op: "add", Collection: id, Word: entry})
				}
			}
			file.Entries = append(file.Entries, entry)
			seen[identity] = struct{}{}
		}
	}
	item.EntryCount = len(file.Entries)
	index.Collections[position] = item
	files[id] = file
	if err := writeMutation(private, index, files, outbox, preexisting, uuid.Nil(), false); err != nil {
		return View{}, err
	}
	locked = false
	_ = lock.Release()
	return finishMutation(preferencesDirectory)
}

func parseCollectionID(idText string) (uuid.UUID, error) {
	// Rust `parse_id`：`builtin` 与 `builtin:*` 是内建词库的保留 id，给的是 `builtin_locked`。
	if idText == "builtin" || strings.HasPrefix(idText, "builtin:") {
		return uuid.Nil(), ErrBuiltinLocked
	}
	if idText == "" || len(idText) > 36 {
		return uuid.Nil(), ErrInvalid
	}
	id, err := uuid.Parse(idText)
	if err != nil || id == uuid.Nil() {
		return uuid.Nil(), ErrInvalid
	}
	return id, nil
}

func openMutation(preferencesDirectory string) (*storage.Directory, *filelock.Scoped, bool, indexFile, map[uuid.UUID]collectionFile, *outboxFile, map[string]struct{}, error) {
	directory := filepath.Join(preferencesDirectory, DirectoryName)
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, nil, false, indexFile{}, nil, nil, nil, ErrStorage
	}
	lockFile, err := private.OpenLockFile("index.json.lock")
	if err != nil {
		private.Close()
		return nil, nil, false, indexFile{}, nil, nil, nil, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		private.Close()
		return nil, nil, false, indexFile{}, nil, nil, nil, ErrStorage
	}
	index, files, err := readFlushCollections(private)
	if err != nil {
		lock.Release()
		private.Close()
		return nil, nil, false, indexFile{}, nil, nil, nil, err
	}
	outbox, err := readOutboxFile(private)
	if err != nil {
		lock.Release()
		private.Close()
		return nil, nil, false, indexFile{}, nil, nil, nil, err
	}
	preexistingFileValue, err := readJSON[preexistingFile](private, "preexisting.json", maxOutboxBytes)
	if err != nil {
		lock.Release()
		private.Close()
		return nil, nil, false, indexFile{}, nil, nil, nil, err
	}
	preexisting := make(map[string]struct{})
	if preexistingFileValue != nil {
		for _, identity := range preexistingFileValue.Identities {
			if identity == "" {
				lock.Release()
				private.Close()
				return nil, nil, false, indexFile{}, nil, nil, nil, ErrCorrupt
			}
			preexisting[identity] = struct{}{}
		}
	}
	return private, lock, true, index, files, outbox, preexisting, nil
}

func releaseMutation(private *storage.Directory, lock *filelock.Scoped, locked *bool) {
	if *locked {
		_ = lock.Release()
	}
	_ = private.Close()
}

func collectionPosition(index indexFile, id uuid.UUID) int {
	for position, item := range index.Collections {
		if item.ID == id {
			return position
		}
	}
	return -1
}

func writeMutation(directory *storage.Directory, index indexFile, files map[uuid.UUID]collectionFile, outbox *outboxFile, preexisting map[string]struct{}, removed uuid.UUID, removeFile bool) error {
	pruned := prunePreexistingMap(index, files, preexisting)
	if removeFile {
		if err := directory.RemoveFile(removed.String() + ".json"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return ErrStorage
		}
	}
	for id, file := range files {
		data, err := sjson.Marshal(file)
		if err != nil || len(data) > maxCollectionBytes {
			return ErrStorage
		}
		if err := directory.WriteFile(id.String()+".json", data); err != nil {
			return ErrStorage
		}
	}
	indexData, err := sjson.Marshal(index)
	if err != nil || len(indexData) > maxIndexBytes {
		return ErrStorage
	}
	if err := directory.WriteFile("index.json", indexData); err != nil {
		return ErrStorage
	}
	// 与 Rust 的 `write_preexisting` 一样只在这次真的移掉了身份时才写：一份空表不该在文件树里留下 Rust 没有的文件。
	if pruned {
		if err := writePreexisting(directory, preexisting); err != nil {
			return err
		}
	}
	return writeOutbox(directory, outbox)
}

func prunePreexistingMap(index indexFile, files map[uuid.UUID]collectionFile, preexisting map[string]struct{}) bool {
	held := make(map[string]struct{})
	for _, item := range index.Collections {
		for _, entry := range files[item.ID].Entries {
			held[wordIdentity(entry)] = struct{}{}
		}
	}
	changed := false
	for identity := range preexisting {
		if _, ok := held[identity]; !ok {
			delete(preexisting, identity)
			changed = true
		}
	}
	return changed
}

func finishMutation(preferencesDirectory string) (View, error) {
	view, err := Flush(preferencesDirectory)
	if err != nil {
		if !errors.Is(err, ErrPersonalBusy) && !errors.Is(err, ErrPersonalFailed) {
			return View{}, err
		}
		view, err = Load(preferencesDirectory)
		if err != nil {
			return View{}, err
		}
	}
	view.Sent = nil
	return view, nil
}
