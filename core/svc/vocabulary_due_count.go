package svc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/resources"
	"msime/core/vocabulary"
	"msime/core/wire"
)

const vocabularyDueCountRequestLimit = 1024 * 1024

func init() { addArea("vocabulary_due_count", vocabularyDueCountRegister) }

func vocabularyDueCountRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "vocabulary_due_count",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
		Ret:   "i32",
	}, func(r *Request) []byte {
		return vocabularyDueCount(r, d)
	})
}

func vocabularyDueCount(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > vocabularyDueCountRequestLimit {
		return Err("invalid", nil)
	}
	var request struct {
		sjson.DenyUnknownFields
		Directory   string          `json:"directory"`
		Resources   *string         `json:"resources"`
		HostOptions json.RawMessage `json:"host_options"`
		Day         string          `json:"day"`
		Plugins     *string         `json:"plugins"`
	}
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid", nil)
	}
	hostOptionsProvided := len(bytes.TrimSpace(request.HostOptions)) > 0 && !bytes.Equal(bytes.TrimSpace(request.HostOptions), []byte("null"))
	if hostOptionsProvided && request.Resources != nil {
		return Err("invalid", nil)
	}
	if hostOptionsProvided {
		document, err := ParseValue(request.HostOptions)
		if err != nil {
			return Err("invalid", nil)
		}
		root, ok := vocabularyResourceRootFromHostOptions(document)
		if !ok {
			return Err("invalid", nil)
		}
		request.Resources = &root
	}
	if request.Resources == nil {
		return Err("invalid", nil)
	}
	if request.Plugins != nil && (len(*request.Plugins) > 16*1024 || !pathtrust.IsAbs(*request.Plugins)) {
		return Err("invalid", nil)
	}
	if len(request.Directory) > 16*1024 || len(*request.Resources) > 16*1024 || !pathtrust.IsAbs(request.Directory) || !pathtrust.IsAbs(*request.Resources) {
		return Err("invalid", nil)
	}
	plugins := ""
	if request.Plugins != nil {
		plugins = *request.Plugins
	}
	count, err := vocabulary.VocabularyDueCount(request.Directory, *request.Resources, plugins, request.Day)
	if err != nil {
		return Err("invalid", nil)
	}
	return OK(int32(count))
}

func vocabularyRustFallback(r *Request, d *Deps) []byte {
	if d.Rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	raw, err := d.Rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return raw
}

func vocabularyResourceRootFromHostOptions(document any) (string, bool) {
	object, ok := document.(map[string]any)
	if !ok {
		return "", false
	}
	resourcesPath, ok := object["resources"].(string)
	if !ok || !pathtrust.IsAbs(resourcesPath) {
		return "", false
	}
	selected := resourcesPath
	state, stateOK := object["preferences_directory"].(string)
	userData, userDataOK := object["user_data"].(string)
	dictionaries, dictionariesOK := object["dictionaries"].(string)
	if stateOK && userDataOK && dictionariesOK && pathtrust.IsAbs(state) && pathtrust.IsAbs(userData) && pathtrust.IsAbs(dictionaries) && filepath.Clean(userData) == filepath.Join(filepath.Clean(state), "user") && filepath.Clean(filepath.Dir(dictionaries)) == filepath.Join(filepath.Clean(userData), "dictionaries") {
		if currentEdition := edition.OfHostOptions(document); currentEdition != nil {
			if baseline, err := currentEdition.ResourceSet(); err == nil {
				if bundled, ok := resources.BundledResources(state, baseline); ok && isDirectory(bundled) {
					selected = bundled
				}
			}
		}
	}
	root := filepath.Dir(selected)
	return root, pathtrust.IsAbs(root)
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
