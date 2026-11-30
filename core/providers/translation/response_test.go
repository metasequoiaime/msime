package translation

import "testing"

func TestParseAIResponseReadsJSONAndFencedContent(t *testing.T) {
	for _, body := range []string{
		`{"translation":" synthetic gloss "}`,
		"```json\n{\"translation\":\"synthetic gloss\"}\n```",
	} {
		wrapped := `{"choices":[{"message":{"content":` + quoteJSON(body) + `}}]}`
		got, valid, err := ParseAIResponse([]byte(wrapped))
		if err != nil || !valid || got != "synthetic gloss" {
			t.Fatalf("%s: got %q/%v, err=%v", body, got, valid, err)
		}
	}
	for _, body := range []string{
		`{"error":{"message":"synthetic failure"}}`,
		`{"choices":[{"message":{"content":"{bad}"}}]}`,
		`{"choices":[{"message":{"content":"{\"translation\":\"\"}"}}]}`,
	} {
		got, valid, err := ParseAIResponse([]byte(body))
		if err != nil || !valid || got != "" {
			t.Fatalf("%s: got %q/%v, err=%v", body, got, valid, err)
		}
	}
}

func TestParseCustomResponseKeepsShapePriorityAndStatusRules(t *testing.T) {
	for _, tc := range []struct {
		body string
		want string
	}{
		{`{"data":"translated"}`, "translated"},
		{`{"data":{"text":"","translation":"synthetic"}}`, "synthetic"},
		{`{"code":200,"result":[{"text":"","data":" synthetic\ntranslation "}]}`, "synthetic translation"},
		{`{"translations":[{"text":"","translation":"synthetic translation"}]}`, "synthetic translation"},
	} {
		got, valid, err := ParseCustomResponse([]byte(tc.body))
		if err != nil || !valid || got != tc.want {
			t.Fatalf("%s: got %q/%v, err=%v", tc.body, got, valid, err)
		}
	}
	for _, body := range []string{
		`{"code":500,"data":"ignored"}`,
		`{"error":"rate limited","data":{"translation":"ignored"}}`,
		`{"data":"bad\u0000gloss"}`,
	} {
		got, valid, err := ParseCustomResponse([]byte(body))
		if err != nil || !valid || got != "" {
			t.Fatalf("%s: got %q/%v, err=%v", body, got, valid, err)
		}
	}
}

func TestParseNiuTransResponsePreservesEmptyAnswersAndErrors(t *testing.T) {
	for _, tc := range []struct {
		body string
		want string
	}{
		{`{"tgtText":""}`, ""},
		{`{"tgtText":" synthetic\ngloss "}`, "synthetic gloss"},
		{`{"errorCode":"13001","tgtText":"synthetic"}`, ""},
		{`{"tgtText":42}`, ""},
	} {
		got, valid, err := ParseNiuTransResponse([]byte(tc.body))
		if err != nil || !valid || got != tc.want {
			t.Fatalf("%s: got %q/%v, err=%v", tc.body, got, valid, err)
		}
	}
}

func quoteJSON(value string) string {
	const hex = "0123456789abcdef"
	out := make([]byte, 0, len(value)+2)
	out = append(out, '"')
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch c {
		case '"', '\\':
			out = append(out, '\\', c)
		case '\n':
			out = append(out, '\\', 'n')
		default:
			if c < 0x20 {
				out = append(out, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
			} else {
				out = append(out, c)
			}
		}
	}
	return string(append(out, '"'))
}
