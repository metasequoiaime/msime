package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestVoiceWebSocketEndpointReturnsTransportDescriptor(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	voiceEndpointRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "voice_websocket_endpoint", []byte(`"wss://[::1]/stream?"`))
	if err != nil || string(raw) != `{"ok":true,"value":{"socket_host":"::1","port":443,"host_header":"[::1]","request_target":"/stream?"}}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}
