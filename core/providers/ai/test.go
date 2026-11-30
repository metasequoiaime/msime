package ai

import (
	"errors"
	"strings"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/providers/credentials"
)

const TestTextLimit = 16 * 1024

var ErrTestInvalid = errors.New("ai_test_invalid")
var ErrTestUnavailable = errors.New("ai_test_unavailable")

// ValidateTestRequest checks the fields accepted by the AI settings test.
func ValidateTestRequest(endpoint, model, prompt, token, input string) error {
	if problem, _ := credentials.AIEndpointCheck(endpoint); problem.Problem != nil {
		return ErrModelsInvalidInput
	}
	if err := ValidateModelsToken(token); err != nil || model == "" || !text.IsBoundedText(model, ModelsIDLimit) || !text.IsBoundedTextWithOptions(prompt, TestTextLimit, true) || !text.IsBoundedTextWithOptions(input, TestTextLimit, true) || input == "" {
		return ErrModelsInvalidInput
	}
	return nil
}

// TestBody constructs the non-streaming chat request used by the AI settings test.
func TestBody(endpoint, model, prompt, input string) map[string]any {
	body := map[string]any{
		"model":       model,
		"stream":      false,
		"temperature": 0.2,
		"messages": []any{
			map[string]any{"role": "system", "content": prompt},
			map[string]any{"role": "user", "content": input},
		},
	}
	if testDisablesArkSeedThinking(endpoint, model) {
		body["thinking"] = map[string]any{"type": "disabled"}
	}
	return body
}

func testDisablesArkSeedThinking(endpoint, model string) bool {
	return strings.Contains(strings.ToLower(endpoint), ".volces.com/") && strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "doubao-seed-")
}

// ParseTestReply extracts and trims choices[0].message.content from an OpenAI-compatible response.
func ParseTestReply(body []byte) (string, error) {
	var document struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if len(body) > ModelsResponseLimit || sjson.Unmarshal(body, &document) != nil || len(document.Choices) == 0 {
		return "", ErrTestInvalid
	}
	value := strings.TrimSpace(document.Choices[0].Message.Content)
	if value == "" || !text.IsBoundedTextWithOptions(value, TestTextLimit, true) {
		return "", ErrTestInvalid
	}
	return value, nil
}
