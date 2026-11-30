//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSnapshotStageReaderChecksCountAndDigestAtEOF(t *testing.T) {
	const input = `{"type":"header"}
{"type":"entry"}
{"type":"overlay","deleted":false,"data":{"kind":"future_kind","code":"a","word":"z","weight":1}}
{"type":"selection","data":{"context":"a","code":"b","word":"c","count":1}}
{"type":"footer"}
`
	path := filepath.Join(t.TempDir(), "snapshot.ndjson")
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name       string
		records    int
		digest     string
		wantResult int64
	}{
		{"verified", 2, snapshotFixtureDigest(input), 0},
		{"too many", 3, snapshotFixtureDigest(input), -1},
		{"too few", 1, snapshotFixtureDigest(input), -1},
		{"changed", 2, snapshotFixtureDigest(input + " "), -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			reader := snapshotStageReader{
				reader:    newSnapshotReader(context.Background(), file, test.digest),
				remaining: test.records,
			}
			buffer := make([]byte, 1024)
			got := reader.next(buffer)
			if test.records != 1 {
				if got <= 0 || !strings.Contains(string(buffer[:got]), `"key":"b"`) {
					t.Fatalf("expected converted selection, got %d", got)
				}
				got = reader.next(buffer)
			}
			if got != test.wantResult || reader.complete != (test.wantResult == 0) {
				t.Fatalf("end of stream = %d, complete = %t", got, reader.complete)
			}
		})
	}
}
