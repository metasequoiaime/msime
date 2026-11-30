package account

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

const syntheticChatReply = `{"choices":[{"message":{"role":"assistant","content":"合成回答\n第二行"}}]}`
const syntheticChatModels = `{"data":[{"id":"synthetic-model"}],"default_model":"synthetic-model"}`

func chatHTTPCases() []authHTTPInput {
	var rows []authHTTPInput
	add := func(op, name string, change func(*authHTTPInput)) {
		row := authHTTPInput{ID: "chat-" + op + "-" + name, Op: op, Token: strings.Repeat("a", 64), Status: 200, Model: "synthetic-model", Messages: []ChatMessage{{Role: "user", Content: "合成问题<>&\u2028"}}, Body: syntheticChatReply}
		if strings.HasPrefix(op, "chat_models") {
			row.Body = syntheticChatModels
		}
		change(&row)
		rows = append(rows, row)
	}
	for _, op := range []string{"chat_models", "chat_models_detailed", "chat", "chat_detailed"} {
		add(op, "valid", func(r *authHTTPInput) {})
		add(op, "invalid-token", func(r *authHTTPInput) { r.Token = "opaque-token" })
		for _, status := range []int{302, 401, 403, 409, 413, 429, 503} {
			add(op, strconv.Itoa(status), func(r *authHTTPInput) {
				r.Status = status
				r.Retry = "13"
				r.Body = `{"error":{"code":"blocked_content"}}`
			})
		}
		add(op, "invalid-utf8", func(r *authHTTPInput) { r.InvalidUTF8 = true })
		add(op, "large-response", func(r *authHTTPInput) { r.Large = true })
	}
	for _, op := range []string{"chat_models", "chat_models_detailed"} {
		for _, row := range []struct{ name, body string }{
			{"empty-models", `{"data":[],"default_model":"synthetic-model"}`},
			{"missing-default", `{"data":[{"id":"synthetic-model"}]}`},
			{"unknown-default", strings.Replace(syntheticChatModels, `"default_model":"synthetic-model"`, `"default_model":"missing"`, 1)},
			{"duplicate-id", `{"data":[{"id":"a"},{"id":"a"}],"default_model":"a"}`},
			{"duplicate-field", `{"data":[],"data":[],"default_model":"a"}`},
			{"duplicate-unknown", `{"extra":1,"extra":2,` + syntheticChatModels[1:]},
			{"sequence", `[[["synthetic-model"]],"synthetic-model"]`},
			{"null-row", `{"data":[null],"default_model":"a"}`},
			{"empty-id", `{"data":[{"id":""}],"default_model":""}`},
			{"control-id", `{"data":[{"id":"bad\u0000id"}],"default_model":"bad\u0000id"}`},
		} {
			add(op, row.name, func(r *authHTTPInput) { r.Body = row.body })
		}
		for _, count := range []int{33, 34} {
			add(op, "model-count-"+strconv.Itoa(count), func(r *authHTTPInput) {
				value := ChatModels{DefaultModel: "model-0", Data: make([]ChatModel, count)}
				for i := range value.Data {
					value.Data[i].ID = "model-" + strconv.Itoa(i)
				}
				data, err := sjson.Marshal(value)
				if err != nil {
					panic(err)
				}
				r.Body = string(data)
			})
		}
	}
	for _, op := range []string{"chat", "chat_detailed"} {
		for _, row := range []struct{ name, body string }{
			{"empty-choices", `{"choices":[]}`}, {"null-choices", `{"choices":null}`}, {"missing-message", `{"choices":[{}]}`},
			{"wrong-role", strings.Replace(syntheticChatReply, "assistant", "user", 1)},
			{"empty-reply", `{"choices":[{"message":{"role":"assistant","content":" \t\n"}}]}`},
			{"control-reply", strings.Replace(syntheticChatReply, `合成回答\n第二行`, `a\u0085b`, 1)},
			{"duplicate-content", `{"choices":[{"message":{"role":"assistant","content":"a","content":"b"}}]}`},
			{"duplicate-unknown", `{"extra":1,"extra":2,` + syntheticChatReply[1:]},
			{"sequence", `[[[["assistant","synthetic"]]]]`},
			{"invalid-second-choice", `{"choices":[{"message":{"role":"assistant","content":"first"}},{}]}`},
			{"valid-second-choice", `{"choices":[{"message":{"role":"assistant","content":"first"}},{"message":{"role":"user","content":"second"}}]}`},
		} {
			add(op, row.name, func(r *authHTTPInput) { r.Body = row.body })
		}
		for _, row := range []struct{ name, model string }{{"empty-model", ""}, {"maximum-model", strings.Repeat("a", 200)}, {"long-model", strings.Repeat("a", 201)}, {"control-model", "a\nb"}} {
			add(op, row.name, func(r *authHTTPInput) { r.Model = row.model })
		}
		for _, role := range []string{"assistant", "system", "tool", "", "USER"} {
			add(op, "role-"+role, func(r *authHTTPInput) { r.Messages[0].Role = role })
		}
		for _, row := range []struct{ name, content string }{{"empty-content", ""}, {"whitespace-content", " \t\n"}, {"control-content", "a\u0085b"}, {"maximum-content", strings.Repeat("a", maxChatReplyBytes)}, {"long-content", strings.Repeat("a", maxChatReplyBytes+1)}} {
			add(op, row.name, func(r *authHTTPInput) { r.Messages[0].Content = row.content })
		}
		for _, count := range []int{0, 16, 17} {
			add(op, "message-count-"+strconv.Itoa(count), func(r *authHTTPInput) {
				r.Messages = make([]ChatMessage, count)
				if count == 0 {
					r.Messages = nil
				}
				for i := range r.Messages {
					r.Messages[i] = ChatMessage{Role: "user", Content: "synthetic"}
				}
			})
		}
		add(op, "request-body-too-large", func(r *authHTTPInput) { r.LargeChat = true })
		for _, size := range []int{maxChatReplyBytes, maxChatReplyBytes + 1} {
			add(op, "response-bytes-"+strconv.Itoa(size), func(r *authHTTPInput) { r.ResponseBytes = size })
		}
	}
	return rows
}

func TestChatHTTPMatchesFrozenOriginalRust(t *testing.T) {
	oracle := os.Getenv("MSIME_ACCOUNT_HTTP_ORACLE")
	if oracle == "" {
		t.Skip("explicit frozen original account client required")
	}
	for _, row := range chatHTTPCases() {
		t.Run(row.ID, func(t *testing.T) {
			actual, err := json.Marshal(runAuthHTTP(t, row, ""))
			if err != nil {
				t.Fatal(err)
			}
			want, err := json.Marshal(runAuthHTTP(t, row, oracle))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, want)) {
				t.Fatalf("Go: %s\nRust: %s", actual, want)
			}
		})
	}
}
