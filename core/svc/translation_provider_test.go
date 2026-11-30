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

func TestTranslationProviderForwardsEnvelopeAndResponse(t *testing.T) {
	directory, err := os.MkdirTemp("/tmp", "msime-translation-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(directory) })
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(directory, "translation.sock")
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
		if envelope["version"] != float64(1) || envelope["kind"] != "translation" {
			done <- fmt.Errorf("unexpected translation envelope")
			return
		}
		done <- json.NewEncoder(connection).Encode(map[string]any{
			"translations": []map[string]string{{"text": "合成", "translation": "synthetic"}},
		})
	}()

	query := json.RawMessage(`{"generation":1,"candidates":["合成"],"provider":"tencent"}`)
	params, err := json.Marshal(map[string]any{"query": query, "socket_path": socket})
	if err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	translationProviderRegister(c, nil)
	raw, err := c.Call(context.Background(), "translation_provider_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"translations":[{"text":"合成","translation":"synthetic"}]}}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
