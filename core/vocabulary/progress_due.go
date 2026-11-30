package vocabulary

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const (
	vocabularyProgressFile     = "vocabulary-progress.json"
	vocabularyProgressLock     = "vocabulary-progress.lock"
	vocabularyProgressMaxBytes = 4 * 1024 * 1024
	vocabularyProgressMaxBooks = 32
	vocabularyProgressMaxDays  = 366
	vocabularyMaxReviewsPerDay = 86_400
	vocabularyMaxIntervalDays  = 3_650
	vocabularyMinEasePermille  = 1_300
	vocabularyMaxEasePermille  = 2_500
	vocabularyDefaultNew       = 20
	vocabularyDefaultSession   = 200
)

type vocabularyCardState struct {
	IntervalDays uint32 `json:"intervalDays"`
	EasePermille uint16 `json:"easePermille"`
	Due          string `json:"due"`
	Reviews      uint32 `json:"reviews"`
	Lapses       uint32 `json:"lapses"`
	LastReviewed string `json:"lastReviewed,omitzero"`
}

type vocabularyDailyCounts struct {
	Answered   uint32 `json:"answered"`
	Introduced uint32 `json:"introduced"`
}

type vocabularySettings struct {
	Wordbook     string `json:"wordbook,omitzero"`
	NewPerDay    uint32 `json:"newPerDay"`
	SessionLimit uint32 `json:"sessionLimit"`
}

type vocabularySettingsWire struct {
	Wordbook     string  `json:"wordbook"`
	NewPerDay    *uint32 `json:"newPerDay"`
	SessionLimit *uint32 `json:"sessionLimit"`
}

type vocabularyProgressWire struct {
	Cards    map[string]map[string]vocabularyCardState `json:"cards"`
	Daily    map[string]vocabularyDailyCounts          `json:"daily"`
	Settings *vocabularySettingsWire                   `json:"settings"`
}

type vocabularyProgress struct {
	Cards    map[string]map[string]vocabularyCardState `json:"cards,omitzero"`
	Daily    map[string]vocabularyDailyCounts          `json:"daily,omitzero"`
	Settings vocabularySettings                        `json:"settings"`
}

// VocabularyDueCount 读取复习进度，返回今天的到期卡片数和允许加入的新卡片数。
// plugins 是插件目录，插件词书按与 Rust 相同的包契约读取。
func VocabularyDueCount(directory, resources, plugins, day string) (int, error) {
	if !vocabularyValidDay(day) || !pathtrust.IsAbs(directory) || !pathtrust.IsAbs(resources) || (plugins != "" && !pathtrust.IsAbs(plugins)) {
		return -1, errors.New("invalid vocabulary review request")
	}
	progress, exists, err := loadVocabularyProgress(directory)
	if err != nil {
		return -1, err
	}
	if !exists || progress.Settings.Wordbook == "" {
		return 0, nil
	}
	book, ok, err := loadVocabularySelectedBook(directory, resources, plugins, progress.Settings.Wordbook)
	if err != nil {
		return -1, err
	}
	if !ok {
		return 0, nil
	}

	states := progress.Cards[book.ID]
	due := 0
	fresh := 0
	for _, entry := range book.Entries {
		state, found := states[entry.Word]
		if !found {
			fresh++
			continue
		}
		if state.Due <= day {
			due++
		}
	}
	introduced := 0
	if counts, ok := progress.Daily[day]; ok {
		introduced = int(counts.Introduced)
	}
	newAllowance := int(progress.Settings.NewPerDay) - introduced
	if newAllowance < 0 {
		newAllowance = 0
	}
	sessionLimit := int(progress.Settings.SessionLimit)
	dueTake := minInt(due, sessionLimit)
	room := sessionLimit - dueTake
	introducing := minInt(fresh, minInt(newAllowance, room))
	return due + introducing, nil
}

func loadVocabularyProgress(directory string) (vocabularyProgress, bool, error) {
	path := filepath.Join(directory, vocabularyProgressFile)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return vocabularyProgress{}, false, nil
	} else if err != nil {
		return vocabularyProgress{}, false, err
	}
	if err := storage.RejectSymlink(filepath.Dir(directory)); err != nil {
		return vocabularyProgress{}, false, err
	}
	real, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !real {
		return vocabularyProgress{}, false, errors.New("vocabulary progress directory is invalid")
	}
	root, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return vocabularyProgress{}, false, err
	}
	defer root.Close()
	lockFile, err := root.OpenLockFile(vocabularyProgressLock)
	if err != nil {
		return vocabularyProgress{}, false, err
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return vocabularyProgress{}, false, err
	}
	defer lock.Release()
	file, err := root.OpenFile(vocabularyProgressFile)
	if errors.Is(err, fs.ErrNotExist) {
		return vocabularyProgress{}, false, nil
	}
	if err != nil {
		return vocabularyProgress{}, false, err
	}
	data, err := boundedio.ReadBoundedFile(file, vocabularyProgressMaxBytes, func() error { return errors.New("vocabulary progress document is too large") })
	_ = file.Close()
	if err != nil {
		return vocabularyProgress{}, false, err
	}
	var document vocabularyProgressWire
	if err := sjson.Unmarshal(data, &document); err != nil {
		return vocabularyProgress{}, false, err
	}
	progress := vocabularyProgress{
		Cards: document.Cards,
		Daily: document.Daily,
		Settings: vocabularySettings{
			NewPerDay:    vocabularyDefaultNew,
			SessionLimit: vocabularyDefaultSession,
		},
	}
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
		return vocabularyProgress{}, false, err
	}
	return progress, true, nil
}

func (p *vocabularyProgress) validate() error {
	if len(p.Cards) > vocabularyProgressMaxBooks || len(p.Daily) > vocabularyProgressMaxDays {
		return errors.New("invalid vocabulary progress document")
	}
	if !((p.Settings.Wordbook == "") || IDIsWellFormed(p.Settings.Wordbook)) || p.Settings.NewPerDay > MaxEntries || p.Settings.SessionLimit < 1 || p.Settings.SessionLimit > MaxEntries {
		return errors.New("invalid vocabulary progress document")
	}
	for id, words := range p.Cards {
		if !IDIsWellFormed(id) || len(words) > MaxEntries {
			return errors.New("invalid vocabulary progress document")
		}
		for word, state := range words {
			if !wordIsValid(word) || !vocabularyValidCard(state) {
				return errors.New("invalid vocabulary progress document")
			}
		}
	}
	for day, counts := range p.Daily {
		if !vocabularyValidDay(day) || counts.Answered > vocabularyMaxReviewsPerDay || counts.Introduced > counts.Answered {
			return errors.New("invalid vocabulary progress document")
		}
	}
	return nil
}

func vocabularyValidCard(state vocabularyCardState) bool {
	return vocabularyValidDay(state.Due) && (state.LastReviewed == "" || vocabularyValidDay(state.LastReviewed)) && state.IntervalDays <= vocabularyMaxIntervalDays && state.EasePermille >= vocabularyMinEasePermille && state.EasePermille <= vocabularyMaxEasePermille
}

func loadVocabularySelectedBook(directory, resources, plugins, id string) (Wordbook, bool, error) {
	if id == "" {
		return Wordbook{}, false, nil
	}
	if slices.Contains(vocabularyBuiltinIDs[:], id) {
		return loadVocabularyBundledBook(resources, id)
	}
	if strings.HasPrefix(id, pluginWordbookPrefix) {
		if plugins == "" {
			return Wordbook{}, false, nil
		}
		book, ok := LoadPluginWordbook(plugins, id)
		return book, ok, nil
	}
	return NewLibrary(directory).Load(id)
}

var vocabularyBuiltinIDs = [...]string{"zk", "gk", "cet4", "cet6", "ky", "ielts", "toefl", "gre"}

func loadVocabularyBundledBook(resources, id string) (Wordbook, bool, error) {
	root := filepath.Join(resources, "wordbooks")
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return Wordbook{}, false, nil
	}
	path := filepath.Join(root, id+".json")
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Wordbook{}, false, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxBookBytes {
		return Wordbook{}, false, errors.New("invalid bundled vocabulary wordbook")
	}
	file, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		return Wordbook{}, false, err
	}
	data, err := boundedio.ReadBoundedFile(file, MaxBookBytes, func() error { return errors.New("invalid bundled vocabulary wordbook") })
	_ = file.Close()
	if err != nil {
		return Wordbook{}, false, err
	}
	var book Wordbook
	if err := sjson.Unmarshal(data, &book); err != nil || book.ID != id || !book.IsValid() {
		return Wordbook{}, false, errors.New("invalid bundled vocabulary wordbook")
	}
	return book, true, nil
}

func vocabularyValidDay(day string) bool {
	if len(day) != 10 || day[4] != '-' || day[7] != '-' {
		return false
	}
	for index, value := range []byte(day) {
		if index != 4 && index != 7 && (value < '0' || value > '9') {
			return false
		}
	}
	var year, month, date int
	if _, err := fmt.Sscanf(day, "%04d-%02d-%02d", &year, &month, &date); err != nil {
		return false
	}
	if month < 1 || month > 12 || date < 1 {
		return false
	}
	days := [...]int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	max := days[month]
	if month == 2 && (year%4 == 0 && (year%100 != 0 || year%400 == 0)) {
		max = 29
	}
	return date <= max
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}
