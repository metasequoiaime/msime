package collections

import (
	"path/filepath"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"uuid"
)

const maxQueuedWords = 20_000

var unownedWordsCollection = uuid.MustParse("6d73696d-652d-6261-636b-757000000001")

// QueueWords 把不属于集合的个人词条排进待发送队列。它只修改集合目录里的 outbox，不尝试访问 Engine。
func QueueWords(preferencesDirectory string, entries []Word) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) || len(entries) > maxQueuedWords {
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

	index, err := readJSON[indexFile](private, "index.json", maxIndexBytes)
	if err != nil {
		return View{}, err
	}
	if index == nil {
		index = &indexFile{Version: 1, Collections: []metadata{}}
	}
	if err := validateIndex(*index); err != nil {
		return View{}, err
	}
	for _, item := range index.Collections {
		collection, err := readJSON[collectionFile](private, item.ID.String()+".json", maxCollectionBytes)
		if err != nil || collection == nil || !validCollection(item, *collection) {
			return View{}, ErrCorrupt
		}
	}
	outbox, err := readOutboxFile(private)
	if err != nil {
		return View{}, err
	}
	queued := 0
	positions := make(map[string]int, len(outbox.Operations))
	for index, operation := range outbox.Operations {
		positions[wordIdentity(operation.Word)] = index
	}
	for _, entry := range entries {
		if !validNewWord(entry) {
			continue
		}
		identity := wordIdentity(entry)
		if position, ok := positions[identity]; ok {
			if outbox.Operations[position].Op == "add" {
				outbox.Operations[position] = outboxOperation{Op: "add", Collection: unownedWordsCollection, Word: entry}
			} else {
				outbox.Operations[position].Op = ""
				delete(positions, identity)
			}
			continue
		}
		outbox.Operations = append(outbox.Operations, outboxOperation{Op: "add", Collection: unownedWordsCollection, Word: entry})
		positions[identity] = len(outbox.Operations) - 1
		queued++
	}
	kept := outbox.Operations[:0]
	for _, operation := range outbox.Operations {
		if operation.Op != "" {
			kept = append(kept, operation)
		}
	}
	outbox.Operations = kept
	data, err := sjson.Marshal(*outbox)
	if err != nil || len(data) > maxOutboxBytes {
		return View{}, ErrStorage
	}
	if err := private.WriteFile("outbox.json", data); err != nil {
		return View{}, ErrStorage
	}
	indexData, err := sjson.Marshal(*index)
	if err != nil || len(indexData) > maxIndexBytes {
		return View{}, ErrStorage
	}
	if err := private.WriteFile("index.json", indexData); err != nil {
		return View{}, ErrStorage
	}
	locked = false
	_ = lock.Release()
	view, err := Load(preferencesDirectory)
	if err != nil {
		return View{}, err
	}
	view.Queued = &queued
	return view, nil
}

func validNewWord(item word) bool {
	if !validWord(item) {
		return false
	}
	switch item.Kind {
	case "pinyin":
		return codeBytesOnly(item.Key, true)
	case "cantonese":
		return cantoneseCode(item.Key)
	case "wubi", "wubi98", "wubixsj", "quickPhrase":
		return lowercaseASCII(item.Key)
	case "english":
		for _, char := range item.Key {
			if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && char != '-' && char != '\'' {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func codeBytesOnly(value string, allowSpace bool) bool {
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || char == '\'' || (allowSpace && char == ' ') {
			continue
		}
		return false
	}
	return true
}

func cantoneseCode(value string) bool {
	hasLetter := false
	for _, char := range value {
		if char >= 'a' && char <= 'z' {
			hasLetter = true
			continue
		}
		if (char >= '1' && char <= '6') || char == ' ' || char == '\'' {
			continue
		}
		return false
	}
	return hasLetter
}

func lowercaseASCII(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < 'a' || char > 'z' {
			return false
		}
	}
	return true
}
