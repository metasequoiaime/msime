package account

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
)

func syntheticStreamDelta(content string) string {
	data, err := sjson.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": content}}}})
	if err != nil {
		panic(err)
	}
	return "data: " + string(data) + "\n\n"
}

const streamDone = "data: [DONE]\n\n"

func streamHTTPCases() []authHTTPInput {
	var rows []authHTTPInput
	add := func(name string, change func(*authHTTPInput)) {
		row := authHTTPInput{ID: "stream-" + name, Op: "chat_stream", Token: strings.Repeat("a", 64), Status: 200, ContentType: "text/event-stream", Model: "synthetic-model", Messages: []ChatMessage{{Role: "user", Content: "合成问题"}}, Body: syntheticStreamDelta("合成回答") + streamDone}
		change(&row)
		rows = append(rows, row)
	}
	add("valid", func(r *authHTTPInput) {})
	for _, value := range []string{"text/event-stream; charset=utf-8", "TEXT/EVENT-STREAM", "text/event-stream-suffix", "application/json", "", " text/event-stream"} {
		add("type-"+strconv.Itoa(len(rows)), func(r *authHTTPInput) { r.ContentType = value })
	}
	add("json-response", func(r *authHTTPInput) { r.ContentType = "application/json"; r.Body = syntheticChatReply })
	add("json-fallback", func(r *authHTTPInput) {
		r.Status = 400
		r.Body = `{"error":{"code":"invalid_chat_request"}}`
		r.FollowupStatus = 200
		r.FollowupBody = syntheticChatReply
		r.FollowupType = "application/json"
	})
	add("fallback-error", func(r *authHTTPInput) {
		r.Status = 400
		r.Body = `{"error":{"code":"invalid_chat_request"}}`
		r.FollowupStatus = 503
		r.FollowupBody = `{"error":{"code":"server_busy"}}`
	})
	for _, status := range []int{302, 400, 401, 403, 429, 503} {
		add("status-"+strconv.Itoa(status), func(r *authHTTPInput) {
			r.Status = status
			r.Retry = "19"
			r.Body = `{"error":{"code":"synthetic_rejected"}}`
		})
	}
	for _, entry := range []struct{ name, body string }{
		{"bom", "\ufeff" + syntheticStreamDelta("合成") + streamDone},
		{"crlf", strings.ReplaceAll(syntheticStreamDelta("合成")+streamDone, "\n", "\r\n")},
		{"cr", strings.ReplaceAll(syntheticStreamDelta("合成")+streamDone, "\n", "\r")},
		{"bare-data-ignored", "data\n" + syntheticStreamDelta("合成") + "data\n" + streamDone},
		{"multiline", "data: {\"choices\":[{\"delta\":\ndata: {\"content\":\"合成\"}}]}\n\n" + streamDone},
		{"noise", ": heartbeat\nevent: message\nid: synthetic\nretry: 1\ndata:\n\ndata: invalid JSON\n\ndata: []\n\n" + syntheticStreamDelta("合成") + streamDone},
		{"empty-done", streamDone},
		{"eof", syntheticStreamDelta("合成")},
		{"unfinished", strings.TrimSuffix(syntheticStreamDelta("合成"), "\n")},
		{"done-with-space", syntheticStreamDelta("合成") + "data:  [DONE]\n\n"},
		{"whitespace", syntheticStreamDelta(" \t\n") + streamDone},
		{"control", syntheticStreamDelta("a\u0007b") + streamDone},
		{"upstream-error", syntheticStreamDelta("先交出") + "data: {\"error\":{\"code\":\"upstream_error\"}}\n\n"},
		{"duplicate-content", "data: {\"choices\":[{\"delta\":{\"content\":\"first\",\"content\":\"second\"}}]}\n\n" + streamDone},
		{"invalid-later-choice", syntheticStreamDelta("先交出") + "data: {\"choices\":[{\"delta\":{\"content\":\"x\"}},{\"delta\":7}]}\n\n" + streamDone},
		{"after-done", syntheticStreamDelta("合成") + streamDone + "data: {\"error\":1}\n\n"},
		{"reply-limit", syntheticStreamDelta(strings.Repeat("a", 16*1024)) + streamDone},
		{"reply-overflow", syntheticStreamDelta(strings.Repeat("a", 16*1024+1)) + streamDone},
	} {
		add(entry.name, func(r *authHTTPInput) { r.Body = entry.body })
	}
	add("invalid-data-utf8", func(r *authHTTPInput) {
		r.ResponseBase64 = base64.StdEncoding.EncodeToString(append([]byte(syntheticStreamDelta("先交出")), []byte("data: \xff\n\n")...))
	})
	add("invalid-comment-utf8", func(r *authHTTPInput) {
		r.ResponseBase64 = base64.StdEncoding.EncodeToString([]byte(": \xff\n\n" + syntheticStreamDelta("合成") + streamDone))
	})
	for _, size := range []int{1024 * 1024, 1024*1024 + 1} {
		add("line-"+strconv.Itoa(size), func(r *authHTTPInput) { r.ResponseBytes = size })
	}
	for _, size := range []int{4 * 1024 * 1024, 4*1024*1024 + 1} {
		add("total-"+strconv.Itoa(size), func(r *authHTTPInput) { r.ResponseBytes = size; r.StreamComments = true })
	}
	for _, size := range []int{1024*1024/2 - 1, 1024 * 1024 / 2} {
		add("data-"+strconv.Itoa(size), func(r *authHTTPInput) { r.StreamDataParts = []int{1024 * 1024 / 2, size} })
	}
	for _, after := range []uint64{0, 1} {
		add("cancel-"+strconv.FormatUint(after, 10), func(r *authHTTPInput) {
			r.CancelAfter = &after
			r.Body = syntheticStreamDelta("first") + syntheticStreamDelta("second") + streamDone
		})
	}
	add("cancel-invalid-token", func(r *authHTTPInput) { zero := uint64(0); r.CancelAfter = &zero; r.Token = "bad" })
	return rows
}

var streamOracleSources = []string{"crates/client-services/src/account.rs", "crates/client-services/src/account/chat_stream.rs", "crates/client-services/src/early_cancels.rs", "tools/netx-golden/account_stream.rs"}

func TestRecordOriginalChatStreamHTTP(t *testing.T) {
	oracle, library, output := os.Getenv("MSIME_ACCOUNT_STREAM_ORACLE"), os.Getenv("MSIME_ACCOUNT_STREAM_LIBRARY"), os.Getenv("MSIME_ACCOUNT_STREAM_OUTPUT")
	if oracle == "" || library == "" || output == "" {
		t.Skip("explicit frozen stream oracle, library and output required")
	}
	golden := authHTTPGolden{Format: 1, Inputs: streamHTTPCases(), SHA256: make(map[string]string)}
	for _, row := range golden.Inputs {
		t.Run(row.ID, func(t *testing.T) { golden.Results = append(golden.Results, runAuthHTTP(t, row, oracle)) })
	}
	for _, source := range streamOracleSources {
		golden.SHA256[source] = accountFileHash(t, "../../"+source)
	}
	golden.NativeConfirmations = map[string]map[string]string{runtime.GOOS: {"oracle": accountFileHash(t, oracle), "services_rlib": accountFileHash(t, library)}}
	if t.Failed() {
		t.Fatal("incomplete original stream capture")
	}
	data, err := json.MarshalIndent(golden, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("recorded", len(golden.Inputs), "original stream cases")
}

// 先独立冻结取消登记表，后续 Go 实现对照同一批公开操作。
func TestRecordOriginalChatStreamRegistry(t *testing.T) {
	oracle, output := os.Getenv("MSIME_ACCOUNT_STREAM_ORACLE"), os.Getenv("MSIME_ACCOUNT_STREAM_REGISTRY_OUTPUT")
	if oracle == "" || output == "" {
		t.Skip("explicit frozen registry oracle and output required")
	}
	commands := []map[string]string{{"op": "cancel", "id": "early"}, {"op": "begin", "id": "early"}, {"op": "check", "id": "early"}, {"op": "begin", "id": "early"}, {"op": "finish", "id": "early"}, {"op": "cancel", "id": "early"}, {"op": "begin", "id": "early", "handle": "reused"}, {"op": "check", "id": "early", "handle": "reused"}}
	for i := 0; i < 65; i++ {
		commands = append(commands, map[string]string{"op": "cancel", "id": "bounded-" + strconv.Itoa(i)})
	}
	for _, i := range []int{0, 1, 64} {
		commands = append(commands, map[string]string{"op": "begin", "id": "bounded-" + strconv.Itoa(i)})
	}
	for i := 0; i < 257; i++ {
		commands = append(commands, map[string]string{"op": "finish", "id": "finished-" + strconv.Itoa(i)})
	}
	commands = append(commands, map[string]string{"op": "cancel", "id": "finished-0"}, map[string]string{"op": "begin", "id": "finished-0"}, map[string]string{"op": "cancel", "id": "finished-256"}, map[string]string{"op": "begin", "id": "finished-256"})
	input, err := json.Marshal(map[string]any{"kind": "registry", "commands": commands})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, oracle)
	command.Stdin = bytes.NewReader(input)
	data, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	proof := map[string]any{"input": json.RawMessage(input), "output": json.RawMessage(data), "oracle": accountFileHash(t, oracle)}
	data, err = json.MarshalIndent(proof, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
}
