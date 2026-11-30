package difftest

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"unicode/utf8"
)

// byteSensitive reports whether a file must match byte for byte, the persisted places design section 4.2 lists: the preferences document's pretty output, runtime-options.json, whose size is part of its contract, and the cloud sync state holding the value_digest baselines. Everything else that parses as JSON is compared as values.
func byteSensitive(rel string) bool {
	switch path.Base(rel) {
	case "preferences.json", "runtime-options.json":
		return true
	}
	return strings.HasSuffix(rel, "cloud-sync/state.json") || strings.HasSuffix(rel, "cloud-sync/pending.json")
}

type treeEntry struct {
	raw  string // path as written, relative to the root
	dir  bool
	mode fs.FileMode
	data []byte
}

// readTree lists the directories and regular files under root by normalised relative path, root itself as ".". A root that does not exist has no entries. Symbolic links are listed with the mode they carry and no content.
func readTree(root string, n *Normalizer) (map[string]treeEntry, error) {
	out := map[string]treeEntry{}
	var names []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root && os.IsNotExist(err) {
				return fs.SkipAll
			}
			return err
		}
		names = append(names, p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Normalised in the order of the raw names, so ordinals in names follow the directory layout.
	sort.Strings(names)
	for _, p := range names {
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(p)
		if err != nil {
			return nil, err
		}
		e := treeEntry{raw: filepath.ToSlash(rel), dir: info.IsDir(), mode: info.Mode()}
		if info.Mode().IsRegular() {
			if e.data, err = os.ReadFile(p); err != nil {
				return nil, err
			}
		}
		out[n.String(filepath.ToSlash(rel))] = e
	}
	return out, nil
}

// compareTrees compares the state roots of the two sides, placeholder by placeholder, and returns the number of entries compared and the differences.
func compareTrees(rootsA, rootsB map[string]string, nA, nB *Normalizer) (int, []Diff) {
	phs := make([]string, 0, len(rootsA))
	for ph := range rootsA {
		phs = append(phs, ph)
	}
	sort.Strings(phs)
	var diffs []Diff
	files := 0
	tree := func(detail string) { diffs = append(diffs, Diff{Where: "tree", Detail: detail}) }
	for _, ph := range phs {
		ta, err := readTree(rootsA[ph], nA)
		if err != nil {
			tree(fmt.Sprintf("%s: reading A: %v", ph, err))
			continue
		}
		tb, err := readTree(rootsB[ph], nB)
		if err != nil {
			tree(fmt.Sprintf("%s: reading B: %v", ph, err))
			continue
		}
		keys := map[string]bool{}
		for k := range ta {
			keys[k] = true
		}
		for k := range tb {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			name := ph + "/" + k
			a, inA := ta[k]
			b, inB := tb[k]
			switch {
			case !inB:
				tree(fmt.Sprintf("%s exists only in A (%s)", name, a.raw))
				continue
			case !inA:
				tree(fmt.Sprintf("%s exists only in B (%s)", name, b.raw))
				continue
			}
			files++
			if a.mode != b.mode {
				tree(fmt.Sprintf("%s: mode A %v, B %v", name, a.mode, b.mode))
			}
			if a.dir || b.dir || !a.mode.IsRegular() || !b.mode.IsRegular() {
				continue
			}
			if d := compareContent(k, a.data, b.data, nA, nB); d != "" {
				tree(name + ": " + d)
			}
		}
	}
	return files, diffs
}

// compareContent compares two versions of one file and describes the first difference, or returns "".
func compareContent(rel string, a, b []byte, nA, nB *Normalizer) string {
	// The sides' directories and the ids they drew differ, so those are replaced by placeholders first; nothing else is touched before a byte comparison.
	pa, pb := a, b
	if utf8.Valid(a) && utf8.Valid(b) {
		pa, pb = []byte(nA.Text(string(a))), []byte(nB.Text(string(b)))
	}
	if byteSensitive(rel) {
		return compareBytes(pa, pb)
	}
	va, errA := nA.JSON(a)
	vb, errB := nB.JSON(b)
	if errA == nil && errB == nil {
		if reflect.DeepEqual(va, vb) {
			return ""
		}
		return fmt.Sprintf("JSON values differ: A %s, B %s", clip(Encode(va)), clip(Encode(vb)))
	}
	if la, lb, ok := jsonLines(a, b); ok {
		if len(la) != len(lb) {
			return fmt.Sprintf("A has %d JSON lines, B %d", len(la), len(lb))
		}
		for i := range la {
			va, _ := nA.JSON(la[i])
			vb, _ := nB.JSON(lb[i])
			if !reflect.DeepEqual(va, vb) {
				return fmt.Sprintf("JSON line %d differs: A %s, B %s", i+1, clip(Encode(va)), clip(Encode(vb)))
			}
		}
		return ""
	}
	return compareBytes(pa, pb)
}

// jsonLines splits both files into their non-empty lines when every line of both is a JSON document.
func jsonLines(a, b []byte) ([][]byte, [][]byte, bool) {
	split := func(data []byte) ([][]byte, bool) {
		var out [][]byte
		for l := range bytes.SplitSeq(data, []byte("\n")) {
			if len(bytes.TrimSpace(l)) == 0 {
				continue
			}
			if _, err := decodeJSON(l); err != nil {
				return nil, false
			}
			out = append(out, l)
		}
		return out, len(out) > 0
	}
	la, okA := split(a)
	lb, okB := split(b)
	return la, lb, okA && okB
}

func compareBytes(a, b []byte) string {
	if bytes.Equal(a, b) {
		return ""
	}
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	window := func(d []byte) string {
		lo, hi := max(i-16, 0), min(i+16, len(d))
		return fmt.Sprintf("%q", d[lo:hi])
	}
	return fmt.Sprintf("bytes differ at offset %d (A %d bytes, B %d bytes): A %s, B %s", i, len(a), len(b), window(a), window(b))
}
