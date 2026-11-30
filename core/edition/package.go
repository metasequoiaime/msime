package edition

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

// PackageMarkerFile is the file an installed package declares its edition in (edition.rs:358-359), holding {"edition": "<id>"}. The macOS settings app keeps it in Contents/Resources/, the Windows package in the Server directory (beside MSIME.exe and msime-mcp.exe), the Linux package in the prefix's bin directory (beside msime-linux-desktop and msime-mcp). On macOS and Linux full's package carries no marker, so it is what it was before editions existed; on Windows every edition's package carries one, full included, because full has its own set of names there too.
const PackageMarkerFile = "edition.json"

// ErrInvalidPackageMarker is the error DeclaredByPackage wraps when a marker exists but is not a valid declaration of an edition this build knows (Rust's io::ErrorKind::InvalidData, edition.rs:376-380).
var ErrInvalidPackageMarker = errors.New("invalid edition declaration")

// errPackageUnknown is the error the package lookups give for a marker that cannot be used (edition.rs:397,441).
var errPackageUnknown = errors.New("the package declares an edition this build does not know")

// DeclaredByPackage reads an installed package's edition declaration at marker (edition.rs:361-381). A missing file means full; a file that exists but cannot be read, is not a valid declaration or declares an id outside the table is an error: a package that declares an edition must not run as full, or it would read and write full's state directory and input method. A final symbolic link is not followed, at most STATE_RECORD_LIMIT bytes are read, and one leading UTF-8 byte order mark is ignored: Windows tools often write it and serde_json does not accept it (#10816).
func DeclaredByPackage(marker string) (*Edition, error) {
	file, err := storage.OpenPrivateFile(marker)
	if errors.Is(err, fs.ErrNotExist) {
		return Full(), nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, stateRecordLimit))
	if err != nil {
		return nil, err
	}
	// read_to_string fails on bytes that are not UTF-8, with InvalidData.
	if !utf8.Valid(contents) {
		return nil, fmt.Errorf("%w: stream did not contain valid UTF-8", ErrInvalidPackageMarker)
	}
	text := strings.TrimPrefix(string(contents), "\ufeff")
	var declaration struct {
		_       sjson.DenyUnknownFields
		Edition *string `json:"edition"`
	}
	if err := sjson.Unmarshal([]byte(text), &declaration); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPackageMarker, err)
	}
	// serde requires the String field: missing and null both fail.
	if declaration.Edition == nil {
		return nil, fmt.Errorf("%w: missing field `edition`", ErrInvalidPackageMarker)
	}
	edition := ByID(*declaration.Edition)
	if edition == nil {
		return nil, fmt.Errorf("%w: unknown edition", ErrInvalidPackageMarker)
	}
	return edition, nil
}

// packageResult is one cached package lookup.
type packageResult struct {
	edition *Edition
	err     error
}

// packageState holds the once-per-process package lookups (Rust's OnceLock statics, edition.rs:387,405,413) and the executable path they start from. packageResetForTest replaces both, so tests can point the lookups at a temporary package.
var packageState struct {
	mu         sync.Mutex
	executable func() (string, error)
	macos      *packageResult
	windows    *packageResult
	linux      *packageResult
}

func init() {
	packageState.executable = os.Executable
}

// packageCached returns *slot, computing it with lookup the first time.
func packageCached(slot **packageResult, lookup func(executable func() (string, error)) (*Edition, error)) (*Edition, error) {
	packageState.mu.Lock()
	defer packageState.mu.Unlock()
	if *slot == nil {
		edition, err := lookup(packageState.executable)
		*slot = &packageResult{edition: edition, err: err}
	}
	return (*slot).edition, (*slot).err
}

// OfMacosBundle is the edition the macOS bundle of this process declares (edition.rs:383-398). The settings app's and msime-mcp's executables live in <App>.app/Contents/MacOS/, the declaration in Contents/Resources/edition.json (PackageMarkerFile). Without it the edition is full: full's bundle, development runs and test processes all are. It is read on the first call only; later calls return the same result.
//
// A broken declaration (unreadable, not a valid declaration, or an edition this build does not know) is an error rather than full: a bundle that declares an edition must not stop or change full's input method and state directory. The settings app checks it at start and exits when it is broken.
func OfMacosBundle() (*Edition, error) {
	return packageCached(&packageState.macos, packageOfMacosBundle)
}

func packageOfMacosBundle(executable func() (string, error)) (*Edition, error) {
	path, err := executable()
	if err != nil {
		return nil, errors.New("cannot locate the running executable")
	}
	// macOS reports the path the process was started with and does not resolve symbolic links; msime-mcp started through a link on PATH (such as ~/.local/bin/msime) has to find the bundle the link points into, or the Wubi and other editions would run as full.
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		if absolute, err := filepath.Abs(resolved); err == nil {
			path = absolute
		}
	}
	macosDirectory, ok := pathtrust.Parent(path)
	if !ok {
		return Full(), nil
	}
	contents, ok := pathtrust.Parent(macosDirectory)
	if !ok {
		return Full(), nil
	}
	edition, err := DeclaredByPackage(pathtrust.Join(pathtrust.Join(contents, "Resources"), PackageMarkerFile))
	if err != nil {
		return nil, errPackageUnknown
	}
	return edition, nil
}

// OfWindowsPackage is the edition the Windows package of this process declares (edition.rs:400-406). MSIME.exe and msime-mcp.exe are installed in the Server directory and the declaration is PackageMarkerFile beside them; only administrators can write Program Files, so an ordinary process cannot change it. Every edition's package carries it, full included; without it the edition is full, as for development runs and test processes. It is read on the first call only.
//
// A broken declaration is an error rather than full, for the reason OfMacosBundle gives: a package that declares an edition must not connect to full's Server or change full's state directory.
func OfWindowsPackage() (*Edition, error) {
	return packageCached(&packageState.windows, packageDeclaredBesideExecutable)
}

// OfLinuxPackage is the edition the Linux package of this process declares (edition.rs:408-415). msime-linux-desktop and msime-mcp are installed in the prefix's bin directory and the declaration is PackageMarkerFile beside them; full installs under /usr without it, the other editions under /opt/<package>, which only root can write. The commands in /usr/bin that point to other editions are symbolic links and the executable path resolves to the link's target, so the declaration read is the one of the target's prefix. Without it the edition is full. It is read on the first call only.
//
// A broken declaration is an error rather than full, for the reason OfMacosBundle gives: a package that declares an edition must not connect to full's socket or change full's state directory.
func OfLinuxPackage() (*Edition, error) {
	return packageCached(&packageState.linux, packageDeclaredBesideExecutable)
}

// LinuxPackageIdentity is the Linux identity of the edition OfLinuxPackage gives (edition.rs:417-422).
func LinuxPackageIdentity() (*LinuxIdentity, error) {
	edition, err := OfLinuxPackage()
	if err != nil {
		return nil, err
	}
	identity := edition.Linux()
	if identity == nil {
		return nil, errors.New("this edition has no Linux identifiers")
	}
	return identity, nil
}

// LinuxPackageIdentityOrFull is LinuxPackageIdentity falling back to full's identity when the declaration is broken (edition.rs:424-432). It is only for processes that already checked the declaration at start (the settings app exits when it is broken), so they need not handle an error that cannot happen when they derive per-user directory names, the socket directory and unit names.
func LinuxPackageIdentityOrFull() *LinuxIdentity {
	identity, err := LinuxPackageIdentity()
	if err == nil {
		return identity
	}
	full := Full().Linux()
	if full == nil {
		panic("shared/contracts/editions.json gives full Linux identifiers")
	}
	return full
}

// packageDeclaredBesideExecutable reads the declaration in the executable's own directory: the Windows Server directory, the Linux prefix's bin directory (edition.rs:434-442). On Linux the Go runtime reads /proc/self/exe as Rust's current_exe does, so the path is already resolved.
func packageDeclaredBesideExecutable(executable func() (string, error)) (*Edition, error) {
	path, err := executable()
	if err != nil {
		return nil, errors.New("cannot locate the running executable")
	}
	directory, ok := pathtrust.Parent(path)
	if !ok {
		return Full(), nil
	}
	edition, err := DeclaredByPackage(pathtrust.Join(directory, PackageMarkerFile))
	if err != nil {
		return nil, errPackageUnknown
	}
	return edition, nil
}

// WindowsPackageIdentity is the Windows identity of the edition OfWindowsPackage gives (edition.rs:444-449).
func WindowsPackageIdentity() (*WindowsIdentity, error) {
	edition, err := OfWindowsPackage()
	if err != nil {
		return nil, err
	}
	identity := edition.Windows()
	if identity == nil {
		return nil, errors.New("this edition has no Windows identifiers")
	}
	return identity, nil
}
