package resources

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"msime"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
)

// This file holds the resource-pack metadata and read-only inventory used by the settings host. Installation and download remain in Rust.

// packsLanguageLockPath is the language dictionaries lock, the file resource_packs.rs:27 includes as LANGUAGE_LOCK, under its path in msime.ResourceLocks.
const packsLanguageLockPath = "resources/language-dictionaries.lock.json"

// 与 Rust local_models::MAX_MANIFEST_BYTES 一致；已发布清单不能按 1 MiB 宽松读取。
const resourcePackManifestLimit = 64 * 1024

// packsLanguageDictionarySchemes are the schemes with a language dictionary of their own, LANGUAGE_DICTIONARY_SCHEMES (resource_packs.rs:361), in that order.
var packsLanguageDictionarySchemes = [3]string{"cantonese", "zhuyin", "stroke"}

var packsLanguageSchemes = sync.OnceValue(func() []string {
	data, err := fs.ReadFile(msime.ResourceLocks, packsLanguageLockPath)
	if err != nil {
		panic("resources: " + packsLanguageLockPath + " is not embedded: " + err.Error())
	}
	set, err := DecodeResourceSet(data)
	if err != nil {
		// resource_packs.rs:803-804 expects the embedded lock to parse; a lock this build cannot read is a build defect.
		panic("resources: language dictionaries lock is not valid: " + err.Error())
	}
	pinned := make(map[string]bool, len(set.Artifacts))
	for _, artifact := range set.Artifacts {
		pinned[artifact.Name] = true
	}
	var schemes []string
	for _, scheme := range packsLanguageDictionarySchemes {
		if pinned["msime-"+scheme+".db"] {
			schemes = append(schemes, scheme)
		}
	}
	return schemes
})

// LanguageDictionaryPackSchemes is ResourcePack::LanguageDictionaries.schemes() (resource_packs.rs:716-732): the schemes among cantonese, zhuyin and stroke, in that order, whose msime-<scheme>.db the embedded language dictionaries lock pins. A scheme whose dictionary is not published yet could not be installed from the pack, so the pack does not count as providing it. The result is a fresh slice.
func LanguageDictionaryPackSchemes() []string {
	return slices.Clone(packsLanguageSchemes())
}

// PackState 是设置页展示的资源包状态，对应 ResourcePackStatus.state。
type PackState string

const (
	PackMissing   PackState = "missing"
	PackInstalled PackState = "installed"
	PackOutdated  PackState = "outdated"
)

// ResourcePackImportFile 是离线导入资源包时需要用户提供的文件。
type ResourcePackImportFile struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size uint64 `json:"size"`
}

// ResourcePackStatus 是 resource_packs 的一个返回项。
type ResourcePackStatus struct {
	ID          string                   `json:"id"`
	State       PackState                `json:"state"`
	Size        uint64                   `json:"size"`
	Schemes     []string                 `json:"schemes"`
	ImportFiles []ResourcePackImportFile `json:"import_files"`
}

type resourcePackSpec struct {
	id              string
	set             ResourceSet
	schemes         []string
	importArtifacts []Artifact
	grammar         bool
}

type resourcePackLockArtifact struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   uint64 `json:"size"`
}

func (a resourcePackLockArtifact) artifact() Artifact {
	return Artifact{Name: a.Name, URL: a.URL, SHA256: a.SHA256, Size: a.Size}
}

var resourcePackSpecs = sync.OnceValue(func() []resourcePackSpec {
	read := func(path string, value any) {
		data, err := fs.ReadFile(msime.ResourceLocks, path)
		if err != nil {
			panic("resources: missing resource pack lock " + path + ": " + err.Error())
		}
		if err := json.Unmarshal(data, value); err != nil {
			panic("resources: invalid resource pack lock " + path + ": " + err.Error())
		}
	}
	set := func(path string) ResourceSet {
		data, err := fs.ReadFile(msime.ResourceLocks, path)
		if err != nil {
			panic("resources: missing resource pack lock " + path + ": " + err.Error())
		}
		result, err := DecodeResourceSet(data)
		if err != nil {
			panic("resources: invalid resource pack lock " + path + ": " + err.Error())
		}
		return result
	}
	pack := func(id string, value ResourceSet, schemes []string, importArtifacts []Artifact) resourcePackSpec {
		return resourcePackSpec{id: id, set: value, schemes: schemes, importArtifacts: importArtifacts}
	}
	desktop := set("resources/desktop-dictionary.lock.json")
	language := set("resources/language-dictionaries.lock.json")
	handwriting := struct {
		SourceCommit string                     `json:"source_commit"`
		Artifacts    []resourcePackLockArtifact `json:"artifacts"`
	}{}
	read("resources/handwriting-model.lock.json", &handwriting)
	settled := set("resources/settled-model.lock.json")
	grammar := struct {
		Models []struct {
			ID           string                     `json:"id"`
			SourceCommit string                     `json:"source_commit"`
			Artifacts    []resourcePackLockArtifact `json:"artifacts"`
		} `json:"models"`
	}{}
	read("resources/grammar-models.lock.json", &grammar)
	grammarSets := make(map[string]ResourceSet, len(grammar.Models))
	for _, model := range grammar.Models {
		artifacts := make([]Artifact, 0, len(model.Artifacts))
		for _, artifact := range model.Artifacts {
			artifacts = append(artifacts, artifact.artifact())
		}
		grammarSets[model.ID] = ResourceSet{SourceCommit: model.SourceCommit, Artifacts: artifacts}
	}
	offline := struct {
		Input struct {
			SourceRevision string `json:"source_revision"`
		} `json:"input"`
		Artifacts []resourcePackLockArtifact `json:"artifacts"`
	}{}
	read("resources/offline-glosses.lock.json", &offline)
	pronunciations := struct {
		SourceCommit string                     `json:"source_commit"`
		Built        []resourcePackLockArtifact `json:"built"`
	}{}
	read("resources/pronunciations.lock.json", &pronunciations)
	targetPronunciations := struct {
		SourceRevision string                     `json:"source_revision"`
		Built          []resourcePackLockArtifact `json:"built"`
	}{}
	read("resources/target-pronunciations.lock.json", &targetPronunciations)
	rerank := struct {
		SourceCommit string `json:"source_commit"`
		Models       []struct {
			Directory string `json:"directory"`
			Artifacts []struct {
				File   string `json:"file"`
				URL    string `json:"url"`
				SHA256 string `json:"sha256"`
				Size   uint64 `json:"size"`
			} `json:"artifacts"`
		} `json:"models"`
	}{}
	read("resources/rerank-model.lock.json", &rerank)
	var rerankSet ResourceSet
	for _, model := range rerank.Models {
		if model.Directory != "rerank-model-small" {
			continue
		}
		for _, artifact := range model.Artifacts {
			rerankSet.Artifacts = append(rerankSet.Artifacts, Artifact{Name: artifact.File, URL: artifact.URL, SHA256: artifact.SHA256, Size: artifact.Size})
		}
		rerankSet.SourceCommit = rerank.SourceCommit
	}
	localTranslation := set("resources/local-translation-model.lock.json")
	voiceRuntime := struct {
		SourceCommit string `json:"source_commit"`
		Platforms    map[string]struct {
			Name   string `json:"name"`
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
			Size   uint64 `json:"size"`
		} `json:"platforms"`
	}{}
	read("resources/voice-runtime.lock.json", &voiceRuntime)
	voiceAndroid := struct {
		ArchivePlatform string `json:"archive_platform"`
		Artifacts       []struct {
			Name   string `json:"name"`
			SHA256 string `json:"sha256"`
			Size   uint64 `json:"size"`
		} `json:"artifacts"`
	}{}
	read("resources/voice-runtime-android.lock.json", &voiceAndroid)
	voiceArchive := voiceRuntime.Platforms[voiceAndroid.ArchivePlatform]
	voiceSet := ResourceSet{SourceCommit: voiceRuntime.SourceCommit}
	for _, member := range voiceAndroid.Artifacts {
		voiceSet.Artifacts = append(voiceSet.Artifacts, Artifact{Name: member.Name, URL: voiceArchive.URL, SHA256: member.SHA256, Size: member.Size})
	}
	voiceImport := []Artifact{{Name: voiceArchive.Name, URL: voiceArchive.URL, SHA256: voiceArchive.SHA256, Size: voiceArchive.Size}}
	ocr := struct {
		SourceCommit string                    `json:"source_commit"`
		Artifact     *resourcePackLockArtifact `json:"artifact"`
	}{}
	read("resources/ocr-module-android.lock.json", &ocr)
	result := []resourcePackSpec{
		pack("japanese", desktop.Only(OnDemandJapaneseArtifacts[:]), []string{"japanese"}, desktop.Only(OnDemandJapaneseArtifacts[:]).Artifacts),
		pack("language-dictionaries", language, LanguageDictionaryPackSchemes(), language.Artifacts),
		pack("handwriting", ResourceSet{SourceCommit: handwriting.SourceCommit, Artifacts: artifacts(handwriting.Artifacts)}, nil, artifacts(handwriting.Artifacts)),
		pack("settled-model", settled, nil, settled.Artifacts),
		{id: "grammar-model-wanxiang", set: grammarSets["wanxiang"], importArtifacts: grammarSets["wanxiang"].Artifacts, grammar: true},
		{id: "grammar-model-baguwen", set: grammarSets["baguwen"], importArtifacts: grammarSets["baguwen"].Artifacts, grammar: true},
		{id: "grammar-model-baguwen-compact", set: grammarSets["baguwen-compact"], importArtifacts: grammarSets["baguwen-compact"].Artifacts, grammar: true},
		pack("offline-glosses", ResourceSet{SourceCommit: offline.Input.SourceRevision, Artifacts: artifacts(offline.Artifacts)}, nil, artifacts(offline.Artifacts)),
		pack("pronunciations", ResourceSet{SourceCommit: pronunciations.SourceCommit, Artifacts: artifacts(pronunciations.Built)}, nil, artifacts(pronunciations.Built)),
		pack("target-pronunciations", ResourceSet{SourceCommit: targetPronunciations.SourceRevision, Artifacts: artifacts(targetPronunciations.Built)}, nil, artifacts(targetPronunciations.Built)),
		{id: "voice-runtime", set: voiceSet, importArtifacts: voiceImport},
		pack("wubi", desktop.Only(OnDemandWubiArtifacts[:]), []string{"wubi"}, desktop.Only(OnDemandWubiArtifacts[:]).Artifacts),
	}
	macos := struct {
		SourceCommit string                    `json:"source_commit"`
		Archive      *resourcePackLockArtifact `json:"archive"`
		Artifacts    []struct {
			Name   string `json:"name"`
			SHA256 string `json:"sha256"`
			Size   uint64 `json:"size"`
		} `json:"artifacts"`
	}{}
	read("resources/voice-runtime-macos.lock.json", &macos)
	if macos.Archive != nil && len(macos.Artifacts) != 0 {
		members := make([]Artifact, 0, len(macos.Artifacts))
		for _, member := range macos.Artifacts {
			members = append(members, Artifact{Name: member.Name, URL: macos.Archive.URL, SHA256: member.SHA256, Size: member.Size})
		}
		result = append(result, resourcePackSpec{id: "voice-runtime-macos", set: ResourceSet{SourceCommit: macos.SourceCommit, Artifacts: members}, importArtifacts: []Artifact{macos.Archive.artifact()}})
	}
	if ocr.Artifact != nil {
		artifact := ocr.Artifact.artifact()
		result = append(result, pack("ocr-module-android", ResourceSet{SourceCommit: ocr.SourceCommit, Artifacts: []Artifact{artifact}}, nil, []Artifact{artifact}))
	}
	result = append(result,
		pack("rerank-model-small", rerankSet, nil, rerankSet.Artifacts),
		pack("local-translation", localTranslation, nil, localTranslation.Artifacts),
	)
	return result
})

func artifacts(values []resourcePackLockArtifact) []Artifact {
	result := make([]Artifact, 0, len(values))
	for _, value := range values {
		result = append(result, value.artifact())
	}
	return result
}

// ResourcePackStatuses 返回与 Rust provider 相同的已发布资源包清单。
func ResourcePackStatuses(stateRoot string) []ResourcePackStatus {
	result := make([]ResourcePackStatus, 0, len(resourcePackSpecs()))
	for _, spec := range resourcePackSpecs() {
		schemes := slices.Clone(spec.schemes)
		if schemes == nil {
			schemes = []string{}
		}
		status := ResourcePackStatus{ID: spec.id, State: PackMissing, Schemes: schemes, ImportFiles: resourcePackImportFiles(spec.importArtifacts)}
		status.Size = 0
		for _, artifact := range spec.importArtifacts {
			status.Size += artifact.Size
		}
		if resourcePackInstalled(stateRoot, spec) {
			status.State = PackInstalled
		} else if resourcePackManifestPresent(stateRoot, spec.id) {
			status.State = PackOutdated
		}
		result = append(result, status)
	}
	return result
}

func resourcePackImportFiles(values []Artifact) []ResourcePackImportFile {
	result := make([]ResourcePackImportFile, 0, len(values))
	for _, value := range values {
		result = append(result, ResourcePackImportFile{Name: value.Name, URL: value.URL, Size: value.Size})
	}
	return result
}

func resourcePackManifestPresent(stateRoot, id string) bool {
	if storage.RejectSymlink(stateRoot) != nil {
		return false
	}
	root := pathtrust.Join(stateRoot, "resource-packs")
	if storage.RejectSymlink(root) != nil {
		return false
	}
	path := pathtrust.Join(pathtrust.Join(stateRoot, "resource-packs"), id)
	directory, err := os.Lstat(path)
	if err != nil || !directory.IsDir() || directory.Mode()&os.ModeSymlink != 0 {
		return false
	}
	info, err := os.Lstat(pathtrust.Join(path, "msime-model.json"))
	return err == nil && info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0
}

func resourcePackInstalled(stateRoot string, spec resourcePackSpec) bool {
	if storage.RejectSymlink(stateRoot) != nil {
		return false
	}
	root := pathtrust.Join(stateRoot, "resource-packs")
	if storage.RejectSymlink(root) != nil {
		return false
	}
	directory, err := storage.OpenPrivateDirectory(root)
	if errors.Is(err, fs.ErrNotExist) || err != nil {
		return false
	}
	defer directory.Close()
	packDirectory, err := directory.OpenDirectory(spec.id)
	if err != nil {
		return false
	}
	defer packDirectory.Close()
	manifest, err := packDirectory.OpenFile("msime-model.json")
	if err != nil {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(manifest, resourcePackManifestLimit+1))
	manifest.Close()
	if err != nil || len(data) > resourcePackManifestLimit || !resourcePackManifestMatches(data, spec) {
		return false
	}
	for _, artifact := range spec.set.Artifacts {
		file, err := packDirectory.OpenFile(artifact.Name)
		if err != nil {
			return false
		}
		file.Close()
	}
	return true
}

func resourcePackManifestMatches(data []byte, spec resourcePackSpec) bool {
	var manifest struct {
		Pack      string `json:"pack"`
		Artifacts []struct {
			Name   string `json:"name"`
			SHA256 string `json:"sha256"`
			Size   uint64 `json:"size"`
		} `json:"artifacts"`
	}
	if json.Unmarshal(data, &manifest) != nil || manifest.Pack != spec.id {
		return false
	}
	if spec.grammar {
		return len(manifest.Artifacts) == 1 && manifest.Artifacts[0].Name == spec.set.Artifacts[0].Name && text.IsLowerHex(manifest.Artifacts[0].SHA256, 64) && manifest.Artifacts[0].Size >= 44
	}
	installed := make([]string, 0, len(manifest.Artifacts))
	for _, artifact := range manifest.Artifacts {
		installed = append(installed, artifact.Name+"\x00"+strings.ToLower(artifact.SHA256)+"\x00"+strconv.FormatUint(artifact.Size, 10))
	}
	expected := make([]string, 0, len(spec.set.Artifacts))
	for _, artifact := range spec.set.Artifacts {
		expected = append(expected, artifact.Name+"\x00"+strings.ToLower(artifact.SHA256)+"\x00"+strconv.FormatUint(artifact.Size, 10))
	}
	sort.Strings(installed)
	sort.Strings(expected)
	return slices.Equal(installed, expected)
}
