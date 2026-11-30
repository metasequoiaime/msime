package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/prefs"
	"msime/core/wire"
)

const helpcodeSchemasResourceLimit = 16384

func init() { addArea("helpcode_schemas", helpcodeSchemasRegister) }

func helpcodeSchemasRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "helpcode_schemas", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "resources", Enc: wire.EncText}, {Name: "state_root", Enc: wire.EncOptText}}}, helpcodeSchemas)
}

func helpcodeSchemas(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "resources", Kind: KindText}, {Name: "state_root", Kind: KindOptText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	resources := args[0].(string)
	if len(resources) > helpcodeSchemasResourceLimit {
		return Err("invalid helpcode resource buffer", nil)
	}
	var stateRoot string
	if value := args[1].(*string); value != nil {
		stateRoot = *value
		if len(stateRoot) > helpcodeSchemasResourceLimit {
			return Err("invalid helpcode resource buffer", nil)
		}
	}
	if !pathtrust.IsAbs(resources) || stateRoot != "" && !pathtrust.IsAbs(stateRoot) {
		if !pathtrust.IsAbs(resources) {
			return Err("resources path must be absolute", nil)
		}
		return Err("state root must be absolute", nil)
	}
	schemas := prefs.ListCustomHelpcodeSchemasIn(resources, stateRoot)
	if schemas == nil {
		schemas = []prefs.CustomHelpcodeSchema{}
	}
	return OK(schemas)
}
