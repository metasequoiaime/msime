package vocabulary

import (
	"sort"

	"msime/core/base/pathtrust"
)

// ReviewSettings 是背单词进度文档里供页面显示的设置。
type ReviewSettings struct {
	Wordbook     string `json:"wordbook"`
	NewPerDay    uint32 `json:"newPerDay"`
	SessionLimit uint32 `json:"sessionLimit"`
}

// ReviewStatus 是 vocabulary_review 的只读 load 应答。写入动作仍由 Rust 处理。
type ReviewStatus struct {
	Wordbooks     []Summary      `json:"wordbooks"`
	Settings      ReviewSettings `json:"settings"`
	Due           int            `json:"due"`
	AnsweredToday uint32         `json:"answeredToday"`
	Introducing   int            `json:"introducing"`
	Remaining     int            `json:"remaining"`
	Queue         []Entry        `json:"queue"`
}

// VocabularyReviewLoad 组装 vocabulary_review 的 load 状态，不修改任何文件内容。
func VocabularyReviewLoad(directory, resources, plugins, day string) (ReviewStatus, error) {
	if !pathtrust.IsAbs(directory) || !pathtrust.IsAbs(resources) || (plugins != "" && !pathtrust.IsAbs(plugins)) || !vocabularyValidDay(day) {
		return ReviewStatus{}, ErrInvalidVocabularyReview
	}
	builtins, err := loadVocabularyBuiltinBooks(resources)
	if err != nil {
		return ReviewStatus{}, err
	}
	wordbooks := make([]Summary, 0, len(builtins))
	for _, book := range builtins {
		wordbooks = append(wordbooks, Summary{ID: book.ID, Name: book.Name, Total: uint(len(book.Entries)), Builtin: true})
	}
	if plugins != "" {
		wordbooks = append(wordbooks, ListPluginWordbooks(plugins)...)
	}
	library := NewLibrary(directory)
	imported, err := library.List()
	if err != nil {
		return ReviewStatus{}, err
	}
	wordbooks = append(wordbooks, imported...)

	progress, exists, err := loadVocabularyProgress(directory)
	if err != nil {
		return ReviewStatus{}, err
	}
	if !exists {
		progress.Settings = vocabularySettings{NewPerDay: vocabularyDefaultNew, SessionLimit: vocabularyDefaultSession}
	}
	status := ReviewStatus{
		Wordbooks: wordbooks,
		Settings: ReviewSettings{
			Wordbook:     progress.Settings.Wordbook,
			NewPerDay:    progress.Settings.NewPerDay,
			SessionLimit: progress.Settings.SessionLimit,
		},
		AnsweredToday: progress.Daily[day].Answered,
	}
	selected, ok, err := loadVocabularySelectedBook(directory, resources, plugins, progress.Settings.Wordbook)
	if err != nil {
		return ReviewStatus{}, err
	}
	if !ok {
		return status, nil
	}
	words, due, introducing, remaining, ok := buildVocabularyQueue(&progress, &selected, day, int(progress.Settings.NewPerDay), int(progress.Settings.SessionLimit))
	if !ok {
		return ReviewStatus{}, ErrInvalidVocabularyReview
	}
	status.Due = due + introducing
	status.Introducing = introducing
	status.Remaining = remaining
	status.Queue = make([]Entry, 0, len(words))
	for _, word := range words {
		if entry, found := selected.Entry(word); found {
			status.Queue = append(status.Queue, entry)
		}
	}
	return status, nil
}

// ErrInvalidVocabularyReview 表示请求日期或路径不符合 vocabulary_review 契约。
var ErrInvalidVocabularyReview = &vocabularyReviewError{}

type vocabularyReviewError struct{}

func (*vocabularyReviewError) Error() string { return "invalid vocabulary review request" }

func loadVocabularyBuiltinBooks(resources string) ([]Wordbook, error) {
	books := make([]Wordbook, 0, len(vocabularyBuiltinIDs))
	for _, id := range vocabularyBuiltinIDs {
		book, ok, err := loadVocabularyBundledBook(resources, id)
		if err != nil {
			return nil, err
		}
		if ok {
			books = append(books, book)
		}
	}
	return books, nil
}

func buildVocabularyQueue(progress *vocabularyProgress, book *Wordbook, day string, newPerDay, sessionLimit int) ([]string, int, int, int, bool) {
	if !vocabularyValidDay(day) || !IDIsWellFormed(book.ID) || sessionLimit < 1 {
		return nil, 0, 0, 0, false
	}
	states := progress.Cards[book.ID]
	type dueWord struct {
		word string
		due  string
	}
	due := make([]dueWord, 0, len(book.Entries))
	fresh := make([]string, 0, len(book.Entries))
	for _, entry := range book.Entries {
		state, found := states[entry.Word]
		if !found {
			fresh = append(fresh, entry.Word)
		} else if state.Due <= day {
			due = append(due, dueWord{word: entry.Word, due: state.Due})
		}
	}
	sort.Slice(due, func(i, j int) bool {
		if due[i].due == due[j].due {
			return due[i].word < due[j].word
		}
		return due[i].due < due[j].due
	})
	introduced := 0
	if counts, ok := progress.Daily[day]; ok {
		introduced = int(counts.Introduced)
	}
	allowance := newPerDay - introduced
	if allowance < 0 {
		allowance = 0
	}
	dueTake := minInt(len(due), sessionLimit)
	room := sessionLimit - dueTake
	introducing := minInt(len(fresh), minInt(allowance, room))
	words := make([]string, 0, dueTake+introducing)
	for _, item := range due[:dueTake] {
		words = append(words, item.word)
	}
	words = append(words, fresh[:introducing]...)
	return words, len(due), introducing, len(fresh) - introducing, true
}
