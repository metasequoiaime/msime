package svc

import (
	"msime/core/providers/credentials"
	"msime/core/wire"
)

func init() { addArea("voice_endpoint", voiceEndpointRegister) }

// voiceEndpointRegister 注册语音 WebSocket 地址规范化。
func voiceEndpointRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "voice_websocket_endpoint", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "endpoint", Enc: wire.EncText}}}, voiceWebSocketEndpoint)
}

func voiceWebSocketEndpoint(r *Request) []byte {
	var endpoint string
	if failure := r.Parse(&endpoint); failure != nil {
		return failure
	}
	value, err := credentials.VoiceWebSocketEndpointDescriptor(endpoint)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(value)
}
