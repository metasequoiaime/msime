package svc

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"msime/core/base/text"
	"msime/core/prefs"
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
	}, func(r *Request) []byte {
		if len(r.Params) == 0 || len(r.Params) > localTranslationRequestLimit || !localTranslationRequestValid(r.Params) {
			return Err("local_translation_invalid_input", nil)
		}
		return localTranslationEngine(r, d.LocalTranslationEngine)
	})
	Handle(c, Spec{
		Name:         "local_translation_batch",
		Flags:        FlagJobRequired,
		Shape:        wire.ShapeBuf,
		Args:         []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
		CancelTarget: "local_translation_cancel",
		RequestID:    true,
	}, func(r *Request) []byte {
		if len(r.Params) == 0 || len(r.Params) > localTranslationRequestLimit || !localTranslationBatchValid(r.Params) {
			return Err("local_translation_invalid_input", nil)
		}
		return localTranslationEngine(r, d.LocalTranslationEngine)
	})
	Handle(c, Spec{
		Name:  "local_translation_cancel",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request_id", Enc: wire.EncText}},
	}, func(r *Request) []byte { return localTranslationCancel(r, d.LocalTranslationEngine) })
	Handle(c, Spec{
		Name:         "local_translation_query",
		Flags:        FlagJobRequired,
		Shape:        wire.ShapeBuf,
		Args:         []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
		CancelTarget: "local_translation_cancel",
		RequestID:    true,
	}, func(r *Request) []byte {
		if len(r.Params) == 0 || len(r.Params) > localTranslationRequestLimit || !localTranslationQueryValid(r.Params) {
			return Err("local_translation_invalid_input", nil)
		}
		return localTranslationEngine(r, d.LocalTranslationEngine)
	})
}

func localTranslationCancel(r *Request, engine LocalTranslationEngine) []byte {
	args, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "request_id", Kind: KindNonEmptyText}}, r.Params)
	if err != nil {
		return Err("local_translation_invalid_input", nil)
	}
	if !text.IsBoundedASCIIIdentifier(args[0].(string), 64) {
		return Err("local_translation_invalid_input", nil)
	}
	return localTranslationEngine(r, engine)
}

const localTranslationRequestLimit = 16 * 1024

func localTranslationEngine(r *Request, engine LocalTranslationEngine) []byte {
	if len(r.Params) == 0 || len(r.Params) > localTranslationRequestLimit {
		return Err("local_translation_invalid_input", nil)
	}
	if engine == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := engine.LocalTranslation(context.WithoutCancel(r.Ctx), r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}

type localTranslationCatalogLanguage struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type localTranslationRequest struct {
	StateRoot      string `json:"state_root"`
	RequestID      string `json:"request_id"`
	Text           string `json:"text"`
	TargetLanguage string `json:"target_language"`
	TimeoutMS      uint64 `json:"timeout_ms"`
}

func localTranslationLanguageSupported(language string) bool {
	for _, entry := range prefs.LocalTranslationLanguages {
		if entry[0] == language {
			return true
		}
	}
	return false
}

func localTranslationTextValid(value string) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= 256 &&
		!text.HasDisallowedControlWithAllowed(value, nil) && !strings.Contains(value, "<|plamo:")
}

func localTranslationCommonValid(stateRoot, requestID, targetLanguage string, timeoutMS uint64) bool {
	return filepath.IsAbs(stateRoot) && text.IsBoundedText(stateRoot, 4096) &&
		text.IsBoundedASCIIIdentifier(requestID, 64) && localTranslationLanguageSupported(targetLanguage) &&
		timeoutMS >= 1 && timeoutMS <= 120000
}

func localTranslationRequestValid(raw []byte) bool {
	var request localTranslationRequest
	if json.Unmarshal(raw, &request) != nil {
		return false
	}
	if request.TimeoutMS == 0 {
		request.TimeoutMS = 30000
	}
	return localTranslationCommonValid(request.StateRoot, request.RequestID, request.TargetLanguage, request.TimeoutMS) && localTranslationTextValid(request.Text)
}

func localTranslationBatchValid(raw []byte) bool {
	var batch struct {
		StateRoot      string   `json:"state_root"`
		RequestID      string   `json:"request_id"`
		Candidates     []string `json:"candidates"`
		TargetLanguage string   `json:"target_language"`
		TimeoutMS      uint64   `json:"timeout_ms"`
	}
	if json.Unmarshal(raw, &batch) != nil || len(batch.Candidates) == 0 || len(batch.Candidates) > 10 {
		return false
	}
	if batch.TimeoutMS == 0 {
		batch.TimeoutMS = 30000
	}
	if !localTranslationCommonValid(batch.StateRoot, batch.RequestID, batch.TargetLanguage, batch.TimeoutMS) {
		return false
	}
	for _, candidate := range batch.Candidates {
		if !localTranslationTextValid(candidate) {
			return false
		}
	}
	return true
}

func localTranslationQueryValid(raw []byte) bool {
	var query struct {
		Provider       string `json:"provider"`
		StateRoot      string `json:"state_root"`
		RequestID      string `json:"request_id"`
		TargetLanguage string `json:"target_language"`
		TimeoutMS      uint64 `json:"timeout_ms"`
		Candidates     []struct {
			Text string `json:"text"`
		} `json:"candidates"`
	}
	if json.Unmarshal(raw, &query) != nil || query.Provider != "local" || len(query.Candidates) == 0 || len(query.Candidates) > 10 {
		return false
	}
	if query.TimeoutMS == 0 {
		query.TimeoutMS = 30000
	}
	if !localTranslationCommonValid(query.StateRoot, query.RequestID, query.TargetLanguage, query.TimeoutMS) {
		return false
	}
	for _, candidate := range query.Candidates {
		if !localTranslationTextValid(candidate.Text) {
			return false
		}
	}
	return true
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
