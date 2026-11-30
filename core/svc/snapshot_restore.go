package svc

import (
	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/dictionary/snapshot"
	"msime/core/wire"
)

const snapshotRestoreRequestLimit = 64 * 1024

func init() { addArea("snapshot_restore", snapshotRestoreRegister) }

func snapshotRestoreRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "snapshot_restore",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}, {Name: "path", Enc: wire.EncText}},
	}, func(r *Request) []byte { return snapshotRestore(r, d) })
}

func snapshotRestore(r *Request, d *Deps) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "request", Kind: KindJSON}, {Name: "path", Kind: KindText}}, r.Params)
	if err != nil {
		return Err("account_invalid", nil)
	}
	if len(args[0].([]byte)) == 0 || len(args[0].([]byte)) > snapshotRestoreRequestLimit {
		return Err("account_invalid", nil)
	}
	var request snapshotRestoreRequest
	if sjson.Unmarshal(args[0].([]byte), &request) != nil || !snapshotRestoreHasFields(args[0].([]byte)) || request.Revision < 0 || !text.IsLowerHex(request.ExpectedSHA256, 64) || request.AccessToken == "" {
		return Err("account_invalid", nil)
	}
	path := args[1].(string)
	if len(path) == 0 || len(path) > 16*1024 || !pathtrust.IsAbs(path) {
		return Err("account_invalid", nil)
	}
	metadata, err := snapshot.Inspect(path)
	if err != nil || metadata.FileSHA256 != request.ExpectedSHA256 {
		return Err("account_invalid", nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	result, err := api.RestoreDictionarySnapshotFile(r.Ctx, path, request.Revision, request.AccessToken)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(result)
}

type snapshotRestoreRequest struct {
	sjson.DenyUnknownFields
	Revision       int64  `json:"revision"`
	ExpectedSHA256 string `json:"expected_sha256"`
	AccessToken    string `json:"access_token"`
}

func snapshotRestoreHasFields(data []byte) bool {
	var members map[string]any
	if sjson.Unmarshal(data, &members) != nil {
		return false
	}
	for _, field := range []string{"revision", "expected_sha256", "access_token"} {
		if _, ok := members[field]; !ok {
			return false
		}
	}
	return true
}
