package chat_test

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/pages/ai/aitest"
	"msime/settings-nsgo/internal/pages/chat"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestHistoryKeepsTheLatestWithinItsBounds(t *testing.T) {
	var history []chat.Message
	for i := 0; i < 20; i++ {
		history = append(history, chat.Message{Role: chat.RoleUser, Content: strings.Repeat("字", i+1)})
	}
	bounded := chat.BoundedHistory(history)
	if len(bounded) != 14 || bounded[13].Content != history[19].Content {
		t.Fatalf("kept %d, last %q", len(bounded), bounded[len(bounded)-1].Content)
	}
	request := chat.Request(history)
	if len(request) != 14 || request[0].Role != chat.RoleSystem || request[0].Content != chat.SystemPrompt || request[13].Content != history[19].Content {
		t.Fatalf("request has %d messages starting %q", len(request), request[0].Role)
	}
	big := []chat.Message{{Role: chat.RoleUser, Content: strings.Repeat("a", 30_000)}, {Role: chat.RoleUser, Content: strings.Repeat("b", 30_000)}}
	if got := chat.BoundedHistory(big); len(got) != 1 || got[0].Content[0] != 'b' {
		t.Fatalf("bytes bound kept %d", len(got))
	}
}

// service is the account's chat: its models, and a stream that sends what it is told to and ends when released or cancelled.
type service struct {
	mu       sync.Mutex
	streams  []map[string]any
	models   []map[string]any
	deltas   []string
	release  chan struct{}
	signedIn bool
}

func (s *service) serve(c *rusttest.Core) {
	c.Handle(rust.Method{Name: chat.MethodAccount, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobAllowed, Store: true},
		func(raw json.RawMessage) (any, error) {
			var p map[string]any
			_ = json.Unmarshal(raw, &p)
			s.mu.Lock()
			s.models = append(s.models, p)
			signedIn := s.signedIn
			s.mu.Unlock()
			if !signedIn {
				return nil, rusttest.Failf("account_unauthorized", nil)
			}
			return map[string]any{"data": []any{map[string]any{"id": "m1"}}, "defaultModel": "m1"}, nil
		})
	c.HandleJob(aitest.JSONMethod(chat.MethodStream, rust.JobRequired), func(job *rusttest.Job, raw json.RawMessage) (any, error) {
		var p map[string]any
		_ = json.Unmarshal(raw, &p)
		s.mu.Lock()
		s.streams = append(s.streams, p)
		deltas, release := s.deltas, s.release
		s.mu.Unlock()
		for _, d := range deltas {
			job.Delta(d)
		}
		select {
		case <-job.Cancelled():
			return nil, rusttest.Failf("account_cancelled", nil)
		case <-release:
			return map[string]any{"content": strings.Join(deltas, "")}, nil
		}
	})
}

func (s *service) stream(i int) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i >= len(s.streams) {
		return nil
	}
	return s.streams[i]
}

func (s *service) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.streams)
}

// shown waits until some text on the page contains want.
func shown(f *aitest.Fixture, want string) {
	f.T.Helper()
	f.App.WaitUntil(5*time.Second, func() bool {
		for _, text := range f.App.Texts() {
			if strings.Contains(text, want) {
				return true
			}
		}
		return false
	})
}

func send(f *aitest.Fixture, text string) {
	f.App.Type("composer", text)
	// 发送 waits for the account or a model; the account is read on a goroutine after the page opens.
	f.App.WaitUntil(5*time.Second, func() bool { return f.App.Enabled("label:发送") })
	f.App.Press("label:发送")
}

func TestARepliesStreamsInAndEndsInTheConversation(t *testing.T) {
	s := &service{signedIn: true, deltas: []string{"你好", "，我是水杉"}, release: make(chan struct{})}
	f := aitest.Start(t, aitest.Setup{AccountDirectory: "/account", Core: s.serve}, chat.New)
	f.WaitCall(chat.MethodAccount, 1)
	f.App.Advance(100 * time.Millisecond)
	send(f, "shuishan")
	shown(f, "你好，我是水杉")
	f.App.WaitFor("label:停止", 5*time.Second)
	close(s.release)
	f.App.WaitFor("chat-reply", 5*time.Second)
	f.App.WaitForGone("label:停止", 5*time.Second)
	p := s.stream(0)
	messages, _ := p["messages"].([]any)
	if p["directory"] != "/account" || p["model"] != "m1" || len(messages) != 2 {
		t.Fatalf("stream request %v", p)
	}
	first, _ := messages[0].(map[string]any)
	last, _ := messages[1].(map[string]any)
	if first["role"] != chat.RoleSystem || first["content"] != chat.SystemPrompt || last["content"] != "shuishan" {
		t.Fatalf("messages %v", messages)
	}
	// The next request carries the reply.
	s.mu.Lock()
	s.deltas, s.release = []string{"好的"}, make(chan struct{})
	close(s.release)
	s.mu.Unlock()
	send(f, "再说一句")
	f.App.WaitUntil(5*time.Second, func() bool { return s.count() == 2 })
	if got, _ := s.stream(1)["messages"].([]any); len(got) != 4 {
		t.Fatalf("second request carries %d messages", len(got))
	}
}

func TestStoppingKeepsWhatAlreadyCame(t *testing.T) {
	s := &service{signedIn: true, deltas: []string{"一半的回答"}, release: make(chan struct{})}
	f := aitest.Start(t, aitest.Setup{AccountDirectory: "/account", Core: s.serve}, chat.New)
	f.WaitCall(chat.MethodAccount, 1)
	f.App.Advance(100 * time.Millisecond)
	send(f, "写一首诗")
	shown(f, "一半的回答")
	f.App.Press("label:停止")
	shown(f, "一半的回答")
	f.App.WaitForGone("chat-streaming", 5*time.Second)
	f.App.WaitFor("chat-reply", 5*time.Second)
	if f.App.Exists("chat-problem") {
		t.Fatal("a stop shows as a failure")
	}
	if !f.App.Exists("label:发送") {
		t.Fatal("the composer still runs")
	}
}

func TestSignedOutAsksToSignIn(t *testing.T) {
	s := &service{release: make(chan struct{})}
	f := aitest.Start(t, aitest.Setup{AccountDirectory: "/account", Core: s.serve}, chat.New)
	shown(f, "登录后即可与 AI 对话。")
	if s.count() != 0 {
		t.Fatal("a stream started without a model")
	}
}

func TestANewConversationAsksFirst(t *testing.T) {
	s := &service{signedIn: true, deltas: []string{"回答"}, release: make(chan struct{})}
	close(s.release)
	f := aitest.Start(t, aitest.Setup{AccountDirectory: "/account", Core: s.serve}, chat.New)
	f.WaitCall(chat.MethodAccount, 1)
	f.App.Advance(100 * time.Millisecond)
	send(f, "你好")
	shown(f, "回答")
	f.App.Press("chat-new")
	f.App.Press("chat-new-yes")
	f.App.WaitForGone("chat-reply", 5*time.Second)
	f.App.WaitFor("chat-empty", 5*time.Second)
}

func TestPhonesUseTheSessionStore(t *testing.T) {
	s := &service{signedIn: true, deltas: []string{"嗯"}, release: make(chan struct{})}
	close(s.release)
	f := aitest.Start(t, aitest.Setup{Platform: "android", SessionStore: 7, Core: s.serve}, chat.New)
	f.WaitCall(chat.MethodAccount, 1)
	f.App.Advance(100 * time.Millisecond)
	send(f, "hi")
	shown(f, "嗯")
	if p := s.stream(0); p["session_store"] != float64(7) || p["directory"] != nil {
		t.Fatalf("phone stream request %v", p)
	}
}
