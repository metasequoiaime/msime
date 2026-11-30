package svc

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestOnlineProviderRejectsInvalidQueryBeforeSocket(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	onlineProviderRegister(c, nil)
	query := []byte(`{"query_text":"synthetic"}`)
	params, err := json.Marshal(map[string]any{"query": json.RawMessage(query), "socket_path": "/missing/provider.sock"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "online_provider_request", params)
	if err != nil || string(raw) != `{"error":"invalid online query document","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestOnlineProviderForwardsEnvelopeAndCandidates(t *testing.T) {
	directory, err := os.MkdirTemp("/tmp", "msime-online-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(directory) })
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(directory, "online.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		connection, acceptErr := listener.Accept()
		if acceptErr != nil {
			done <- acceptErr
			return
		}
		defer connection.Close()
		line, readErr := bufio.NewReader(connection).ReadString('\n')
		if readErr != nil {
			done <- readErr
			return
		}
		var envelope map[string]any
		if decodeErr := json.Unmarshal([]byte(line), &envelope); decodeErr != nil {
			done <- decodeErr
			return
		}
		if envelope["version"] != float64(1) || envelope["kind"] != "online" {
			done <- fmt.Errorf("unexpected envelope: %s", line)
			return
		}
		done <- json.NewEncoder(connection).Encode(map[string]any{
			"candidates": []map[string]any{{"text": "合成候选", "source": 1}},
		})
	}()

	query := json.RawMessage(`{"scheme":0,"generation":1,"identity":"synthetic","query_text":"nihao","cache_key":"synthetic","pinyin_segments":["ni","hao"],"cloud_eligible":true,"ai_eligible":true,"cloud_candidates":false,"session_id":1,"ai_assistant":{"enabled":true,"candidate_limit":1}}`)
	params, err := json.Marshal(map[string]any{"query": query, "socket_path": socket})
	if err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	onlineProviderRegister(c, nil)
	raw, err := c.Call(context.Background(), "online_provider_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"candidates":[{"text":"合成候选","source":1}]}}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
