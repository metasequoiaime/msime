package resource

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
	"uuid"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

type Kind string

const (
	KindDictionary Kind = "dictionary"
	KindReply      Kind = "reply"
	KindPhrase     Kind = "phrase"
)

func (Kind) SerdeVariants() []string { return []string{"dictionary", "reply", "phrase"} }

type DictionaryKind string

func (DictionaryKind) SerdeVariants() []string {
	return []string{"pinyin", "wubi", "quick", "english", "wubi98", "wubixsj"}
}

type SharedWord struct {
	_      sjson.DenyUnknownFields
	_      serde.Serde    `serde:"SharedWord,deny_unknown_fields"`
	Kind   DictionaryKind `serde:"kind" json:"kind"`
	Code   string         `serde:"code" json:"code"`
	Word   string         `serde:"word" json:"word"`
	Weight int64          `serde:"weight" json:"weight"`
}

type SharedPhrase struct {
	_     sjson.DenyUnknownFields
	_     serde.Serde `serde:"SharedPhrase,deny_unknown_fields"`
	Text  string      `serde:"text" json:"text"`
	Group string      `serde:"group,default" json:"group"`
}

type Content struct {
	_       sjson.DenyUnknownFields
	_       serde.Serde    `serde:"CommunityResourceContent,deny_unknown_fields"`
	Entries []SharedWord   `serde:"entries,default" json:"entries,omitempty"`
	Prompt  *string        `serde:"prompt" json:"prompt,omitzero"`
	Phrases []SharedPhrase `serde:"phrases,default" json:"phrases,omitempty"`
}

type Resource struct {
	_             sjson.DenyUnknownFields
	_             serde.Serde     `serde:"CommunityResource,deny_unknown_fields"`
	ID            string          `serde:"id" json:"id"`
	Kind          Kind            `serde:"kind" json:"kind"`
	Name          string          `serde:"name" json:"name"`
	Description   string          `serde:"description" json:"description"`
	Author        string          `serde:"author" json:"author"`
	Content       Content         `serde:"content" json:"content"`
	Revision      uint32          `serde:"revision" json:"revision"`
	Saves         uint64          `serde:"saves" json:"saves"`
	Saved         bool            `serde:"saved" json:"saved"`
	Owned         bool            `serde:"owned" json:"owned"`
	RatingCount   uint64          `serde:"rating_count" json:"rating_count"`
	RatingAverage float64         `serde:"rating_average" json:"rating_average"`
	MyRating      uint8           `serde:"my_rating" json:"my_rating"`
	Moderation    json.RawMessage `serde:"moderation,default" json:"moderation,omitzero"`
}

const maximumCommunityCount = 1<<53 - 1

func (item *Resource) validateStoredReply() bool {
	if item.Kind != KindReply {
		return false
	}
	// 旧 Go 收藏库把审核状态声明为 JSON 对象。已保存的对象保留为未知状态。
	storedModeration := strings.TrimSpace(string(item.Moderation))
	if strings.HasPrefix(storedModeration, "{") {
		item.Moderation = json.RawMessage(`"unknown"`)
	}
	return item.Validate()
}

// Validate 核对社区条目并规范化公开给宿主的编号和审核状态。
func (item *Resource) Validate() bool {
	id, err := uuid.Parse(item.ID)
	if err != nil || id == uuid.Nil() || item.Revision == 0 ||
		!validName(item.Name, 32) || !validText(item.Description, 0, 280) || !validName(item.Author, 128) ||
		item.Saves > maximumCommunityCount || item.RatingCount > maximumCommunityCount || item.MyRating > 5 ||
		!(item.RatingAverage >= 0 && item.RatingAverage <= 5) || item.RatingCount == 0 && item.RatingAverage != 0 ||
		!item.Content.validFor(item.Kind) {
		return false
	}
	item.ID = id.String()
	if len(item.Moderation) == 0 {
		return true
	}
	var moderation *string
	if serde.Parse(item.Moderation, &moderation) != nil {
		return false
	}
	if moderation == nil {
		item.Moderation = nil
	} else {
		switch *moderation {
		case "approved", "pending", "removed":
			item.Moderation, _ = sjson.Marshal(*moderation)
		default:
			item.Moderation = json.RawMessage(`"unknown"`)
		}
	}
	return true
}

// ValidPublication 保留三类资源互斥的内容约束与发布正文限制。
func ValidPublication(kind Kind, name, description string, content Content, revision uint32) bool {
	if revision > 50_000 || !validName(name, 32) || !validText(description, 0, 280) || !content.validFor(kind) {
		return false
	}
	data, err := sjson.Marshal(content)
	return err == nil && len(data) <= 350_000
}

func (content Content) validFor(kind Kind) bool {
	switch kind {
	case KindReply:
		return len(content.Entries) == 0 && len(content.Phrases) == 0 &&
			content.Prompt != nil && validText(*content.Prompt, 1, 2_000)
	case KindDictionary:
		return content.Prompt == nil && len(content.Phrases) == 0 && validWords(content.Entries)
	case KindPhrase:
		return content.Prompt == nil && len(content.Entries) == 0 && validPhrases(content.Phrases)
	default:
		return false
	}
}

func validWords(entries []SharedWord) bool {
	if len(entries) == 0 || len(entries) > 128 {
		return false
	}
	type identity struct {
		kind       DictionaryKind
		code, word string
	}
	seen := make(map[identity]struct{}, len(entries))
	for _, entry := range entries {
		switch entry.Kind {
		case "pinyin", "wubi", "quick", "english", "wubi98", "wubixsj":
		default:
			return false
		}
		key := identity{entry.Kind, entry.Code, entry.Word}
		if _, duplicate := seen[key]; duplicate || entry.Weight < 0 ||
			entry.Code == "" || !text.IsBoundedChars(entry.Code, 256) ||
			entry.Word == "" || !text.IsBoundedChars(entry.Word, 1024) {
			return false
		}
		seen[key] = struct{}{}
	}
	return true
}

func validPhrases(phrases []SharedPhrase) bool {
	if len(phrases) == 0 || len(phrases) > 200 {
		return false
	}
	for _, phrase := range phrases {
		if strings.TrimSpace(phrase.Text) == "" || !text.IsBoundedUTF16(phrase.Text, 2_000) ||
			text.HasDisallowedControlWithLineBreaks(phrase.Text) || !text.IsBoundedChars(phrase.Group, 32) ||
			strings.TrimSpace(phrase.Group) != phrase.Group {
			return false
		}
	}
	return true
}

func validName(value string, maximum int) bool {
	return value != "" && strings.TrimSpace(value) == value && text.IsBoundedChars(value, maximum)
}

func validText(value string, minimum, maximum int) bool {
	count := utf8.RuneCountInString(value)
	return count >= minimum && count <= maximum && !text.HasDisallowedControlWithAllowed(value, []rune{'\n', '\t'})
}
