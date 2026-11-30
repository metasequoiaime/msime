package svc

import (
	"msime/core/online"
	"msime/core/wire"
)

func init() { addArea("voice_control", voiceControlRegister) }

func voiceControlRegister(c *wire.Core, _ *Deps) {
	for _, method := range []string{"voice_provider_cancel", "voice_provider_stop"} {
		name := method
		Handle(c, Spec{
			Name:  name,
			Shape: wire.ShapeMulti,
			Args:  []wire.Arg{{Name: "socket_path", Enc: wire.EncText}, {Name: "generation", Enc: wire.EncU64}},
		}, func(r *Request) []byte {
			args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "socket_path", Kind: KindText}, {Name: "generation", Kind: KindU64}}, r.Params)
			if err != nil {
				return InvalidParams(r.Method, err.Error())
			}
			kind := "voice_stop"
			if name == "voice_provider_cancel" {
				kind = "voice_cancel"
			}
			return OK(online.VoiceControl(args[0].(string), args[1].(uint64), kind))
		})
	}
}
