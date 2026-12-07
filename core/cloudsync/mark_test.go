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
