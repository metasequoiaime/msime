package resources_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/resources"
)

// resourcesDescribe describes directory and fails the test on an error.
func resourcesDescribe(t *testing.T, directory string, spec resources.ResourceSet) *resources.VerifiedMarker {
	t.Helper()
	marker, err := resources.DescribeVerifiedMarker(directory, spec)
	if err != nil {
		t.Fatal(err)
	}
	return marker
}

// resourcesWriteMarker stands in for VerifiedMarker::write, which stays in Rust in P2: the bytes are serde_json::to_vec's.
func resourcesWriteMarker(t *testing.T, path string, marker *resources.VerifiedMarker) {
	t.Helper()
	encoded, err := sjson.Marshal(marker)
	if err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, path, encoded)
}

// What the marker may skip and what it must not (resources.rs:1441-1506): a different resource set, a file that grew or shrank, a file written again or a missing file puts the hashing back.
func TestVerifiedMarkerOnlyMatchesTheFilesItRecorded(t *testing.T) {
	directory := t.TempDir()
	spec := resourcesSpecification()
	artifact := filepath.Join(directory, "msime-pinyin.db")
	resourcesWrite(t, artifact, []byte("fixture"))

	recorded := resourcesDescribe(t, directory, spec)
	if recorded == nil {
		t.Fatal("every artifact is present")
	}
	if again := resourcesDescribe(t, directory, spec); !again.Equal(recorded) {
		t.Fatalf("an untouched directory describes as %+v, recorded %+v", again, recorded)
	}
	generation, _ := spec.Generation()
	if recorded.Generation != generation || recorded.Directory != directory || len(recorded.Files) != 1 || recorded.Files[0].Name != "msime-pinyin.db" || recorded.Files[0].Size != 7 || len(recorded.Entries) != 1 || recorded.Entries[0] != "msime-pinyin.db" {
		t.Fatalf("recorded %+v", recorded)
	}

	// A different resource set never matches, even over the same bytes.
	other := resourcesSpecification()
	other.SourceCommit = strings.Repeat("b", 40)
	if resourcesDescribe(t, directory, other).Equal(recorded) {
		t.Fatal("the generation is not part of the record")
	}

	// Rewritten at the same length with the modification time moved on explicitly, so clock or file system resolution cannot hide it.
	info, err := os.Stat(artifact)
	if err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, artifact, []byte("FIXTURE"))
	modified := info.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(artifact, modified, modified); err != nil {
		t.Fatal(err)
	}
	if resourcesDescribe(t, directory, spec).Equal(recorded) {
		t.Fatal("a rewritten file of the same size matched")
	}

	// A different length is caught whatever the clock did.
	resourcesWrite(t, artifact, []byte("fixture-and-more"))
	grown := resourcesDescribe(t, directory, spec)
	if grown == nil || grown.Files[0].Size == recorded.Files[0].Size {
		t.Fatalf("grown %+v", grown)
	}

	// A missing artifact is not describable, so there is nothing to compare and it is hashed.
	if err := os.Remove(artifact); err != nil {
		t.Fatal(err)
	}
	if marker := resourcesDescribe(t, directory, spec); marker != nil {
		t.Fatalf("described %+v", marker)
	}
}

// resources.rs:1508-1538, the part that needs no symbolic link.
func TestVerifiedMarkerMissesUnpinnedEntries(t *testing.T) {
	directory := t.TempDir()
	spec := resourcesSpecification()
	resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), []byte("fixture"))
	if resourcesDescribe(t, directory, spec) == nil {
		t.Fatal("not described")
	}
	// Verification rejects files outside the pinned set, so the fast path must stop matching when one appears.
	resourcesWrite(t, filepath.Join(directory, "unexpected.db"), []byte("fixture"))
	if marker := resourcesDescribe(t, directory, spec); marker != nil {
		t.Fatalf("described %+v", marker)
	}
	if err := os.Remove(filepath.Join(directory, "unexpected.db")); err != nil {
		t.Fatal(err)
	}
	// helpcodes must be a real directory, and then it is recorded.
	resourcesWrite(t, filepath.Join(directory, "helpcodes"), nil)
	if marker := resourcesDescribe(t, directory, spec); marker != nil {
		t.Fatalf("a helpcodes file was described: %+v", marker)
	}
	if err := os.Remove(filepath.Join(directory, "helpcodes")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(directory, "helpcodes"), 0o700); err != nil {
		t.Fatal(err)
	}
	marker := resourcesDescribe(t, directory, spec)
	if marker == nil || len(marker.Entries) != 2 || marker.Entries[0] != "helpcodes" || marker.Entries[1] != "msime-pinyin.db" {
		t.Fatalf("described %+v", marker)
	}
	// An unlistable directory is a miss, an invalid specification an error.
	if marker := resourcesDescribe(t, filepath.Join(directory, "missing"), spec); marker != nil {
		t.Fatalf("described %+v", marker)
	}
	invalid := resourcesSpecification()
	invalid.SourceCommit = ""
	if _, err := resources.DescribeVerifiedMarker(directory, invalid); !errors.Is(err, resources.ErrInvalidManifest) {
		t.Fatalf("invalid specification: %v", err)
	}
}

// A marker that cannot be read is a miss, not a failure (resources.rs:1540-1591, without the Rust-only write half).
func TestVerifiedMarkerAnUnusableMarkerFallsBackToHashing(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "verified-resources.json")
	if resources.ReadVerifiedMarker(path) != nil {
		t.Fatal("absent")
	}
	resourcesWrite(t, path, []byte("{ not json"))
	if resources.ReadVerifiedMarker(path) != nil {
		t.Fatal("unparseable")
	}
	resourcesWrite(t, path, []byte(`{"generation":"a"}`))
	if resources.ReadVerifiedMarker(path) != nil {
		t.Fatal("an older or newer shape")
	}

	spec := resourcesSpecification()
	resourceDirectory := filepath.Join(directory, "resources")
	if err := os.Mkdir(resourceDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	resourcesWrite(t, filepath.Join(resourceDirectory, "msime-pinyin.db"), []byte("fixture"))
	marker := resourcesDescribe(t, resourceDirectory, spec)
	resourcesWriteMarker(t, path, marker)
	if read := resources.ReadVerifiedMarker(path); !read.Equal(marker) {
		t.Fatalf("round trip read %+v, wrote %+v", read, marker)
	}

	resourcesWrite(t, path, bytes.Repeat([]byte(" "), resources.MaxMarkerBytes+1))
	if resources.ReadVerifiedMarker(path) != nil {
		t.Fatal("an oversized marker was read")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if resources.ReadVerifiedMarker(path) != nil {
		t.Fatal("a directory was read as a marker")
	}
}

// The marker bytes are serde_json's for the Rust struct: files are (String, u64, u128) tuples, so a u128 beyond 64 bits round-trips and every shape serde_json refuses is a miss.
func TestVerifiedMarkerReadsTheRustShape(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "verified-resources.json")
	document := `{"generation":"` + strings.Repeat("c", 64) + `","directory":"/r/水杉","files":[["msime-english.db",0,0],["msime-pinyin.db",7,340282366920938463463374607431768211455]],"entries":["helpcodes","msime-english.db","msime-pinyin.db"]}`
	resourcesWrite(t, path, []byte(document))
	marker := resources.ReadVerifiedMarker(path)
	want := &resources.VerifiedMarker{
		Generation: strings.Repeat("c", 64),
		Directory:  "/r/水杉",
		Files: []resources.VerifiedFile{
			{Name: "msime-english.db"},
			{Name: "msime-pinyin.db", Size: 7, ModifiedNanos: resources.Uint128{Hi: ^uint64(0), Lo: ^uint64(0)}},
		},
		Entries: []string{"helpcodes", "msime-english.db", "msime-pinyin.db"},
	}
	if !marker.Equal(want) {
		t.Fatalf("read %+v", marker)
	}
	encoded, err := sjson.Marshal(marker)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != document {
		t.Fatalf("wrote %s", encoded)
	}
	if got := (resources.Uint128{Hi: 1, Lo: 2}).String(); got != "18446744073709551618" {
		t.Fatalf("u128 %s", got)
	}

	files := func(tuple string) string {
		return `{"generation":"g","directory":"d","files":[` + tuple + `],"entries":[]}`
	}
	for _, bad := range []string{
		files(`["a",1,340282366920938463463374607431768211456]`),
		files(`["a",1,-1]`),
		files(`["a",1,1.0]`),
		files(`["a",1,1e3]`),
		files(`["a",1,"1"]`),
		files(`["a",1.0,1]`),
		files(`["a",-1,1]`),
		files(`["a",18446744073709551616,1]`),
		files(`["a",1]`),
		files(`["a",1,1,1]`),
		files(`[1,1,1]`),
		files(`null`),
		`{"generation":"g","directory":"d","files":[],"entries":[],"extra":1}`,
		`{"generation":"g","directory":"d","files":[]}`,
		`{"generation":"g","directory":null,"files":[],"entries":[]}`,
		`{"generation":"g","directory":"d","files":[],"entries":[]} {}`,
	} {
		resourcesWrite(t, path, []byte(bad))
		if marker := resources.ReadVerifiedMarker(path); marker != nil {
			t.Fatalf("%s read as %+v", bad, marker)
		}
	}
	resourcesWrite(t, path, []byte(files(`["a",18446744073709551615,0]`)))
	if marker := resources.ReadVerifiedMarker(path); marker == nil || marker.Files[0].Size != ^uint64(0) {
		t.Fatalf("u64 max read as %+v", marker)
	}
}

// to_string_lossy replaces each maximal invalid subpart with one U+FFFD (Rust's Utf8Chunks), so a non-UTF-8 directory describes as Rust describes it; Go's strings.ToValidUTF8 would merge whole runs instead.
func TestVerifiedMarkerDirectoryIsLossyLikeRust(t *testing.T) {
	for input, want := range map[string]string{
		"/r/水杉":                      "/r/水杉",
		"r\xe2\x82A\xff\xf0\x9f\x98": "r�A��",
		"\xed\xa0\x80":               "���",
		"\xe0\x80\xaf":               "���",
		"\xf4\x90\x80\x80":           "����",
		"\xc3":                       "�",
		"a\xf1\x80\x80b":             "a�b",
		"\xef\xbf\xbd":               "�",
	} {
		if got := resources.VerifiedMarkerLossyForTest(input); got != want {
			t.Fatalf("%q became %q, want %q", input, got, want)
		}
	}
}
