package svc

import (
	"errors"
	"math"
	"time"

	"msime/core/base/serde"
	"msime/core/wire"
)

func init() { addArea("debug_host_call", debugHostCallRegister) }

func debugHostCallRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "debug.host_call",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "op", Enc: wire.EncText}, {Name: "data", Enc: wire.EncJSON}, {Name: "timeout_ms", Enc: wire.EncU64}},
	}, func(r *Request) []byte { return debugHostCall(r, c) })
}

type debugHostCallParams struct {
	_         serde.Serde `serde:"HostCallParams,deny_unknown_fields"`
	Op        string      `serde:"op"`
	Data      any         `serde:"data,default"`
	TimeoutMS *uint64     `serde:"timeout_ms,default"`
}

func debugHostCall(r *Request, c *wire.Core) []byte {
	var params debugHostCallParams
	if failure := r.Parse(&params); failure != nil {
		return failure
	}
	timeout := time.Duration(0)
	if params.TimeoutMS != nil {
		if *params.TimeoutMS == 0 {
			// Rust 把显式传入的零视为立即超时，wire.HostCall 则把非正时长保留给默认值。
			timeout = time.Nanosecond
		} else if *params.TimeoutMS > uint64(math.MaxInt64/time.Millisecond) {
			timeout = time.Duration(math.MaxInt64)
		} else {
			timeout = time.Duration(*params.TimeoutMS) * time.Millisecond
		}
	}
	result, err := c.HostCall(r.Ctx, params.Op, params.Data, timeout)
	if err == nil {
		return OK(result)
	}
	var failure *wire.Error
	if errors.As(err, &failure) {
		return Err(failure.Code, failure.Extra)
	}
	return Err(wire.CodeHostUnavailable, map[string]string{"op": params.Op})
}
