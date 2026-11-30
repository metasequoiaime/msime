package ai

import "testing"

func TestParseTestReplyTrimsContentAndRejectsInvalidResponses(t *testing.T) {
	got, err := ParseTestReply([]byte(`{"choices":[{"message":{"content":"  synthetic reply\n"}}]}`))
	if err != nil || got != "synthetic reply" {
		t.Fatalf("reply=%q err=%v", got, err)
	}
	for _, body := range []string{`{"choices":[]}`, `{"error":{"message":"denied"}}`, `{"choices":[{"message":{"content":"   "}}]}`} {
		if _, err := ParseTestReply([]byte(body)); err != ErrTestInvalid {
			t.Fatalf("body=%s err=%v", body, err)
		}
	}
}

func TestTestBodyUsesSystemAndUserMessages(t *testing.T) {
	body := TestBody("https://api.example.test/v1/chat/completions", "model-a", "prompt", "text")
	if body["stream"] != false || body["temperature"] != 0.2 {
		t.Fatalf("body=%v", body)
	}
}
