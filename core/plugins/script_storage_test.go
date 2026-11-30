package plugins

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func storageFixture(t *testing.T, enabled bool, capabilities []string, epoch uint64) (string, *ScriptStorage) {
	t.Helper()
	root := t.TempDir()
	write, err := LockRootWrite(root)
	if err != nil {
		t.Fatal(err)
	}
	grants := emptyScriptGrants()
	grants.Plugins = []ScriptGrant{{ID: "synthetic", Hash: strings.Repeat("a", 64), Enabled: enabled, Granted: capabilities}}
	if err := writeScriptGrants(write.Directory, grants); err != nil {
		t.Fatal(err)
	}
	settings := emptyScriptSettings()
	settings.Plugins["synthetic"] = ScriptPluginSettings{Values: map[string]any{"number": uint64(7)}, StorageEpoch: epoch}
	if err := writeScriptSettings(write.Directory, settings); err != nil {
		t.Fatal(err)
	}
	if err := write.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := NewScriptStorage(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, store
}

func TestScriptStorageWritesCheckCapabilityAndEpochWithoutChangingDocuments(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, granted := range []bool{false, true} {
			var capabilities []string
			if granted {
				capabilities = []string{"persist_data"}
			}
			root, store := storageFixture(t, enabled, capabilities, 7)
			before := map[string][]byte{}
			for _, name := range []string{ScriptGrantsFile, ScriptSettingsFile} {
				before[name], _ = os.ReadFile(filepath.Join(root, name))
			}
			for _, epoch := range []uint64{6, 7, 8} {
				accepted, err := store.Write("synthetic", epoch, []byte("synthetic-storage"))
				if err != nil || accepted != (granted && epoch == 7) {
					t.Fatalf("enabled=%v granted=%v epoch=%d saved=%v err=%v", enabled, granted, epoch, accepted, err)
				}
			}
			data, epoch, err := store.Read("synthetic")
			if err != nil || epoch != 7 || granted && string(data) != "synthetic-storage" || !granted && len(data) != 0 {
				t.Fatalf("read: %q epoch=%d err=%v", data, epoch, err)
			}
			for name, contents := range before {
				after, err := os.ReadFile(filepath.Join(root, name))
				if err != nil || !bytes.Equal(after, contents) {
					t.Fatalf("write changed %s", name)
				}
			}
		}
	}
}

func TestScriptStorageClearRefusesStaleBufferAndPreservesSettings(t *testing.T) {
	root, store := storageFixture(t, true, []string{"persist_data"}, 9)
	if saved, err := store.Write("synthetic", 9, []byte("synthetic-old")); !saved || err != nil {
		t.Fatal(saved, err)
	}
	write, err := LockRootWrite(root)
	if err != nil {
		t.Fatal(err)
	}
	epoch, err := ClearScriptData(write.Directory, "synthetic", true)
	if closeErr := write.Close(); err != nil || closeErr != nil || epoch != 10 {
		t.Fatal(epoch, err, closeErr)
	}
	if saved, err := store.Write("synthetic", 9, []byte("synthetic-stale")); saved || err != nil {
		t.Fatal("old buffer revived cleared data", saved, err)
	}
	data, epoch, err := store.Read("synthetic")
	if err != nil || len(data) != 0 || epoch != 10 {
		t.Fatal(data, epoch, err)
	}
	if saved, err := store.Write("synthetic", 10, bytes.Repeat([]byte{0xab}, MaxScriptStorageBytes)); !saved || err != nil {
		t.Fatal("exact storage limit rejected", saved, err)
	}
	if saved, err := store.Write("synthetic", 10, make([]byte, MaxScriptStorageBytes+1)); saved || err != nil {
		t.Fatal("oversized storage accepted", saved, err)
	}
	if saved, err := store.Write("synthetic", 10, nil); !saved || err != nil {
		t.Fatal("empty storage did not remove data", saved, err)
	}
	if _, err := os.Stat(filepath.Join(root, ScriptDataDirectory, "synthetic.bin")); !os.IsNotExist(err) {
		t.Fatal("empty buffer retained file", err)
	}
}

func TestScriptStorageRejectsInvalidIDAndMissingRootWithoutCreatingIt(t *testing.T) {
	if _, err := NewScriptStorage("relative"); err == nil {
		t.Fatal("relative storage root accepted")
	}
	root := filepath.Join(t.TempDir(), "missing")
	store, err := NewScriptStorage(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"synthetic", "../outside", ""} {
		if saved, err := store.Write(id, 0, []byte("synthetic")); saved || err != nil {
			t.Fatal(saved, err)
		}
		data, epoch, err := store.Read(id)
		if err != nil || epoch != 0 || len(data) != 0 {
			t.Fatal(data, epoch, err)
		}
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("storage access created root")
	}
}
