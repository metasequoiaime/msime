package resources_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"msime"
	"msime/core/resources"
)

// resourcesSpecification is the one-artifact fixture of resources.rs:762-772.
func resourcesSpecification() resources.ResourceSet {
	return resources.ResourceSet{
		SourceCommit: strings.Repeat("a", 40),
		Artifacts: []resources.Artifact{{
			Name:   "msime-pinyin.db",
			URL:    "https://example.invalid/msime-pinyin.db",
			SHA256: resourcesDigest([]byte("fixture")),
			Size:   7,
		}},
	}
}

func resourcesDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func resourcesFixtureArtifact(name string, data []byte) resources.Artifact {
	return resources.Artifact{
		Name:   name,
		URL:    "https://example.invalid/" + name,
		SHA256: resourcesDigest(data),
		Size:   uint64(len(data)),
	}
}

// resourcesDesktopSpecification appends the three on-demand Japanese files between the core files, so order preservation shows (resources.rs:993-1009).
func resourcesDesktopSpecification() resources.ResourceSet {
	set := resourcesSpecification()
	set.Artifacts = append(set.Artifacts,
		resourcesFixtureArtifact(resources.OnDemandJapaneseArtifacts[0], []byte("japanese")),
		resourcesFixtureArtifact(resources.OnDemandJapaneseArtifacts[1], []byte("readme")),
		resourcesFixtureArtifact(resources.OnDemandJapaneseArtifacts[2], []byte("license")),
		resourcesFixtureArtifact("msime-english.db", []byte("english")),
	)
	return set
}

func resourcesWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func resourcesWriteCore(t *testing.T, directory string) {
	t.Helper()
	resourcesWrite(t, filepath.Join(directory, "msime-pinyin.db"), []byte("fixture"))
	resourcesWrite(t, filepath.Join(directory, "msime-english.db"), []byte("english"))
}

func resourcesNames(set resources.ResourceSet) []string {
	names := make([]string, 0, len(set.Artifacts))
	for _, artifact := range set.Artifacts {
		names = append(names, artifact.Name)
	}
	return names
}

func resourcesVerify(directory string, set resources.ResourceSet) error {
	return resources.NewResourceStore(directory).Verify(directory, set)
}

func TestResourceSetOnlyAndWithoutPartitionTheSetInLockOrder(t *testing.T) {
	spec := resourcesDesktopSpecification()
	onDemand := spec.Only(resources.OnDemandJapaneseArtifacts[:])
	core := spec.Without(resources.OnDemandJapaneseArtifacts[:])
	if got := resourcesNames(onDemand); !slices.Equal(got, []string{"msime-japanese.dat", "msime-mozc_dictionary_oss_README.txt", "msime-mozc_LICENSE.txt"}) {
		t.Fatalf("only kept %v", got)
	}
	if got := resourcesNames(core); !slices.Equal(got, []string{"msime-pinyin.db", "msime-english.db"}) {
		t.Fatalf("without kept %v", got)
	}
	if onDemand.SourceCommit != spec.SourceCommit || core.SourceCommit != spec.SourceCommit {
		t.Fatal("the source commit changed")
	}
	if onDemand.Validate() != nil || core.Validate() != nil {
		t.Fatal("a partition does not validate")
	}
}

func TestResourceSetACoreOnlyDirectoryShipsAndVerifiesTheSubset(t *testing.T) {
	directory := t.TempDir()
	resourcesWriteCore(t, directory)
	spec := resourcesDesktopSpecification()
	shipped := spec.AsShippedIn(directory, resources.OnDemandJapaneseArtifacts[:])
	if got := resourcesNames(shipped); !slices.Equal(got, []string{"msime-pinyin.db", "msime-english.db"}) {
		t.Fatalf("shipped %v", got)
	}
	if err := resourcesVerify(directory, shipped); err != nil {
		t.Fatal(err)
	}
	full, _ := spec.Generation()
	subset, _ := shipped.Generation()
	if full == subset {
		t.Fatal("the subset has the full set's generation")
	}
}

func TestResourceSetAHalfPresentPairIsVerifiedAgainstTheFullSet(t *testing.T) {
	directory := t.TempDir()
	resourcesWriteCore(t, directory)
	resourcesWrite(t, filepath.Join(directory, "msime-japanese.dat"), []byte("japanese"))
	spec := resourcesDesktopSpecification()
	shipped := spec.AsShippedIn(directory, resources.OnDemandJapaneseArtifacts[:])
	if !slices.Equal(resourcesNames(shipped), resourcesNames(spec)) {
		t.Fatalf("shipped %v", resourcesNames(shipped))
	}
	err := resourcesVerify(directory, shipped)
	var existing *resources.ExistingGenerationError
	if !errors.As(err, &existing) || !strings.Contains(existing.Detail, "msime-mozc_dictionary_oss_README.txt") || !strings.Contains(existing.Detail, "msime-mozc_LICENSE.txt") {
		t.Fatalf("verify: %v", err)
	}
	want := directory + " holds 3 of the 5 pinned resources, missing: msime-mozc_LICENSE.txt, msime-mozc_dictionary_oss_README.txt"
	if existing.Detail != want {
		t.Fatalf("detail %q, want %q", existing.Detail, want)
	}
}

func TestResourceSetACompleteDirectoryShipsTheFullSet(t *testing.T) {
	directory := t.TempDir()
	resourcesWriteCore(t, directory)
	resourcesWrite(t, filepath.Join(directory, "msime-japanese.dat"), []byte("japanese"))
	resourcesWrite(t, filepath.Join(directory, "msime-mozc_dictionary_oss_README.txt"), []byte("readme"))
	resourcesWrite(t, filepath.Join(directory, "msime-mozc_LICENSE.txt"), []byte("license"))
	spec := resourcesDesktopSpecification()
	shipped := spec.AsShippedIn(directory, resources.OnDemandJapaneseArtifacts[:])
	if !slices.Equal(resourcesNames(shipped), resourcesNames(spec)) {
		t.Fatalf("shipped %v", resourcesNames(shipped))
	}
	if err := resourcesVerify(directory, shipped); err != nil {
		t.Fatal(err)
	}
}

// The user dictionary generation comes from the full lock's generation; trimming the shipped list must not change it (resources.rs:1089-1104).
func TestResourceSetTheFullGenerationIsUnchanged(t *testing.T) {
	data, err := fs.ReadFile(msime.ResourceLocks, "resources/desktop-dictionary.lock.json")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := resources.DecodeResourceSet(data)
	if err != nil {
		t.Fatal(err)
	}
	before, err := lock.Generation()
	if err != nil {
		t.Fatal(err)
	}
	_ = lock.Only(resources.OnDemandJapaneseArtifacts[:])
	_ = lock.Without(resources.OnDemandJapaneseArtifacts[:])
	shipped := lock.AsShippedIn(t.TempDir(), resources.OnDemandJapaneseArtifacts[:])
	if after, _ := lock.Generation(); after != before {
		t.Fatalf("generation moved from %s to %s", before, after)
	}
	if len(lock.Artifacts) != 12 || len(shipped.Artifacts) != 9 {
		t.Fatalf("lock has %d artifacts, shipped %d", len(lock.Artifacts), len(shipped.Artifacts))
	}
}

// Desktop, Android, HarmonyOS and iOS packages may leave out the Japanese group and the Wubi table (resources.rs:1123-1165).
func TestResourceSetDesktopAndMobileTargetsAllowOptionalGroups(t *testing.T) {
	want := [][]string{resources.OnDemandJapaneseArtifacts[:], resources.OnDemandWubiArtifacts[:]}
	for _, target := range []string{"macos", "windows", "linux", "android", "ohos", "ios"} {
		if got := resources.OnDemandArtifacts(target); !slices.EqualFunc(got, want, slices.Equal) {
			t.Fatalf("%s: %v", target, got)
		}
	}
	for _, target := range []string{"", "androi", "android ", "ohos ", "ios ", "macos ", "windows ", "linux ", "darwin"} {
		if got := resources.OnDemandArtifacts(target); len(got) != 0 {
			t.Fatalf("%q: %v", target, got)
		}
	}
	if resources.RustTargetOS("darwin") != "macos" || resources.RustTargetOS("android") != "android" {
		t.Fatal("RustTargetOS")
	}
	// On a target that allows on-demand files, a directory without the optional groups verifies against the subset.
	directory := t.TempDir()
	resourcesWriteCore(t, directory)
	spec := resourcesDesktopSpecification()
	for _, target := range []string{"android", "windows", "linux", "ohos"} {
		shipped := spec.AsShippedInGroups(directory, resources.OnDemandArtifacts(target))
		if err := resourcesVerify(directory, shipped); err != nil {
			t.Fatalf("%s: %v", target, err)
		}
	}
}

// The Wubi table and the Japanese group are left out on their own (resources.rs:1167-1213).
func TestResourceSetEachOnDemandGroupIsLeftOutOnItsOwn(t *testing.T) {
	spec := resourcesDesktopSpecification()
	spec.Artifacts = append(spec.Artifacts, resourcesFixtureArtifact(resources.OnDemandWubiArtifacts[0], []byte("wubi")))
	for _, target := range []string{"macos", "windows", "linux", "android", "ohos"} {
		groups := resources.OnDemandArtifacts(target)
		directory := t.TempDir()
		resourcesWriteCore(t, directory)
		shipped := spec.AsShippedInGroups(directory, groups)
		if got := resourcesNames(shipped); !slices.Equal(got, []string{"msime-pinyin.db", "msime-english.db"}) {
			t.Fatalf("%s: %v", target, got)
		}
		if err := resourcesVerify(directory, shipped); err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		// Like the Wubi edition: the Wubi table without the Japanese dictionary is verified as usual.
		resourcesWrite(t, filepath.Join(directory, "msime-wubi.db"), []byte("wubi"))
		shipped = spec.AsShippedInGroups(directory, groups)
		if got := resourcesNames(shipped); !slices.Equal(got, []string{"msime-pinyin.db", "msime-english.db", "msime-wubi.db"}) {
			t.Fatalf("%s: %v", target, got)
		}
		if err := resourcesVerify(directory, shipped); err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		resourcesWrite(t, filepath.Join(directory, "msime-wubi.db"), []byte("tampered"))
		if err := resourcesVerify(directory, spec.AsShippedInGroups(directory, groups)); err == nil {
			t.Fatalf("%s: a tampered Wubi table verified", target)
		}
	}
	// iOS tolerates a missing Wubi table too.
	directory := t.TempDir()
	resourcesWriteCore(t, directory)
	ios := spec.AsShippedInGroups(directory, resources.OnDemandArtifacts("ios"))
	if slices.Contains(resourcesNames(ios), "msime-wubi.db") {
		t.Fatal("iOS kept the Wubi table")
	}
	if err := resourcesVerify(directory, ios); err != nil {
		t.Fatal(err)
	}
}

func TestResourceSetAnEmptyOnDemandListKeepsTheFullSet(t *testing.T) {
	directory := t.TempDir()
	resourcesWriteCore(t, directory)
	spec := resourcesDesktopSpecification()
	if got := resourcesNames(spec.AsShippedIn(directory, nil)); !slices.Equal(got, resourcesNames(spec)) {
		t.Fatalf("shipped %v", got)
	}
}

func TestResourceSetAnArtifactNeedsAnHTTPSURL(t *testing.T) {
	with := func(url string) error {
		set := resourcesSpecification()
		set.Artifacts[0].URL = url
		return set.Validate()
	}
	if err := with("https://example.invalid/a"); err != nil {
		t.Fatal(err)
	}
	for _, url := range []string{"", "http://example.invalid/a"} {
		if err := with(url); !errors.Is(err, resources.ErrInvalidManifest) {
			t.Fatalf("%q: %v", url, err)
		}
	}
}

func TestResourceSetRejectsPathAliasesAndDuplicateNames(t *testing.T) {
	for _, name := range []string{"../secret", "a/b", `a\b`, "CON", "nul.db", "msime-pinyin.db.", ".hidden", "", "com1", "LPT9.txt", strings.Repeat("a", 129)} {
		spec := resourcesSpecification()
		spec.Artifacts[0].Name = name
		if err := spec.Validate(); !errors.Is(err, resources.ErrInvalidManifest) {
			t.Fatalf("%q: %v", name, err)
		}
		if _, err := spec.Generation(); !errors.Is(err, resources.ErrInvalidManifest) {
			t.Fatalf("%q generation: %v", name, err)
		}
	}
	for _, name := range []string{"com", "com10", "comx", "console.db", strings.Repeat("a", 128)} {
		spec := resourcesSpecification()
		spec.Artifacts[0].Name = name
		if err := spec.Validate(); err != nil {
			t.Fatalf("%q: %v", name, err)
		}
	}
	spec := resourcesSpecification()
	duplicate := spec.Artifacts[0]
	duplicate.Name = "MSIME-PINYIN.DB"
	spec.Artifacts = append(spec.Artifacts, duplicate)
	if err := spec.Validate(); !errors.Is(err, resources.ErrInvalidManifest) {
		t.Fatalf("duplicate: %v", err)
	}
}

func TestResourceSetValidateBoundsTheSetAndItsFields(t *testing.T) {
	cases := map[string]func(*resources.ResourceSet){
		"short commit":     func(s *resources.ResourceSet) { s.SourceCommit = strings.Repeat("a", 39) },
		"uppercase commit": func(s *resources.ResourceSet) { s.SourceCommit = strings.Repeat("A", 40) },
		"no artifacts":     func(s *resources.ResourceSet) { s.Artifacts = nil },
		"uppercase digest": func(s *resources.ResourceSet) { s.Artifacts[0].SHA256 = strings.ToUpper(s.Artifacts[0].SHA256) },
		"too large":        func(s *resources.ResourceSet) { s.Artifacts[0].Size = 2*1024*1024*1024 + 1 },
		"too many": func(s *resources.ResourceSet) {
			for i := range 128 {
				s.Artifacts = append(s.Artifacts, resourcesFixtureArtifact("f"+strings.Repeat("x", i), []byte("x")))
			}
		},
	}
	for name, mutate := range cases {
		spec := resourcesSpecification()
		mutate(&spec)
		if err := spec.Validate(); !errors.Is(err, resources.ErrInvalidManifest) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	spec := resourcesSpecification()
	spec.Artifacts[0].Size = 2 * 1024 * 1024 * 1024
	if err := spec.Validate(); err != nil {
		t.Fatalf("2 GiB: %v", err)
	}
}

// A lock is read as serde_json reads the deny_unknown_fields structs: unknown members, missing fields and null all fail.
func TestResourceSetDecodeFollowsSerde(t *testing.T) {
	artifact := `{"name":"a","url":"https://x","sha256":"00","size":1}`
	good := `{"source_commit":"c","artifacts":[` + artifact + `]}`
	set, err := resources.DecodeResourceSet([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if set.SourceCommit != "c" || len(set.Artifacts) != 1 || set.Artifacts[0] != (resources.Artifact{Name: "a", URL: "https://x", SHA256: "00", Size: 1}) {
		t.Fatalf("read %+v", set)
	}
	for _, document := range []string{
		`{"source_commit":"c"}`,
		`{"artifacts":[]}`,
		`{"source_commit":null,"artifacts":[]}`,
		`{"source_commit":"c","artifacts":null}`,
		`{"source_commit":"c","artifacts":[],"extra":1}`,
		`{"source_commit":"c","artifacts":[{"name":"a","url":"https://x","sha256":"00"}]}`,
		`{"source_commit":"c","artifacts":[{"name":"a","url":"https://x","sha256":"00","size":-1}]}`,
		`{"source_commit":"c","artifacts":[{"name":"a","url":"https://x","sha256":"00","size":1.5}]}`,
		`{"source_commit":"c","artifacts":[{"name":"a","url":"https://x","sha256":"00","size":1,"extra":1}]}`,
		`{"source_commit":"c","artifacts":[{"name":"a","url":null,"sha256":"00","size":1}]}`,
		good + ` x`,
	} {
		if _, err := resources.DecodeResourceSet([]byte(document)); err == nil {
			t.Fatalf("%s was read", document)
		}
	}
}
