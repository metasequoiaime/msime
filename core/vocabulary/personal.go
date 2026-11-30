package vocabulary

import (
	"strings"
	"unicode/utf8"
)

// PersonalAddOutcome 是加入生词本的结果。
type PersonalAddOutcome string

const (
	PersonalAdded          PersonalAddOutcome = "added"
	PersonalMerged         PersonalAddOutcome = "merged"
	PersonalAlreadyPresent PersonalAddOutcome = "already_present"
	PersonalFull           PersonalAddOutcome = "full"
	PersonalInvalid        PersonalAddOutcome = "invalid"
)

// PersonalGlossReply 是候选菜单要显示的结果和提示。
type PersonalGlossReply struct {
	Outcome PersonalAddOutcome `json:"outcome"`
	Notice  string             `json:"notice"`
}

// PersonalImportReport 是跨沙箱个人词书合并的统计结果。
type PersonalImportReport struct {
	Added         int             `json:"added"`
	Merged        int             `json:"merged"`
	Unchanged     int             `json:"unchanged"`
	OverLimit     int             `json:"overLimit"`
	Failed        int             `json:"failed"`
	FirstFailures []ImportFailure `json:"firstFailures"`
	Truncated     bool            `json:"truncated"`
}

// PersonalEntryFromGloss turns a candidate translation into one valid wordbook entry.
func PersonalEntryFromGloss(candidate, gloss, pronunciation string) (Entry, bool) {
	glossLines := strings.FieldsFunc(gloss, func(r rune) bool { return r == '\n' || r == '\r' || r == '\u2028' })
	word := ""
	for _, line := range glossLines {
		line = strings.TrimSpace(line)
		for _, sense := range strings.FieldsFunc(line, func(r rune) bool { return r == ';' || r == '；' }) {
			if strings.TrimSpace(sense) != "" {
				word = strings.TrimSpace(sense)
				break
			}
		}
		if word != "" {
			break
		}
	}
	readingText := strings.FieldsFunc(pronunciation, func(r rune) bool { return r == '\n' || r == '\u2028' })
	reading := ""
	if len(readingText) > 0 {
		reading = strings.TrimSpace(readingText[0])
	}
	entry := Entry{Word: word, Phonetic: reading, Meaning: strings.TrimSpace(candidate)}
	if entry.IsValid() {
		return entry, true
	}
	entry.Phonetic = ""
	return entry, entry.IsValid()
}

// AddPersonal adds or merges one entry in the personal wordbook.
func (l *Library) AddPersonal(entry Entry) (PersonalAddOutcome, error) {
	if !entry.IsValid() {
		return PersonalInvalid, &LibraryError{Kind: ErrorInvalidEntry}
	}
	lock, err := l.lock()
	if err != nil {
		return PersonalInvalid, err
	}
	defer lock.release()
	book, ok, err := l.loadLocked(lock, PersonalID)
	if err != nil {
		return PersonalInvalid, err
	}
	entries := []Entry{}
	if ok {
		entries = append(entries, book.Entries...)
	}
	for index := range entries {
		if entries[index].Word != entry.Word {
			continue
		}
		changed := false
		if entries[index].Phonetic == "" && entry.Phonetic != "" {
			entries[index].Phonetic = entry.Phonetic
			changed = true
		}
		known := map[string]bool{}
		for _, part := range strings.FieldsFunc(entries[index].Meaning, func(r rune) bool { return r == '；' || r == ';' }) {
			known[strings.TrimSpace(part)] = true
		}
		meaning := entries[index].Meaning
		for _, part := range strings.FieldsFunc(entry.Meaning, func(r rune) bool { return r == '；' || r == ';' }) {
			part = strings.TrimSpace(part)
			if part == "" || known[part] {
				continue
			}
			candidate := meaning + "；" + part
			if utf8.RuneCountInString(candidate) <= MaxMeaningChars {
				meaning = candidate
				known[part] = true
				changed = true
			}
		}
		if !changed {
			return PersonalAlreadyPresent, nil
		}
		entries[index].Meaning = meaning
		return PersonalMerged, l.writePersonalLocked(lock, entries)
	}
	if len(entries) >= MaxPersonalEntries {
		return PersonalFull, nil
	}
	entries = append(entries, entry)
	return PersonalAdded, l.writePersonalLocked(lock, entries)
}

func personalReply(outcome PersonalAddOutcome) PersonalGlossReply {
	notice := map[PersonalAddOutcome]string{
		PersonalAdded: "已加入生词本", PersonalMerged: "已加入生词本", PersonalAlreadyPresent: "已在生词本里",
		PersonalFull: "生词本已满", PersonalInvalid: "这条释义不能加入生词本",
	}[outcome]
	return PersonalGlossReply{Outcome: outcome, Notice: notice}
}

// PersonalReplyForOutcome formats the stable notice returned to hosts.
func PersonalReplyForOutcome(outcome PersonalAddOutcome) PersonalGlossReply {
	return personalReply(outcome)
}
