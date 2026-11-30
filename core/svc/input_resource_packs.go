package svc

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"msime/core/base/hostplatform"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/resources"
	"msime/core/wire"
)

const (
	inputResourcePacksRequestLimit = 16 * 1024
	inputResourcePacksPathLimit    = 4096
	inputResourcePacksOptionsLimit = 1 << 20
)

func init() { addArea("input_resource_packs", inputResourcePacksRegister) }

type inputResourcePacksRequest struct {
	_               sjson.DenyUnknownFields
	StateRoot       string  `json:"state_root"`
	Edition         *string `json:"edition"`
	HostOptionsPath *string `json:"host_options_path"`
}

func inputResourcePacksRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "input.resource_packs",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return inputResourcePacks(r, d) })
}

func inputResourcePacks(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > inputResourcePacksRequestLimit {
		return InvalidParams(r.Method, "invalid resource pack request")
	}
	var request inputResourcePacksRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return InvalidParams(r.Method, "invalid resource pack request")
	}
	if !inputResourcePacksAbsolute(request.StateRoot) {
		return InvalidParams(r.Method, "state_root must be an absolute directory")
	}
	document := any(nil)
	if request.HostOptionsPath != nil {
		if !inputResourcePacksAbsolute(*request.HostOptionsPath) {
			return InvalidParams(r.Method, "host_options_path must be absolute")
		}
		document, _ = inputResourcePacksReadOptions(*request.HostOptionsPath)
	}
	selected := edition.Full()
	if request.Edition != nil {
		selected = edition.ByID(*request.Edition)
		if selected == nil {
			return InvalidParams(r.Method, "unknown edition")
		}
	} else if fromDocument := edition.OfHostOptions(document); fromDocument != nil {
		selected = fromDocument
	}
	platform := inputResourcePacksPlatform(d)
	installation := inputResourcePackInstallation(platform, selected, document, d.Getenv)
	statuses := resources.ResourcePackStatuses(request.StateRoot)
	filtered := statuses[:0]
	for _, status := range statuses {
		if inputResourcePackOffered(status.ID, selected, installation) {
			filtered = append(filtered, status)
		}
	}
	return OK(filtered)
}

type inputResourcePackInstall struct {
	platform             hostplatform.Platform
	handwritingModel     bool
	inkChineseRecognizer bool
	settledModel         bool
	languageDictionaries bool
	wubiDictionary       bool
	pronunciations       bool
	targetPronunciations bool
	voiceRuntime         bool
}

func inputResourcePacksPlatform(d *Deps) hostplatform.Platform {
	if d != nil && d.HostParams != nil {
		if params, ok := d.HostParams(); ok && params.Platform.IsDesktop() {
			return params.Platform
		}
	}
	switch runtime.GOOS {
	case "darwin":
		return hostplatform.MacOS
	case "windows":
		return hostplatform.Windows
	default:
		return hostplatform.Linux
	}
}

func inputResourcePackInstallation(platform hostplatform.Platform, selected *edition.Edition, document any, getenv func(string) string) inputResourcePackInstall {
	installation := inputResourcePackInstall{
		platform:     platform,
		voiceRuntime: platform == hostplatform.Windows || platform == hostplatform.Linux,
	}
	if document == nil {
		installation.languageDictionaries = true
		installation.wubiDictionary = true
		installation.pronunciations = true
		installation.targetPronunciations = true
	} else {
		installation.languageDictionaries = resources.PackagedLanguageDictionaries(document, func() (resources.ResourceSet, bool) {
			set, err := selected.ResourceSet()
			return set, err == nil
		})
		resourcesDirectory, _ := inputResourcePackString(document, "resources")
		installation.wubiDictionary = inputResourcePackFile(filepath.Join(resourcesDirectory, "msime-wubi.db"))
		installation.pronunciations = inputResourcePackFile(filepath.Join(filepath.Dir(resourcesDirectory), "pronunciations", "en-phonetic.db"))
		installation.targetPronunciations = inputResourcePackFile(filepath.Join(filepath.Dir(resourcesDirectory), "target-pronunciations", "target-pronunciations-NOTICE.txt"))
		installation.settledModel = inputResourcePackSettledModel(document, resourcesDirectory)
	}
	if value, ok := inputResourcePackString(document, "handwriting_model"); ok && value != "" {
		installation.handwritingModel = true
	}
	if getenv != nil && getenv("MSIME_HANDWRITING_MODEL") != "" {
		installation.handwritingModel = true
	}
	return installation
}

func inputResourcePackOffered(id string, selected *edition.Edition, installation inputResourcePackInstall) bool {
	if selected == nil {
		selected = edition.Full()
	}
	hasChineseMain := false
	for _, component := range selected.Resources.Components {
		if component == "chinese-main" {
			hasChineseMain = true
			break
		}
	}
	switch id {
	case "local-translation", "offline-glosses", "voice-runtime", "ocr-module-android", "rerank-model-small":
		return false
	case "japanese":
		return true
	case "language-dictionaries":
		return installation.platform == hostplatform.MacOS || (!installation.languageDictionaries && len(selected.LanguageDictionaries) != 0)
	case "handwriting":
		if !selected.Features.Handwriting {
			return false
		}
		if installation.platform == hostplatform.MacOS {
			return true
		}
		return !installation.handwritingModel && !installation.inkChineseRecognizer
	case "settled-model":
		return hasChineseMain && !installation.settledModel
	case "grammar-model-wanxiang", "grammar-model-baguwen", "grammar-model-baguwen-compact":
		return hasChineseMain
	case "pronunciations":
		return installation.platform == hostplatform.Linux && !installation.pronunciations
	case "target-pronunciations":
		return installation.platform == hostplatform.Linux && !installation.targetPronunciations
	case "wubi":
		return slicesContains(selected.InputSchemes, "wubi") && !installation.wubiDictionary
	case "voice-runtime-macos":
		return installation.platform == hostplatform.MacOS && !installation.voiceRuntime
	default:
		return false
	}
}

func inputResourcePacksAbsolute(path string) bool {
	return len(path) <= inputResourcePacksPathLimit && pathtrust.IsAbs(path)
}

func inputResourcePacksReadOptions(path string) (any, bool) {
	if err := resourcesRejectPath(path); err != nil {
		return nil, false
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, inputResourcePacksOptionsLimit+1))
	if err != nil || len(data) > inputResourcePacksOptionsLimit {
		return nil, false
	}
	var document any
	if json.Unmarshal(data, &document) != nil {
		return nil, false
	}
	return document, true
}

func inputResourcePackString(document any, key string) (string, bool) {
	object, ok := document.(map[string]any)
	if !ok {
		return "", false
	}
	value, ok := object[key].(string)
	return value, ok
}

func inputResourcePackFile(path string) bool {
	if path == "" || !pathtrust.IsAbs(path) {
		return false
	}
	if resourcesRejectPath(path) != nil {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0
}

func inputResourcePackSettledModel(document any, resourcesDirectory string) bool {
	if recorded, ok := inputResourcePackString(document, "settled_model"); ok && inputResourcePackFile(recorded) {
		return true
	}
	return inputResourcePackFile(filepath.Join(resourcesDirectory, "sentence-model-desktop.safetensors"))
}

func resourcesRejectPath(path string) error { return pathtrust.RejectSymlinkedComponents(path) }

func slicesContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
