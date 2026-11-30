package svc

import (
	"path/filepath"

	"msime/core/base/pathtrust"
	"msime/core/skin/catalog"
	"msime/core/wire"
)

const skinCatalogDirectoryLimit = 16 * 1024

func init() { addArea("skin_catalog", skinCatalogRegister) }

func skinCatalogRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "skin_catalog", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "directory", Enc: wire.EncText}}}, func(r *Request) []byte {
		args, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "directory", Kind: KindText}}, r.Params)
		if err != nil {
			return InvalidParams(r.Method, err.Error())
		}
		return skinCatalogScan(args[0].(string))
	})
	Handle(c, Spec{Name: "skin.catalog", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "preferences_directory", Enc: wire.EncText}}}, func(r *Request) []byte {
		args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "preferences_directory", Kind: KindText}}, r.Params)
		if err != nil {
			return InvalidParams(r.Method, err.Error())
		}
		preferences := args[0].(string)
		if len(preferences) > skinCatalogDirectoryLimit {
			return InvalidParams(r.Method, "preferences_directory is too long")
		}
		if !pathtrust.IsAbs(preferences) {
			return InvalidParams(r.Method, "preferences_directory must be absolute")
		}
		return skinCatalogScanExtension(preferences)
	})
}

func skinCatalogScan(root string) []byte {
	if len(root) > skinCatalogDirectoryLimit {
		return Err("invalid skin directory buffer", nil)
	}
	if !pathtrust.IsAbs(root) {
		return Err("skin directory must be absolute", nil)
	}
	return OK(catalog.Scan(root))
}

func skinCatalogScanExtension(preferences string) []byte {
	root := filepath.Join(preferences, "skins")
	value := catalog.Scan(root)
	valueMap := map[string]any{"directory": root, "packages": value.Packages, "issues": value.Issues}
	return OK(valueMap)
}
