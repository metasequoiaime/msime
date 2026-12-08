package cloudsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/dictionary/snapshot"
)

func TestMarkDirtyDoesNothingWhenDisabled(t *testing.T) {
	marked, err := MarkDirty(t.TempDir(), "settings")
	if err != nil || marked {
		t.Fatalf("marked=%v err=%v", marked, err)
	}
}

func TestDisableKeepingLocalClosesCloudClearedState(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, directoryName)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	state := `{"version":2,"enabled":true,"account_id":"synthetic-account","state_version":4,"sections":{"settings":{"cleared":true},"skins":{},"phrases":{},"dictionary":{"choice":"use_cloud"}}}`
	if err := os.WriteFile(filepath.Join(directory, "state.json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := DisableKeepingLocal(root, "synthetic-account", time.UnixMilli(1_700_000_000_000))
	if err != nil || value["outcome"] != nil || value["enabled"] != false || value["disabled_on_cloud_cleared"] != true {
		t.Fatalf("value=%#v err=%v", value, err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "state.json"))
	if err != nil || strings.Contains(string(data), `"choice":"use_cloud"`) {
		t.Fatalf("state=%s err=%v", data, err)
	}
}

func TestMarkDirtyIncrementsGenerationWhenEnabled(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, directoryName)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	state := `{"version":2,"enabled":true,"sections":{"settings":{"generation":3,"clean":1}}}`
	if err := os.WriteFile(filepath.Join(directory, "state.json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	marked, err := MarkDirty(root, "settings")
	if err != nil || !marked {
		t.Fatalf("marked=%v err=%v", marked, err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "state.json"))
	if err != nil || string(data) == state {
		t.Fatalf("state=%s err=%v", data, err)
	}
}

func TestResetDictionaryClearsActivationAndMarksWhenEnabled(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, directoryName)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	state := `{"version":2,"enabled":true,"sections":{"dictionary":{"generation":3,"clean":1,"activation":"pending"}}}`
	if err := os.WriteFile(filepath.Join(directory, "state.json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	marked, err := ResetDictionary(root)
	if err != nil || !marked {
		t.Fatalf("marked=%v err=%v", marked, err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "state.json"))
	if err != nil || string(data) == state {
		t.Fatalf("state=%s err=%v", data, err)
	}
}

func TestResetDictionaryWithSnapshotCancelsTheBoundAccount(t *testing.T) {
	root := t.TempDir()
	stateDirectory := filepath.Join(root, "cloud-state")
	cloudDirectory := filepath.Join(stateDirectory, directoryName)
	if err := os.MkdirAll(cloudDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cloudDirectory, "state.json"), []byte(`{"version":2,"enabled":true,"account_id":"account-synthetic","sections":{"dictionary":{"activation":"pending"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	queueDirectory := filepath.Join(root, "snapshot-queue")
	if err := os.MkdirAll(queueDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(queueDirectory, "state.json"), []byte(`{"version":1,"request":{"id":"00000000-0000-4000-8000-000000000001","accountId":"account-synthetic","cloudRevision":1,"expectedLocalVersion":"local-v1:legacy:0000000000000000000000000000000000000000000000000000000000000000","fileSha256":"0000000000000000000000000000000000000000000000000000000000000000","status":"queued"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	marked, err := ResetDictionaryWithSnapshot(stateDirectory, queueDirectory)
	if err != nil || !marked {
		t.Fatalf("marked=%v err=%v", marked, err)
	}
	state, err := snapshot.Read(queueDirectory)
	if err != nil || state.Request != nil {
		t.Fatalf("queue state=%+v err=%v", state, err)
	}
	cloudState, err := os.ReadFile(filepath.Join(cloudDirectory, "state.json"))
	if err != nil || string(cloudState) == `{"version":2,"enabled":true,"account_id":"account-synthetic","sections":{"dictionary":{"activation":"pending"}}}` {
		t.Fatalf("cloud state=%s err=%v", cloudState, err)
	}
}

func TestPeekMissingDirectoryReturnsClosedStatus(t *testing.T) {
	value, err := Peek(t.TempDir())
	if err != nil || value["enabled"] != false || value["status_line"] != "云同步已关闭" {
		t.Fatalf("value=%v err=%v", value, err)
	}
}

func TestStatusLineMatchesCloudSyncPolicyPriority(t *testing.T) {
	for _, test := range []struct {
		name       string
		enabled    bool
		disabled   bool
		failure    any
		cleared    bool
		trimmed    bool
		unheld     int
		lastSynced any
		want       string
	}{
		{name: "closed", want: "云同步已关闭"},
		{name: "closed after clear", disabled: true, want: "云端数据已被清空，已关闭同步，本机数据没有改动"},
		{name: "failure", enabled: true, failure: map[string]any{"message": "合成失败"}, want: "合成失败"},
		{name: "cleared", enabled: true, cleared: true, want: "云端数据已被清空，请选择合并、使用云端或关闭同步"},
		{name: "trimmed", enabled: true, trimmed: true, want: "自定义皮肤太多，只同步了最近的设计"},
		{name: "unheld", enabled: true, unheld: 2, want: "云端有 2 条常用语超出本机上限，未下载但已保留"},
		{name: "never synced", enabled: true, want: "云同步已开启 · 尚未同步"},
		{name: "recent", enabled: true, lastSynced: uint64(1_700_000_000_000), want: "已同步 · 最近 2 小时前"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := StatusLine(test.enabled, test.disabled, test.failure, test.cleared, test.trimmed, test.unheld, test.lastSynced, 1_700_007_200_000)
			if got != test.want {
				t.Fatalf("status line = %q, want %q", got, test.want)
			}
		})
	}
}

func TestRelativeAgoHandlesClockRewind(t *testing.T) {
	if got := relativeAgo(1_000, 2_000); got != "刚刚" {
		t.Fatalf("rewound clock = %q", got)
	}
}
