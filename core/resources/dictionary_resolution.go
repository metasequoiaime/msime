package resources

import (
	"io"
	"os"
	"path/filepath"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

// DictionaryResolution 由一次请求独占，只在该请求内复用选择与校验结果，不跨请求缓存。
type DictionaryResolution struct {
	state       string
	baseline    func() (ResourceSet, bool)
	selected    bool
	selection   *languagedictsSelection
	verified    [2]bool
	directories [2]string
	canonical   string
}

func NewDictionaryResolution(state string, baseline func() (ResourceSet, bool)) *DictionaryResolution {
	return &DictionaryResolution{state: state, baseline: baseline}
}

func (resolution *DictionaryResolution) canonicalRoot() string {
	if resolution.canonical == "" {
		resolution.canonical = resolution.state
		if canonical, err := selectedCanonicalize(resolution.state); err == nil {
			resolution.canonical = canonical
		}
	}
	return resolution.canonical
}

// UpdatedFile 只采用选择记录所属的完整已校验代次；失败在本请求内也会缓存。
func (resolution *DictionaryResolution) UpdatedFile(name string) string {
	if !resolution.selected {
		resolution.selected = true
		if baseline, ok := resolution.baseline(); ok {
			resolution.selection, _ = selectedActive(resolution.state, baseline)
		}
	}
	if resolution.selection == nil {
		return ""
	}
	for i, set := range []*ResourceSet{resolution.selection.Desktop, resolution.selection.Languages} {
		if set == nil {
			continue
		}
		for _, artifact := range set.Artifacts {
			if artifact.Name != name {
				continue
			}
			if !resolution.verified[i] {
				resolution.verified[i] = true
				if directory, ok := selectedDirectory(resolution.state, *set); ok && resolution.verify(directory, *set) {
					resolution.directories[i] = directory
				}
			}
			if resolution.directories[i] == "" {
				return ""
			}
			path := pathtrust.Join(resolution.directories[i], name)
			if pathtrust.RejectSymlinkedComponents(path) != nil {
				return ""
			}
			info, err := os.Stat(path)
			if err == nil && info.Mode().IsRegular() && uint64(info.Size()) == artifact.Size {
				return path
			}
			return ""
		}
	}
	return ""
}

func (resolution *DictionaryResolution) verify(directory string, set ResourceSet) bool {
	generation, err := set.Generation()
	if err != nil {
		return false
	}
	markerRoot := pathtrust.Join(pathtrust.Join(pathtrust.Join(resolution.state, "dictionary-updates"), "verification"), generation)
	if pathtrust.RejectSymlinkedComponents(markerRoot) != nil {
		return false
	}
	if info, err := os.Lstat(markerRoot); err == nil && !info.IsDir() || err != nil && !os.IsNotExist(err) {
		return false
	}
	markerPath := pathtrust.Join(markerRoot, readyMarkerFile)
	current, err := DescribeVerifiedMarker(directory, set)
	if err != nil {
		return false
	}
	if recorded := ReadVerifiedMarker(markerPath); current != nil && recorded != nil && current.Equal(recorded) {
		return true
	}
	if NewResourceStore(directory).Verify(directory, set) != nil {
		return false
	}
	if current != nil {
		writeDictionaryMarker(markerPath, current)
	}
	return true
}

// 校验标记写失败不影响已验证的资源，与 Rust verify_resources_once 的派生缓存一致。
func writeDictionaryMarker(path string, marker *VerifiedMarker) {
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return
	}
	parent := filepath.Dir(path)
	if ok, err := storage.CreateDirectoryAndCheck(parent); err != nil || !ok {
		return
	}
	encoded, err := sjson.Marshal(marker)
	if err != nil {
		return
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return
	}
	defer directory.Close()
	_ = directory.WriteFile(filepath.Base(path), encoded)
}

// OptionalFile 采用已验证更新，其次采用固定资源包已发布的目标文件。
func (resolution *DictionaryResolution) OptionalFile(pack, name string) string {
	if path := resolution.UpdatedFile(name); path != "" {
		return path
	}
	return InstalledDictionaryFile(resolution.state, pack, name)
}

func (resolution *DictionaryResolution) LanguageDictionaries(recorded string) LanguageDictionaries {
	find := func(name string) string {
		if path := resolution.OptionalFile("language-dictionaries", name); path != "" {
			return path
		}
		if !pathtrust.IsAbs(recorded) {
			return ""
		}
		if _, inside := pathtrust.StripPrefix(recorded, pathtrust.Join(resolution.canonicalRoot(), "dictionary-updates")); inside {
			return ""
		}
		path := pathtrust.Join(recorded, name)
		if languagedictsTrustedRegularFile(path) {
			return path
		}
		return ""
	}
	return LanguageDictionaries{Cantonese: find(LanguageDictionaryCantonese), Zhuyin: find(LanguageDictionaryZhuyin), Stroke: find(LanguageDictionaryStroke)}
}

// InstalledDictionaryFile 对应 resource_packs::installed_file，仅用于固定的词库资源包。
func InstalledDictionaryFile(state, pack, name string) string {
	if pack != "language-dictionaries" && pack != "japanese" && pack != "wubi" {
		return ""
	}
	for _, spec := range resourcePackSpecs() {
		if spec.id != pack {
			continue
		}
		member := false
		for _, artifact := range spec.set.Artifacts {
			if artifact.Name == name {
				member = true
				break
			}
		}
		if !member {
			return ""
		}
		root := pathtrust.Join(pathtrust.Join(state, "resource-packs"), pack)
		if pathtrust.RejectSymlinkedComponents(root) != nil {
			return ""
		}
		info, err := os.Lstat(root)
		if err != nil || !info.IsDir() {
			return ""
		}
		file, err := storage.OpenPrivateFileIn(pathtrust.Join(root, "msime-model.json"))
		if err != nil {
			return ""
		}
		data, err := io.ReadAll(io.LimitReader(file, resourcePackManifestLimit+1))
		file.Close()
		if err != nil || len(data) > resourcePackManifestLimit || !resourcePackManifestMatches(data, spec) {
			return ""
		}
		path := pathtrust.Join(root, name)
		info, err = os.Lstat(path)
		if err == nil && info.Mode().IsRegular() {
			return path
		}
		return ""
	}
	return ""
}
