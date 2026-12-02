package resources

import (
	"io/fs"
	"sync"

	"msime"
	"msime/core/base/sjson"
)

// KnownResourcePack 报告编译期资源包清单是否认识这个已固定的包 ID。
// 返回 true 不代表 Go 已能处理其锁格式，归档、嵌套锁和语法模型仍可由 Rust owner 处理。
func KnownResourcePack(id string) bool {
	for _, spec := range resourcePackSpecs() {
		if spec.id == id {
			return true
		}
	}
	return false
}

// ResourcePackSet 返回 Go ResourceSet 已能表达的资源包锁。固定语法模型和普通直接锁格式共用同一份导入、校验和发布流程。
func ResourcePackSet(id string) (ResourceSet, bool) {
	set, ok := resourcePackSets()[id]
	if !ok {
		return ResourceSet{}, false
	}
	return set.resourceSetClone(), true
}

// ResourcePackVerificationSet 返回验证已发布目录所需的固定成员清单。
// 归档包的安装仍由 Rust 解包，但发布后的成员可以按同一份锁在 Go 中核对。
func ResourcePackVerificationSet(id string) (ResourceSet, bool) {
	for _, spec := range resourcePackSpecs() {
		if spec.id == id && len(spec.set.Artifacts) != 0 {
			return spec.set.resourceSetClone(), true
		}
	}
	return ResourcePackSet(id)
}

// grammarResourcePackSet 返回语法目录校验使用的固定语法模型锁。
func grammarResourcePackSet(id string) (ResourceSet, bool) {
	packID := "grammar-model-" + id
	set, ok := ResourcePackSet(packID)
	return set, ok
}

var resourcePackSets = sync.OnceValue(func() map[string]ResourceSet {
	read := func(path string) []byte {
		data, err := fs.ReadFile(msime.ResourceLocks, path)
		if err != nil {
			panic("resources: missing resource pack lock " + path + ": " + err.Error())
		}
		return data
	}
	decode := func(path string) ResourceSet {
		set, err := DecodeResourceSet(read(path))
		if err != nil {
			panic("resources: invalid resource pack lock " + path + ": " + err.Error())
		}
		return set
	}
	decodePackLock := func(path string) ResourceSet {
		var lock struct {
			SourceCommit string     `json:"source_commit"`
			Artifacts    []Artifact `json:"artifacts"`
		}
		if err := sjson.Unmarshal(read(path), &lock); err != nil {
			panic("resources: invalid resource pack lock " + path + ": " + err.Error())
		}
		set := ResourceSet{SourceCommit: lock.SourceCommit, Artifacts: lock.Artifacts}
		if err := set.Validate(); err != nil {
			panic("resources: invalid resource pack set " + path + ": " + err.Error())
		}
		return set
	}
	decodeBuiltLock := func(path, sourceCommitPath string) ResourceSet {
		var lock struct {
			SourceCommit   string `json:"source_commit"`
			SourceRevision string `json:"source_revision"`
			Input          struct {
				SourceRevision string `json:"source_revision"`
			} `json:"input"`
			Artifacts []Artifact `json:"artifacts"`
			Built     []Artifact `json:"built"`
		}
		if err := sjson.Unmarshal(read(path), &lock); err != nil {
			panic("resources: invalid resource pack lock " + path + ": " + err.Error())
		}
		sourceCommit := lock.SourceCommit
		if sourceCommitPath == "input" {
			sourceCommit = lock.Input.SourceRevision
			if sourceCommit == "" {
				sourceCommit = lock.SourceRevision
			}
		}
		artifacts := lock.Artifacts
		if len(lock.Built) != 0 {
			artifacts = lock.Built
		}
		set := ResourceSet{SourceCommit: sourceCommit, Artifacts: artifacts}
		if err := set.Validate(); err != nil {
			panic("resources: invalid resource pack set " + path + ": " + err.Error())
		}
		return set
	}
	decodeRerank := func(path string) ResourceSet {
		var lock struct {
			SourceCommit string `json:"source_commit"`
			Models       []struct {
				Directory string `json:"directory"`
				Artifacts []struct {
					Name   string `json:"name"`
					URL    string `json:"url"`
					SHA256 string `json:"sha256"`
					Size   uint64 `json:"size"`
				} `json:"artifacts"`
			} `json:"models"`
		}
		if err := sjson.Unmarshal(read(path), &lock); err != nil {
			panic("resources: invalid resource pack lock " + path + ": " + err.Error())
		}
		for _, model := range lock.Models {
			if model.Directory == "rerank-model-small" {
				artifacts := make([]Artifact, 0, len(model.Artifacts))
				for _, artifact := range model.Artifacts {
					artifacts = append(artifacts, Artifact{Name: artifact.Name, URL: artifact.URL, SHA256: artifact.SHA256, Size: artifact.Size})
				}
				set := ResourceSet{SourceCommit: lock.SourceCommit, Artifacts: artifacts}
				if err := set.Validate(); err != nil {
					panic("resources: invalid resource pack set " + path + ": " + err.Error())
				}
				return set
			}
		}
		panic("resources: rerank-model-small is missing from " + path)
	}
	desktop := decode("resources/desktop-dictionary.lock.json")
	sets := map[string]ResourceSet{
		"japanese":              desktop.Only(OnDemandJapaneseArtifacts[:]),
		"wubi":                  desktop.Only(OnDemandWubiArtifacts[:]),
		"language-dictionaries": decode("resources/language-dictionaries.lock.json"),
		"handwriting":           decodePackLock("resources/handwriting-model.lock.json"),
		"settled-model":         decode("resources/settled-model.lock.json"),
		"local-translation":     decode("resources/local-translation-model.lock.json"),
		"offline-glosses":       decodeBuiltLock("resources/offline-glosses.lock.json", "input"),
		"pronunciations":        decodeBuiltLock("resources/pronunciations.lock.json", "source_commit"),
		"target-pronunciations": decodeBuiltLock("resources/target-pronunciations.lock.json", "input"),
		"rerank-model-small":    decodeRerank("resources/rerank-model.lock.json"),
	}
	for _, spec := range resourcePackSpecs() {
		if spec.grammar || spec.id == "ocr-module-android" {
			sets[spec.id] = spec.set.resourceSetClone()
		}
	}
	return sets
})
