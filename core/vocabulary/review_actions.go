package vocabulary

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

var (
	// ErrVocabularyUnknownWordbook 表示当前进度选择的词书不可用。
	ErrVocabularyUnknownWordbook = errors.New("vocabulary wordbook is not available")
	// ErrVocabularyUnknownWord 表示作答的词不属于请求指定的词书。
	ErrVocabularyUnknownWord     = errors.New("word is not in the wordbook")
	ErrVocabularyBuiltinWordbook = errors.New("a bundled vocabulary wordbook cannot be deleted")
	ErrVocabularyPackWordbook    = errors.New("a plugin vocabulary wordbook is removed on the plugins page")
)

// VocabularyReviewSetSettings 原子替换背单词会话设置，保留已有卡片和每日计数。
func VocabularyReviewSetSettings(directory, wordbook string, newPerDay, sessionLimit uint32) error {
	if !IDIsWellFormedOrEmpty(wordbook) || newPerDay > MaxEntries || sessionLimit < 1 || sessionLimit > MaxEntries {
		return ErrInvalidVocabularyReview
	}
	_, err := updateVocabularyProgress(directory, func(progress *vocabularyProgress) error {
		progress.Settings = vocabularySettings{Wordbook: wordbook, NewPerDay: newPerDay, SessionLimit: sessionLimit}
		return nil
	})
	return err
}

// VocabularyReviewImport parses and stores a user wordbook, then selects it.
func VocabularyReviewImport(directory, name, input string) error {
	report, err := ParseWordbookImport(input, MaxImportBytes)
	if err != nil {
		return err
	}
	id, err := NewImportedWordbookID()
	if err != nil {
		return err
	}
	if _, err := NewLibrary(directory).Import(name, report.Entries, id); err != nil {
		return err
	}
	_, err = updateVocabularyProgress(directory, func(progress *vocabularyProgress) error {
		progress.Settings.Wordbook = id
		return nil
	})
	return err
}

// VocabularyReviewRemove removes an imported wordbook and its unreachable progress.
func VocabularyReviewRemove(directory, wordbook string) error {
	if slices.Contains(vocabularyBuiltinIDs[:], wordbook) {
		return ErrVocabularyBuiltinWordbook
	}
	if strings.HasPrefix(wordbook, pluginWordbookPrefix) {
		return ErrVocabularyPackWordbook
	}
	if !IDIsWellFormed(wordbook) {
		return ErrInvalidVocabularyReview
	}
	if _, _, err := loadVocabularyProgress(directory); err != nil {
		return err
	}
	if err := NewLibrary(directory).Remove(wordbook); err != nil {
		return err
	}
	_, err := updateVocabularyProgress(directory, func(progress *vocabularyProgress) error {
		delete(progress.Cards, wordbook)
		if progress.Settings.Wordbook == wordbook {
			progress.Settings.Wordbook = ""
		}
		return nil
	})
	return err
}

// VocabularyReviewRemovePersonalWord removes one entry from the personal wordbook.
func VocabularyReviewRemovePersonalWord(directory, word string) error {
	_, err := NewLibrary(directory).RemovePersonalEntry(word)
	return err
}

// VocabularyReviewAnswer 记录一次认识或不认识，并在同一把进度锁内更新每日计数。
func VocabularyReviewAnswer(directory, resources, plugins, day, wordbook, word string, known bool) error {
	book, ok, err := loadVocabularySelectedBook(directory, resources, plugins, wordbook)
	if err != nil {
		return err
	}
	if !ok {
		return ErrVocabularyUnknownWordbook
	}
	if _, ok := book.Entry(word); !ok {
		return ErrVocabularyUnknownWord
	}
	_, err = updateVocabularyProgress(directory, func(progress *vocabularyProgress) error {
		if progress.Cards == nil {
			progress.Cards = make(map[string]map[string]vocabularyCardState)
		}
		if progress.Daily == nil {
			progress.Daily = make(map[string]vocabularyDailyCounts)
		}
		words := progress.Cards[book.ID]
		if words == nil {
			words = make(map[string]vocabularyCardState)
			progress.Cards[book.ID] = words
		}
		state, exists := words[word]
		if !exists {
			state = vocabularyCardState{EasePermille: 2500, Due: day}
		}
		if len(words) >= MaxEntries && !exists {
			return errors.New("vocabulary progress document is invalid")
		}
		firstAnswer := state.Reviews == 0 && state.Lapses == 0 && state.LastReviewed == ""
		next, err := scheduleVocabularyCard(state, known, day)
		if err != nil {
			return err
		}
		words[word] = next
		counts := progress.Daily[day]
		if counts.Answered == vocabularyMaxReviewsPerDay {
			return errors.New("vocabulary review count exhausted")
		}
		counts.Answered++
		if firstAnswer {
			counts.Introduced++
		}
		progress.Daily[day] = counts
		pruneVocabularyDaily(progress, day)
		return nil
	})
	return err
}

// VocabularyReviewReset 清空卡片和每日计数，保留最新的会话设置。
func VocabularyReviewReset(directory string) error {
	_, err := updateVocabularyProgress(directory, func(progress *vocabularyProgress) error {
		settings := progress.Settings
		*progress = vocabularyProgress{Settings: settings}
		return nil
	})
	return err
}

func IDIsWellFormedOrEmpty(id string) bool {
	return id == "" || IDIsWellFormed(id)
}

func updateVocabularyProgress(directory string, mutate func(*vocabularyProgress) error) (vocabularyProgress, error) {
	if !pathtrust.IsAbs(directory) {
		return vocabularyProgress{}, ErrInvalidVocabularyReview
	}
	if err := storage.RejectSymlink(filepath.Dir(directory)); err != nil {
		return vocabularyProgress{}, err
	}
	real, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !real {
		if err != nil {
			return vocabularyProgress{}, err
		}
		return vocabularyProgress{}, errors.New("vocabulary progress directory is invalid")
	}
	root, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return vocabularyProgress{}, err
	}
	defer root.Close()
	lockFile, err := root.OpenLockFile(vocabularyProgressLock)
	if err != nil {
		return vocabularyProgress{}, err
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return vocabularyProgress{}, err
	}
	defer lock.Release()
	progress, err := readVocabularyProgressLocked(root)
	if err != nil {
		return vocabularyProgress{}, err
	}
	if err := mutate(&progress); err != nil {
		return vocabularyProgress{}, err
	}
	if err := progress.validate(); err != nil {
		return vocabularyProgress{}, err
	}
	data, err := sjson.Marshal(progress)
	if err != nil || len(data) > vocabularyProgressMaxBytes {
		return vocabularyProgress{}, errors.New("vocabulary progress document is invalid")
	}
	if err := root.WriteFile(vocabularyProgressFile, data); err != nil {
		return vocabularyProgress{}, err
	}
	return progress, nil
}

func readVocabularyProgressLocked(root *storage.Directory) (vocabularyProgress, error) {
	file, err := root.OpenFile(vocabularyProgressFile)
	if errors.Is(err, fs.ErrNotExist) {
		return vocabularyProgress{Settings: vocabularySettings{NewPerDay: vocabularyDefaultNew, SessionLimit: vocabularyDefaultSession}}, nil
	}
	if err != nil {
		return vocabularyProgress{}, err
	}
	data, err := boundedio.ReadBoundedFile(file, vocabularyProgressMaxBytes, func() error { return errors.New("vocabulary progress document is invalid") })
	_ = file.Close()
	if err != nil {
		return vocabularyProgress{}, err
	}
	var document vocabularyProgressWire
	if err := sjson.Unmarshal(data, &document); err != nil {
		return vocabularyProgress{}, err
	}
	progress := vocabularyProgress{Cards: document.Cards, Daily: document.Daily, Settings: vocabularySettings{NewPerDay: vocabularyDefaultNew, SessionLimit: vocabularyDefaultSession}}
	if document.Settings != nil {
		progress.Settings.Wordbook = document.Settings.Wordbook
		if document.Settings.NewPerDay != nil {
			progress.Settings.NewPerDay = *document.Settings.NewPerDay
		}
		if document.Settings.SessionLimit != nil {
			progress.Settings.SessionLimit = *document.Settings.SessionLimit
		}
	}
	if err := progress.validate(); err != nil {
		return vocabularyProgress{}, err
	}
	return progress, nil
}

func pruneVocabularyDaily(progress *vocabularyProgress, today string) {
	boundary, ok := shiftVocabularyDay(today, -(vocabularyProgressMaxDays - 1))
	if ok {
		for day := range progress.Daily {
			if day < boundary {
				delete(progress.Daily, day)
			}
		}
	}
	if len(progress.Daily) <= vocabularyProgressMaxDays {
		return
	}
	days := make([]string, 0, len(progress.Daily))
	for day := range progress.Daily {
		if day != today {
			days = append(days, day)
		}
	}
	sort.Strings(days)
	for len(progress.Daily) > vocabularyProgressMaxDays && len(days) > 0 {
		delete(progress.Daily, days[0])
		days = days[1:]
	}
}
