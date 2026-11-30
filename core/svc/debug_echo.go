package svc

import (
	"msime/core/base/serde"
	"msime/core/wire"
)

func init() { addArea("debug_echo", debugEchoRegister) }

func debugEchoRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "debug.echo", Flags: FlagJobAllowed}, debugEcho)
}

func debugEcho(r *Request) []byte {
	value, err := serde.ParseValue(r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	return OK(value)
}
