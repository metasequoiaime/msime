//go:build hostlib && ((darwin && !ios) || (linux && !android) || windows)

package rust

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/dictionary/snapshot"
	"msime/core/engine"
	"msime/core/prefs"
	"msime/settings-nsgo/internal/hostenv"
)

func TestHostLibraryStagesAndPublishesSnapshot(t *testing.T) {
	sqlite, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 is needed for the synthetic dictionary fixture")
	}
	root := t.TempDir()
	makeDirectory := func(name string) string {
		t.Helper()
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	paths := snapshot.VersionPaths{
		Resources: makeDirectory("resources"), UserData: makeDirectory("user"),
		Cache: makeDirectory("cache"), Dictionaries: makeDirectory("dictionaries"),
	}
	writeSQL := func(dir, filename, sql string) {
		t.Helper()
		if log, err := exec.Command(sqlite, filepath.Join(dir, filename), sql).CombinedOutput(); err != nil {
			t.Fatalf("synthetic dictionary: %v: %s", err, log)
		}
	}
	writeSQL(paths.Resources, "msime-pinyin.db", `
		CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);
		CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
		CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER);
		CREATE INDEX idx_quick_parases_key_weight ON quick_parases(key,weight DESC);`)
	writeSQL(paths.Resources, "msime-english.db", `
		CREATE TABLE english_words(word TEXT, display TEXT, weight INTEGER, UNIQUE(word,display));`)

	transport, err := openPurego(os.Getenv(hostenv.EnvHostLibrary))
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	host := transport.(*hostAPITransport)
	local, err := host.engine.ReadSnapshotLocalVersion(paths)
	if err != nil {
		t.Fatal(err)
	}
	_, expected, _ := snapshot.SplitLocalVersion(local)
	options, err := sjson.Marshal(map[string]any{
		"api_version": 1, "preferences": prefs.DefaultPreferences(), "resources": paths.Resources,
		"user_data": paths.UserData, "cache": paths.Cache, "dictionaries": paths.Dictionaries,
	})
	if err != nil {
		t.Fatal(err)
	}
	scratch, discard, err := snapshot.CreateStagingDirectory(makeDirectory("staging"), paths)
	if err != nil {
		t.Fatal(err)
	}
	defer discard()

	const stream = `{"type":"selection","data":{"context":"ab","code":"ab","word":"合成","count":2}}
`
	source := filepath.Join(root, "snapshot.ndjson")
	if err := os.WriteFile(source, []byte(stream), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	next := snapshotStageReader{reader: newSnapshotReader(context.Background(), file, snapshotFixtureDigest(stream)), remaining: 1}
	contentID := strings.Repeat("a", 64)
	staged, err := host.engine.SnapshotStage(engine.SnapshotStagePaths(paths), filepath.Join(scratch, "generation"), contentID, 1, 1, next.next)
	if err != nil {
		t.Fatal(err)
	}
	if !next.complete {
		t.Fatal("Engine returned before verifying the complete record stream")
	}
	const receipt = "b5d717a3-e45f-403e-8eda-b81176a07401"
	if err := snapshot.WriteActivationReceipt(staged.UserData, receipt); err != nil {
		t.Fatal(err)
	}
	payload, err := sjson.Marshal(snapshotPublishStagedRequest{
		Options: options, Scratch: scratch, ContentID: contentID, ExpectedVersion: expected,
	})
	if err != nil {
		t.Fatal(err)
	}
	ptr, length := bytesArgForSnapshot(payload)
	raw, err := takeCString(host.snapshotPublishStaged(ptr, length, snapshotPublishCallback()), host.free)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeSnapshotResponse(raw); err != nil {
		t.Fatal(err)
	}
	activated, err := host.engine.ReadSnapshotLocalVersion(paths)
	if generation, digest, ok := snapshot.SplitLocalVersion(activated); err != nil || !ok || generation != receipt || digest == expected {
		t.Fatalf("published version = %q, %v", activated, err)
	}
}
