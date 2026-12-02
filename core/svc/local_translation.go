package svc

import (
	"context"

	"msime/core/prefs"
	"msime/core/router"
	"msime/core/wire"
)

const (
	localTranslationSource     = "https://huggingface.co/pfnet/plamo-3-translate-0.8b-GGUF"
	localTranslationLicense    = "PLaMo Community License"
	localTranslationLicenseURL = "https://plamo.preferredai.jp/info/plamo-community-license-en"
	localTranslationPack       = "local-translation"
	localTranslationModel      = "PLaMo 0.8B Q4_K_M"
	localTranslationSize       = 573123200
)

func init() { addArea("local_translation", localTranslationRegister) }

func localTranslationRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "local_translation_catalog", Shape: wire.ShapeVoid}, localTranslationCatalog)
	Handle(c, Spec{
		Name:         "local_translation",
		Flags:        FlagJobRequired,
		Shape:        wire.ShapeBuf,
		Args:         []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
		CancelTarget: "local_translation_cancel",
		RequestID:    true,
	}, func(r *Request) []byte { return localTranslationRustBoundary(r, d.Rust) })
	Handle(c, Spec{
		Name:         "local_translation_batch",
		Flags:        FlagJobRequired,
		Shape:        wire.ShapeBuf,
		Args:         []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
		CancelTarget: "local_translation_cancel",
		RequestID:    true,
	}, func(r *Request) []byte { return localTranslationRustBoundary(r, d.Rust) })
	Handle(c, Spec{
		Name:  "local_translation_cancel",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request_id", Enc: wire.EncText}},
	}, func(r *Request) []byte { return localTranslationCancel(r, d.Rust) })
	Handle(c, Spec{
		Name:         "local_translation_query",
		Flags:        FlagJobRequired,
		Shape:        wire.ShapeBuf,
		Args:         []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
		CancelTarget: "local_translation_cancel",
		RequestID:    true,
	}, func(r *Request) []byte { return localTranslationRustBoundary(r, d.Rust) })
}

func localTranslationCancel(r *Request, rust router.Caller) []byte {
	_, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "request_id", Kind: KindNonEmptyText}}, r.Params)
	if err != nil {
		return Err("local_translation_invalid_input", nil)
	}
	return localTranslationRustBoundary(r, rust)
}

const localTranslationRequestLimit = 16 * 1024

func localTranslationRustBoundary(r *Request, rust router.Caller) []byte {
	if len(r.Params) == 0 || len(r.Params) > localTranslationRequestLimit {
		return Err("local_translation_invalid_input", nil)
	}
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(context.WithoutCancel(r.Ctx), r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}

type localTranslationCatalogLanguage struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func localTranslationCatalog(*Request) []byte {
	languages := make([]localTranslationCatalogLanguage, 0, len(prefs.LocalTranslationLanguages))
	for _, entry := range prefs.LocalTranslationLanguages {
		languages = append(languages, localTranslationCatalogLanguage{Code: entry[0], Name: entry[1]})
	}
	return OK(map[string]any{
		"available":   true,
		"source":      localTranslationSource,
		"license":     localTranslationLicense,
		"license_url": localTranslationLicenseURL,
		"pack":        localTranslationPack,
		"model":       localTranslationModel,
		"size":        localTranslationSize,
		"languages":   languages,
	})
}
