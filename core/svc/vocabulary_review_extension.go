package svc

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/wire"
)

const vocabularyReviewExtensionHostOptionsLimit = 2 << 20

type vocabularyReviewExtensionRequest struct {
	sjson.DenyUnknownFields
	HostOptions string          `json:"host_options"`
	Directory   string          `json:"directory"`
	Day         string          `json:"day"`
	Action      json.RawMessage `json:"action"`
}

func init() { addArea("vocabulary.review", vocabularyReviewExtensionRegister) }

func vocabularyReviewExtensionRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "vocabulary.review",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, vocabularyReviewExtension)
}

func vocabularyReviewExtension(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > 17*1024*1024 {
		return InvalidParams(r.Method, "invalid vocabulary review request")
	}
	var request vocabularyReviewExtensionRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return InvalidParams(r.Method, "invalid vocabulary review request")
	}
	if len(request.Directory) > vocabularyReviewPathLimit || !pathtrust.IsAbs(request.Directory) {
		return InvalidParams(r.Method, "directory must be absolute")
	}
	if len(request.HostOptions) > vocabularyReviewPathLimit || !pathtrust.IsAbs(request.HostOptions) {
		return InvalidParams(r.Method, "host_options must be absolute")
	}
	resources, err := vocabularyReviewExtensionResources(request.HostOptions)
	if err != nil {
		return Err("storage", nil)
	}
	plugins := ""
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		plugins = filepath.Join(request.Directory, "plugins")
	}
	return vocabularyReviewAction(r, request.Directory, resources, plugins, request.Day, request.Action)
}

func vocabularyReviewExtensionResources(path string) (string, error) {
	metadata, err := os.Lstat(path)
	if err != nil || !metadata.Mode().IsRegular() {
		return "", os.ErrNotExist
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, vocabularyReviewExtensionHostOptionsLimit+1))
	if err != nil || len(data) > vocabularyReviewExtensionHostOptionsLimit {
		return "", os.ErrInvalid
	}
	document, err := ParseValue(data)
	if err != nil {
		return "", err
	}
	object, ok := document.(map[string]any)
	if !ok {
		return "", os.ErrInvalid
	}
	delete(object, "candidate_skin_catalog")
	resourcesValue, ok := object["resources"].(string)
	if !ok || !pathtrust.IsAbs(resourcesValue) {
		return "", os.ErrInvalid
	}
	return filepath.Dir(resourcesValue), nil
}
