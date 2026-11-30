package ipc

import (
	"bytes"
	"encoding/json"
	"strconv"
	"unicode/utf8"

	"msime/core/base/serde"
	"msime/core/wire"
)

type request struct {
	_      serde.Serde     `serde:"CoreRequest,deny_unknown_fields"`
	ID     uint64          `serde:"id"`
	Method string          `serde:"method"`
	Params json.RawMessage `serde:"params"`
}

func parseRequest(data []byte) (request, error) {
	var r request
	if !object(data) || serde.Parse(data, &r) != nil || r.ID == 0 || r.ID > wire.MaxU53 || r.Method == "" {
		return r, ErrProtocol
	}
	return r, nil
}

func object(data []byte) bool { data = bytes.TrimSpace(data); return len(data) > 0 && data[0] == '{' }

func encodeRequest(id uint64, method string, params []byte) ([]byte, error) {
	if id == 0 || id > wire.MaxU53 || method == "" || !utf8.ValidString(method) {
		return nil, ErrProtocol
	}
	if len(params) == 0 {
		params = []byte("null")
	}
	if !utf8.Valid(params) || !json.Valid(params) {
		return nil, ErrProtocol
	}
	name, _ := json.Marshal(method)
	out := append([]byte(`{"id":`), strconv.AppendUint(nil, id, 10)...)
	out = append(out, `,"method":`...)
	out = append(out, name...)
	out = append(out, `,"params":`...)
	out = append(out, params...)
	out = append(out, '}')
	if len(out) > MaxFrame {
		return nil, ErrFrameTooLarge
	}
	return out, nil
}

func encodeResponse(id uint64, envelope []byte) []byte {
	if len(envelope) > MaxFrame-64 {
		envelope = wire.EncodeErr(wire.Fail("core_response_too_large", nil))
	}
	if _, err := wire.ParseEnvelope(envelope); err != nil {
		envelope = wire.EncodeErr(wire.Fail(wire.CodeInternal, nil))
	}
	out := append([]byte(`{"id":`), strconv.AppendUint(nil, id, 10)...)
	out = append(out, `,"envelope":`...)
	out = append(out, envelope...)
	return append(out, '}')
}

type response struct {
	_        serde.Serde     `serde:"CoreResponse,deny_unknown_fields"`
	ID       uint64          `serde:"id"`
	Envelope json.RawMessage `serde:"envelope"`
}

func compatible(data []byte) bool {
	env, err := wire.ParseEnvelope(data)
	if err != nil || !env.OK {
		return false
	}
	var description struct {
		ABI      int `json:"abi"`
		Dispatch int `json:"dispatch"`
	}
	return json.Unmarshal(env.Value, &description) == nil && description.ABI == wire.ABI && description.Dispatch == wire.Dispatch
}
