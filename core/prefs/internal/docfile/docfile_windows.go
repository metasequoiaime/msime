package docfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"msime/core/base/storage"
)

// isReadOnlyFileSystem is std::io::ErrorKind::ReadOnlyFilesystem on Windows: ERROR_WRITE_PROTECT.
func isReadOnlyFileSystem(err error) bool {
	return errors.Is(err, windows.ERROR_WRITE_PROTECT)
}

// replaceDocument is the non-Unix half of atomic_write (preferences.rs:5892-5899): a NamedTempFile in the directory, named .tmp followed by random characters so an abandoned one is swept like Rust's, is written, synced and moved over the document with storage.PersistReplacing, which waits out a reader that briefly holds the document open. The temporary file is removed when anything fails, as dropping the NamedTempFile does.
func replaceDocument(directory, path string, contents []byte) error {
	temporary, err := os.CreateTemp(directory, stagedWritePrefix+"*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	_, err = temporary.Write(contents)
	if err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = storage.PersistReplacing(name, path)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

// sweepStaleTemporaries is the non-Unix sweep (preferences.rs:5960-5992): the directory is listed by path and an entry's own metadata, not that of a link's target, decides whether it is a regular file old enough to remove.
func sweepStaleTemporaries(directory string, now time.Time) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), stagedWritePrefix) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if isAbandoned(info.ModTime(), now) {
			os.Remove(filepath.Join(directory, entry.Name()))
		}
	}
}
