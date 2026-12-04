package snapshot

import (
	"os"
	"testing"

	"msime/core/dictionary/query"
)

type exportReaderEngine struct{}
type exportReader struct{ done bool }

func (exportReaderEngine) OpenDictionaryReader(query.Paths) (query.Reader, error) {
	return &exportReader{}, nil
}
func (r *exportReader) Close() error { return nil }
func (r *exportReader) Read(request query.ReadRequest) (query.RawPage, error) {
	if r.done {
		return query.RawPage{}, nil
	}
	r.done = true
	return query.RawPage{Entries: []query.RawEntry{{Kind: "pinyin", Key: "ni", Value: "你", Weight: 3}}, HasMore: false}, nil
}

func TestExportLocalSnapshotUsesGoFormatAndStateStream(t *testing.T) {
	destination := t.TempDir() + "/snapshot.ndjson"
	result, err := ExportLocalSnapshot(destination, true, exportReaderEngine{}, query.Paths{Resources: "/r", UserData: "/u", Cache: "/c", Dictionaries: "/d"}, func(emit func([]byte) bool) error {
		emit([]byte(`{"type":"position","context":"ni","key":"ni","value":"你","position":2}`))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if result["entries"] != 1 || result["positions"] != 1 || result["learning"] != 1 {
		t.Fatalf("result = %#v", result)
	}
	if _, err := os.Stat(destination); err != nil {
		t.Fatal(err)
	}
}
