package svc

import (
	"context"
	"encoding/json"

	"msime/core/base/serde"
	"msime/core/router"
	"msime/core/wire"
)

const dictionaryRequestLimit = (1 << 20) + 1_200_000

type dictionaryRequest struct {
	_       serde.Serde     `serde:"Request,deny_unknown_fields"`
	Options json.RawMessage `serde:"options"`
	Action  json.RawMessage `serde:"action"`
}

type dictionaryListAction struct {
	_         serde.Serde     `serde:"List,deny_unknown_fields"`
	Operation string          `serde:"operation"`
	Offset    uint64          `serde:"offset"`
	Limit     uint64          `serde:"limit"`
	Kind      *dictionaryKind `serde:"kind"`
	Query     *string         `serde:"query"`
	UserOnly  bool            `serde:"user_only,default"`
}

func init() { addArea("dictionary", dictionaryRegister) }

func dictionaryRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "dictionary",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return dictionaryRequestCall(r, d) })
}

func dictionaryRequestCall(r *Request, d *Deps) []byte {
	return dictionaryAction(r.Ctx, d, r.Params)
}

// dictionaryAction answers one dictionary request's serialized bytes (`{options, action}` as `msime_client_dictionary` takes it) with its envelope. It is the Go side of `dictionary_request_json` (crates/host-api/src/dictionary.rs:795-812), shared by the `dictionary` method and by the settings pages' batching, which sends its batches through it.
func dictionaryAction(ctx context.Context, d *Deps, params []byte) []byte {
	if len(params) > dictionaryRequestLimit {
		return Err("invalid dictionary buffer", nil)
	}
	var request dictionaryRequest
	if serde.Parse(params, &request) != nil {
		return Err("invalid dictionary request", nil)
	}
	if value, ok := settingsDictionaryWubiCodes(request.Options, request.Action, d.WubiCodesEngine); ok {
		return value
	}
	if value, ok := dictionaryReadCall(request.Options, request.Action, d.DictionaryRequestEngine, d.DictionaryRequestJSONEngine); ok {
		return value
	}
	if value, ok := dictionaryMutationCall(request.Options, request.Action, d.DictionaryMutationEngine); ok {
		return value
	}
	if value, ok := dictionarySnapshotCall(request.Options, request.Action); ok {
		return value
	}
	if value, ok := dictionaryLearningHabitsCall(request.Options, request.Action, d.DictionaryLearningHabitsEngine); ok {
		return value
	}
	if value, ok := dictionaryExportSnapshotCall(request.Options, request.Action, d.DictionaryRequestEngine, d.DictionaryStateStreamEngine); ok {
		return value
	}
	if value, ok := dictionaryMergePendingLearningCall(request.Options, request.Action, d); ok {
		return value
	}
	if value, ok := dictionaryUpdatesLocalCall(request.Options, request.Action, d); ok {
		return value
	}
	if value, ok := dictionaryStaticRustErrorCall(request.Options, request.Action); ok {
		return value
	}
	if value, ok := dictionaryLearningCountCall(request.Options, request.Action, d.DictionaryLearningCountEngine); ok {
		return value
	}
	if !dictionaryKnownRustOperation(request.Action) {
		return Err("invalid dictionary request", nil)
	}
	return dictionaryRust(ctx, d.Rust, params)
}

func dictionaryKnownRustOperation(action []byte) bool {
	var operation struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal(action, &operation) != nil {
		return false
	}
	switch operation.Operation {
	case "updates":
		return true
	default:
		return false
	}
}

// dictionaryAnswer runs dictionaryAction and answers its value, or the host's reason ("" on success). The settings pages keep why a request was refused (settings_dictionary.rs:364), so a failure envelope's code is returned as it is instead of being flattened.
func dictionaryAnswer(ctx context.Context, d *Deps, params []byte) (json.RawMessage, string) {
	answer := dictionaryAction(ctx, d, params)
	envelope, err := wire.ParseEnvelope(answer)
	if err != nil || envelope.Err == nil && !envelope.OK {
		return nil, "storage"
	}
	if envelope.OK {
		return envelope.Value, ""
	}
	return nil, envelope.Err.Code
}

func dictionaryRust(ctx context.Context, rust router.Caller, params []byte) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(context.WithoutCancel(ctx), "dictionary", params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}
