package collections

import (
	"path/filepath"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	communityresource "msime/core/community/resource"
	"uuid"
)

// InstallCommunity 安装或更新一份社区词库。资源内容通过社区模型先做完整校验，
// 集合文件和待发送队列仍沿用普通集合变更的同一把锁与原子写入规则。
func InstallCommunity(preferencesDirectory string, item communityresource.Resource) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) || item.Kind != communityresource.KindDictionary || !item.Validate() {
		return View{}, ErrInvalid
	}
	resourceID, err := uuid.Parse(item.ID)
	if err != nil || resourceID == uuid.Nil() {
		return View{}, ErrInvalid
	}
	words, kind, err := communityWords(item.Content.Entries)
	if err != nil {
		return View{}, err
	}
	directory := filepath.Join(preferencesDirectory, DirectoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return View{}, ErrStorage
	}

	private, lock, locked, index, files, outbox, preexisting, err := openMutation(preferencesDirectory)
	if err != nil {
		return View{}, err
	}
	defer releaseMutation(private, lock, &locked)

	position := -1
	for i, metadata := range index.Collections {
		if metadata.Source.Type == "community" && metadata.Source.ResourceID == resourceID {
			position = i
			break
		}
	}
	if position < 0 {
		if len(index.Collections) >= maxCollections {
			return View{}, ErrLimit
		}
		id := uuid.New()
		metadata := metadata{ID: id, Name: item.Name, Kind: kind, Source: source{
			Type: "community", ResourceID: resourceID, Revision: item.Revision,
		}, Enabled: true, EntryCount: len(words)}
		index.Collections = append(index.Collections, metadata)
		files[id] = collectionFile{ID: id, Kind: kind, Entries: append([]word(nil), words...)}
		elsewhere := enabledIdentities(index, files, id)
		for _, word := range words {
			if _, held := elsewhere[wordIdentity(word)]; !held {
				queueOutboxOperation(outbox, outboxOperation{Op: "add", Collection: id, Word: word})
			}
		}
	} else {
		itemMetadata := index.Collections[position]
		if itemMetadata.Kind != kind {
			return View{}, ErrInvalid
		}
		id := itemMetadata.ID
		file := files[id]
		incoming := make(map[string]struct{}, len(words))
		for _, word := range words {
			incoming[wordIdentity(word)] = struct{}{}
		}
		stale := make(map[string]struct{})
		for _, word := range file.Entries {
			if _, ok := incoming[wordIdentity(word)]; !ok {
				stale[wordIdentity(word)] = struct{}{}
			}
		}
		if len(stale) > 0 {
			elsewhere := enabledIdentities(index, files, id)
			kept := file.Entries[:0]
			for _, word := range file.Entries {
				identity := wordIdentity(word)
				if _, remove := stale[identity]; !remove {
					kept = append(kept, word)
					continue
				}
				if !itemMetadata.Enabled {
					continue
				}
				if _, held := elsewhere[identity]; held {
					continue
				}
				if _, protected := preexisting[identity]; protected {
					outbox.Operations = removeIdentities(outbox.Operations, []string{identity})
				} else {
					queueOutboxOperation(outbox, outboxOperation{Op: "remove", Collection: id, Word: word})
				}
			}
			file.Entries = kept
		}
		seen := wordIdentities(file.Entries)
		elsewhere := enabledIdentities(index, files, id)
		for _, word := range words {
			identity := wordIdentity(word)
			if _, exists := seen[identity]; exists {
				continue
			}
			if len(file.Entries) >= maxCollectionEntries {
				return View{}, ErrLimit
			}
			if itemMetadata.Enabled {
				if _, held := elsewhere[identity]; !held {
					queueOutboxOperation(outbox, outboxOperation{Op: "add", Collection: id, Word: word})
				}
			}
			file.Entries = append(file.Entries, word)
			seen[identity] = struct{}{}
		}
		itemMetadata.Source = source{Type: "community", ResourceID: resourceID, Revision: item.Revision}
		itemMetadata.EntryCount = len(file.Entries)
		index.Collections[position] = itemMetadata
		files[id] = file
	}

	if err := writeMutation(private, index, files, outbox, preexisting, uuid.Nil(), false); err != nil {
		return View{}, err
	}
	locked = false
	_ = lock.Release()
	return finishMutation(preferencesDirectory)
}

func communityWords(entries []communityresource.SharedWord) ([]word, string, error) {
	words := make([]word, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	kind := ""
	for _, entry := range entries {
		entryKind, ok := communityWordKind(entry.Kind)
		if !ok || kind != "" && kind != entryKind {
			return nil, "", ErrInvalid
		}
		kind = entryKind
		item := word{Kind: entryKind, Key: asciiLower(entry.Code), Value: entry.Word, Weight: entry.Weight}
		if !validNewWord(item) {
			return nil, "", ErrInvalid
		}
		if _, exists := seen[wordIdentity(item)]; exists {
			continue
		}
		seen[wordIdentity(item)] = struct{}{}
		words = append(words, item)
	}
	if len(words) == 0 {
		return nil, "", ErrInvalid
	}
	return words, kind, nil
}

func communityWordKind(kind communityresource.DictionaryKind) (string, bool) {
	switch kind {
	case "pinyin":
		return "pinyin", true
	case "wubi":
		return "wubi", true
	case "wubi98":
		return "wubi98", true
	case "wubixsj":
		return "wubixsj", true
	case "quick":
		return "quickPhrase", true
	case "english":
		return "english", true
	default:
		return "", false
	}
}

func asciiLower(value string) string {
	return strings.Map(func(char rune) rune {
		if char >= 'A' && char <= 'Z' {
			return char + ('a' - 'A')
		}
		return char
	}, value)
}
