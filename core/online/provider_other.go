//go:build !unix

package online

type Candidate struct {
	Text   string `json:"text"`
	Source uint8  `json:"source"`
}

type TranslationResult struct {
	Text        string `json:"text"`
	Translation string `json:"translation"`
}

type EmojiPanelItem struct {
	Text       string `json:"text"`
	Annotation string `json:"annotation"`
}

type HandwritingPoint struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

func Query([]byte, string) ([]Candidate, bool) { return nil, false }

func ValidateQuery(query []byte) string {
	if len(query) == 0 || len(query) > 131072 {
		return "invalid online provider buffer"
	}
	return "invalid online query document"
}

func ValidateSocketPath(path string) string {
	if len(path) > 4096 {
		return "invalid online provider buffer"
	}
	return "socket path must be absolute"
}

func ValidateTranslationQuery(query []byte) string {
	if len(query) == 0 || len(query) > 16384 {
		return "invalid translation provider buffer"
	}
	return "invalid translation query document"
}

func Translate([]byte, string) ([]TranslationResult, bool) { return nil, false }

func ValidateEmojiQuery(query []byte) string {
	if len(query) == 0 || len(query) > 16384 {
		return "invalid emoji provider buffer"
	}
	return "invalid emoji query document"
}

func Emoji([]byte, string) ([]EmojiPanelItem, bool) { return nil, false }

func ValidateHandwritingQuery(query []byte) string {
	if len(query) == 0 || len(query) > 262144 {
		return "invalid handwriting provider buffer"
	}
	return "invalid handwriting query document"
}

func Handwriting([]byte, string) ([]string, bool) { return nil, false }

func ValidateCloudClipboardRequest(query []byte) string {
	if len(query) == 0 || len(query) > 65536 {
		return "invalid cloud clipboard request"
	}
	return "invalid cloud clipboard request"
}

func CloudClipboard([]byte, string) (map[string]any, bool) { return nil, false }

func ValidateCloudDictionaryRequest(query []byte) string {
	if len(query) == 0 || len(query) > 65536 {
		return "invalid cloud dictionary request"
	}
	return "invalid cloud dictionary request"
}

func CloudDictionary([]byte, string) (map[string]any, bool) { return nil, false }

func ValidateVoiceQuery(query []byte) string {
	if len(query) == 0 || len(query) > 16384 {
		return "invalid voice provider buffer"
	}
	return "invalid voice query document"
}

func Voice([]byte, string) (string, bool) { return "", false }

func VoiceControl(string, uint64, string) bool { return false }
