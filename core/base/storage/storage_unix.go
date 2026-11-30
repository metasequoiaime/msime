//go:build unix

package storage

import (
	"errors"
	"io/fs"
	"os"
	"runtime"
	"strconv"
	"sync/atomic"

	"golang.org/x/sys/unix"

	"msime/core/base/pathtrust"
)

// privateFileCounter numbers this process's temporary files, as PRIVATE_FILE_COUNTER does in Rust; with the process id it keeps temporary names unique across Go and Rust writers in one directory.
var privateFileCounter atomic.Uint64

// Directory is an opened private directory. Every operation through it uses the descriptor, so it stays bound to the directory that was opened even if that path is renamed or replaced by a symbolic link later.
type Directory struct {
	file *os.File
}

// directoryFlags open a private directory for reading without following a final symbolic link.
const directoryFlags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK

// OpenPrivateDirectory opens the directory at path without following a symbolic link the system did not make; "" means the current directory.
func OpenPrivateDirectory(path string) (*Directory, error) {
	fd, err := openPrivateDirectoryFD(path)
	if err != nil {
		return nil, err
	}
	return &Directory{file: newFile(fd, path)}, nil
}

// DirectoryFromFile takes over a directory that was already opened without following a symbolic link, such as the dictionary root the engine's lease opens. It fails when file is not a directory; the caller must not use file afterwards.
func DirectoryFromFile(file *os.File) (*Directory, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, &fs.PathError{Op: "open", Path: file.Name(), Err: ErrNotDirectory}
	}
	return &Directory{file: file}, nil
}

// Close closes the directory.
func (d *Directory) Close() error {
	return d.file.Close()
}

// Name is the path the directory was opened with. It is for messages only: the path may name another directory by now.
func (d *Directory) Name() string {
	return d.file.Name()
}

// Clone opens a second descriptor of the same directory.
func (d *Directory) Clone() (*Directory, error) {
	var duplicate int
	err := d.control(func(fd int) error {
		var err error
		duplicate, err = unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
		return wrap("dup", d.Name(), err)
	})
	if err != nil {
		return nil, err
	}
	return &Directory{file: newFile(duplicate, d.Name())}, nil
}

// Stat describes the opened directory.
func (d *Directory) Stat() (fs.FileInfo, error) {
	return d.file.Stat()
}

// Sync makes the creations, renames and removals already done in this directory durable by syncing the directory itself.
func (d *Directory) Sync() error {
	return d.file.Sync()
}

// File is the opened directory, for package pathtrust and for callers handing the descriptor on. Closing it closes the Directory.
func (d *Directory) File() *os.File {
	return d.file
}

func (d *Directory) control(operation func(fd int) error) error {
	conn, err := d.file.SyscallConn()
	if err != nil {
		return err
	}
	var result error
	if err := conn.Control(func(fd uintptr) { result = operation(int(fd)) }); err != nil {
		return err
	}
	return result
}

// OpenDirectory opens the real child directory name without following a symbolic link. The result stays bound to that directory if its entry here is replaced later.
func (d *Directory) OpenDirectory(name string) (*Directory, error) {
	var child int
	err := d.control(func(fd int) error {
		var err error
		child, err = unix.Openat(fd, name, directoryFlags, 0)
		return wrap("openat", name, err)
	})
	if err != nil {
		return nil, err
	}
	return &Directory{file: newFile(child, name)}, nil
}

// OpenFile opens the regular file name read-only without following a symbolic link. A file with several hard links is accepted only when this directory is trusted (pathtrust.MultiLinkInDirectoryIsTrusted).
func (d *Directory) OpenFile(name string) (*os.File, error) {
	var opened int
	err := d.control(func(fd int) error {
		var err error
		opened, err = unix.Openat(fd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
		return wrap("openat", name, err)
	})
	if err != nil {
		return nil, err
	}
	file := newFile(opened, name)
	var status unix.Stat_t
	if err := fstat(opened, name, &status); err != nil {
		file.Close()
		return nil, err
	}
	if status.Mode&unix.S_IFMT == unix.S_IFREG {
		if status.Nlink == 1 {
			return file, nil
		}
		trusted, err := pathtrust.MultiLinkInDirectoryIsTrusted(d.file)
		if err != nil {
			file.Close()
			return nil, err
		}
		if trusted {
			return file, nil
		}
	}
	file.Close()
	return nil, &fs.PathError{Op: "open", Path: name, Err: ErrNotRegular}
}

// OpenLockFile opens or creates (0600) the lock file name for reading and writing without following a symbolic link, and refuses anything but a regular file with a single link.
func (d *Directory) OpenLockFile(name string) (*os.File, error) {
	var opened int
	err := d.control(func(fd int) error {
		open := func() (int, error) {
			return unix.Openat(fd, name, unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0o600)
		}
		var err error
		opened, err = open()
		// When lock files are first created concurrently, Darwin's openat now and then answers ENOENT; the directory descriptor is still good and the same entry opens on a retry.
		if errors.Is(err, unix.ENOENT) && (runtime.GOOS == "darwin" || runtime.GOOS == "ios") {
			runtime.Gosched()
			opened, err = open()
		}
		return wrap("openat", name, err)
	})
	if err != nil {
		return nil, err
	}
	return ensureLockFile(newFile(opened, name))
}

// ReadNames lists the directory's entries without "." and "..".
func (d *Directory) ReadNames() ([]string, error) {
	var listing int
	err := d.control(func(fd int) error {
		var err error
		listing, err = unix.Openat(fd, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		return wrap("openat", d.Name(), err)
	})
	if err != nil {
		return nil, err
	}
	file := newFile(listing, d.Name())
	defer file.Close()
	return file.Readdirnames(-1)
}

// CreateDirectory creates the private (0700) directory name.
func (d *Directory) CreateDirectory(name string) error {
	return d.control(func(fd int) error {
		return wrap("mkdirat", name, unix.Mkdirat(fd, name, 0o700))
	})
}

// RemoveDirectory removes the empty directory name.
func (d *Directory) RemoveDirectory(name string) error {
	return d.control(func(fd int) error {
		return wrap("unlinkat", name, unix.Unlinkat(fd, name, unix.AT_REMOVEDIR))
	})
}

// RemoveFile removes the file name.
func (d *Directory) RemoveFile(name string) error {
	return d.control(func(fd int) error {
		return wrap("unlinkat", name, unix.Unlinkat(fd, name, 0))
	})
}

// RemoveTree removes the file or directory tree name. The walk never rebuilds a path, and a symbolic link is removed, not followed.
func (d *Directory) RemoveTree(name string) error {
	return d.control(func(fd int) error { return removeTreeAt(fd, name) })
}

func removeTreeAt(parent int, name string) error {
	child, err := unix.Openat(parent, name, directoryFlags, 0)
	if errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP) {
		return wrap("unlinkat", name, unix.Unlinkat(parent, name, 0))
	}
	if err != nil {
		return wrap("openat", name, err)
	}
	names, err := readNamesAt(child, name)
	if err != nil {
		unix.Close(child)
		return err
	}
	for _, entry := range names {
		if err := removeTreeAt(child, entry); err != nil {
			unix.Close(child)
			return err
		}
	}
	unix.Close(child)
	return wrap("unlinkat", name, unix.Unlinkat(parent, name, unix.AT_REMOVEDIR))
}

func readNamesAt(directory int, name string) ([]string, error) {
	listing, err := unix.Openat(directory, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, wrap("openat", name, err)
	}
	file := newFile(listing, name)
	defer file.Close()
	return file.Readdirnames(-1)
}

// Rename moves fromName in from to toName in to, both bound to their opened directories.
func Rename(from *Directory, fromName string, to *Directory, toName string) error {
	return from.control(func(fromFD int) error {
		return to.control(func(toFD int) error {
			return wrap("renameat", fromName, unix.Renameat(fromFD, fromName, toFD, toName))
		})
	})
}

// WriteFile replaces the private file name: the contents go to a new 0600 temporary file in this directory, which is synced and then renamed over name.
func (d *Directory) WriteFile(name string, contents []byte) error {
	return d.writeFile(name, contents, nil)
}

// WriteFileWithMode is WriteFile that sets mode on the temporary file before it is synced and published.
func (d *Directory) WriteFileWithMode(name string, contents []byte, mode fs.FileMode) error {
	return d.writeFile(name, contents, &mode)
}

func (d *Directory) writeFile(name string, contents []byte, mode *fs.FileMode) error {
	_, err := d.publish(name, func(file *os.File) error {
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

// WriteFileNoClobber publishes the private file name only if nothing is there yet. It reports false, and leaves the existing file alone, when another writer published first.
//
// Linux and Android publish with renameat2(RENAME_NOREPLACE), which is atomic and needs no hard link: Android's SELinux refuses hard links to apps (and to adb shell). Where that flag or call is missing, and on the other Unix systems, a hard link from the unique temporary name publishes instead and fails when the destination exists; the temporary name is then removed.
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

// WriteFileWith streams a private file: write fills a 0600 temporary file in this directory, which is then synced and renamed over name. It returns the size written.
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
	var size int64
	err := d.control(func(fd int) error {
		temporary := temporaryName()
		created, err := unix.Openat(fd, temporary, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
		if err != nil {
			return wrap("openat", temporary, err)
		}
		file := newFile(created, temporary)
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
		if err != nil {
			unix.Unlinkat(fd, temporary, 0)
			return err
		}
		if !noReplace {
			if err := unix.Renameat(fd, temporary, fd, name); err != nil {
				unix.Unlinkat(fd, temporary, 0)
				return wrap("renameat", name, err)
			}
			return nil
		}
		return publishNoReplace(fd, temporary, name)
	})
	return size, err
}

// publishNoReplace moves temporary to name unless name exists; it fails with an error satisfying errors.Is(err, fs.ErrExist) when it does, and never leaves temporary behind.
func publishNoReplace(fd int, temporary, name string) error {
	switch err := renameNoReplace(fd, temporary, name); {
	case err == nil:
		return nil
	case errors.Is(err, unix.EEXIST):
		unix.Unlinkat(fd, temporary, 0)
		return wrap("renameat2", name, err)
	case errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS):
	default:
		unix.Unlinkat(fd, temporary, 0)
		return wrap("renameat2", name, err)
	}
	if err := unix.Linkat(fd, temporary, fd, name, 0); err != nil {
		unix.Unlinkat(fd, temporary, 0)
		return wrap("linkat", name, err)
	}
	return wrap("unlinkat", temporary, unix.Unlinkat(fd, temporary, 0))
}

// StagedFile is a private temporary file whose creation, publication and removal all go through the same opened directory, so a large file can be streamed before the caller takes its state lock.
type StagedFile struct {
	directory *Directory
	name      string
	file      *os.File
}

// NewStagedFile creates a 0600 temporary file in directory.
func NewStagedFile(directory *Directory) (*StagedFile, error) {
	clone, err := directory.Clone()
	if err != nil {
		return nil, err
	}
	name := temporaryName()
	var created int
	err = clone.control(func(fd int) error {
		var err error
		created, err = unix.Openat(fd, name, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
		return wrap("openat", name, err)
	})
	if err != nil {
		clone.Close()
		return nil, err
	}
	return &StagedFile{directory: clone, name: name, file: newFile(created, name)}, nil
}

// File is the staged file to write. It is closed by Persist or Discard.
func (s *StagedFile) File() *os.File {
	return s.file
}

// Directory is the directory the file is staged in.
func (s *StagedFile) Directory() *Directory {
	return s.directory
}

// Persist syncs the staged file and renames it to name in its directory. The StagedFile is finished afterwards whatever the outcome; on failure the temporary file is removed.
func (s *StagedFile) Persist(name string) error {
	defer s.Discard()
	err := s.file.Sync()
	if closeErr := s.file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return Rename(s.directory, s.name, s.directory, name)
}

// Discard closes and removes the staged file unless it was published; it may be called more than once.
func (s *StagedFile) Discard() {
	if s.directory == nil {
		return
	}
	s.file.Close()
	s.directory.RemoveFile(s.name)
	s.directory.Close()
	s.directory = nil
}

// StagingDirectory is a staging directory whose creation and cleanup are both bound to one opened parent directory.
type StagingDirectory struct {
	path    string
	parent  *Directory
	name    string
	created bool
}

// NewStagingDirectory prepares the staging directory path; nothing is created before Create.
func NewStagingDirectory(path string) (*StagingDirectory, error) {
	parentPath, ok := pathtrust.Parent(path)
	if !ok {
		return nil, &fs.PathError{Op: "stage", Path: path, Err: errors.New("staging has no parent")}
	}
	name, ok := pathtrust.FileName(path)
	if !ok {
		return nil, &fs.PathError{Op: "stage", Path: path, Err: errors.New("staging has no name")}
	}
	parent, err := OpenPrivateDirectory(parentPath)
	if err != nil {
		return nil, err
	}
	return &StagingDirectory{path: path, parent: parent, name: name}, nil
}

// NewStagingDirectoryAt is NewStagingDirectory with the parent already opened.
func NewStagingDirectoryAt(path string, parent *Directory) (*StagingDirectory, error) {
	name, ok := pathtrust.FileName(path)
	if !ok {
		return nil, &fs.PathError{Op: "stage", Path: path, Err: errors.New("staging has no name")}
	}
	clone, err := parent.Clone()
	if err != nil {
		return nil, err
	}
	return &StagingDirectory{path: path, parent: clone, name: name}, nil
}

// Path is the staging directory's path.
func (s *StagingDirectory) Path() string {
	return s.path
}

// Create creates the staging directory (0700). An existing directory is an error and is left alone.
func (s *StagingDirectory) Create() error {
	if err := s.parent.CreateDirectory(s.name); err != nil {
		return err
	}
	s.created = true
	return nil
}

// OpenDirectory opens the staging directory.
func (s *StagingDirectory) OpenDirectory() (*Directory, error) {
	return s.parent.OpenDirectory(s.name)
}

// CreateChild creates the private directory name inside the staging directory.
func (s *StagingDirectory) CreateChild(name string) error {
	directory, err := s.OpenDirectory()
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.CreateDirectory(name)
}

// OpenChild opens the directory name inside the staging directory.
func (s *StagingDirectory) OpenChild(name string) (*Directory, error) {
	directory, err := s.OpenDirectory()
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	return directory.OpenDirectory(name)
}

// Close removes the staging directory and everything in it if Create made it, and closes the parent.
func (s *StagingDirectory) Close() error {
	if s.created {
		s.created = false
		s.parent.RemoveTree(s.name)
	}
	return s.parent.Close()
}

// OpenPrivateFileIn opens a regular file in a private directory through the opened parent directory.
func OpenPrivateFileIn(path string) (*os.File, error) {
	directory, name, err := openParent(path)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	return directory.OpenFile(name)
}

// ReplacePrivateFile replaces a private file, publishing it through its opened parent directory.
func ReplacePrivateFile(path string, contents []byte) error {
	directory, name, err := openParent(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.WriteFile(name, contents)
}

// ReplacePrivateFileWithMode is ReplacePrivateFile that sets mode on the new file before it is published.
func ReplacePrivateFileWithMode(path string, contents []byte, mode fs.FileMode) error {
	directory, name, err := openParent(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.WriteFileWithMode(name, contents, mode)
}

// RemovePrivateFile removes a private file through its opened parent directory, so a concurrent replacement of the directory cannot redirect the removal through a symbolic link.
func RemovePrivateFile(path string) error {
	directory, name, err := openParent(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.RemoveFile(name)
}

func openParent(path string) (*Directory, string, error) {
	parent, ok := pathtrust.Parent(path)
	if !ok {
		parent = "."
	}
	name, ok := pathtrust.FileName(path)
	if !ok {
		return nil, "", &fs.PathError{Op: "open", Path: path, Err: ErrNoName}
	}
	directory, err := OpenPrivateDirectory(parent)
	if err != nil {
		return nil, "", err
	}
	return directory, name, nil
}

// PersistReplacing moves the finished temporary file over path. rename(2) is not affected by open handles on Unix, so this is a plain rename; on Windows it waits out a target someone briefly holds open. When it fails the temporary file is left for the caller to remove.
func PersistReplacing(temporary, path string) error {
	return os.Rename(temporary, path)
}

// noFollowFlags is how a private file is opened by path: never through a final symbolic link, never inherited, and without blocking on a FIFO someone put in its place.
const noFollowFlags = unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK

func openPath(path string, flags int, mode uint32) (*os.File, error) {
	fd, err := unix.Open(path, flags, mode)
	if err != nil {
		return nil, wrap("open", path, err)
	}
	return newFile(fd, path), nil
}

// OpenPrivateFile opens a regular file read-only without following a final symbolic link.
//
// A file with several hard links is accepted only when its directory can be written by no one but root or the current user (pathtrust.MultiLinkIsTrusted): Nix store deduplication and ostree deployments merge files of an install directory into hard links, while in a directory others can write the link may be theirs. Reading does not change the other end of a link; write paths such as lock files keep requiring a single link.
func OpenPrivateFile(path string) (*os.File, error) {
	file, err := openPath(path, unix.O_RDONLY|noFollowFlags, 0)
	if err != nil {
		return nil, err
	}
	regular, links, err := regularAndLinks(file)
	if err == nil && regular && links != 1 {
		var trusted bool
		trusted, err = pathtrust.MultiLinkIsTrusted(file, path)
		regular = trusted
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	if !regular {
		file.Close()
		return nil, &fs.PathError{Op: "open", Path: path, Err: ErrNotRegular}
	}
	return file, nil
}

// CreatePrivateFile creates a new file for writing without following a final symbolic link; the caller decides when to write and sync it.
func CreatePrivateFile(path string) (*os.File, error) {
	return openPath(path, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o666)
}

// OpenPrivateReadWriteFile opens or creates a private resumable file for reading and writing without following a final symbolic link, and refuses anything but a regular file. The caller bounds the path and the contents.
func OpenPrivateReadWriteFile(path string) (*os.File, error) {
	file, err := openPath(path, unix.O_RDWR|unix.O_CREAT|noFollowFlags, 0o666)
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

// OpenLockFile opens or creates the lock file at path for reading and writing with the process's default mode, refusing a symbolic link on any level and anything but a regular file with a single link.
func OpenLockFile(path string) (*os.File, error) {
	return openLockPath(path, unix.O_RDWR|unix.O_CREAT, 0o666)
}

// OpenPrivateLockFile is OpenLockFile that creates the lock file owner-only (0600).
func OpenPrivateLockFile(path string) (*os.File, error) {
	return openLockPath(path, unix.O_RDWR|unix.O_CREAT, 0o600)
}

// OpenExistingLockFileReadOnly opens an existing lock file read-only, creating nothing and following no symbolic link. It is for a party that may not write the lock file's directory and only takes the shared lock (the iOS keyboard without full access in the App Group): flock does not need a writable descriptor, and the lock taken is the same one a read-write opener takes. A missing file satisfies errors.Is(err, fs.ErrNotExist).
func OpenExistingLockFileReadOnly(path string) (*os.File, error) {
	return openLockPath(path, unix.O_RDONLY, 0)
}

func openLockPath(path string, flags int, mode uint32) (*os.File, error) {
	if err := RejectSymlink(path); err != nil {
		return nil, err
	}
	file, err := openPath(path, flags|noFollowFlags, mode)
	if err != nil {
		return nil, err
	}
	return ensureLockFile(file)
}

func ensureLockFile(file *os.File) (*os.File, error) {
	regular, links, err := regularAndLinks(file)
	if err == nil && (!regular || links != 1) {
		err = &fs.PathError{Op: "open", Path: file.Name(), Err: ErrNotLockFile}
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// HasSingleLink reports whether the opened file has exactly one hard link. Writing a private file that is hard-linked elsewhere would change the file at the other end, so writers refuse it after opening.
func HasSingleLink(file *os.File) (bool, error) {
	_, links, err := regularAndLinks(file)
	return links == 1, err
}

func regularAndLinks(file *os.File) (bool, uint64, error) {
	conn, err := file.SyscallConn()
	if err != nil {
		return false, 0, err
	}
	var status unix.Stat_t
	var statErr error
	if err := conn.Control(func(fd uintptr) { statErr = fstat(int(fd), file.Name(), &status) }); err != nil {
		return false, 0, err
	}
	if statErr != nil {
		return false, 0, statErr
	}
	return status.Mode&unix.S_IFMT == unix.S_IFREG, uint64(status.Nlink), nil
}

func fstat(fd int, name string, status *unix.Stat_t) error {
	return wrap("fstat", name, unix.Fstat(fd, status))
}

// newFile wraps a descriptor this package opened. O_NONBLOCK only kept the open itself from blocking on a FIFO; it is cleared so that os treats the file as the ordinary blocking file it is and never hands it to the poller.
func newFile(fd int, name string) *os.File {
	unix.SetNonblock(fd, false)
	return os.NewFile(uintptr(fd), name)
}

func wrap(op, path string, err error) error {
	if err == nil {
		return nil
	}
	return &fs.PathError{Op: op, Path: path, Err: err}
}
