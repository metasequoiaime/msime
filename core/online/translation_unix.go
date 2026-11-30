//go:build unix

package online

import (
	"errors"
	"net"
	"time"
	"unicode/utf8"

	"msime/core/base/sjson"
	"msime/core/base/text"
)

const (
	translationQueryLimit    = 16384
	translationResponseLimit = 131072
)

type translationProviderConfig struct {
	Enabled  bool   `json:"enabled"`
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"api_key"`
}

type niutransConfig struct {
	Enabled bool   `json:"enabled"`
	AppID   string `json:"app_id"`
	APIKey  string `json:"apikey"`
}

type translationQuery struct {
	Generation         uint64                     `json:"generation"`
	TargetLanguage     string                     `json:"target_language,omitempty"`
	Candidates         []string                   `json:"candidates"`
	Sentence           bool                       `json:"sentence,omitempty"`
	Provider           string                     `json:"provider"`
	TranslationAccount bool                       `json:"translation_account,omitempty"`
	CustomTranslation  *translationProviderConfig `json:"custom_translation,omitempty"`
	NiuTrans           *niutransConfig            `json:"niutrans,omitempty"`
	AIAssistant        any                        `json:"ai_assistant,omitempty"`
}

type TranslationResult struct {
	Text        string `json:"text"`
	Translation string `json:"translation"`
}

func ValidateTranslationQuery(data []byte) string {
	if len(data) == 0 || len(data) > translationQueryLimit {
		return "invalid translation provider buffer"
	}
	if _, err := decodeTranslationQuery(data); err != nil {
		return "invalid translation query document"
	}
	return ""
}

func decodeTranslationQuery(data []byte) (translationQuery, error) {
	var members map[string]any
	if err := sjson.Unmarshal(data, &members); err != nil || members == nil {
		return translationQuery{}, errors.New("invalid translation query document")
	}
	for _, name := range []string{"generation", "candidates", "provider"} {
		if _, ok := members[name]; !ok {
			return translationQuery{}, errors.New("invalid translation query document")
		}
	}
	var query translationQuery
	if err := sjson.Unmarshal(data, &query); err != nil {
		return translationQuery{}, err
	}
	if _, ok := members["target_language"]; !ok {
		query.TargetLanguage = "en"
	}
	if !validTranslationProvider(query.Provider) || query.Candidates == nil {
		return translationQuery{}, errors.New("invalid translation query document")
	}
	return query, nil
}

func validTranslationProvider(value string) bool {
	switch value {
	case "none", "account", "local", "tencent", "niutrans", "custom", "ai":
		return true
	default:
		return false
	}
}

func translationCandidatesValid(query translationQuery) bool {
	limit := 9
	if query.Sentence {
		limit = 1
	}
	if len(query.Candidates) == 0 || len(query.Candidates) > limit {
		return false
	}
	for _, candidate := range query.Candidates {
		if candidate == "" || !text.IsBoundedText(candidate, 4096) || query.Sentence && utf8.RuneCountInString(candidate) > 512 {
			return false
		}
	}
	return true
}

func Translate(queryBytes []byte, socketPath string) ([]TranslationResult, bool) {
	query, err := decodeTranslationQuery(queryBytes)
	if err != nil || !translationCandidatesValid(query) || !validSocketPath(socketPath) {
		return nil, false
	}
	if query.Provider == "none" || query.Provider == "local" {
		return []TranslationResult{}, true
	}
	request, err := sjson.Marshal(struct {
		Version int              `json:"version"`
		Kind    string           `json:"kind"`
		Query   translationQuery `json:"query"`
	}{Version: 1, Kind: "translation", Query: query})
	if err != nil || len(request) > translationQueryLimit || !safeSocket(socketPath) {
		return nil, false
	}
	connection, err := net.DialTimeout("unix", socketPath, 500*time.Millisecond)
	if err != nil {
		return nil, false
	}
	defer connection.Close()
	if err := writeRequest(connection, request); err != nil {
		return nil, false
	}
	response, err := readLineLimit(connection, 8*time.Second, translationResponseLimit, false)
	if err != nil {
		return nil, false
	}
	return parseTranslationResponse(response, query)
}

func parseTranslationResponse(data []byte, query translationQuery) ([]TranslationResult, bool) {
	var members map[string]any
	if sjson.Unmarshal(data, &members) != nil || members == nil {
		return nil, false
	}
	raw, ok := members["translations"]
	if !ok || raw == nil {
		return nil, false
	}
	var reply struct {
		Translations []TranslationResult `json:"translations"`
	}
	if err := sjson.Unmarshal(data, &reply); err != nil {
		return nil, false
	}
	limit := 9
	if query.Sentence {
		limit = 1
	}
	if len(reply.Translations) > limit {
		return nil, false
	}
	rows, ok := raw.([]any)
	if !ok || len(rows) != len(reply.Translations) {
		return nil, false
	}
	for index, row := range rows {
		members, ok := row.(map[string]any)
		if !ok {
			return nil, false
		}
		if _, ok := members["text"]; !ok {
			return nil, false
		}
		if _, ok := members["translation"]; !ok {
			return nil, false
		}
		item := reply.Translations[index]
		if !text.IsBoundedText(item.Text, 4096) || item.Translation == "" || !text.IsBoundedText(item.Translation, 4096) || !containsString(query.Candidates, item.Text) {
			return nil, false
		}
	}
	return reply.Translations, true
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
