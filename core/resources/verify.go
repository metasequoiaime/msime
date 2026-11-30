package resources

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

// resourceStoreHelpcodeDirectory is where the Engine looks for its helpcode tables, relative to the resource directory (resources.rs:546-547).
const resourceStoreHelpcodeDirectory = "helpcodes"

// ResourceStore is an application-owned resource root, separate from user learning data (resources.rs:209-211). In P2 the Go port only verifies; installing, removing and staging generations stay in Rust until P3.
type ResourceStore struct {
	root string
}

// NewResourceStore returns the store rooted at root (resources.rs:331-334).
func NewResourceStore(root string) *ResourceStore {
	return &ResourceStore{root: root}
}

// Root is the directory the store was created with.
func (s *ResourceStore) Root() string {
	return s.root
}

// Verify checks that directory holds exactly the artifacts specification pins, each with its pinned length and SHA-256, and nothing else; a real helpcodes directory is let through for the Engine's helpcode tables (resources.rs:473-544). It never writes.
//
// A symbolic link on directory's path and every I/O failure are *IOError, an invalid specification is ErrInvalidManifest, an unexpected or missing entry is *ExistingGenerationError and a wrong length or digest is ErrIntegrity.
func (s *ResourceStore) Verify(directory string, specification ResourceSet) error {
	if err := storage.RejectSymlink(directory); err != nil {
		return resourceSetIOError(err)
	}
	if err := specification.Validate(); err != nil {
		return err
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return resourceSetIOError(err)
	}
	if !info.IsDir() {
		return &ExistingGenerationError{Detail: fmt.Sprintf("%s is not a directory (%s)", directory, resourceStoreDescribe(info.Mode()))}
	}
	expected := make(map[string]struct{}, len(specification.Artifacts))
	for _, artifact := range specification.Artifacts {
		expected[artifact.Name] = struct{}{}
	}
	entries, err := resourceStoreReadDir(directory)
	if err != nil {
		return resourceSetIOError(err)
	}
	count := 0
	for _, entry := range entries {
		name := entry.Name()
		if !utf8.ValidString(name) {
			return &ExistingGenerationError{Detail: fmt.Sprintf("non-UTF-8 entry in %s", directory)}
		}
		kind := entry.Type()
		// The Engine reads its helpcode tables from helpcodes/ under this same directory. They are an Engine asset rather than part of the pinned dictionary release, so a host that ships them puts them here; only the directory itself is let through, and every pinned file is still checked below.
		if name == resourceStoreHelpcodeDirectory && kind.IsDir() {
			continue
		}
		if !kind.IsRegular() {
			return &ExistingGenerationError{Detail: fmt.Sprintf("%s in %s is a %s, not a file", name, directory, resourceStoreDescribe(kind))}
		}
		if _, ok := expected[name]; !ok {
			return &ExistingGenerationError{Detail: fmt.Sprintf("%s in %s is not in the pinned resource set", name, directory)}
		}
		count++
	}
	if count != len(expected) {
		missing := make([]string, 0, len(expected))
		for name := range expected {
			// Like Rust's Path::is_file this follows a symbolic link.
			if info, err := os.Stat(pathtrust.Join(directory, name)); err != nil || !info.Mode().IsRegular() {
				missing = append(missing, name)
			}
		}
		slices.Sort(missing)
		return &ExistingGenerationError{Detail: fmt.Sprintf("%s holds %d of the %d pinned resources, missing: %s", directory, count, len(expected), strings.Join(missing, ", "))}
	}
	for _, artifact := range specification.Artifacts {
		if err := resourceStoreVerifyFile(pathtrust.Join(directory, artifact.Name), artifact); err != nil {
			return err
		}
	}
	return nil
}

// resourceStoreReadDir lists directory in the order the system returns, as Rust's fs::read_dir does (os.ReadDir would sort by name and change which entry an error names first).
func resourceStoreReadDir(directory string) ([]fs.DirEntry, error) {
	file, err := os.Open(directory)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return file.ReadDir(-1)
}

func resourceStoreVerifyFile(path string, artifact Artifact) error {
	input, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		return resourceSetIOError(err)
	}
	defer input.Close()
	return resourceStoreCopyVerified(input, io.Discard, artifact)
}

// resourceStoreCopyVerified is copy_verified (resources.rs:565-589): it copies input to output while hashing, failing with ErrIntegrity as soon as input holds more than the pinned size and at the end when it held less or hashes differently. It never asks input for more than one byte past the pinned size.
func resourceStoreCopyVerified(input io.Reader, output io.Writer, artifact Artifact) error {
	hash := sha256.New()
	remaining := artifact.Size
	buffer := make([]byte, 64*1024)
	for {
		limit := uint64(len(buffer))
		if remaining < limit {
			limit = remaining + 1
		}
		count, err := input.Read(buffer[:limit])
		if count > 0 {
			if uint64(count) > remaining {
				return ErrIntegrity
			}
			remaining -= uint64(count)
			hash.Write(buffer[:count])
			if _, err := output.Write(buffer[:count]); err != nil {
				return resourceSetIOError(err)
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return resourceSetIOError(err)
		}
	}
	if remaining != 0 || hex.EncodeToString(hash.Sum(nil)) != artifact.SHA256 {
		return ErrIntegrity
	}
	return nil
}

// resourceStoreDescribe names a file type in ExistingGeneration details (resources.rs:552-563).
func resourceStoreDescribe(mode fs.FileMode) string {
	switch {
	case mode.IsDir():
		return "directory"
	case mode&fs.ModeSymlink != 0:
		return "symlink"
	case mode.IsRegular():
		return "file"
	default:
		return "special file"
	}
}
