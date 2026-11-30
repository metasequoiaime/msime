// Package resources is the Go port of the read side of crates/client-core/src/resources.rs: the pinned resource sets the product locks describe (Artifact, ResourceSet), their validation and generation digest, the shipped subsets of a release package without its on-demand files, the read-only ResourceStore.Verify and the VerifiedMarker that lets a start skip re-hashing a directory it verified before.
//
// Installing, removing and staging generations and VerifiedMarker.write stay in Rust in P2: their writers (dictionary updates and host-api verify_resources_once, the inventory entries resource-generations and verified-resources-marker) move in P3.
//
// The generation of a set names its installed directory and keys every user's learning data, so it must stay byte for byte what Rust computes: the SHA-256 of serde_json::to_vec of the set. Sets are only ever encoded through package sjson, and shared/contracts/serde-bytes/resource-set-*.json pins the bytes (design 2026-11-15-nsgo-go-core.md section 4.2).
package resources

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

// Artifact is one pinned file of a resource set (resources.rs:18-26). The field order is the serde order and therefore part of the generation bytes.
type Artifact struct {
	_    sjson.DenyUnknownFields
	Name string `json:"name"`
	// URL is the HTTPS download location.
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   uint64 `json:"size"`
}

// ResourceSet is a reviewed product lock: the commit of the data source and the files it pins (resources.rs:28-34). The field order is the serde order and therefore part of the generation bytes.
type ResourceSet struct {
	_ sjson.DenyUnknownFields
	// SourceCommit is the actual source of the data, independently of the Engine code revision.
	SourceCommit string     `json:"source_commit"`
	Artifacts    []Artifact `json:"artifacts"`
}

// OnDemandJapaneseArtifacts are the desktop dictionary files a release package may leave out and download on demand (resources.rs:36-41). The three appear or are absent together: the Japanese dictionary and its two license texts.
var OnDemandJapaneseArtifacts = [3]string{
	"msime-japanese.dat",
	"msime-mozc_dictionary_oss_README.txt",
	"msime-mozc_LICENSE.txt",
}

// OnDemandWubiArtifacts is the Wubi table a release package may leave out and download on demand (resources.rs:43-44). The Wubi edition's packages always carry it; the packaging scripts guarantee that, and verification only tolerates its absence.
var OnDemandWubiArtifacts = [1]string{"msime-wubi.db"}

// OnDemandArtifacts returns the groups of resource files a release package for targetOS may leave out, each group present or absent as a whole (see ResourceSet.AsShippedInGroups); resources.rs:46-62. targetOS takes Rust's std::env::consts::OS names ("macos", "windows", "linux", "android", "ohos", "ios"), not GOOS: use RustTargetOS to convert runtime.GOOS. Desktop, Android, HarmonyOS and iOS may leave out the Japanese dictionary group and the Wubi table; every other target keeps its full list. The returned slices are fresh copies.
func OnDemandArtifacts(targetOS string) [][]string {
	switch targetOS {
	case "macos", "windows", "linux", "android", "ohos", "ios":
		return [][]string{
			slices.Clone(OnDemandJapaneseArtifacts[:]),
			slices.Clone(OnDemandWubiArtifacts[:]),
		}
	}
	return [][]string{}
}

// RustTargetOS maps a GOOS value to the std::env::consts::OS name OnDemandArtifacts takes: "darwin" is "macos", the other GOOS values the targets share are spelled alike.
func RustTargetOS(goos string) string {
	if goos == "darwin" {
		return "macos"
	}
	return goos
}

var (
	// ErrInvalidManifest is ResourceError::InvalidManifest (resources.rs:82-83): the set fails ResourceSet.Validate.
	ErrInvalidManifest = errors.New("invalid pinned resource set")
	// ErrIntegrity is ResourceError::Integrity (resources.rs:84-85): a pinned file's length or SHA-256 differs.
	ErrIntegrity = errors.New("resource length or digest mismatch")
)

// ExistingGenerationError is ResourceError::ExistingGeneration (resources.rs:86-91): a resource directory holds files other than the pinned ones. Detail lists what was actually found, the one resource error a host cannot reproduce off the device.
type ExistingGenerationError struct {
	Detail string
}

func (e *ExistingGenerationError) Error() string {
	return "existing resource generation has unexpected files: " + e.Detail
}

// IOError is ResourceError::Io (resources.rs:92-93): resource storage or transport failed.
type IOError struct {
	Err error
}

func (e *IOError) Error() string {
	return "resource storage or transport failed: " + e.Err.Error()
}

func (e *IOError) Unwrap() error { return e.Err }

// resourceSetIOError wraps err as ResourceError::Io does with #[from].
func resourceSetIOError(err error) error {
	return &IOError{Err: err}
}

// Validate checks the set as resources.rs:96-130 does: a 40-digit lowercase hex source commit, 1 to 128 artifacts, each with a flat portable name (no traversal, aliases, Windows device names or case-insensitive duplicates), a 64-digit lowercase hex SHA-256, at most 2 GiB and an https:// URL.
func (s ResourceSet) Validate() error {
	if !text.IsLowerHex(s.SourceCommit, 40) || len(s.Artifacts) == 0 || len(s.Artifacts) > 128 {
		return ErrInvalidManifest
	}
	names := make(map[string]struct{}, len(s.Artifacts))
	for _, artifact := range s.Artifacts {
		stem := resourceSetASCIILower(strings.SplitN(artifact.Name, ".", 2)[0])
		reserved := stem == "con" || stem == "prn" || stem == "aux" || stem == "nul" ||
			(len(stem) == 4 && (strings.HasPrefix(stem, "com") || strings.HasPrefix(stem, "lpt")) && stem[3] >= '0' && stem[3] <= '9')
		if artifact.Name == "" ||
			len(artifact.Name) > 128 ||
			strings.HasPrefix(artifact.Name, ".") ||
			strings.HasSuffix(artifact.Name, ".") ||
			!text.IsASCIIIdentifierWithDots(artifact.Name) ||
			reserved {
			return ErrInvalidManifest
		}
		folded := resourceSetASCIILower(artifact.Name)
		if _, duplicate := names[folded]; duplicate {
			return ErrInvalidManifest
		}
		names[folded] = struct{}{}
		if !text.IsLowerHex(artifact.SHA256, 64) ||
			artifact.Size > 2*1024*1024*1024 ||
			!strings.HasPrefix(artifact.URL, "https://") {
			return ErrInvalidManifest
		}
	}
	return nil
}

// Generation is the set's digest (resources.rs:132-137): the lowercase hex SHA-256 of the set's serde_json bytes, written through package sjson. It names the installed directory and keys the user's learning data, so any change to these bytes changes every user's generation.
func (s ResourceSet) Generation() (string, error) {
	if err := s.Validate(); err != nil {
		return "", err
	}
	encoded, err := sjson.Marshal(s)
	if err != nil {
		return "", ErrInvalidManifest
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

// Only keeps the artifacts listed in names, in lock order, with the same source commit (resources.rs:139-142).
func (s ResourceSet) Only(names []string) ResourceSet {
	return s.resourceSetFiltered(func(name string) bool { return slices.Contains(names, name) })
}

// Without drops the artifacts listed in names; the complement of Only (resources.rs:144-147).
func (s ResourceSet) Without(names []string) ResourceSet {
	return s.resourceSetFiltered(func(name string) bool { return !slices.Contains(names, name) })
}

// AsShippedIn is the list directory was actually shipped with (resources.rs:149-163). When none of the onDemand files exists there (not even as a symbolic link) the package left them out and the subset without them is returned; in every other case (an empty list, some present, a symbolic link, an error other than not found) the full set is returned, so Verify reports the half-present group or the damaged file as before.
func (s ResourceSet) AsShippedIn(directory string, onDemand []string) ResourceSet {
	allAbsent := len(onDemand) != 0
	for _, name := range onDemand {
		if !allAbsent {
			break
		}
		_, err := os.Lstat(pathtrust.Join(directory, name))
		allAbsent = err != nil && errors.Is(err, fs.ErrNotExist)
	}
	if allAbsent {
		return s.Without(onDemand)
	}
	return s.resourceSetClone()
}

// AsShippedInGroups applies AsShippedIn group by group: each group whose files are all absent is dropped, independently of the others (resources.rs:165-170).
func (s ResourceSet) AsShippedInGroups(directory string, groups [][]string) ResourceSet {
	set := s.resourceSetClone()
	for _, group := range groups {
		set = set.AsShippedIn(directory, group)
	}
	return set
}

func (s ResourceSet) resourceSetFiltered(keep func(string) bool) ResourceSet {
	artifacts := make([]Artifact, 0, len(s.Artifacts))
	for _, artifact := range s.Artifacts {
		if keep(artifact.Name) {
			artifacts = append(artifacts, artifact)
		}
	}
	return ResourceSet{SourceCommit: s.SourceCommit, Artifacts: artifacts}
}

func (s ResourceSet) resourceSetClone() ResourceSet {
	return ResourceSet{SourceCommit: s.SourceCommit, Artifacts: slices.Clone(s.Artifacts)}
}

// resourceSetArtifactWire and resourceSetWire read a lock with serde's rules for required fields: sjson leaves a missing member's Go field as it was, while serde_json fails, and both reject null for a String or a u64.
type resourceSetArtifactWire struct {
	_      sjson.DenyUnknownFields
	Name   *string `json:"name"`
	URL    *string `json:"url"`
	SHA256 *string `json:"sha256"`
	Size   *uint64 `json:"size"`
}

type resourceSetWire struct {
	_            sjson.DenyUnknownFields
	SourceCommit *string     `json:"source_commit"`
	Artifacts    *[]Artifact `json:"artifacts"`
}

// UnmarshalJSON reads an artifact as serde_json reads the Rust struct: unknown members and missing or null fields fail.
func (a *Artifact) UnmarshalJSON(data []byte) error {
	var wire resourceSetArtifactWire
	if err := sjson.Unmarshal(data, &wire); err != nil {
		return err
	}
	switch {
	case wire.Name == nil:
		return resourceSetMissingField("name")
	case wire.URL == nil:
		return resourceSetMissingField("url")
	case wire.SHA256 == nil:
		return resourceSetMissingField("sha256")
	case wire.Size == nil:
		return resourceSetMissingField("size")
	}
	*a = Artifact{Name: *wire.Name, URL: *wire.URL, SHA256: *wire.SHA256, Size: *wire.Size}
	return nil
}

// UnmarshalJSON reads a set as serde_json reads the Rust struct: unknown members and missing or null fields fail. It does not validate; call Validate or Generation.
func (s *ResourceSet) UnmarshalJSON(data []byte) error {
	var wire resourceSetWire
	if err := sjson.Unmarshal(data, &wire); err != nil {
		return err
	}
	switch {
	case wire.SourceCommit == nil:
		return resourceSetMissingField("source_commit")
	case wire.Artifacts == nil:
		return resourceSetMissingField("artifacts")
	}
	*s = ResourceSet{SourceCommit: *wire.SourceCommit, Artifacts: *wire.Artifacts}
	return nil
}

// DecodeResourceSet reads a lock document such as resources/desktop-dictionary.lock.json (embedded in msime.ResourceLocks) as serde_json::from_str::<ResourceSet> does.
func DecodeResourceSet(data []byte) (ResourceSet, error) {
	var set ResourceSet
	if err := sjson.Unmarshal(data, &set); err != nil {
		return ResourceSet{}, err
	}
	return set, nil
}

func resourceSetMissingField(name string) error {
	return fmt.Errorf("missing field `%s`", name)
}

// resourceSetASCIILower is Rust's str::to_ascii_lowercase: only A-Z change.
func resourceSetASCIILower(value string) string {
	lowered := []byte(value)
	for i, b := range lowered {
		if b >= 'A' && b <= 'Z' {
			lowered[i] = b + ('a' - 'A')
		}
	}
	return string(lowered)
}
