package svc

import (
	"context"
	"errors"
	"strings"

	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/router"
	"msime/core/skin/editor"
	skinsync "msime/core/skin/sync"
	"msime/core/wire"
)

func communityCandidateSync(ctx context.Context, rust router.Caller, session *account.Session, request communityRequest) (skinsync.SyncReport, error) {
	var action struct {
		_         serde.Serde `serde:"CandidateSkinSync,deny_unknown_fields"`
		Operation string      `serde:"operation"`
	}
	if serde.Parse(request.Action, &action) != nil {
		return skinsync.SyncReport{}, account.Invalid
	}
	var native skinsync.NativeDrafts
	native.Check = func(draft editor.Draft) error {
		return candidateSyncDraft(ctx, rust, draft, "check", nil)
	}
	native.Install = func(draft editor.Draft) error {
		// 安装开始后等待当前包的结果，随后才能决定是否记录其同步状态。
		return candidateSyncDraft(context.WithoutCancel(ctx), rust, draft, "create", request.SkinsDirectory)
	}
	return skinsync.Reconcile(ctx, *request.SkinsDirectory, session, native)
}

// candidateSyncDraft 先复用 Go 编辑器处理同步包。只有 Go 明确遇到尚未支持的图片格式时，才把当前草稿交回旧入口。
func candidateSyncDraft(ctx context.Context, rust router.Caller, draft editor.Draft, operation string, root *string) error {
	var err error
	switch operation {
	case "check":
		_, err = draft.Check()
	case "create":
		if root == nil {
			return &editor.Failure{Code: "storage"}
		}
		_, err = draft.Install(*root, true)
	default:
		return &editor.Failure{Code: "storage"}
	}
	if errors.Is(err, editor.ErrNeedsNative) && rust != nil {
		return callCandidateSyncDraft(ctx, rust, draft, operation, root)
	}
	return err
}

func callCandidateSyncDraft(ctx context.Context, rust router.Caller, draft editor.Draft, operation string, root *string) error {
	storageFailure := &editor.Failure{Code: "storage"}
	params, err := sjson.Marshal(candidateSkinEditorRequest{
		Operation: operation, Directory: root, PackageID: draft.ID, Manifest: draft.Manifest,
		Files: draft.Files, Replace: operation == "create",
	})
	if err != nil || len(params) > candidateSkinEditorRequestLimit {
		return storageFailure
	}
	answer, err := rust.Call(ctx, "candidate_skin_editor", params)
	if err != nil {
		return storageFailure
	}
	envelope, err := wire.ParseEnvelope(answer)
	if err != nil {
		return storageFailure
	}
	if !envelope.OK {
		if strings.HasPrefix(envelope.Err.Code, "candidate_skin_") {
			return &editor.Failure{Code: envelope.Err.Code}
		}
		return storageFailure
	}
	var result struct {
		ID string `json:"id"`
	}
	if sjson.Unmarshal(envelope.Value, &result) != nil || result.ID != draft.ID {
		return storageFailure
	}
	return nil
}
