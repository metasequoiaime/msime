package svc

import (
	"errors"
	"path/filepath"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/wire"
)

const (
	dictionaryManifestDirectoryLimit = 16 * 1024
	dictionaryManifestFileLimit      = 1 << 20
	dictionaryManifestFileName       = "msime-dictionary-manifest.json"
)

type dictionaryManifestSource struct {
	Commit string `json:"commit"`
}

type dictionaryManifestDocument struct {
	Profile string                   `json:"profile"`
	Source  dictionaryManifestSource `json:"source"`
}

func init() { addArea("dictionary_manifest", dictionaryManifestRegister) }

func dictionaryManifestRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "dictionary_manifest",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "resources", Enc: wire.EncText}},
	}, dictionaryManifest)
}

func dictionaryManifest(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "resources", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	resources := args[0].(string)
	if len(resources) > dictionaryManifestDirectoryLimit || !pathtrust.IsAbs(resources) {
		return Err("dictionary_manifest_unavailable", nil)
	}
	file, err := storage.OpenPrivateFileIn(filepath.Join(resources, dictionaryManifestFileName))
	if err != nil {
		return Err("dictionary_manifest_unavailable", nil)
	}
	data, err := boundedio.ReadBoundedFile(file, dictionaryManifestFileLimit, func() error {
		return errors.New("dictionary manifest too large")
	})
	file.Close()
	if err != nil {
		return Err("dictionary_manifest_unavailable", nil)
	}
	var document dictionaryManifestDocument
	if err := sjson.Unmarshal(data, &document); err != nil || document.Profile == "" || !text.IsBoundedText(document.Profile, 64) || !text.IsASCIIHex(document.Source.Commit, 40) {
		return Err("dictionary_manifest_unavailable", nil)
	}
	return OK(struct {
		Profile      string `json:"profile"`
		SourceCommit string `json:"sourceCommit"`
	}{Profile: document.Profile, SourceCommit: document.Source.Commit})
}
