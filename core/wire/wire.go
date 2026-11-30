// Package wire is dispatch wire contract v1 on the Go side (design sections 3.1 and 6): the method descriptions of dispatch.describe, the envelope every call returns, and Core, a registry of Go handlers that serves the contract's adapter methods itself: the event ring behind events.poll, jobs (job.start, job.result, job.cancel) and calls back into the host (host.serve, host.unserve, host.reply). It grew out of the in-memory test core of apps/settings-nsgo (internal/rust/rusttest) and follows the Rust dispatcher (crates/host-api/src/dispatch) where the two differ, since a Core stands in front of the real Rust core while methods move over.
package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"msime/core/base/sjson"
)

// The contract versions a Core speaks: the C ABI of msime_client.h and dispatch wire contract v1.
const (
	ABI      = 3
	Dispatch = 1
)

// MaxU53 is the largest integer the contract carries in a sequence number, job id or host call id; the Rust dispatcher refuses anything larger (crates/host-api/src/dispatch/mod.rs:45), because a JSON number past it does not survive every caller.
const MaxU53 = 1<<53 - 1

// Dispatcher error codes of wire contract v1. The dispatcher's own codes carry the dispatch_ prefix so they never collide with a callee's codes.
const (
	CodeUnknownMethod   = "dispatch_unknown_method"
	CodeInvalidParams   = "dispatch_invalid_params"
	CodeRequiresJob     = "dispatch_requires_job"
	CodeJobPending      = "dispatch_job_pending"
	CodeUnknownJob      = "dispatch_unknown_job"
	CodeBusy            = "dispatch_busy"
	CodeCancelled       = "dispatch_cancelled"
	CodeHostUnavailable = "host_unavailable"
	CodeHostTimeout     = "host_timeout"
	// CodeInternal is the envelope of a handler that panicked, as every Rust export answers a panic.
	CodeInternal = "internal runtime failure"
)

// Event types of wire contract v1.
const (
	EventJobProgress = "job.progress"
	EventJobDelta    = "job.delta"
	EventJobDone     = "job.done"
	EventHostCall    = "host.call"
)

// Job values of Method.Job.
const (
	JobNever    = "never"
	JobAllowed  = "allowed"
	JobRequired = "required"
)

// CancelBehavior 描述运行中的任务收到 job.cancel 后的确认方式。
type CancelBehavior uint8

const (
	// CancelDetached 只标记任务，调用方不确认任务会停止。
	CancelDetached CancelBehavior = iota
	// CancelCooperative 确认任务会响应上下文取消。
	CancelCooperative
	// CancelUnconfirmed 发送取消后等待任务结束，再确认是否停止。
	CancelUnconfirmed
)

// CancelPolicy 根据实际任务参数选择取消确认方式。它不参与 dispatch.describe 的 JSON。
type CancelPolicy func(params json.RawMessage) CancelBehavior

// Shapes of Method.Shape, as the Rust dispatcher reports them.
const (
	ShapeBuf   = "buf"
	ShapeVoid  = "void"
	ShapeMulti = "multi"
)

// Arg encodings of Arg.Enc.
const (
	EncJSON    = "json"
	EncText    = "text"
	EncOptText = "opt_text"
	EncU64     = "u64"
	EncI32     = "i32"
	EncBool    = "bool"
)

// Describe is dispatch.describe's value.
type Describe struct {
	ABI      int    `json:"abi"`
	Dispatch int    `json:"dispatch"`
	Platform string `json:"platform"`
	// SettingsHost is msime-settings-host's version, nil where no settings host is linked.
	SettingsHost *int     `json:"settings_host"`
	Methods      []Method `json:"methods"`
}

// Method is one entry of dispatch.describe. Its JSON form is the Rust dispatcher's (crates/host-api/src/dispatch/mod.rs:306-330), every member always present.
type Method struct {
	Name string `json:"name"`
	// Shape is buf, void or multi.
	Shape string `json:"shape"`
	// Args lists the parameters with their encodings; nil (JSON null) for a method that takes none.
	Args []Arg  `json:"args"`
	Ret  string `json:"ret"`
	// Job is never, allowed or required.
	Job string `json:"job"`
	// Cancel describes what job.cancel does for a job of this method: null, "cooperative", or the name of the method that cancels it.
	Cancel            json.RawMessage `json:"cancel"`
	Store             bool            `json:"store"`
	WritesPreferences bool            `json:"writes_preferences"`
	// RequestID makes job.start fill a request_id member into object params that lack one, from job.start's own request_id or job-<id>, as the Rust dispatcher does for methods built with_request_id.
	RequestID bool `json:"-"`
	// CancelPolicy 只供 Go dispatcher 内部选择按参数变化的取消确认方式。
	CancelPolicy CancelPolicy `json:"-"`
}

// Arg is one parameter of a method: its name and its encoding.
type Arg struct {
	Name string `json:"name"`
	Enc  string `json:"enc"`
}

// MarshalJSON 按 Rust dispatcher 的对象键序输出，并保留无参数 null 与空参数列表 [] 的区别。
func (m Method) MarshalJSON() ([]byte, error) {
	var args any
	if m.Args != nil {
		args = m.Args
	}
	return sjson.Marshal(map[string]any{
		"name": m.Name, "shape": m.Shape, "args": args, "ret": m.Ret,
		"job": m.Job, "cancel": m.Cancel, "store": m.Store, "writes_preferences": m.WritesPreferences,
	})
}

// Event is one entry of events.poll: {seq, type, job?, data}.
type Event struct {
	Seq  uint64          `json:"seq"`
	Type string          `json:"type"`
	Job  uint64          `json:"job,omitempty,omitzero"`
	Data json.RawMessage `json:"data"`
}

// Poll is events.poll's value.
type Poll struct {
	Events  []Event `json:"events"`
	Next    uint64  `json:"next"`
	Dropped bool    `json:"dropped"`
}

// ErrClosed is returned by Core.Call once the core is closed.
var ErrClosed = errors.New("wire: core closed")

// Error is a failed envelope, {"ok":false,"error":code,...extra}. A handler returns one to fail with a code and extra members; any other error becomes {"ok":false,"error":err.Error()}.
type Error struct {
	Code  string
	Extra map[string]json.RawMessage
}

func (e *Error) Error() string {
	if len(e.Extra) == 0 {
		return "wire: " + e.Code
	}
	keys := make([]string, 0, len(e.Extra))
	for k := range e.Extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+string(e.Extra[k]))
	}
	return fmt.Sprintf("wire: %s (%s)", e.Code, strings.Join(parts, ", "))
}

// Fail returns an *Error with code and the given extra members, each marshalled to JSON.
func Fail(code string, extra map[string]any) *Error {
	e := &Error{Code: code}
	if len(extra) > 0 {
		e.Extra = make(map[string]json.RawMessage, len(extra))
		for k, v := range extra {
			e.Extra[k] = mustJSON(v)
		}
	}
	return e
}

// InvalidParams is the dispatch_invalid_params failure for method, {method, detail}.
func InvalidParams(method, detail string) *Error {
	return Fail(CodeInvalidParams, map[string]any{"method": method, "detail": detail})
}

// Envelope is a decoded msime_client_call result.
type Envelope struct {
	OK    bool
	Value json.RawMessage
	Err   *Error
}

// ParseEnvelope decodes an envelope, keeping every member besides ok and error as Extra on failure.
func ParseEnvelope(data []byte) (Envelope, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil {
		return Envelope{}, fmt.Errorf("wire: malformed envelope: %w", err)
	}
	okRaw, has := members["ok"]
	if !has {
		return Envelope{}, errors.New("wire: malformed envelope: no ok member")
	}
	var ok bool
	if err := json.Unmarshal(okRaw, &ok); err != nil {
		return Envelope{}, fmt.Errorf("wire: malformed envelope: ok is not a boolean: %w", err)
	}
	if ok {
		value := members["value"]
		if len(value) == 0 {
			value = json.RawMessage("null")
		}
		return Envelope{OK: true, Value: value}, nil
	}
	var code string
	if raw, has := members["error"]; has {
		if err := json.Unmarshal(raw, &code); err != nil {
			return Envelope{}, fmt.Errorf("wire: malformed envelope: error is not a string: %w", err)
		}
	}
	delete(members, "ok")
	delete(members, "error")
	if len(members) == 0 {
		members = nil
	}
	return Envelope{Err: &Error{Code: code, Extra: members}}, nil
}

// EncodeOK returns {"ok":true,"value":value}. A json.RawMessage value is spliced in as it is.
func EncodeOK(value any) []byte {
	raw, err := marshal(value)
	if err != nil {
		return EncodeErr(fmt.Errorf("encode value: %w", err))
	}
	var b bytes.Buffer
	b.WriteString(`{"ok":true,"value":`)
	b.Write(raw)
	b.WriteByte('}')
	return b.Bytes()
}

// EncodeErr returns the failed envelope for err: an *Error's code and extra members, else err.Error() as the code. Members are in key order, as serde_json writes the Rust envelopes, and extra members cannot replace ok or error.
func EncodeErr(err error) []byte {
	var we *Error
	if !errors.As(err, &we) {
		return mustJSON(map[string]any{"ok": false, "error": err.Error()})
	}
	out := make(map[string]json.RawMessage, len(we.Extra)+2)
	for k, v := range we.Extra {
		out[k] = v
	}
	out["error"] = mustJSON(we.Code)
	out["ok"] = json.RawMessage("false")
	raw, merr := marshal(out)
	if merr != nil {
		// An extra member a handler built by hand is not valid JSON: the code alone still reaches the caller.
		return mustJSON(map[string]any{"ok": false, "error": we.Code})
	}
	return raw
}

// marshal 复用 serde_json 兼容编码器，保留 Unicode 分隔符与 Rust 数字格式。
func marshal(v any) ([]byte, error) {
	return sjson.Marshal(v)
}

func mustJSON(v any) json.RawMessage {
	b, err := marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// decodeParams decodes params into p strictly, as the Rust dispatcher's deny_unknown_fields structs do; a missing or null params decodes as an empty object.
func decodeParams(method string, params json.RawMessage, p any) error {
	if len(params) == 0 || bytes.Equal(bytes.TrimSpace(params), []byte("null")) {
		params = json.RawMessage("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(params))
	dec.DisallowUnknownFields()
	if err := dec.Decode(p); err != nil {
		return InvalidParams(method, err.Error())
	}
	if dec.More() {
		return InvalidParams(method, "trailing data after params")
	}
	return nil
}

// u53 is an integer member that must be present and no larger than MaxU53.
type u53 struct {
	v   uint64
	set bool
}

func (u *u53) UnmarshalJSON(b []byte) error {
	var v uint64
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v > MaxU53 {
		return errors.New("integer exceeds 2^53-1")
	}
	u.v, u.set = v, true
	return nil
}

// require reports a missing member as the invalid params failure serde gives a missing field.
func (u u53) require(method, name string) error {
	if !u.set {
		return InvalidParams(method, "missing field `"+name+"`")
	}
	return nil
}
