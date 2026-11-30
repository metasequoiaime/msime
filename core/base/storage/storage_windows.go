package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"msime/core/base/pathtrust"
)

var privateFileCounter atomic.Uint64

// Directory on Windows has no openat family to bind to: it records the path that was checked to be a real directory (not a symbolic link or junction), and files are opened by name below it, as the Rust crate's non-Unix PrivateDirectory does.
type Directory struct {
	path string
}

// OpenPrivateDirectory checks that path itself is a real directory and not a link to one.
func OpenPrivateDirectory(path string) (*Directory, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, &fs.PathError{Op: "open", Path: path, Err: ErrNotDirectory}
	}
	return &Directory{path: path}, nil
}

// Close does nothing on Windows; it exists so that callers need not tell the platforms apart.
func (d *Directory) Close() error {
	return nil
}

// Name is the directory's path.
func (d *Directory) Name() string {
	return d.path
}

// Clone returns another Directory for the same path.
func (d *Directory) Clone() (*Directory, error) {
	return &Directory{path: d.path}, nil
}

// Stat describes the directory.
func (d *Directory) Stat() (fs.FileInfo, error) {
	return os.Stat(d.path)
}

// Sync does nothing: Windows has no call that syncs a directory.
func (d *Directory) Sync() error {
	return nil
}

func (d *Directory) join(name string) string {
	return filepath.Join(d.path, name)
}

// OpenDirectory checks that name below this directory is a real directory.
func (d *Directory) OpenDirectory(name string) (*Directory, error) {
	return OpenPrivateDirectory(d.join(name))
}

// OpenFile opens the regular file name read-only, refusing a link and a file with several hard links.
func (d *Directory) OpenFile(name string) (*os.File, error) {
	path := d.join(name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, &fs.PathError{Op: "open", Path: path, Err: errors.New("private input is not a regular file")}
	}
	return OpenPrivateFile(path)
}

// OpenLockFile opens or creates the lock file name, see OpenPrivateLockFile.
func (d *Directory) OpenLockFile(name string) (*os.File, error) {
	return OpenPrivateLockFile(d.join(name))
}

// ReadNames lists the directory's entries.
func (d *Directory) ReadNames() ([]string, error) {
	entries, err := os.ReadDir(d.path)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names, nil
}

// CreateDirectory creates the directory name.
func (d *Directory) CreateDirectory(name string) error {
	return os.Mkdir(d.join(name), 0o700)
}

// RemoveDirectory removes the empty directory name.
func (d *Directory) RemoveDirectory(name string) error {
	return pathCall("rmdir", d.join(name), syscall.RemoveDirectory)
}

// RemoveFile removes the file name.
func (d *Directory) RemoveFile(name string) error {
	return pathCall("remove", d.join(name), syscall.DeleteFile)
}

// RemoveTree removes the file or directory tree name; links are removed, not followed.
func (d *Directory) RemoveTree(name string) error {
	return os.RemoveAll(d.join(name))
}

// Rename moves fromName in from to toName in to, replacing what is there.
func Rename(from *Directory, fromName string, to *Directory, toName string) error {
	return os.Rename(from.join(fromName), to.join(toName))
}

// WriteFile replaces the file name with a temporary file written, synced and then moved over it, see PersistReplacing.
func (d *Directory) WriteFile(name string, contents []byte) error {
	return replacePrivateFile(d.join(name), contents, nil)
}

// WriteFileWithMode is WriteFile that sets mode (only its write bit means anything on Windows) on the new file.
func (d *Directory) WriteFileWithMode(name string, contents []byte, mode fs.FileMode) error {
	return replacePrivateFile(d.join(name), contents, &mode)
}

// WriteFileNoClobber publishes name only if nothing is there yet, moving the temporary file without MOVEFILE_REPLACE_EXISTING; it reports false when another writer published first.
func (d *Directory) WriteFileNoClobber(name string, contents []byte) (bool, error) {
	_, err := d.publish(name, func(file *os.File) error {
		_, err := file.Write(contents)
		return err
	}, true)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	return err == nil, err
}

// WriteFileWith streams a file into a temporary file in this directory, then syncs it and moves it over name. It returns the size written.
func (d *Directory) WriteFileWith(name string, write func(*os.File) error) (int64, error) {
	return d.publish(name, write, false)
}

// WriteFileNoClobberWith is WriteFileWith that publishes only if nothing is at name yet; when something is, the error satisfies errors.Is(err, fs.ErrExist).
func (d *Directory) WriteFileNoClobberWith(name string, write func(*os.File) error) (int64, error) {
	return d.publish(name, write, true)
}

func temporaryName() string {
	return ".msime-private-" + strconv.Itoa(os.Getpid()) + "-" + strconv.FormatUint(privateFileCounter.Add(1)-1, 10)
}

func (d *Directory) publish(name string, write func(*os.File) error, noReplace bool) (int64, error) {
	temporary := d.join(temporaryName())
	file, err := openWindows(temporary, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.CREATE_NEW)
	if err != nil {
		return 0, err
	}
	var size int64
	err = write(file)
	if err == nil {
		var info fs.FileInfo
		if info, err = file.Stat(); err == nil {
			size = info.Size()
			err = file.Sync()
		}
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		if noReplace {
			err = moveNoReplace(temporary, d.join(name))
		} else {
			err = PersistReplacing(temporary, d.join(name))
		}
	}
	if err != nil {
		os.Remove(temporary)
		return 0, err
	}
	return size, nil
}

func moveNoReplace(from, to string) error {
	fromPtr, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	toPtr, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(fromPtr, toPtr, 0); err != nil {
		return &os.LinkError{Op: "move", Old: from, New: to, Err: err}
	}
	return nil
}

// StagedFile is a temporary file in a directory that is published under its final name later.
type StagedFile struct {
	directory *Directory
	path      string
	file      *os.File
}

// NewStagedFile creates a temporary file in directory.
func NewStagedFile(directory *Directory) (*StagedFile, error) {
	path := directory.join(temporaryName())
	file, err := openWindows(path, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.CREATE_NEW)
	if err != nil {
		return nil, err
	}
	return &StagedFile{directory: directory, path: path, file: file}, nil
}

// File is the staged file to write. It is closed by Persist or Discard.
func (s *StagedFile) File() *os.File {
	return s.file
}

// Directory is the directory the file is staged in.
func (s *StagedFile) Directory() *Directory {
	return s.directory
}

// Persist syncs the staged file and moves it over name in its directory. The StagedFile is finished afterwards whatever the outcome; on failure the temporary file is removed.
func (s *StagedFile) Persist(name string) error {
	defer s.Discard()
	err := s.file.Sync()
	if closeErr := s.file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return PersistReplacing(s.path, s.directory.join(name))
}

// Discard closes and removes the staged file unless it was published; it may be called more than once.
func (s *StagedFile) Discard() {
	if s.path == "" {
		return
	}
	s.file.Close()
	os.Remove(s.path)
	s.path = ""
}

// StagingDirectory is a staging directory removed with everything in it when it is closed, if Create made it.
type StagingDirectory struct {
	path    string
	created bool
}

// NewStagingDirectory prepares the staging directory path; nothing is created before Create.
func NewStagingDirectory(path string) (*StagingDirectory, error) {
	return &StagingDirectory{path: path}, nil
}

// Path is the staging directory's path.
func (s *StagingDirectory) Path() string {
	return s.path
}

// Create creates the staging directory. An existing directory is an error and is left alone.
func (s *StagingDirectory) Create() error {
	if err := os.Mkdir(s.path, 0o700); err != nil {
		return err
	}
	s.created = true
	return nil
}

// OpenDirectory opens the staging directory.
func (s *StagingDirectory) OpenDirectory() (*Directory, error) {
	return OpenPrivateDirectory(s.path)
}

// CreateChild creates the directory name inside the staging directory.
func (s *StagingDirectory) CreateChild(name string) error {
	return os.Mkdir(filepath.Join(s.path, name), 0o700)
}

// OpenChild opens the directory name inside the staging directory.
func (s *StagingDirectory) OpenChild(name string) (*Directory, error) {
	return OpenPrivateDirectory(filepath.Join(s.path, name))
}

// Close removes the staging directory and everything in it if Create made it.
func (s *StagingDirectory) Close() error {
	if !s.created {
		return nil
	}
	s.created = false
	return os.RemoveAll(s.path)
}

// OpenPrivateFileIn opens a regular file by path; Windows has no directory-bound open, see OpenPrivateFile.
func OpenPrivateFileIn(path string) (*os.File, error) {
	return OpenPrivateFile(path)
}

// ReplacePrivateFile replaces a private file: its directory path must hold no symbolic link, and the contents go to a temporary file there that is synced and moved over path (PersistReplacing).
func ReplacePrivateFile(path string, contents []byte) error {
	return replacePrivateFile(path, contents, nil)
}

// ReplacePrivateFileWithMode is ReplacePrivateFile that sets mode on the new file before it is published.
func ReplacePrivateFileWithMode(path string, contents []byte, mode fs.FileMode) error {
	return replacePrivateFile(path, contents, &mode)
}

func replacePrivateFile(path string, contents []byte, mode *fs.FileMode) error {
	parent, ok := pathtrust.Parent(path)
	if !ok {
		parent = "."
	}
	name, ok := pathtrust.FileName(path)
	if !ok {
		return &fs.PathError{Op: "open", Path: path, Err: ErrNoName}
	}
	if err := RejectSymlink(parent); err != nil {
		return err
	}
	_, err := (&Directory{path: parent}).publish(name, func(file *os.File) error {
		if _, err := file.Write(contents); err != nil {
			return err
		}
		if mode != nil {
			return file.Chmod(*mode)
		}
		return nil
	}, false)
	return err
}

// RemovePrivateFile removes the file at path.
func RemovePrivateFile(path string) error {
	return pathCall("remove", path, syscall.DeleteFile)
}

// PersistReplacing moves the finished temporary file over path. When the move fails because another process briefly holds the target open (antivirus, backup and sync tools and the search indexer often open a file for a few milliseconds), it waits and retries for about a second (replaceRetryDelays); other errors are returned at once.
//
// MoveFileEx(MOVEFILE_REPLACE_EXISTING) fails with access denied (5) or a sharing violation (32) while any process has the target open, whether or not it shares delete access. The save itself was fine, yet without the retry it failed, the settings page read back the old value and the user's change was lost. While retrying the temporary file stays where it is, so the target always holds either the old contents or the whole new ones. When the move still fails, the temporary file is left for the caller to remove. A caller holding its storage lock waits inside the lock, so readers of that lock wait at most this second longer and never read a writer that slipped in.
func PersistReplacing(temporary, path string) error {
	return retryTransientReplace(func() error { return os.Rename(temporary, path) }, time.Sleep)
}

// OpenPrivateFile opens a regular file read-only without following a final link (FILE_FLAG_OPEN_REPARSE_POINT), refusing a file with several hard links: Windows directories have no owner and mode bits to trust.
func OpenPrivateFile(path string) (*os.File, error) {
	file, err := openWindows(path, windows.GENERIC_READ, windows.OPEN_EXISTING)
	if err != nil {
		return nil, err
	}
	regular, links, err := regularAndLinks(file)
	if err == nil && (!regular || links != 1) {
		err = &fs.PathError{Op: "open", Path: path, Err: ErrNotRegular}
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// CreatePrivateFile creates a new file for writing without following a final link; the caller decides when to write and sync it.
func CreatePrivateFile(path string) (*os.File, error) {
	return openWindows(path, windows.GENERIC_WRITE, windows.CREATE_NEW)
}

// OpenPrivateReadWriteFile opens or creates a resumable file for reading and writing without following a final link, and refuses anything but a regular file.
func OpenPrivateReadWriteFile(path string) (*os.File, error) {
	file, err := openWindows(path, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.OPEN_ALWAYS)
	if err != nil {
		return nil, err
	}
	regular, _, err := regularAndLinks(file)
	if err == nil && !regular {
		err = &fs.PathError{Op: "open", Path: path, Err: errors.New("private input is not a regular file")}
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// OpenLockFile opens or creates the lock file at path for reading and writing, refusing a symbolic link on any level and anything but a regular file with a single link.
func OpenLockFile(path string) (*os.File, error) {
	return openLockPath(path, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.OPEN_ALWAYS)
}

// OpenPrivateLockFile is OpenLockFile; Windows has no mode bits to restrict.
func OpenPrivateLockFile(path string) (*os.File, error) {
	return openLockPath(path, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.OPEN_ALWAYS)
}

// OpenExistingLockFileReadOnly opens an existing lock file read-only, creating nothing and following no link. A missing file satisfies errors.Is(err, fs.ErrNotExist).
func OpenExistingLockFileReadOnly(path string) (*os.File, error) {
	return openLockPath(path, windows.GENERIC_READ, windows.OPEN_EXISTING)
}

func openLockPath(path string, access, disposition uint32) (*os.File, error) {
	if err := RejectSymlink(path); err != nil {
		return nil, err
	}
	file, err := openWindows(path, access, disposition)
	if err != nil {
		return nil, err
	}
	regular, links, err := regularAndLinks(file)
	if err == nil && (!regular || links != 1) {
		err = &fs.PathError{Op: "open", Path: path, Err: ErrNotLockFile}
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// HasSingleLink reports whether the opened file has exactly one hard link.
func HasSingleLink(file *os.File) (bool, error) {
	_, links, err := regularAndLinks(file)
	return links == 1, err
}

// openWindows opens path the way Rust's std::fs::OpenOptions does with FILE_FLAG_OPEN_REPARSE_POINT: sharing read, write and delete, and opening a link itself rather than its target.
func openWindows(path string, access, disposition uint32) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	handle, err := windows.CreateFile(name, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, disposition, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}

type fileAttributeTagInfo struct {
	FileAttributes uint32
	ReparseTag     uint32
}

// regularAndLinks reports whether the opened file is a regular file as Rust's Metadata::is_file sees it (neither a directory nor a name-surrogate reparse point such as a symbolic link or junction) and its hard link count.
func regularAndLinks(file *os.File) (bool, uint32, error) {
	conn, err := file.SyscallConn()
	if err != nil {
		return false, 0, err
	}
	var tags fileAttributeTagInfo
	var information windows.ByHandleFileInformation
	var callErr error
	err = conn.Control(func(handle uintptr) {
		callErr = windows.GetFileInformationByHandleEx(windows.Handle(handle), windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&tags)), uint32(unsafe.Sizeof(tags)))
		if callErr == nil {
			callErr = windows.GetFileInformationByHandle(windows.Handle(handle), &information)
		}
	})
	if err != nil {
		return false, 0, err
	}
	if callErr != nil {
		return false, 0, &fs.PathError{Op: "stat", Path: file.Name(), Err: callErr}
	}
	const nameSurrogate = 0x20000000
	directory := tags.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0
	link := tags.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && tags.ReparseTag&nameSurrogate != 0
	return !directory && !link, information.NumberOfLinks, nil
}

func pathCall(op, path string, call func(*uint16) error) error {
	name, err := syscall.UTF16PtrFromString(path)
	if err == nil {
		err = call(name)
	}
	if err != nil {
		return &fs.PathError{Op: op, Path: path, Err: err}
	}
	return nil
}
