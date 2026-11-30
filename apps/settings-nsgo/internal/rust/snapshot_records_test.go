//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import "testing"

func TestConvertSnapshotRecordToEngineEntry(t *testing.T) {
	got, err := convertSnapshotRecord([]byte(`{"type":"overlay","deleted":false,"data":{"kind":"english","code":"hello","word":"你好","weight":3}}`))
	if err != nil || string(got) != `{"type":"entry","kind":"english","key":"hello","value":"你好","weight":3,"display":"你好","deleted":false,"user_inserted":true}` {
		t.Fatalf("record = %s, err=%v", got, err)
	}
}

func TestConvertSnapshotRecordSkipsValidationOnlyAndForeignRecords(t *testing.T) {
	for _, line := range []string{
		`{"type":"entry","data":{"kind":"pinyin","code":"ni","word":"你"}}`,
		`{"type":"overlay","deleted":false,"data":{"kind":"future_dictionary","code":"x","word":"未来","weight":1}}`,
	} {
		got, err := convertSnapshotRecord([]byte(line))
		if err != nil || got != nil {
			t.Fatalf("record = %s, err=%v, want skipped", got, err)
		}
	}
}

func TestConvertSnapshotRecordSkipsEnvelope(t *testing.T) {
	got, err := convertSnapshotRecord([]byte(`{"type":"header","format":"msime-dictionary-snapshot"}`))
	if err != nil || got != nil {
		t.Fatalf("header = %s, err=%v", got, err)
	}
}
