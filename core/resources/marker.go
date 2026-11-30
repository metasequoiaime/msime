package resources

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"math/bits"
	"os"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/go-json-experiment/json/jsontext"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
)

// MaxMarkerBytes bounds a verification marker (resources.rs:548-550): markers are generated locally and hold only the pinned names and metadata, so a corrupt or replaced one is discarded as a cache miss before it can allocate without bound.
const MaxMarkerBytes = 64 * 1024

// VerifiedMarker records that one resource directory was verified, so the next start need not hash it again (resources.rs:591-620).
//
// It records the identity of the set and, per file, the size and modification time the verified bytes had. A file whose size or modification time moved is re-hashed, so is a missing one, and so is the whole set when the specification changes. A replacement crafted to keep both size and modification time would be accepted: the resources sit in the installation directory, so writing there already needs the privileges that hashing at launch would not have stopped.
//
// In P2 the Go port describes and reads markers; Rust's host-api verify_resources_once still writes them (inventory entry verified-resources-marker).
type VerifiedMarker struct {
	_ sjson.DenyUnknownFields
	// Generation is the specification's generation digest, so a different resource set never matches.
	Generation string `json:"generation"`
	// Directory is the absolute path of the directory the files were verified in.
	Directory string `json:"directory"`
	// Files holds (name, size, modified nanoseconds) per artifact, sorted.
	Files []VerifiedFile `json:"files"`
	// Entries is every entry of the resource directory, including the Engine-owned helpcodes directory, sorted. The fast path must notice an unpinned file appearing after the first verification, which the full verifier rejects.
	Entries []string `json:"entries"`
}

// VerifiedFile is the Rust tuple (String, u64, u128) of VerifiedMarker.files, written as a three-element JSON array.
type VerifiedFile struct {
	Name string
	Size uint64
	// ModifiedNanos is the file's modification time in nanoseconds since the Unix epoch, a u128 in Rust.
	ModifiedNanos Uint128
}

// Uint128 is an unsigned 128-bit integer, Rust's u128: Hi and Lo are its upper and lower 64 bits.
type Uint128 struct {
	Hi, Lo uint64
}

// String is the decimal form serde_json writes for a u128.
func (u Uint128) String() string {
	if u.Hi == 0 {
		return strconv.FormatUint(u.Lo, 10)
	}
	value := new(big.Int).SetUint64(u.Hi)
	value.Lsh(value, 64)
	value.Or(value, new(big.Int).SetUint64(u.Lo))
	return value.String()
}

// Equal reports whether two markers are equal, as the derived PartialEq of the Rust struct does.
func (m *VerifiedMarker) Equal(other *VerifiedMarker) bool {
	if m == nil || other == nil {
		return m == other
	}
	return m.Generation == other.Generation &&
		m.Directory == other.Directory &&
		slices.Equal(m.Files, other.Files) &&
		slices.Equal(m.Entries, other.Entries)
}

// DescribeVerifiedMarker describes directory as it is now (resources.rs:622-693). It returns nil without an error when the directory cannot be listed, holds an entry that is neither a pinned regular file nor a real helpcodes directory, or a pinned file is missing, not a regular file (a symbolic link is not followed) or has no usable modification time. A symbolic link on directory's path is an *IOError and an invalid specification ErrInvalidManifest.
func DescribeVerifiedMarker(directory string, specification ResourceSet) (*VerifiedMarker, error) {
	if err := storage.RejectSymlink(directory); err != nil {
		return nil, resourceSetIOError(err)
	}
	expected := make(map[string]struct{}, len(specification.Artifacts))
	for _, artifact := range specification.Artifacts {
		expected[artifact.Name] = struct{}{}
	}
	directoryEntries, err := resourceStoreReadDir(directory)
	if err != nil {
		return nil, nil
	}
	entries := make([]string, 0, len(specification.Artifacts)+1)
	for _, entry := range directoryEntries {
		name := entry.Name()
		if !utf8.ValidString(name) {
			return nil, nil
		}
		kind := entry.Type()
		// Keep the same exception as Verify: Engine helpcode tables are installed beside the pinned artifacts, but the directory itself must be a real directory.
		if name == resourceStoreHelpcodeDirectory {
			if !kind.IsDir() {
				return nil, nil
			}
		} else if _, ok := expected[name]; !ok || !kind.IsRegular() {
			return nil, nil
		}
		entries = append(entries, name)
	}
	slices.Sort(entries)
	files := make([]VerifiedFile, 0, len(specification.Artifacts))
	for _, artifact := range specification.Artifacts {
		// Lstat, not Stat: the full verifier rejects symbolic links, so a symlinked artifact must miss instead of inheriting its target's size and time.
		info, err := os.Lstat(pathtrust.Join(directory, artifact.Name))
		if err != nil || !info.Mode().IsRegular() {
			return nil, nil
		}
		modified := info.ModTime()
		seconds := modified.Unix()
		if seconds < 0 {
			// Before the epoch: Rust's duration_since(UNIX_EPOCH) fails.
			return nil, nil
		}
		hi, lo := bits.Mul64(uint64(seconds), 1_000_000_000)
		lo, carry := bits.Add64(lo, uint64(modified.Nanosecond()), 0)
		files = append(files, VerifiedFile{
			Name:          artifact.Name,
			Size:          uint64(info.Size()),
			ModifiedNanos: Uint128{Hi: hi + carry, Lo: lo},
		})
	}
	slices.SortFunc(files, verifiedMarkerCompareFiles)
	generation, err := specification.Generation()
	if err != nil {
		return nil, err
	}
	return &VerifiedMarker{
		Generation: generation,
		Directory:  verifiedMarkerLossy(directory),
		Files:      files,
		Entries:    entries,
	}, nil
}

// ReadVerifiedMarker reads a marker Rust's VerifiedMarker::write wrote (resources.rs:695-716). A marker that is absent, unreadable, larger than MaxMarkerBytes, a symbolic link or below a symbolically linked parent, or not the shape this version writes is a miss: nil, and the caller hashes.
func ReadVerifiedMarker(path string) *VerifiedMarker {
	if parent, ok := pathtrust.Parent(path); ok && storage.RejectSymlink(parent) != nil {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&fs.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil
	}
	file, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFileWith(file, MaxMarkerBytes, func() error { return boundedio.ErrExceededLimit }, func(err error) error { return err })
	if err != nil {
		return nil
	}
	var marker VerifiedMarker
	if err := sjson.Unmarshal(data, &marker); err != nil {
		return nil
	}
	return &marker
}

// verifiedMarkerWire reads a marker with serde's rules for required fields; see resourceSetWire.
type verifiedMarkerWire struct {
	_          sjson.DenyUnknownFields
	Generation *string         `json:"generation"`
	Directory  *string         `json:"directory"`
	Files      *[]VerifiedFile `json:"files"`
	Entries    *[]string       `json:"entries"`
}

// UnmarshalJSON reads a marker as serde_json reads the Rust struct: unknown members and missing or null fields fail.
func (m *VerifiedMarker) UnmarshalJSON(data []byte) error {
	var wire verifiedMarkerWire
	if err := sjson.Unmarshal(data, &wire); err != nil {
		return err
	}
	switch {
	case wire.Generation == nil:
		return resourceSetMissingField("generation")
	case wire.Directory == nil:
		return resourceSetMissingField("directory")
	case wire.Files == nil:
		return resourceSetMissingField("files")
	case wire.Entries == nil:
		return resourceSetMissingField("entries")
	}
	*m = VerifiedMarker{Generation: *wire.Generation, Directory: *wire.Directory, Files: *wire.Files, Entries: *wire.Entries}
	return nil
}

// MarshalJSONTo writes the tuple as serde_json does: [name,size,modified].
func (f VerifiedFile) MarshalJSONTo(enc *jsontext.Encoder) error {
	if err := enc.WriteToken(jsontext.BeginArray); err != nil {
		return err
	}
	if err := enc.WriteToken(jsontext.String(f.Name)); err != nil {
		return err
	}
	if err := enc.WriteToken(jsontext.Uint(f.Size)); err != nil {
		return err
	}
	if err := enc.WriteValue(jsontext.Value(f.ModifiedNanos.String())); err != nil {
		return err
	}
	return enc.WriteToken(jsontext.EndArray)
}

// UnmarshalJSON reads the tuple as serde_json does: exactly three elements, a string, a u64 and a u128 (digits only, below 2^128).
func (f *VerifiedFile) UnmarshalJSON(data []byte) error {
	var elements []jsontext.Value
	if err := sjson.Unmarshal(data, &elements); err != nil {
		return err
	}
	if len(elements) != 3 {
		return fmt.Errorf("invalid length %d, expected a tuple of size 3", len(elements))
	}
	var name string
	if err := sjson.Unmarshal(elements[0], &name); err != nil {
		return err
	}
	var size uint64
	if err := sjson.Unmarshal(elements[1], &size); err != nil {
		return err
	}
	modified, err := verifiedMarkerParseUint128(string(elements[2]))
	if err != nil {
		return err
	}
	*f = VerifiedFile{Name: name, Size: size, ModifiedNanos: modified}
	return nil
}

var errVerifiedMarkerUint128 = errors.New("number out of range for u128")

// verifiedMarkerParseUint128 reads a u128 as serde_json's deserialize_u128 does: only a run of decimal digits (a sign, fraction or exponent is an error) whose value fits in 128 bits.
func verifiedMarkerParseUint128(literal string) (Uint128, error) {
	if literal == "" {
		return Uint128{}, errVerifiedMarkerUint128
	}
	for i := 0; i < len(literal); i++ {
		if literal[i] < '0' || literal[i] > '9' {
			return Uint128{}, errVerifiedMarkerUint128
		}
	}
	value, ok := new(big.Int).SetString(literal, 10)
	if !ok || value.BitLen() > 128 {
		return Uint128{}, errVerifiedMarkerUint128
	}
	lo := new(big.Int).And(value, new(big.Int).SetUint64(^uint64(0))).Uint64()
	hi := new(big.Int).Rsh(value, 64).Uint64()
	return Uint128{Hi: hi, Lo: lo}, nil
}

// verifiedMarkerCompareFiles orders files as Rust sorts its (String, u64, u128) tuples.
func verifiedMarkerCompareFiles(a, b VerifiedFile) int {
	return cmp.Or(
		cmp.Compare(a.Name, b.Name),
		cmp.Compare(a.Size, b.Size),
		cmp.Compare(a.ModifiedNanos.Hi, b.ModifiedNanos.Hi),
		cmp.Compare(a.ModifiedNanos.Lo, b.ModifiedNanos.Lo),
	)
}

// verifiedMarkerLossy 复用与 Rust 路径转换相同的 UTF-8 替换规则。
func verifiedMarkerLossy(value string) string { return text.LossyUTF8(value) }
