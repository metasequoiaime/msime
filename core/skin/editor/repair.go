package editor

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"msime/core/base/boundedio"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/skin/catalog"
	"msime/core/skin/folder"
)

const manifestName = "skin.toml"

// AddPreview 为没有预览的包补图，并保留原始清单的其他内容。
func AddPreview(root, id string, data []byte) error {
	return folder.WithWriteLock(func() error { return addPreview(root, id, data) })
}

func addPreview(root, id string, data []byte) error {
	summary, err := catalog.Load(root, id)
	if err != nil || summary.Preview != nil ||
		(summary.DecorationTopDip > 0 && summary.DecorationWidthDip > 0 && summary.DecorationImage == nil) {
		return &Failure{Code: "candidate_skin_package"}
	}
	var extension string
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		extension = "png"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		extension = "jpg"
	default:
		return &Failure{Code: "candidate_skin_image_invalid"}
	}
	if len(data) > maxPreviewBytes {
		return &Failure{Code: "candidate_skin_too_large"}
	}
	if _, err := checkImage("preview."+extension, data, maxPackagePixels); err != nil {
		return err
	}
	packagePath := filepath.Join(root, id)
	directory, err := storage.OpenPrivateDirectory(packagePath)
	if err != nil {
		return &Failure{Code: "storage"}
	}
	defer directory.Close()
	original, err := readManifest(directory)
	if err != nil {
		return err
	}
	paths := summary.ImagePaths()
	if err := checkPackPaths(paths); err != nil {
		return err
	}
	taken := make(map[string]bool, len(paths))
	for _, path := range paths {
		taken[strings.ToLower(path)] = true
	}
	name, err := writeNewPreview(directory, packagePath, extension, data, taken, len(original))
	if err != nil {
		return err
	}
	body := strings.TrimPrefix(original, "\ufeff")
	bom := original[:len(original)-len(body)]
	manifest := bom + "preview = " + strconv.Quote(name) + "\n" + body
	if err := writeManifest(directory, root, id, original, manifest, func(updated *catalog.SkinSummary) bool {
		return updated.Preview != nil && *updated.Preview == name
	}); err != nil {
		_ = directory.RemoveFile(name)
		return err
	}
	return nil
}

func writeNewPreview(directory *storage.Directory, packagePath, extension string, data []byte, taken map[string]bool, manifestBytes int) (string, error) {
	for index := 1; index < 100; index++ {
		name := "preview." + extension
		if index > 1 {
			name = fmt.Sprintf("preview-%d.%s", index, extension)
		}
		if taken[name] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(packagePath, name)); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if manifestBytes+len("preview = \"\"\n")+len(name) > maxManifestBytes {
			return "", &Failure{Code: "candidate_skin_too_large"}
		}
		published, err := directory.WriteFileNoClobber(name, data)
		if err != nil {
			return "", &Failure{Code: "storage"}
		}
		if published {
			return name, nil
		}
	}
	return "", &Failure{Code: "storage"}
}

// AddLicense 在已有的 [license] 中补资材许可，必要时在清单末尾新增许可表。
func AddLicense(root, id, assets string) error {
	return folder.WithWriteLock(func() error { return addLicense(root, id, assets) })
}

func addLicense(root, id, assets string) error {
	assets = strings.TrimSpace(assets)
	if assets == "" || !text.IsBoundedText(assets, 120) {
		return &Failure{Code: "candidate_skin_package"}
	}
	summary, err := catalog.Load(root, id)
	if err != nil || (summary.License != nil && summary.License.Assets != nil) {
		return &Failure{Code: "candidate_skin_package"}
	}
	directory, err := storage.OpenPrivateDirectory(filepath.Join(root, id))
	if err != nil {
		return &Failure{Code: "storage"}
	}
	defer directory.Close()
	original, err := readManifest(directory)
	if err != nil {
		return err
	}
	manifest := insertAssetsLicense(original, assets)
	if len(manifest) > maxManifestBytes {
		return &Failure{Code: "candidate_skin_too_large"}
	}
	var decoded struct {
		License struct {
			Assets string `toml:"assets"`
		} `toml:"license"`
	}
	if _, err := toml.Decode(manifest, &decoded); err != nil || decoded.License.Assets != assets {
		return &Failure{Code: "candidate_skin_package"}
	}
	return writeManifest(directory, root, id, original, manifest, func(updated *catalog.SkinSummary) bool {
		return updated.License != nil && updated.License.Assets != nil && *updated.License.Assets == assets
	})
}

func insertAssetsLicense(original, assets string) string {
	line := "assets = " + strconv.Quote(assets) + "\n"
	offset := 0
	for row := range strings.SplitAfterSeq(original, "\n") {
		offset += len(row)
		tail, header := strings.CutPrefix(strings.TrimSpace(row), "[license]")
		tail = strings.TrimSpace(tail)
		if header && (tail == "" || strings.HasPrefix(tail, "#")) {
			separator := ""
			if !strings.HasSuffix(row, "\n") {
				separator = "\n"
			}
			return original[:offset] + separator + line + original[offset:]
		}
	}
	separator := ""
	if original != "" && !strings.HasSuffix(original, "\n") {
		separator = "\n"
	}
	return original + separator + "\n[license]\n" + line
}

func readManifest(directory *storage.Directory) (string, error) {
	file, err := directory.OpenFile(manifestName)
	if err != nil {
		return "", &Failure{Code: "candidate_skin_package"}
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFileWith(file, maxManifestBytes,
		func() error { return &Failure{Code: "candidate_skin_too_large"} },
		func(error) error { return &Failure{Code: "candidate_skin_package"} })
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", &Failure{Code: "candidate_skin_package"}
	}
	return string(data), nil
}

func writeManifest(directory *storage.Directory, root, id, original, manifest string, accepts func(*catalog.SkinSummary) bool) error {
	if err := directory.WriteFile(manifestName, []byte(manifest)); err != nil {
		return &Failure{Code: "storage"}
	}
	summary, err := catalog.Load(root, id)
	if err == nil && accepts(summary) {
		return nil
	}
	if err := directory.WriteFile(manifestName, []byte(original)); err != nil {
		return &Failure{Code: "storage"}
	}
	return &Failure{Code: "candidate_skin_package"}
}
