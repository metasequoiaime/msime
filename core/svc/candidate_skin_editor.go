package svc

import (
	"errors"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/skin/editor"
	"msime/core/wire"
)

const candidateSkinEditorRequestLimit = 4 << 20

type candidateSkinEditorRequest struct {
	_         serde.Serde       `serde:"CandidateSkinEditorRequest,deny_unknown_fields"`
	Operation string            `json:"operation" serde:"operation"`
	Directory *string           `json:"directory,omitzero" serde:"directory,default"`
	PackageID string            `json:"package_id" serde:"package_id"`
	Manifest  string            `json:"manifest" serde:"manifest"`
	Files     map[string]string `json:"files,omitzero" serde:"files,default"`
	Replace   bool              `json:"replace,omitzero" serde:"replace,default"`
}

func init() { addArea("candidate_skin_editor", candidateSkinEditorRegister) }

func candidateSkinEditorRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "candidate_skin_editor",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return candidateSkinEditor(r) })
}

func candidateSkinEditor(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > candidateSkinEditorRequestLimit {
		return Err("candidate_skin_package", nil)
	}
	var request candidateSkinEditorRequest
	if err := serde.Parse(r.Params, &request); err != nil {
		return Err("candidate_skin_package", nil)
	}
	draft := editor.Draft{ID: request.PackageID, Manifest: request.Manifest, Files: request.Files}
	switch request.Operation {
	case "check":
		value, err := draft.Check()
		if err != nil {
			return candidateSkinEditorError(err)
		}
		return OK(value)
	case "create":
		if request.Directory == nil || !pathtrust.IsAbs(*request.Directory) {
			return Err("candidate_skin_package", nil)
		}
		replaced, err := draft.Install(*request.Directory, request.Replace)
		if err != nil {
			return candidateSkinEditorError(err)
		}
		return OK(map[string]any{"id": request.PackageID, "replaced": replaced})
	default:
		return Err("candidate_skin_package", nil)
	}
}

func candidateSkinEditorError(err error) []byte {
	if errors.Is(err, editor.ErrNeedsNative) {
		return Err("engine_unavailable", nil)
	}
	return candidateSkinError(err)
}

func candidateSkinError(err error) []byte {
	var failure *editor.Failure
	if !errors.As(err, &failure) {
		return Err("storage", nil)
	}
	if failure.Detail != "" {
		return Err(failure.Code, map[string]string{"detail": failure.Detail})
	}
	return Err(failure.Code, nil)
}
