package difftest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestP2CorpusCoversManifest checks the P2 corpus as committed: in every GOOS directory of testdata/difftest/p2, each method a family's <family>.methods.json lists is called by at least one session of that directory (a step's method, or the method a job.start runs), every session names the directory's GOOS as its platform, and every family that has sessions has a manifest.
func TestP2CorpusCoversManifest(t *testing.T) {
	root := filepath.Join(p2CorpusRepoRoot(t), P2CorpusDir)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("the P2 corpus is missing: %v (record it with go run ./core/internal/difftest/p2corpus)", err)
	}
	dirs := 0
	for _, e := range entries {
		if !e.IsDir() {
			t.Errorf("%s/%s is not a GOOS directory", P2CorpusDir, e.Name())
			continue
		}
		dirs++
		goos := e.Name()
		t.Run(goos, func(t *testing.T) {
			dir := filepath.Join(root, goos)
			sessions, err := LoadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			manifests, err := LoadManifests(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(sessions) == 0 || len(manifests) == 0 {
				t.Fatalf("%d sessions and %d manifests", len(sessions), len(manifests))
			}
			called := map[string]bool{}
			families := map[string]bool{}
			for _, s := range sessions {
				if s.Platform != goos {
					t.Errorf("%s was recorded on %q, not %s", s.Name, s.Platform, goos)
				}
				families[p2CorpusFamily(s.Name)] = true
				for _, m := range SessionMethods(s) {
					called[m] = true
				}
			}
			listed := map[string]bool{}
			for _, m := range manifests {
				if m.GOOS != goos {
					t.Errorf("%s%s is for %q, not %s", m.Family, ManifestSuffix, m.GOOS, goos)
				}
				listed[m.Family] = true
				if len(m.Methods) == 0 {
					t.Errorf("%s%s lists no method", m.Family, ManifestSuffix)
				}
				for _, method := range m.Methods {
					if !called[method] {
						t.Errorf("%s%s lists %s, which no session of %s calls", m.Family, ManifestSuffix, method, goos)
					}
				}
			}
			for f := range families {
				if !listed[f] {
					t.Errorf("family %s has sessions in %s but no %s%s", f, goos, f, ManifestSuffix)
				}
			}
		})
	}
	if dirs == 0 {
		t.Fatalf("%s holds no GOOS directory", P2CorpusDir)
	}
}

// p2CorpusFamily is the family part of a P2 session name <family>.<n>.
func p2CorpusFamily(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[:i]
	}
	return name
}

func p2CorpusRepoRoot(t *testing.T) string {
	t.Helper()
	repo, err := RepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	return repo
}
