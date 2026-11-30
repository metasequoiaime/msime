package svc

import (
	"encoding/json"
	"strconv"

	"msime/core/wire"
)

// Flags is what a method allows, the Rust dispatcher's Flags (crates/host-api/src/dispatch/mod.rs:61-79). Combine with |.
type Flags uint8

const (
	// FlagJobRequired: only runs as a job; a synchronous call is refused with dispatch_requires_job.
	FlagJobRequired Flags = 1 << iota
	// FlagJobAllowed: may run synchronously or as a job.
	FlagJobAllowed
	// FlagCancellable: the handler watches its job's context and stops early, so job.cancel really cancels it (cancel "cooperative").
	FlagCancellable
	// FlagAcceptsStore: accepts {session_store: id} in place of {directory} (store true).
	FlagAcceptsStore
	// FlagWritesPreferences: may write the shared preferences document (writes_preferences true).
	FlagWritesPreferences
)

// Spec describes a method as the Rust Method builder does (mod.rs:206-330). The zero values are Method::new's: shape buf with the one argument {params, json}, ret envelope, no cancel target.
type Spec struct {
	Name  string
	Flags Flags
	// Shape is wire.ShapeBuf (the default), wire.ShapeMulti (with_args) or wire.ShapeVoid (without_params).
	Shape string
	// Args are the arguments of a buf or multi method. Nil for buf is Method::new's [{params, json}]; a void method has none.
	Args []wire.Arg
	// Ret is what the method returns as describe reports it: envelope (the default), text, i32 or void, as the C export rows say (crates/host-api/src/dispatch/table.rs:13-36).
	Ret string
	// CancelTarget is the method job.cancel calls for a running job (with_cancel); describe reports it as cancel in place of cooperative.
	CancelTarget string
	// RequestID makes job.start fill a missing request_id into object params (with_request_id).
	RequestID bool
	// CancelPolicy 允许按请求参数选择 job.cancel 的确认方式，不改变 dispatch.describe。
	CancelPolicy wire.CancelPolicy
}

// Describe returns the method's dispatch.describe entry, every member as the Rust describe writes it (mod.rs:306-330).
func (s Spec) Describe() wire.Method {
	m := wire.Method{
		Name:              s.Name,
		Shape:             s.Shape,
		Args:              s.Args,
		Ret:               s.Ret,
		Job:               s.jobMode(),
		Cancel:            json.RawMessage("null"),
		Store:             s.Flags&FlagAcceptsStore != 0,
		WritesPreferences: s.Flags&FlagWritesPreferences != 0,
		RequestID:         s.RequestID,
	}
	if m.Shape == "" {
		m.Shape = wire.ShapeBuf
	}
	switch m.Shape {
	case wire.ShapeVoid:
		m.Args = nil
	case wire.ShapeBuf:
		if m.Args == nil {
			m.Args = []wire.Arg{{Name: "params", Enc: wire.EncJSON}}
		}
	case wire.ShapeMulti:
		if m.Args == nil {
			m.Args = []wire.Arg{}
		}
	default:
		panic("svc: " + s.Name + ": unknown shape " + strconv.Quote(m.Shape))
	}
	if m.Ret == "" {
		m.Ret = "envelope"
	}
	switch {
	case s.CancelTarget != "":
		m.Cancel = json.RawMessage(strconv.Quote(s.CancelTarget))
	case s.Flags&FlagCancellable != 0:
		m.Cancel = json.RawMessage(`"cooperative"`)
	}
	return m
}

// jobMode is the Rust job_mode (mod.rs:284-292).
func (s Spec) jobMode() string {
	switch {
	case s.Flags&FlagJobRequired != 0:
		return wire.JobRequired
	case s.Flags&FlagJobAllowed != 0:
		return wire.JobAllowed
	}
	return wire.JobNever
}
