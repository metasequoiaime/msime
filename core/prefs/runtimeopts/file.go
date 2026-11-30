package runtimeopts

import (
	"errors"
	"fmt"
	"io/fs"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/prefs"
	"msime/core/skin/catalog"
)

// The file layer of crates/client-services/src/linux_runtime_options.rs: reads and writes of runtime-options.json through its opened parent directory.

// ReadLimit is RUNTIME_OPTIONS_READ_LIMIT (linux_runtime_options.rs:14-15): the largest document read. It is larger than Limit, so a document that outgrew the hosts through an old catalog can still be read and rewritten with a catalog that fits.
const ReadLimit uint64 = 2 << 20

// ErrInvalidData is io::ErrorKind::InvalidData of a read: the document is not JSON or not an object. The failure wraps it.
var ErrInvalidData = errors.New("runtime options are not a JSON object")

// ErrInvalidInput is io::ErrorKind::InvalidInput of the path: it has no parent or file name, or it is relative. The failure wraps it.
var ErrInvalidInput = errors.New("invalid runtime options path")

// ErrorCode is RuntimeOptionsError::code (:27-35), the code the settings pages know: runtime_options_too_large for ErrTooLarge, storage for every other failure.
func ErrorCode(err error) string {
	if errors.Is(err, ErrTooLarge) {
		return "runtime_options_too_large"
	}
	return "storage"
}

// open is open (:49-64): the document's parent directory, opened without following a symbolic link, and the file's name in it.
func open(path string) (*storage.Directory, string, error) {
	parent, hasParent := pathtrust.Parent(path)
	name, hasName := pathtrust.FileName(path)
	if !hasParent || !hasName {
		return nil, "", fmt.Errorf("%w: runtime options path has no parent or file name", ErrInvalidInput)
	}
	if !pathtrust.IsAbs(path) {
		return nil, "", fmt.Errorf("%w: runtime options path must be absolute", ErrInvalidInput)
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return nil, "", err
	}
	return directory, name, nil
}

// readAt is read_at (:66-79).
func readAt(directory *storage.Directory, name string) (map[string]any, error) {
	file, err := directory.OpenFile(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	bytes, err := boundedio.ReadBounded(file, ReadLimit)
	if err != nil {
		return nil, err
	}
	var value any
	if err := sjson.Unmarshal(bytes, &value); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidData, err)
	}
	document, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: runtime options must be an object", ErrInvalidData)
	}
	return document, nil
}

// Read is read (:81-85): the runtime options document at the absolute path, a JSON object of at most ReadLimit bytes, read without following a symbolic link. A missing file fails with an error satisfying errors.Is(err, fs.ErrNotExist).
//
// One difference from serde_json::from_slice is deliberate (core/base/sjson): a duplicate member fails to read, where serde_json keeps the last one.
func Read(path string) (map[string]any, error) {
	directory, name, err := open(path)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	return readAt(directory, name)
}

// HostPreferences is host_preferences (:87-99): the copy of preferences the hosts get, the preferences as a Value without custom_theme.keyboard.photo. The IBus and Fcitx5 hosts never draw the screen keyboard and the settings app's own keyboard reads the store, while a few hundred KiB of base64 photo would put the whole document past what the hosts read.
func HostPreferences(preferences prefs.Preferences) (map[string]any, error) {
	data, err := sjson.Marshal(preferences)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidData, err)
	}
	var host map[string]any
	if err := sjson.Unmarshal(data, &host); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidData, err)
	}
	if design, ok := member(host["custom_theme"], "keyboard").(map[string]any); ok {
		delete(design, "photo")
	}
	return host, nil
}

// Catalog is a scanned skin catalog with the root it was scanned from, the Some((root, catalog)) of sync.
type Catalog struct {
	Root  string
	Skins *catalog.SkinCatalog
}

// Sync is sync (:101-121): the preferences in the document at path replaced with preferences, every other member kept as it is on disk (another settings process or the host may have updated endpoints and resource paths), and skins, when not nil, republished beside them. It returns the document written. A document that would outgrow the hosts is not written (ErrTooLarge).
//
// The Linux hosts draw an installed skin from the catalog in this document and no other writer keeps it current, so it is published with every save; a caller that knows no skins directory passes nil and publishes no catalog.
func Sync(path string, skins *Catalog, preferences prefs.Preferences) (map[string]any, error) {
	directory, name, err := open(path)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	current, err := readAt(directory, name)
	if err != nil {
		return nil, err
	}
	host, err := HostPreferences(preferences)
	if err != nil {
		return nil, err
	}
	current["preferences"] = host
	var bytes []byte
	if skins != nil {
		bytes, err = WithSkinCatalog(current, skins.Root, skins.Skins)
	} else {
		bytes, err = Bytes(current)
	}
	if err != nil {
		return nil, err
	}
	if err := directory.WriteFile(name, bytes); err != nil {
		return nil, err
	}
	return current, nil
}

// PublishSkinCatalog is publish_skin_catalog (:123-145): skins, freshly scanned from root, written into the document at path, every other member left as it is on disk. It returns the document as it now stands, or nil before setup, when there is no document to publish into, which is not an error. A rescan that finds what was already published leaves the file alone, so the hosts watching it do not reload for nothing.
func PublishSkinCatalog(path, root string, skins *catalog.SkinCatalog) (map[string]any, error) {
	directory, name, err := open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	current, err := readAt(directory, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	bytes, changed, err := RepublishSkinCatalog(current, root, skins)
	if err != nil {
		return nil, err
	}
	if changed {
		if err := directory.WriteFile(name, bytes); err != nil {
			return nil, err
		}
	}
	return current, nil
}
