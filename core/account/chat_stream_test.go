package account

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

func chatStreamSyntheticDelta(t *testing.T, content string) []byte {
	t.Helper()
	data, err := sjson.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": content}}}})
	if err != nil {
		t.Fatal(err)
	}
	return append([]byte("data: "+string(data)+"\n\n"), "data: [DONE]\n\n"...)
}

func TestChatStreamDecoderAcceptsChunkBoundariesAndLineEndings(t *testing.T) {
	for _, input := range []string{
		string(chatStreamSyntheticDelta(t, "合成")),
		strings.ReplaceAll(string(chatStreamSyntheticDelta(t, "合成")), "\n", "\r\n"),
		strings.ReplaceAll(string(chatStreamSyntheticDelta(t, "合成")), "\n", "\r"),
		"\ufeff" + string(chatStreamSyntheticDelta(t, "合成")),
	} {
		var decoder ChatStreamDecoder
		var got []string
		for index := 0; index < len(input); index++ {
			deltas, done, err := decoder.Feed([]byte(input[index : index+1]))
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, deltas...)
			_ = done
		}
		if strings.Join(got, "") != "合成" || decoder.Reply() != "合成" {
			t.Fatalf("input %q got deltas=%q reply=%q", input, got, decoder.Reply())
		}
	}
}

func TestChatStreamDecoderIgnoresNoiseAndRejectsInvalidResults(t *testing.T) {
	noise := ": heartbeat\nevent: message\nid: synthetic\ndata:\n\ndata: invalid JSON\n\n" + string(chatStreamSyntheticDelta(t, "答"))
	var decoder ChatStreamDecoder
	deltas, done, err := decoder.Feed([]byte(noise))
	if err != nil || !done || strings.Join(deltas, "") != "答" {
		t.Fatalf("noise result deltas=%q done=%v err=%v", deltas, done, err)
	}

	for _, input := range []string{
		"data: [DONE]\n\n",
		"data: {\"error\":{\"code\":\"upstream_error\"}}\n\n",
		"data: {\"choices\":[{\"delta\":{\"content\":\"a\\u0007b\"}}]}\n\ndata: [DONE]\n\n",
	} {
		var invalid ChatStreamDecoder
		if _, _, err := invalid.Feed([]byte(input)); err == nil {
			t.Fatalf("input %q was accepted", input)
		}
	}
	var invalidUTF8 ChatStreamDecoder
	if _, _, err := invalidUTF8.Feed([]byte("data: \xff\n\n")); err == nil {
		t.Fatal("invalid UTF-8 data was accepted")
	}
}

func TestBackendClientChatStreamDetailedStreamsAndFallsBack(t *testing.T) {
	var calls int
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"合成\"}}]}\n\ndata: [DONE]\n\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"回退"}}]}`))
	})
	defer client.Close()
	token := strings.Repeat("a", 64)
	var deltas []string
	reply, err := client.ChatStreamDetailed(context.Background(), []ChatMessage{{Role: "user", Content: "合成问题"}}, "synthetic-model", token, func(delta string) {
		deltas = append(deltas, delta)
	})
	if err != nil || reply != "合成" || strings.Join(deltas, "") != "合成" {
		t.Fatalf("stream reply=%q deltas=%q err=%v", reply, deltas, err)
	}

	client, _ = testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 2 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":"invalid_chat_request"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"回退"}}]}`))
	})
	defer client.Close()
	deltas = nil
	reply, err = client.ChatStreamDetailed(context.Background(), []ChatMessage{{Role: "user", Content: "合成问题"}}, "synthetic-model", token, func(delta string) {
		deltas = append(deltas, delta)
	})
	if err != nil || reply != "回退" || strings.Join(deltas, "") != "回退" {
		t.Fatalf("fallback reply=%q deltas=%q err=%v", reply, deltas, err)
	}
}

func TestChatStreamRequestsSupportsEarlyAndRunningCancellation(t *testing.T) {
	requests := NewChatStreamRequests()
	if requests.Cancel("early") {
		t.Fatal("early cancellation reported a running request")
	}
	ctx, finish, err := requests.Begin(context.Background(), "early")
	if err != nil || ctx.Err() == nil {
		t.Fatalf("early begin ctx=%v err=%v", ctx.Err(), err)
	}
	finish()

	ctx, finish, err = requests.Begin(context.Background(), "running")
	if err != nil || ctx.Err() != nil {
		t.Fatalf("running begin ctx=%v err=%v", ctx.Err(), err)
	}
	if !requests.Cancel("running") || ctx.Err() == nil {
		t.Fatalf("running cancellation ctx=%v", ctx.Err())
	}
	finish()
	if _, _, err := requests.Begin(context.Background(), "running"); err != nil {
		t.Fatal(err)
	}
}
