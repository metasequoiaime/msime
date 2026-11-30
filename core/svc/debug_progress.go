package svc

import (
	"strconv"
	"time"

	"msime/core/base/serde"
	"msime/core/wire"
)

func init() { addArea("debug_progress", debugProgressRegister) }

func debugProgressRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "debug.progress",
		Flags: FlagJobRequired | FlagCancellable,
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "steps", Enc: wire.EncU64}, {Name: "delay_ms", Enc: wire.EncU64}, {Name: "delta", Enc: wire.EncBool}},
	}, debugProgress)
}

type debugProgressParams struct {
	_       serde.Serde `serde:"ProgressParams,deny_unknown_fields"`
	Steps   uint64      `serde:"steps"`
	DelayMS uint64      `serde:"delay_ms,default"`
	Delta   bool        `serde:"delta,default"`
}

func debugProgress(r *Request) []byte {
	var params debugProgressParams
	if failure := r.Parse(&params); failure != nil {
		return failure
	}
	if params.Steps > 100_000 || params.DelayMS > 10_000 {
		return InvalidParams(r.Method, "steps or delay_ms out of range")
	}
	if r.Job == nil {
		return Err("dispatch_requires_job", map[string]string{"method": r.Method})
	}
	var ran uint64
	for step := uint64(1); step <= params.Steps; step++ {
		select {
		case <-r.Ctx.Done():
			return OK(map[string]uint64{"steps": ran})
		default:
		}
		r.Job.Progress(map[string]uint64{"step": step, "steps": params.Steps})
		if params.Delta {
			r.Job.Delta(strconv.FormatUint(step, 10))
		}
		ran = step
		if params.DelayMS > 0 {
			timer := time.NewTimer(time.Duration(params.DelayMS) * time.Millisecond)
			select {
			case <-timer.C:
			case <-r.Ctx.Done():
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				return OK(map[string]uint64{"steps": ran})
			}
		}
	}
	return OK(map[string]uint64{"steps": ran})
}
