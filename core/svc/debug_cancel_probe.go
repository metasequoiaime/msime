package svc

import (
	"encoding/json"
	"time"

	"msime/core/base/serde"
	"msime/core/wire"
)

const debugCancelProbeMaxMS uint64 = 60_000

func init() { addArea("debug_cancel_probe", debugCancelProbeRegister) }

type debugCancelProbeParams struct {
	_         serde.Serde `serde:"ProbeParams,deny_unknown_fields"`
	Mode      *string     `serde:"mode,default"`
	TimeoutMS *uint64     `serde:"timeout_ms,default"`
}

func debugCancelProbeRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:         "debug.cancel_probe",
		Flags:        FlagJobRequired,
		Shape:        wire.ShapeMulti,
		Args:         []wire.Arg{{Name: "mode", Enc: wire.EncOptText}, {Name: "timeout_ms", Enc: wire.EncU64}},
		CancelTarget: "debug.echo",
		CancelPolicy: debugCancelProbeCancelPolicy,
	}, debugCancelProbe)
}

func debugCancelProbeCancelPolicy(params json.RawMessage) wire.CancelBehavior {
	var probe debugCancelProbeParams
	if serde.Parse(params, &probe) != nil || probe.Mode == nil {
		return wire.CancelCooperative
	}
	switch *probe.Mode {
	case "detached":
		return wire.CancelDetached
	case "unconfirmed", "stubborn":
		return wire.CancelUnconfirmed
	default:
		return wire.CancelCooperative
	}
}

func debugCancelProbe(r *Request) []byte {
	var params debugCancelProbeParams
	if failure := r.Parse(&params); failure != nil {
		return failure
	}
	timeoutMS := uint64(10_000)
	if params.TimeoutMS != nil {
		timeoutMS = *params.TimeoutMS
	}
	if timeoutMS > debugCancelProbeMaxMS || (params.Mode != nil && !debugCancelProbeMode(*params.Mode)) {
		return InvalidParams(r.Method, "mode or timeout_ms out of range")
	}
	if r.Job == nil {
		return Err(wire.CodeRequiresJob, map[string]string{"method": r.Method})
	}
	r.Job.Progress(map[string]bool{"running": true})
	stubborn := params.Mode != nil && *params.Mode == "stubborn"
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for stubborn || r.Ctx.Err() == nil {
		if !time.Now().Before(deadline) {
			break
		}
		timer := time.NewTimer(5 * time.Millisecond)
		if stubborn {
			<-timer.C
			continue
		}
		select {
		case <-timer.C:
		case <-r.Ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}
	}
	return OK(map[string]bool{"cancelled": r.Ctx.Err() != nil})
}

func debugCancelProbeMode(mode string) bool {
	switch mode {
	case "action", "detached", "unconfirmed", "stubborn":
		return true
	default:
		return false
	}
}
