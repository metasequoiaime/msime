package voice

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// 本地识别模型目录清单与 Rust 的 local_models 模块共用同一份锁定数据。
//
//go:embed data/local-asr-models.json
var localModelsCatalogJSON []byte

type localModelsCatalog struct {
	Models  []localModelCatalogEntry `json:"models"`
	Exclude []string                 `json:"exclude"`
}

type localModelCatalogEntry struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Default     bool              `json:"default"`
	Streaming   bool              `json:"streaming"`
	Languages   []string          `json:"languages"`
	Archive     localModelArchive `json:"archive"`
	Extra       []localModelExtra `json:"extra"`
	Files       map[string]string `json:"files"`
	Hotwords    string            `json:"hotwords"`
	Installed   uint64            `json:"installed_size"`
	Memory      string            `json:"memory"`
	DesktopOnly bool              `json:"desktop_only"`
	License     localModelLicense `json:"license"`
	manifest    json.RawMessage
}

type localModelArchive struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   uint64 `json:"size"`
	Root   string `json:"root"`
}

type localModelExtra struct {
	Name     string  `json:"name"`
	URL      *string `json:"url"`
	Resource *string `json:"resource"`
	SHA256   string  `json:"sha256"`
	Size     uint64  `json:"size"`
}

type localModelLicense struct {
	SPDX   string  `json:"spdx"`
	Source string  `json:"source"`
	Terms  *string `json:"terms"`
	Notice string  `json:"notice"`
}

// LocalModelImportFile 是用户自行下载模型时需要提供的文件。
type LocalModelImportFile struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size uint64 `json:"size"`
}

// LocalModelStatus 是语音设置页显示的一条本地模型状态。
type LocalModelStatus struct {
	ID            string                 `json:"id"`
	Title         string                 `json:"title"`
	Description   string                 `json:"description"`
	Languages     []string               `json:"languages"`
	Streaming     bool                   `json:"streaming"`
	Default       bool                   `json:"default"`
	DesktopOnly   bool                   `json:"desktop_only"`
	Installed     bool                   `json:"installed"`
	Path          string                 `json:"path"`
	InstalledSize uint64                 `json:"installed_size"`
	ArchiveSize   uint64                 `json:"archive_size"`
	Memory        uint64                 `json:"memory"`
	LicenseSPDX   string                 `json:"license_spdx"`
	LicenseSource string                 `json:"license_source"`
	LicenseTerms  string                 `json:"license_terms"`
	LicenseNotice string                 `json:"license_notice"`
	Hotwords      string                 `json:"hotwords"`
	ImportFiles   []LocalModelImportFile `json:"import_files"`
}

var (
	// ErrLocalModelUnknown 表示请求的 id 不在编译期固定的模型清单中。
	ErrLocalModelUnknown = errors.New("local_model_unknown")
	// ErrLocalModelInvalidRoot 表示模型根目录不是可信的绝对目录。
	ErrLocalModelInvalidRoot = errors.New("local_model_invalid_root")
	// ErrLocalModelInstallRunning 表示同一模型根目录的安装或删除正在进行。
	ErrLocalModelInstallRunning = errors.New("local_model_install_running")
)

var localModelsCatalogValue = func() localModelsCatalog {
	var catalog localModelsCatalog
	if err := json.Unmarshal(localModelsCatalogJSON, &catalog); err != nil {
		panic("embedded local model catalog is invalid: " + err.Error())
	}
	var raw struct {
		Models []json.RawMessage `json:"models"`
	}
	if err := json.Unmarshal(localModelsCatalogJSON, &raw); err != nil || len(raw.Models) != len(catalog.Models) {
		panic("embedded local model catalog has invalid model manifests")
	}
	for index := range catalog.Models {
		catalog.Models[index].manifest = append(json.RawMessage(nil), raw.Models[index]...)
	}
	return catalog
}()

// LocalModelDefaultID 返回清单标记的默认模型；没有标记时返回第一条。
func LocalModelDefaultID() string {
	for _, model := range localModelsCatalogValue.Models {
		if model.Default {
			return model.ID
		}
	}
	if len(localModelsCatalogValue.Models) > 0 {
		return localModelsCatalogValue.Models[0].ID
	}
	return ""
}

// ListLocalModels 返回清单中的全部模型，以及根目录下的安装标记状态。
func ListLocalModels(root string) ([]LocalModelStatus, bool) {
	rootValid := localModelsRootValid(root)
	models := make([]LocalModelStatus, 0, len(localModelsCatalogValue.Models))
	for _, model := range localModelsCatalogValue.Models {
		path := filepath.Join(root, model.ID)
		models = append(models, LocalModelStatus{
			ID:            model.ID,
			Title:         model.Title,
			Description:   model.Description,
			Languages:     append([]string(nil), model.Languages...),
			Streaming:     model.Streaming,
			Default:       model.Default,
			DesktopOnly:   model.DesktopOnly,
			Installed:     rootValid && localModelInstalled(path),
			Path:          path,
			InstalledSize: model.Installed,
			ArchiveSize:   model.Archive.Size,
			Memory:        localModelMemoryBytes(model.Memory),
			LicenseSPDX:   model.License.SPDX,
			LicenseSource: model.License.Source,
			LicenseTerms:  optionalLocalModelString(model.License.Terms),
			LicenseNotice: model.License.Notice,
			Hotwords:      model.Hotwords,
			ImportFiles:   localModelImportFiles(model),
		})
	}
	return models, rootValid
}

func localModelImportFiles(model localModelCatalogEntry) []LocalModelImportFile {
	files := []LocalModelImportFile{{Name: model.Archive.Name, URL: model.Archive.URL, Size: model.Archive.Size}}
	for _, extra := range model.Extra {
		if extra.URL != nil {
			files = append(files, LocalModelImportFile{Name: extra.Name, URL: *extra.URL, Size: extra.Size})
		}
	}
	return files
}

func localModelMemoryBytes(text string) uint64 {
	start := strings.IndexFunc(text, func(r rune) bool { return r >= '0' && r <= '9' })
	if start < 0 {
		return 0
	}
	rest := text[start:]
	end := strings.IndexFunc(rest, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
	if end < 0 {
		end = len(rest)
	}
	value, err := strconvParseFloat(rest[:end])
	if err != nil {
		return 0
	}
	unit := strings.TrimSpace(strings.ToUpper(rest[end:]))
	scale := 1.0
	if strings.HasPrefix(unit, "GB") || strings.HasPrefix(unit, "G") {
		scale = 1e9
	} else if strings.HasPrefix(unit, "MB") || strings.HasPrefix(unit, "M") {
		scale = 1e6
	}
	return uint64(math.Round(value * scale))
}

func strconvParseFloat(value string) (float64, error) {
	return strconv.ParseFloat(value, 64)
}

func optionalLocalModelString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func localModelsRootValid(root string) bool {
	if root == "" || len(root) > 4096 || !pathtrust.IsAbs(root) || pathtrust.RejectSymlinkedComponents(root) != nil {
		return false
	}
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return true
	}
	return err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0
}

func localModelInstalled(path string) bool {
	model, err := os.Lstat(path)
	if err != nil || !model.IsDir() || model.Mode()&os.ModeSymlink != 0 {
		return false
	}
	manifest, err := os.Lstat(filepath.Join(path, "msime-model.json"))
	return err == nil && manifest.Mode().IsRegular() && manifest.Mode()&os.ModeSymlink == 0
}

// RemoveLocalModel 删除清单中的一个已安装模型。先持有与 Rust 安装器相同的目录锁，
// 再把目标整体改名到隐藏的旧目录，最后递归删除，避免中途终止留下带发布清单的残缺目录。
func RemoveLocalModel(root, id string) error {
	if !localModelKnown(id) {
		return ErrLocalModelUnknown
	}
	if !localModelsRootValid(root) {
		return ErrLocalModelInvalidRoot
	}
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return fmt.Errorf("local_model_io: %w", err)
	}
	directory, err := storage.OpenPrivateDirectory(root)
	if err != nil {
		return fmt.Errorf("local_model_io: %w", err)
	}
	defer directory.Close()
	lockFile, err := directory.OpenLockFile(".models.lock")
	if err != nil {
		return fmt.Errorf("local_model_io: %w", err)
	}
	lock, err := filelock.TryExclusiveWithGrace(lockFile)
	if err != nil {
		return fmt.Errorf("local_model_io: %w", err)
	}
	if lock == nil {
		return ErrLocalModelInstallRunning
	}
	defer lock.Release()

	removeLocalModelLeftovers(directory, id)
	if _, err := os.Lstat(filepath.Join(root, id)); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return fmt.Errorf("local_model_io: %w", err)
	}
	aside, err := localModelAsideName(id)
	if err != nil {
		return fmt.Errorf("local_model_io: %w", err)
	}
	if err := storage.Rename(directory, id, directory, aside); err != nil {
		return fmt.Errorf("local_model_io: %w", err)
	}
	if err := directory.RemoveTree(aside); err != nil {
		return fmt.Errorf("local_model_io: %w", err)
	}
	return nil
}

func localModelKnown(id string) bool {
	for _, model := range localModelsCatalogValue.Models {
		if model.ID == id {
			return true
		}
	}
	return false
}

func localModelAsideName(id string) (string, error) {
	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf(".old-%s-%x", id, suffix), nil
}

func removeLocalModelLeftovers(directory *storage.Directory, id string) {
	names, err := directory.ReadNames()
	if err != nil {
		return
	}
	stagingPrefix := ".staging-" + id + "-"
	oldPrefix := ".old-" + id + "-"
	for _, name := range names {
		if strings.HasPrefix(name, stagingPrefix) {
			restoreLocalModelAdoption(directory.Name(), name)
		}
		if strings.HasPrefix(name, stagingPrefix) || strings.HasPrefix(name, oldPrefix) {
			_ = directory.RemoveTree(name)
		}
	}
}
