package account

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

const (
	chatStreamBytesLimit = 4 * 1024 * 1024
	chatStreamLineLimit  = 1024 * 1024
	chatStreamReplyLimit = 16 * 1024
)

// ChatStreamRequests 按 request_id 管理进行中的流以及早到的取消。
type ChatStreamRequests struct {
	mu      sync.Mutex
	running map[string]context.CancelFunc
	early   map[string]struct{}
}

// NewChatStreamRequests 创建一个独立的流式请求登记表。
func NewChatStreamRequests() *ChatStreamRequests {
	return &ChatStreamRequests{running: make(map[string]context.CancelFunc), early: make(map[string]struct{})}
}

// Begin 登记流并返回带独立取消信号的上下文和完成函数。
func (r *ChatStreamRequests) Begin(parent context.Context, id string) (context.Context, func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.running[id]; exists {
		return nil, nil, Busy()
	}
	ctx, cancel := context.WithCancel(parent)
	if _, exists := r.early[id]; exists {
		delete(r.early, id)
		cancel()
	}
	r.running[id] = cancel
	return ctx, func() { r.Finish(id) }, nil
}

// Cancel 取消进行中的流，没有进行中的流时记下早到取消。
func (r *ChatStreamRequests) Cancel(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cancel, exists := r.running[id]; exists {
		cancel()
		return true
	}
	r.early[id] = struct{}{}
	return false
}

// Finish 移除已结束的流和同一 id 的旧早到取消。
func (r *ChatStreamRequests) Finish(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, id)
	delete(r.early, id)
}

// ChatStreamDecoder 解析账号聊天的 SSE 正文。它不持有网络连接，调用方可以按任意字节边界反复喂入正文。
type ChatStreamDecoder struct {
	line     []byte
	skipLF   bool
	started  bool
	data     []byte
	hasData  bool
	reply    strings.Builder
	received int
	done     bool
}

// Feed 消费一块正文，返回这块中完成的非空增量。收到 `[DONE]` 后 done 为 true，后续字节会被忽略。
func (d *ChatStreamDecoder) Feed(chunk []byte) (deltas []string, done bool, err error) {
	d.received += len(chunk)
	if d.received > chatStreamBytesLimit {
		return nil, false, Unavailable
	}
	for _, value := range chunk {
		if d.done {
			break
		}
		if d.skipLF {
			d.skipLF = false
			if value == '\n' {
				continue
			}
		}
		if value == '\r' || value == '\n' {
			d.skipLF = value == '\r'
			if err := d.endLine(&deltas); err != nil {
				return deltas, false, err
			}
			continue
		}
		if len(d.line) >= chatStreamLineLimit {
			return deltas, false, Unavailable
		}
		d.line = append(d.line, value)
	}
	return deltas, d.done, nil
}

// Reply 返回已经通过增量校验的完整正文。
func (d *ChatStreamDecoder) Reply() string { return d.reply.String() }

func (d *ChatStreamDecoder) endLine(deltas *[]string) error {
	line := d.line
	d.line = nil
	value := line
	if !d.started {
		d.started = true
		value = []byte(strings.TrimPrefix(string(value), "\ufeff"))
		line = value
	}
	if len(line) == 0 {
		return d.dispatch(deltas)
	}
	if strings.HasPrefix(string(line), "data:") {
		data := line[len("data:"):]
		if len(data) > 0 && data[0] == ' ' {
			data = data[1:]
		}
		separator := 0
		if d.hasData {
			separator = 1
		}
		if len(d.data)+separator+len(data) > chatStreamLineLimit {
			return Unavailable
		}
		if d.hasData {
			d.data = append(d.data, '\n')
		}
		d.data = append(d.data, data...)
		d.hasData = true
	}
	return nil
}

func (d *ChatStreamDecoder) dispatch(deltas *[]string) error {
	if !d.hasData {
		return nil
	}
	data := d.data
	d.data = nil
	d.hasData = false
	if !utf8.Valid(data) {
		return Unavailable
	}
	value := string(data)
	if value == "[DONE]" {
		if strings.TrimSpace(d.reply.String()) == "" {
			return Unavailable
		}
		d.done = true
		return nil
	}
	var object map[string]any
	if sjson.Unmarshal(data, &object) != nil || object == nil {
		return nil
	}
	if errorValue, exists := object["error"]; exists && errorValue != nil {
		return Unavailable
	}
	var chunk struct {
		_       serde.Serde `serde:"ChatStreamChunk"`
		Choices []struct {
			_     serde.Serde `serde:"ChatStreamChoice"`
			Delta struct {
				_       serde.Serde `serde:"ChatStreamDelta"`
				Content *string     `serde:"content,default"`
			} `serde:"delta,default"`
		} `serde:"choices,default"`
	}
	if serde.Parse(data, &chunk) != nil {
		return Unavailable
	}
	if len(chunk.Choices) == 0 || chunk.Choices[0].Delta.Content == nil || *chunk.Choices[0].Delta.Content == "" {
		return nil
	}
	content := *chunk.Choices[0].Delta.Content
	if text.HasDisallowedControl(content) || d.reply.Len()+len(content) > chatStreamReplyLimit {
		return Unavailable
	}
	d.reply.WriteString(content)
	*deltas = append(*deltas, content)
	return nil
}

// ChatStreamDetailed 发起一次账号流式对话。调用方通过 ctx 取消网络读取，增量只在当前调用线程交付。
func (c *BackendClient) ChatStreamDetailed(ctx context.Context, messages []ChatMessage, model, token string, onDelta func(string)) (string, error) {
	if !text.IsLowerHex(token, 64) {
		return "", Failure{Err: Invalid}
	}
	if err := validateChatRequest(messages, model); err != nil {
		return "", err
	}
	body, err := chatBodyBytes(messages, model, true)
	if err != nil {
		return "", Failure{Err: Invalid}
	}
	if len(body) > maxChatRequestBytes {
		return "", TooLarge()
	}
	policy := requestPolicy{requestLimit: maxChatRequestBytes, responseLimit: chatStreamReplyLimit, timeout: 125 * time.Second, accept: "text/event-stream"}
	request, err := c.prepare(ctx, http.MethodPost, "/v1/chat/completions", &token, body, policy)
	if err != nil {
		return "", Failure{Err: Invalid}
	}
	response, err := c.send(request, policy.timeout)
	if err != nil {
		if ctx.Err() != nil {
			return "", Cancelled
		}
		return "", err
	}
	if !isChatEventStream(response) {
		data, readErr := readDetailedResponse(response, chatStreamReplyLimit)
		if readErr != nil {
			if shouldFallbackChatStream(readErr) {
				reply, fallbackErr := c.ChatDetailed(ctx, messages, model, token)
				if fallbackErr == nil && onDelta != nil {
					onDelta(reply)
				}
				return reply, fallbackErr
			}
			return "", readErr
		}
		reply, replyErr := chatReply(data)
		if replyErr == nil && onDelta != nil {
			onDelta(reply)
		}
		return reply, replyErr
	}
	defer response.Body.Close()
	var decoder ChatStreamDecoder
	buffer := make([]byte, 8*1024)
	for {
		if ctx.Err() != nil {
			return "", Cancelled
		}
		read, readErr := response.Body.Read(buffer)
		if read > 0 {
			deltas, done, feedErr := decoder.Feed(buffer[:read])
			if feedErr != nil {
				return "", feedErr
			}
			for _, delta := range deltas {
				if ctx.Err() != nil {
					return "", Cancelled
				}
				if onDelta != nil {
					onDelta(delta)
				}
			}
			if done {
				return decoder.Reply(), nil
			}
		}
		if readErr != nil {
			if readErr == context.Canceled || ctx.Err() != nil {
				return "", Cancelled
			}
			if readErr.Error() == "EOF" {
				return "", Unavailable
			}
			return "", NetworkFailure()
		}
	}
}

func isChatEventStream(response *http.Response) bool {
	value := response.Header.Get("Content-Type")
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(value)), "text/event-stream")
}

func shouldFallbackChatStream(err error) bool {
	failure, ok := err.(Failure)
	return ok && failure.Status != nil && *failure.Status == http.StatusBadRequest && failure.ServerCode != nil && *failure.ServerCode == "invalid_chat_request"
}
