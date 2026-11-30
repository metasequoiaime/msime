package resources

import (
	"errors"
	"io"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const (
	grammarCatalogLimit = 1024 * 1024
	grammarHeaderBytes  = 44
)

var errInvalidGrammarCatalog = errors.New("local_model_network: invalid grammar catalog")

// GrammarCatalog 是在线语法模型目录的已校验快照。字段保持私有，调用方只能使用 ParseGrammarCatalog 和 CheckGrammarUpdates。
type GrammarCatalog struct {
	version uint32
	models  []grammarCatalogModel
}

type grammarCatalogModel struct {
	id           string
	channel      string
	sourceCommit string
	artifact     Artifact
	format       string
}

type grammarCatalogWire struct {
	_       sjson.DenyUnknownFields
	Version *uint32                `json:"version"`
	Models  *[]grammarCatalogModel `json:"models"`
}

type grammarCatalogModelWire struct {
	_            sjson.DenyUnknownFields
	ID           *string   `json:"id"`
	Channel      *string   `json:"channel"`
	SourceCommit *string   `json:"source_commit"`
	Artifact     *Artifact `json:"artifact"`
	Format       *string   `json:"format"`
}

func (m *grammarCatalogModel) UnmarshalJSON(data []byte) error {
	var wire grammarCatalogModelWire
	if err := sjson.Unmarshal(data, &wire); err != nil {
		return err
	}
	switch {
	case wire.ID == nil:
		return errors.New("missing field `id`")
	case wire.Channel == nil:
		return errors.New("missing field `channel`")
	case wire.SourceCommit == nil:
		return errors.New("missing field `source_commit`")
	case wire.Artifact == nil:
		return errors.New("missing field `artifact`")
	case wire.Format == nil:
		return errors.New("missing field `format`")
	}
	*m = grammarCatalogModel{id: *wire.ID, channel: *wire.Channel, sourceCommit: *wire.SourceCommit, artifact: *wire.Artifact, format: *wire.Format}
	return nil
}

// ParseGrammarCatalog 严格解析并校验在线目录，不接受未知字段或未审过的来源地址。
func ParseGrammarCatalog(data []byte) (GrammarCatalog, error) {
	if len(data) > grammarCatalogLimit {
		return GrammarCatalog{}, errors.New("local_model_network: grammar catalog too large")
	}
	var wire grammarCatalogWire
	if err := sjson.Unmarshal(data, &wire); err != nil {
		return GrammarCatalog{}, errInvalidGrammarCatalog
	}
	if wire.Version == nil || wire.Models == nil {
		return GrammarCatalog{}, errInvalidGrammarCatalog
	}
	catalog := GrammarCatalog{version: *wire.Version, models: *wire.Models}
	if err := validateGrammarCatalog(catalog); err != nil {
		return GrammarCatalog{}, err
	}
	return catalog, nil
}

func grammarReleasePrefix(id string) string {
	switch id {
	case "wanxiang":
		return "https://github.com/amzxyz/rime-wanxiang-data/releases/download/"
	case "baguwen", "baguwen-compact":
		return "https://github.com/lotem/rime-octagram-data/releases/download/"
	default:
		return ""
	}
}

func grammarURLFromUpstream(model grammarCatalogModel) bool {
	prefix := grammarReleasePrefix(model.id)
	if prefix == "" || !strings.HasPrefix(model.artifact.URL, prefix) {
		return false
	}
	rest := strings.TrimPrefix(model.artifact.URL, prefix)
	tag, name, ok := strings.Cut(rest, "/")
	if !ok || tag == "" || tag == "." || tag == ".." || name != model.artifact.Name {
		return false
	}
	for _, r := range tag {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.", r)) {
			return false
		}
	}
	return true
}

func validateGrammarCatalog(catalog GrammarCatalog) error {
	if catalog.version != 1 || len(catalog.models) == 0 || len(catalog.models) > 9 {
		return errInvalidGrammarCatalog
	}
	seen := make(map[string]struct{}, len(catalog.models))
	for _, model := range catalog.models {
		pack, ok := grammarResourcePackSet(model.id)
		if !ok || len(pack.Artifacts) == 0 {
			return errInvalidGrammarCatalog
		}
		key := model.id + "\x00" + model.channel
		if _, exists := seen[key]; exists || (model.channel != "stable" && model.channel != "beta" && model.channel != "nightly") || model.format != "gram-v1" || !text.IsLowerHex(model.sourceCommit, 40) || !grammarURLFromUpstream(model) || !text.IsLowerHex(model.artifact.SHA256, 64) || model.artifact.Size < grammarHeaderBytes || model.artifact.Size > 2*1024*1024*1024 || model.artifact.Name != pack.Artifacts[0].Name {
			return errInvalidGrammarCatalog
		}
		seen[key] = struct{}{}
	}
	return nil
}

func grammarChannelRank(requested, channel string) (uint8, bool) {
	switch {
	case channel == "stable":
		return 1, true
	case channel == "beta" && (requested == "beta" || requested == "nightly"):
		return 2, true
	case channel == "nightly" && requested == "nightly":
		return 3, true
	default:
		return 0, false
	}
}

func selectGrammarModels(catalog GrammarCatalog, channel string) []grammarCatalogModel {
	selected := make([]grammarCatalogModel, 0, 3)
	for _, model := range catalog.models {
		rank, ok := grammarChannelRank(channel, model.channel)
		if !ok {
			continue
		}
		found := false
		for i := range selected {
			if selected[i].id != model.id {
				continue
			}
			oldRank, _ := grammarChannelRank(channel, selected[i].channel)
			if oldRank < rank {
				selected[i] = model
			}
			found = true
			break
		}
		if !found {
			selected = append(selected, model)
		}
	}
	return selected
}

// GrammarModelUpdate 是一次主动检查返回的可选更新。
type GrammarModelUpdate struct {
	Pack         string `json:"pack"`
	SourceCommit string `json:"source_commit"`
	Size         uint64 `json:"size"`
}

// CheckGrammarUpdates 比较在线目录和本地已安装清单；目录必须由调用方先在线获取并通过 ParseGrammarCatalog 校验。
func CheckGrammarUpdates(stateRoot, channel string, catalog GrammarCatalog) []GrammarModelUpdate {
	updates := make([]GrammarModelUpdate, 0, len(catalog.models))
	for _, model := range selectGrammarModels(catalog, channel) {
		_, ok := grammarResourcePackSet(model.id)
		if !ok {
			continue
		}
		packID := "grammar-model-" + model.id
		if installedGrammarSHA256(stateRoot, packID) == model.artifact.SHA256 {
			continue
		}
		updates = append(updates, GrammarModelUpdate{Pack: packID, SourceCommit: model.sourceCommit, Size: model.artifact.Size})
	}
	return updates
}

func installedGrammarSHA256(stateRoot, pack string) string {
	if storage.RejectSymlink(stateRoot) != nil {
		return ""
	}
	root := pathtrust.Join(stateRoot, "resource-packs")
	if storage.RejectSymlink(root) != nil {
		return ""
	}
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		return ""
	}
	defer directory.Close()
	packDirectory, err := directory.OpenDirectory(pack)
	if err != nil {
		return ""
	}
	defer packDirectory.Close()
	manifest, err := packDirectory.OpenFile("msime-model.json")
	if err != nil {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(manifest, 1<<20+1))
	manifest.Close()
	if err != nil || len(data) > 1<<20 {
		return ""
	}
	var value struct {
		Artifacts []struct {
			SHA256 string `json:"sha256"`
		} `json:"artifacts"`
	}
	if sjson.Unmarshal(data, &value) != nil || len(value.Artifacts) == 0 || !text.IsLowerHex(value.Artifacts[0].SHA256, 64) {
		return ""
	}
	return value.Artifacts[0].SHA256
}
