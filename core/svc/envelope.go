package svc

import (
	"encoding/json"

	"msime/core/base/sjson"
	"msime/core/wire"
)

// OK returns {"ok":true,"value":value} byte for byte as envelope_ok writes it (crates/host-api/src/dispatch/mod.rs:343-349): value through sjson, so structs keep their declaration order and maps are sorted as serde_json writes them. A json.RawMessage value is spliced in as it is. A value sjson cannot write is the internal failure every Rust export answers a panic with.
func OK(value any) []byte {
	raw, err := marshalValue(value)
	if err != nil {
		return internalFailure()
	}
	out := make([]byte, 0, len(raw)+20)
	out = append(out, `{"ok":true,"value":`...)
	out = append(out, raw...)
	return append(out, '}')
}

// Err returns {"ok":false,"error":code} with the members of extra beside it, as envelope_err does (mod.rs:351-360): extra is an object (a map, a struct, or a json.RawMessage holding one) whose members are added, anything else (nil included) adds nothing, and its members cannot replace ok or error. Members are in key order, as serde_json's map writes them.
func Err(code string, extra any) []byte {
	members := map[string]any{}
	if extra != nil {
		raw, err := marshalValue(extra)
		if err != nil {
			return internalFailure()
		}
		var object map[string]json.RawMessage
		if raw[0] == '{' && json.Unmarshal(raw, &object) == nil {
			for k, v := range object {
				members[k] = v
			}
		}
	}
	members["ok"] = false
	members["error"] = code
	out, err := sjson.Marshal(members)
	if err != nil {
		return internalFailure()
	}
	return out
}

// InvalidParams is the dispatch_invalid_params envelope for method, {method, detail} (mod.rs:362-368).
func InvalidParams(method, detail string) []byte {
	return Err(wire.CodeInvalidParams, map[string]string{"method": method, "detail": detail})
}

// UnknownMethod is the dispatch_unknown_method envelope for name (mod.rs:535-537).
func UnknownMethod(name string) []byte {
	return Err(wire.CodeUnknownMethod, map[string]string{"method": name})
}

// internalFailure is {"ok":false,"error":"internal runtime failure"}, what catch answers a panic with (mod.rs:370-375).
func internalFailure() []byte {
	return []byte(`{"error":"internal runtime failure","ok":false}`)
}

func marshalValue(value any) ([]byte, error) {
	if raw, ok := value.(json.RawMessage); ok {
		if len(raw) == 0 {
			return []byte("null"), nil
		}
		return raw, nil
	}
	return sjson.Marshal(value)
}

// Result turns an envelope a handler built into what a wire handler returns: the value of an ok envelope as it is, or a failed envelope's code and extra members as a *wire.Error, which wire writes back with its members in key order. An envelope that does not parse is the internal failure.
func Result(envelope []byte) (any, error) {
	e, err := wire.ParseEnvelope(envelope)
	if err != nil {
		return nil, wire.Fail(wire.CodeInternal, nil)
	}
	if e.OK {
		return e.Value, nil
	}
	return nil, e.Err
}
