//go:build unix

package online

import (
	"errors"
	"net"
	"time"

	"msime/core/base/sjson"
	"msime/core/base/text"
)

const emojiQueryLimit = 16384

type emojiQuery struct {
	Search   string `json:"search"`
	Category string `json:"category"`
	Limit    uint8  `json:"limit"`
}

type EmojiPanelItem struct {
	Text       string `json:"text"`
	Annotation string `json:"annotation"`
}

func ValidateEmojiQuery(data []byte) string {
	if len(data) == 0 || len(data) > emojiQueryLimit {
		return "invalid emoji provider buffer"
	}
	if _, err := decodeEmojiQuery(data); err != nil {
		return "invalid emoji query document"
	}
	return ""
}

func decodeEmojiQuery(data []byte) (emojiQuery, error) {
	var members map[string]any
	if err := sjson.Unmarshal(data, &members); err != nil || members == nil {
		return emojiQuery{}, errors.New("invalid emoji query document")
	}
	var query emojiQuery
	if err := sjson.Unmarshal(data, &query); err != nil {
		return emojiQuery{}, err
	}
	if _, present := members["limit"]; !present {
		query.Limit = 48
	}
	if !text.IsBoundedText(query.Search, 256) || !text.IsBoundedText(query.Category, 128) || query.Limit < 1 || query.Limit > 96 {
		return emojiQuery{}, errors.New("invalid emoji query document")
	}
	return query, nil
}

func Emoji(queryBytes []byte, socketPath string) ([]EmojiPanelItem, bool) {
	query, err := decodeEmojiQuery(queryBytes)
	if err != nil || !validSocketPath(socketPath) || !safeSocket(socketPath) {
		return nil, false
	}
	request, err := sjson.Marshal(struct {
		Version int        `json:"version"`
		Kind    string     `json:"kind"`
		Query   emojiQuery `json:"query"`
	}{Version: 1, Kind: "emoji", Query: query})
	if err != nil || len(request) > emojiQueryLimit {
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
	response, err := readLineLimit(connection, 500*time.Millisecond, 262144, true)
	if err != nil {
		return nil, false
	}
	return parseEmojiResponse(response)
}

func parseEmojiResponse(data []byte) ([]EmojiPanelItem, bool) {
	var members map[string]any
	if sjson.Unmarshal(data, &members) != nil || members == nil {
		return nil, false
	}
	raw, ok := members["items"].([]any)
	if !ok || len(raw) > 96 {
		return nil, false
	}
	var reply struct {
		Items []EmojiPanelItem `json:"items"`
	}
	if err := sjson.Unmarshal(data, &reply); err != nil || len(reply.Items) != len(raw) {
		return nil, false
	}
	for index, rawItem := range raw {
		item, ok := rawItem.(map[string]any)
		if !ok {
			return nil, false
		}
		if _, ok := item["text"]; !ok {
			return nil, false
		}
		value := reply.Items[index]
		if value.Text == "" || !text.IsBoundedText(value.Text, 64) || !text.IsBoundedText(value.Annotation, 256) {
			return nil, false
		}
	}
	return reply.Items, true
}
