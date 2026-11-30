package rust

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Dispatcher error codes from wire contract v1 (design section 2.6). The dispatcher's own codes carry the dispatch_ prefix so they never collide with a callee's codes.
const (
	CodeUnknownMethod = "dispatch_unknown_method"
	CodeExcluded      = "dispatch_excluded"
	CodeInvalidParams = "dispatch_invalid_params"
	CodeRequiresJob   = "dispatch_requires_job"
	CodeJobPending    = "dispatch_job_pending"
	CodeUnknownJob    = "dispatch_unknown_job"
	CodeBusy          = "dispatch_busy"
	// CodeCancelled is a job's result when job.cancel reached it while it still waited for a worker, so it never ran (an addition of the Rust dispatcher to contract v1).
	CodeCancelled       = "dispatch_cancelled"
	CodeHostUnavailable = "host_unavailable"
	CodeHostTimeout     = "host_timeout"
	CodeInternal        = "internal runtime failure"
	// CodeInvalid is what the sentinel-returning exports (typing_statistics_enabled, vocabulary_due_count) map -1 to.
	CodeInvalid = "invalid"
)

// ErrGraphGoroutine is returned by Client.Call, Client.Start and Job.Wait when they are called on the NSGo graph goroutine, which must never block on Rust.
var ErrGraphGoroutine = errors.New("rust: blocking call on the graph goroutine; use core.NewResource or rust.Do")

// ErrClosed is returned once the client or its transport has been closed.
var ErrClosed = errors.New("rust: client closed")

// Error is a failed envelope, {"ok":false,"error":code,...extra}.
type Error struct {
	// Code is the envelope's error string: a dispatcher code, a callee code such as settings_conflict, or a callee's free-form message.
	Code string
	// Extra holds every other member of the envelope, such as method, detail, job, op or retry_after_seconds.
	Extra map[string]json.RawMessage
}

func (e *Error) Error() string {
	if len(e.Extra) == 0 {
		return "rust: " + e.Code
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
	return fmt.Sprintf("rust: %s (%s)", e.Code, strings.Join(parts, ", "))
}

// String returns the extra member key as a string, or "" when it is absent or not a string.
func (e *Error) String(key string) string {
	raw, ok := e.Extra[key]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// Uint returns the extra member key as an unsigned integer, with ok false when it is absent or not a non-negative integer.
func (e *Error) Uint(key string) (uint64, bool) {
	raw, ok := e.Extra[key]
	if !ok {
		return 0, false
	}
	var n uint64
	if json.Unmarshal(raw, &n) != nil {
		return 0, false
	}
	return n, true
}

// IsCode reports whether err is an *Error with the given code.
func IsCode(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// envelope is the wire form of every msime_client_call result.
type envelope struct {
	OK    bool
	Value json.RawMessage
	Err   *Error
}

// parseEnvelope decodes an envelope, keeping every member besides ok and error as Extra on failure.
func parseEnvelope(data []byte) (envelope, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil {
		return envelope{}, fmt.Errorf("rust: malformed envelope: %w", err)
	}
	okRaw, has := members["ok"]
	if !has {
		return envelope{}, errors.New("rust: malformed envelope: no ok member")
	}
	var ok bool
	if err := json.Unmarshal(okRaw, &ok); err != nil {
		return envelope{}, fmt.Errorf("rust: malformed envelope: ok is not a boolean: %w", err)
	}
	if ok {
		value := members["value"]
		if len(value) == 0 {
			value = json.RawMessage("null")
		}
		return envelope{OK: true, Value: value}, nil
	}
	var code string
	if raw, has := members["error"]; has {
		if err := json.Unmarshal(raw, &code); err != nil {
			return envelope{}, fmt.Errorf("rust: malformed envelope: error is not a string: %w", err)
		}
	}
	delete(members, "ok")
	delete(members, "error")
	if len(members) == 0 {
		members = nil
	}
	return envelope{Err: &Error{Code: code, Extra: members}}, nil
}
