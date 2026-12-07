package svc

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/plugins"
	"msime/core/skin/catalog"
	"msime/core/skin/editor"
	"uuid"
)

type communityRequest struct {
	_                  serde.Serde     `serde:"CommunityRequest,deny_unknown_fields"`
	Directory          *string         `serde:"directory,default"`
	SessionStore       *uint64         `serde:"session_store,default"`
	LegacyDirectory    *string         `serde:"legacy_directory,default"`
	SkinsDirectory     *string         `serde:"skins_directory,default"`
	StateRoot          *string         `serde:"state_root,default"`
	ExcludeAIGenerated bool            `serde:"exclude_ai_generated,default"`
	Action             json.RawMessage `serde:"action"`
}

type communityIDAction struct {
	_         serde.Serde `serde:"CommunityItemID,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	ID        string      `serde:"id"`
}

type communityRateAction struct {
	_         serde.Serde `serde:"CommunityItemRating,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	ID        string      `serde:"id"`
	Stars     uint8       `serde:"stars"`
}

type communityPackPreview struct {
	_          serde.Serde `serde:"CandidateSkinPackPreview,deny_unknown_fields"`
	Operation  string      `serde:"operation"`
	SkinID     string      `serde:"skin_id"`
	Visibility *string     `serde:"visibility,default"`
}

type communityAddPreview struct {
	_         serde.Serde `serde:"CandidateSkinAddPreview,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	SkinID    string      `serde:"skin_id"`
	Image     string      `serde:"image"`
}

type communityAddLicense struct {
	_         serde.Serde `serde:"CandidateSkinAddLicense,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	SkinID    string      `serde:"skin_id"`
	Assets    string      `serde:"assets"`
}

func communityCall(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > communityRequestLimit {
		return Err("community_storage", nil)
	}
	var probe struct {
		Action struct {
			Operation string `json:"operation"`
		} `json:"action"`
	}
	if sjson.Unmarshal(r.Params, &probe) != nil {
		return Err("community_invalid", nil)
	}
	operation := probe.Action.Operation
	if operation == "" {
		return Err("community_invalid", nil)
	}
	remote := isCandidateRemoteOperation(operation) || isCommunityModerationOperation(operation) || isCommunityResourceOperation(operation) || isCommunityPluginOperation(operation) || isCommunityKeyboardSkinOperation(operation)
	switch operation {
	case "candidate_skin_pack_preview", "candidate_skin_add_preview", "candidate_skin_add_license", "plugin_pack_preview":
	default:
		if !remote {
			return Err("community_invalid", nil)
		}
	}
	var request communityRequest
	if err := serde.Parse(r.Params, &request); err != nil {
		return Err("community_invalid", nil)
	}
	if request.SessionStore != nil {
		if isCommunityLocalOperation(operation) {
			return communityLocalCall(r, d, request, operation)
		}
		if isCommunityPluginStoreOperation(operation) {
			return communityStorePlugin(r, d, request, operation, *request.SessionStore)
		}
		if isCandidateStoreRemoteOperation(operation) {
			return communityStoreCandidateRemote(r, d, request, operation, *request.SessionStore)
		}
		if isCommunityResourceReadOperation(operation) {
			return communityStoreResource(r, d, request.Action, operation, *request.SessionStore)
		}
		if isCommunityResourceWriteOperation(operation) {
			return communityStoreResourceWrite(r, d, request.Action, operation, *request.SessionStore)
		}
		if isCandidateRemoteReadOperation(operation) {
			return communityStoreCandidate(r, d, request.Action, operation, *request.SessionStore)
		}
		if isCandidateRemoteWriteOperation(operation) {
			return communityStoreCandidateWrite(r, d, request.Action, operation, *request.SessionStore)
		}
		if isCommunityKeyboardSkinOperation(operation) {
			return communityStoreKeyboardSkin(r, d, request, operation, *request.SessionStore)
		}
		if operation == "report" {
			return communityStoreReport(r, d, request.Action, *request.SessionStore)
		}
		if isCommunityModerationOperation(operation) {
			return communityStoreModeration(r, d, request.Action, *request.SessionStore)
		}
		return Err("community_invalid", nil)
	}
	requireSkins := !remote && operation != "plugin_pack_preview" || operation == "candidate_skin_install" || operation == "candidate_skin_unpublish" ||
		operation == "candidate_skin_publish" || operation == "candidate_skin_sync"
	if communityKeyboardSkinOperationNeedsStateRoot(operation) && (request.StateRoot == nil || len(*request.StateRoot) > 16<<10 || !pathtrust.IsAbs(*request.StateRoot)) {
		return Err("community_invalid", nil)
	}
	if operation == "keyboard_skin_publish" && len(r.Params) > 9_000_000 {
		return Err("community_invalid", nil)
	}
	limit := 4 << 20
	if operation == "keyboard_skin_publish" {
		limit = communitySkinInstallRequestLimit
	}
	if len(r.Params) > limit || !communityValidDirectories(request, requireSkins) {
		return Err("community_invalid", nil)
	}
	if isCommunityLocalOperation(operation) {
		return communityLocalCall(r, d, request, operation)
	}
	if operation == "plugin_install" {
		var action communityPluginInstallAction
		if serde.Parse(request.Action, &action) != nil || request.StateRoot == nil {
			return Err("community_invalid", nil)
		}
		if _, err := uuid.Parse(action.ID); err != nil {
			return Err("community_invalid", nil)
		}
		if action.Kind == plugins.Script && d.ScriptModuleValidator == nil {
			return Err("engine_unavailable", nil)
		}
	}
	var packed *plugins.PackedPlugin
	if operation == "plugin_pack_preview" || operation == "plugin_publish" {
		var err error
		packed, err = communityPreparePlugin(request, operation, plugins.Reader{ScriptValidator: d.ScriptModuleValidator})
		if errors.Is(err, plugins.ErrNeedsNative) {
			return Err("engine_unavailable", nil)
		}
		if err != nil {
			return communityFailureResponse(err)
		}
		if operation == "plugin_pack_preview" {
			return OK(packed.Preview)
		}
	}
	if remote {
		return communityRemote(r, d, request, operation, packed)
	}
	return communityLocalCall(r, d, request, operation)
}

func isCommunityLocalOperation(operation string) bool {
	switch operation {
	case "candidate_skin_pack_preview", "candidate_skin_add_preview", "candidate_skin_add_license", "plugin_pack_preview":
		return true
	default:
		return false
	}
}

func communityLocalCall(_ *Request, d *Deps, request communityRequest, operation string) []byte {
	if operation == "plugin_pack_preview" {
		if request.StateRoot == nil || len(*request.StateRoot) > 16<<10 || !pathtrust.IsAbs(*request.StateRoot) {
			return Err("community_invalid", nil)
		}
		packed, err := communityPreparePlugin(request, operation, plugins.Reader{ScriptValidator: d.ScriptModuleValidator})
		if errors.Is(err, plugins.ErrNeedsNative) {
			return Err("engine_unavailable", nil)
		}
		if err != nil {
			return communityFailureResponse(err)
		}
		return OK(packed.Preview)
	}
	if request.SkinsDirectory == nil || len(*request.SkinsDirectory) > 16<<10 || !pathtrust.IsAbs(*request.SkinsDirectory) {
		return Err("community_invalid", nil)
	}
	root := *request.SkinsDirectory
	var value any
	var err error
	switch operation {
	case "candidate_skin_pack_preview":
		value, err = communityPreviewPackage(root, request.Action)
	case "candidate_skin_add_preview":
		err = communityRepairPreview(root, request.Action)
	case "candidate_skin_add_license":
		err = communityRepairLicense(root, request.Action)
	}
	if errors.Is(err, editor.ErrNeedsNative) {
		return Err("engine_unavailable", nil)
	}
	if err != nil {
		return candidateSkinError(err)
	}
	if value == nil {
		return communitySkinCatalog(root)
	}
	return OK(value)
}

func communitySkinCatalog(root string) []byte {
	scanned := catalog.Scan(root)
	return OK(map[string]any{"directory": root, "packages": scanned.Packages, "issues": scanned.Issues})
}

func communityPreviewPackage(root string, raw []byte) (editor.PackPreview, error) {
	var preview communityPackPreview
	if serde.Parse(raw, &preview) != nil {
		return editor.PackPreview{}, &editor.Failure{Code: "community_invalid"}
	}
	private := false
	if preview.Visibility != nil {
		switch *preview.Visibility {
		case "private":
			private = true
		case "public":
		default:
			return editor.PackPreview{}, &editor.Failure{Code: "community_invalid"}
		}
	}
	return editor.PreviewPackage(root, preview.SkinID, private)
}

func communityRepairPreview(root string, raw []byte) error {
	var preview communityAddPreview
	if serde.Parse(raw, &preview) != nil || strings.ContainsAny(preview.Image, "\r\n") {
		return &editor.Failure{Code: "community_invalid"}
	}
	data, err := base64.StdEncoding.Strict().DecodeString(preview.Image)
	if err != nil {
		return &editor.Failure{Code: "community_invalid"}
	}
	return editor.AddPreview(root, preview.SkinID, data)
}

func communityRepairLicense(root string, raw []byte) error {
	var license communityAddLicense
	if serde.Parse(raw, &license) != nil {
		return &editor.Failure{Code: "community_invalid"}
	}
	return editor.AddLicense(root, license.SkinID, license.Assets)
}

func communityValidDirectories(request communityRequest, requireSkins bool) bool {
	if request.Directory == nil || requireSkins && request.SkinsDirectory == nil {
		return false
	}
	for _, directory := range []*string{request.Directory, request.SkinsDirectory, request.LegacyDirectory, request.StateRoot} {
		if directory != nil && (len(*directory) > 16<<10 || !pathtrust.IsAbs(*directory)) {
			return false
		}
	}
	return true
}
