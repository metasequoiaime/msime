package account

import (
	"context"
	"net/http"
	"strings"
	"unicode"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

const maxPhrasesBytes = 256 * 1024

type Phrase struct {
	_        serde.Serde `serde:"AccountPhrase"`
	ID       string      `json:"id" serde:"id"`
	Text     string      `json:"text" serde:"text"`
	Group    string      `json:"group" serde:"group"`
	Position int64       `json:"position" serde:"position"`
}

type Phrases struct {
	_        serde.Serde `serde:"AccountPhrases"`
	Revision int64       `json:"revision" serde:"revision"`
	Phrases  []Phrase    `json:"phrases" serde:"phrases"`
}

func ValidPhraseID(id string) bool { return text.IsBoundedASCIIIdentifier(id, 64) }

func ValidPhrases(phrases []Phrase) bool {
	if len(phrases) > 500 {
		return false
	}
	seen := make(map[string]struct{}, len(phrases))
	for _, phrase := range phrases {
		if !ValidPhraseID(phrase.ID) || phrase.Text == "" || strings.ContainsRune(phrase.Text, 0) || !text.IsBoundedUTF16(phrase.Text, 2000) || strings.ContainsFunc(phrase.Group, unicode.IsControl) || !text.IsBoundedUTF16(phrase.Group, 32) || phrase.Position < 0 || phrase.Position > 1_000_000 {
			return false
		}
		if _, exists := seen[phrase.ID]; exists {
			return false
		}
		seen[phrase.ID] = struct{}{}
	}
	return true
}

func PhrasesRequestBody(value Phrases) ([]byte, error) {
	if value.Revision < 0 || !ValidPhrases(value.Phrases) {
		return nil, Failure{Err: Invalid}
	}
	body, err := sjson.Marshal(value)
	if err != nil {
		return nil, Failure{Err: Invalid}
	}
	if len(body) > maxPhrasesBytes {
		return nil, TooLarge()
	}
	return body, nil
}

func (c *BackendClient) Phrases(ctx context.Context, token string) (Phrases, error) {
	return c.phrases(ctx, nil, token)
}

func (c *BackendClient) PutPhrases(ctx context.Context, value Phrases, token string) (Phrases, error) {
	return c.phrases(ctx, &value, token)
}

func (c *BackendClient) phrases(ctx context.Context, replacement *Phrases, token string) (Phrases, error) {
	if !text.IsLowerHex(token, 64) {
		return Phrases{}, Failure{Err: Invalid}
	}
	var body []byte
	method, policy := http.MethodGet, jsonPolicy()
	if replacement != nil {
		var err error
		body, err = PhrasesRequestBody(*replacement)
		if err != nil {
			return Phrases{}, err
		}
		method, policy.requestLimit = http.MethodPut, maxPhrasesBytes
	}
	data, err := c.requestDetailed(ctx, method, "/v1/users/me/phrases", &token, body, policy)
	if err != nil {
		return Phrases{}, err
	}
	var value Phrases
	if serde.Parse(data, &value) != nil || value.Revision < 0 || !ValidPhrases(value.Phrases) {
		return Phrases{}, Failure{Err: Unavailable}
	}
	return value, nil
}

func (s *Session) Phrases(ctx context.Context) (Phrases, error) {
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (Phrases, error) { return api.Phrases(ctx, token) })
	return value, err
}

func (s *Session) PutPhrases(ctx context.Context, value Phrases) (Phrases, error) {
	if _, err := PhrasesRequestBody(value); err != nil {
		return Phrases{}, err
	}
	_, saved, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (Phrases, error) { return api.PutPhrases(ctx, value, token) })
	return saved, err
}
