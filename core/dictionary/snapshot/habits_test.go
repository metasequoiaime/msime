package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// habitsLines 把记录行拼成一份输入习惯文件，footer 的条数和校验和按实际内容算。
func habitsLines(records ...string) string {
	body := `{"type":"header","format":"` + HabitsFormat + `","version":1}` + "\n"
	for _, record := range records {
		body += record + "\n"
	}
	return habitsFooter(body, len(records))
}

// habitsFooter 在 body 后追加 footer（含换行）：条数由调用方给，校验和是 body 的 SHA-256。
func habitsFooter(body string, records int) string {
	digest := sha256.Sum256([]byte(body))
	return body + `{"type":"footer","records":` + strconv.Itoa(records) + `,"sha256":"` + hex.EncodeToString(digest[:]) + `"}` + "\n"
}

// habitsRecords 是每种能写进日志的输入习惯各一条。
var habitsRecords = []string{
	`{"type":"bigram","previous":"你","word":"好","count":2}`,
	`{"type":"trigram","earlier":"很","previous":"你","word":"好","count":2}`,
	`{"type":"pick","previous_code":"ni","previous_word":"你","code":"hao","word":"好","count":3,"updated_at":1700000000}`,
	`{"type":"typo","typed":"nihap","intended":"nihao","accepted":4,"updated_at":1700000000}`,
	`{"type":"suppression","input":"nihao","commits":5,"updated_at":1700000000}`,
	`{"type":"pin","context":"abc","word":"你好","updated_at":1700000000}`,
}

func writeHabits(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "habits.ndjson")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInspectHabitsCountsEveryStorableKind(t *testing.T) {
	path := writeHabits(t, habitsLines(habitsRecords...))
	habits, err := InspectHabits(path)
	if err != nil {
		t.Fatal(err)
	}
	if habits != len(habitsRecords) {
		t.Fatalf("habits = %d", habits)
	}
}

func TestInspectHabitsAcceptsAnEmptyLog(t *testing.T) {
	path := writeHabits(t, habitsLines())
	habits, err := InspectHabits(path)
	if err != nil {
		t.Fatal(err)
	}
	if habits != 0 {
		t.Fatalf("habits = %d", habits)
	}
}

func TestInspectHabitsRejectsBrokenDocuments(t *testing.T) {
	header := `{"type":"header","format":"` + HabitsFormat + `","version":1}` + "\n"
	pick := `{"type":"pick","previous_code":"ni","previous_word":"你","code":"hao","word":"好","count":3,"updated_at":1700000000}` + "\n"
	valid := habitsLines(habitsRecords...)
	cases := map[string]string{
		"header version":                         `{"type":"header","format":"` + HabitsFormat + `","version":2}` + "\n",
		"header format":                          `{"type":"header","format":"other","version":1}` + "\n",
		"header is json but has a fourth member": `{"type":"header","format":"` + HabitsFormat + `","version":1,"extra":1}` + "\n",
		"no footer":                              header + pick,
		"footer count":                           header + pick + `{"type":"footer","records":0,"sha256":"` + strings.Repeat("0", 64) + `"}` + "\n",
		"footer checksum":                        header + pick + `{"type":"footer","records":2,"sha256":"` + strings.Repeat("0", 64) + `"}` + "\n",
		"footer after footer":                    header + pick + `{"type":"footer","records":2,"sha256":"` + strings.Repeat("0", 64) + `"}` + "\n" + `{"type":"footer","records":2,"sha256":"` + strings.Repeat("0", 64) + `"}` + "\n",
		"record after footer":                    valid + `{"type":"pin","context":"abc","word":"你好","updated_at":1}` + "\n",
		"unknown kind":                           header + `{"type":"unknown"}` + "\n",
		"uppercase typo":                         header + `{"type":"typo","typed":"Nihoa","intended":"nihao","accepted":4,"updated_at":1}` + "\n",
		"typo equal":                             header + `{"type":"typo","typed":"nihao","intended":"nihao","accepted":4,"updated_at":1}` + "\n",
		"typo count zero":                        header + `{"type":"typo","typed":"nihap","intended":"nihao","accepted":0,"updated_at":1}` + "\n",
		"typo count over":                        header + `{"type":"typo","typed":"nihap","intended":"nihao","accepted":1001,"updated_at":1}` + "\n",
		"negative time":                          header + `{"type":"pin","context":"abc","word":"你好","updated_at":-1}` + "\n",
		"empty previous":                         header + `{"type":"bigram","previous":"","word":"好","count":2}` + "\n",
		"count zero":                             header + `{"type":"bigram","previous":"你","word":"好","count":0}` + "\n",
		"empty line":                             header + "\n",
		"cr line":                                header + pick[:len(pick)-1] + "\r\n",
		"no final newline":                       valid[:len(valid)-1],
		"line too long":                          header + strings.Repeat("a", maxHabitsLineBytes+1),
		"not utf-8 json":                         header + "\xff\n",
	}
	for name, content := range cases {
		path := writeHabits(t, content)
		if _, err := InspectHabits(path); err == nil || !errors.Is(err, errHabitsDocument) {
			t.Fatalf("%s: err = %v, want %v", name, err, errHabitsDocument)
		}
	}
}

func TestInspectHabitsRejectsPathAndMissingFile(t *testing.T) {
	if _, err := InspectHabits("relative.ndjson"); !errors.Is(err, errHabitsPath) {
		t.Fatalf("relative path: err = %v", err)
	}
	if _, err := InspectHabits(filepath.Join(t.TempDir(), "missing.ndjson")); !errors.Is(err, errHabitsUnavailable) {
		t.Fatalf("missing file: err = %v", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "target.ndjson")
	if err := os.WriteFile(path, []byte(habitsLines(habitsRecords...)), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.ndjson")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectHabits(link); !errors.Is(err, errSnapshotUnavailable) {
		t.Fatalf("symlinked file: err = %v", err)
	}
}

// TestInspectHabitsReadsALineAtTheLimit 钉住读取上限：内容正好 maxHabitsLineBytes 字节的一行加换行可以，再多一字节就不行。
func TestInspectHabitsReadsALineAtTheLimit(t *testing.T) {
	atLimit := strings.Repeat("a", maxHabitsLineBytes-1)
	path := writeHabits(t, habitsLines(`{"type":"pin","context":"`+atLimit+`","word":"x","updated_at":1}`))
	if _, err := InspectHabits(path); err == nil {
		t.Fatal("a record with a key over the limit should fail")
	}
	// 一行正好 maxHabitsLineBytes 字节（含换行）仍可读，随后被内容规则拒绝，而不是报读不出来。
	line := strings.Repeat("b", maxHabitsLineBytes-1)
	path = writeHabits(t, habitsLines(line))
	if _, err := InspectHabits(path); !errors.Is(err, errHabitsDocument) {
		t.Fatalf("a line at the limit: err = %v", err)
	}
}

func TestQueueHabitsMergeCopiesTheValidatedFile(t *testing.T) {
	preferences := t.TempDir()
	content := habitsLines(habitsRecords...)
	path := writeHabits(t, content)
	pending := filepath.Join(preferences, HabitsPendingName)
	if err := os.WriteFile(pending, []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := QueueHabitsMerge(preferences, path)
	if err != nil {
		t.Fatal(err)
	}
	if result["queued"] != true || result["habits"] != len(habitsRecords) {
		t.Fatalf("result = %v", result)
	}
	data, err := os.ReadFile(pending)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != content {
		t.Fatalf("pending = %q", data)
	}
}

func TestQueueHabitsMergeWritesNothingWithoutHabits(t *testing.T) {
	preferences := t.TempDir()
	path := writeHabits(t, habitsLines())
	pending := filepath.Join(preferences, HabitsPendingName)
	if err := os.WriteFile(pending, []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := QueueHabitsMerge(preferences, path)
	if err != nil {
		t.Fatal(err)
	}
	if result["queued"] != false || result["habits"] != 0 {
		t.Fatalf("result = %v", result)
	}
	data, err := os.ReadFile(pending)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "stale\n" {
		t.Fatalf("pending was replaced: %q", data)
	}
}

func TestQueueHabitsMergeRejectsRelativePaths(t *testing.T) {
	path := writeHabits(t, habitsLines(habitsRecords...))
	if _, err := QueueHabitsMerge("relative", path); !errors.Is(err, errHabitsPath) {
		t.Fatalf("relative preferences: err = %v", err)
	}
	if _, err := QueueHabitsMerge(t.TempDir(), "relative.ndjson"); !errors.Is(err, errHabitsPath) {
		t.Fatalf("relative source: err = %v", err)
	}
}
