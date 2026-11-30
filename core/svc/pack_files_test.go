package svc

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestPackFilesReadsBundledSoundAndMusicPacks(t *testing.T) {
	root, err := filepath.Abs("../../resources/sound-packs")
	if err != nil {
		t.Fatal(err)
	}
	core := wire.New(wire.Options{})
	defer core.Close()
	packFilesRegister(core, &Deps{})
	sound, err := core.Call(context.Background(), "key_sound_pack", []byte(`{"sound_packs":"`+root+`","pack":"default"}`))
	if err != nil || !bytes.Contains(sound, []byte(`"mode":"keys"`)) || !bytes.Contains(sound, []byte(`"builtin":true`)) {
		t.Fatalf("sound=%s err=%v", sound, err)
	}
	music, err := core.Call(context.Background(), "music_pack", []byte(`{"sound_packs":"`+root+`","pack":"msime-music-lofi"}`))
	if err != nil || !bytes.Contains(music, []byte(`"max_track_seconds":900`)) {
		t.Fatalf("music=%s err=%v", music, err)
	}
}

func TestPackFilesRejectsRelativePaths(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	packFilesRegister(core, &Deps{})
	raw, err := core.Call(context.Background(), "key_sound_pack", []byte(`{"sound_packs":"relative","pack":"default"}`))
	if err != nil || string(raw) != `{"error":"sound pack paths must be absolute","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestPackFilesReadsInstalledMusicPackFromMusicDirectory(t *testing.T) {
	state := t.TempDir()
	directory := filepath.Join(state, "plugins", "music", "demo")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nkind = \"music\"\nid = \"demo\"\nname = \"Demo\"\nversion = \"1.0\"\nlicense = \"CC0-1.0\"\n[music]\ntracks = [\"track.ogg\"]\n"
	if err := os.WriteFile(filepath.Join(directory, "plugin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "track.ogg"), []byte("OggSsynthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	core := wire.New(wire.Options{})
	defer core.Close()
	packFilesRegister(core, &Deps{})
	raw, err := core.Call(context.Background(), "music_pack", []byte(`{"state_root":"`+state+`","pack":"demo"}`))
	if err != nil || !bytes.Contains(raw, []byte(`"id":"demo"`)) || !bytes.Contains(raw, []byte("track.ogg")) {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestPackFilesRejectsUnlistedFilesAndInvalidAudioSignature(t *testing.T) {
	state := t.TempDir()
	directory := filepath.Join(state, "plugins", "music", "bad")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nkind = \"music\"\nid = \"bad\"\nname = \"Bad\"\nversion = \"1.0\"\nlicense = \"CC0-1.0\"\n[music]\ntracks = [\"track.ogg\"]\n"
	if err := os.WriteFile(filepath.Join(directory, "plugin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "track.ogg"), []byte("not ogg"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "stray.bin"), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	core := wire.New(wire.Options{})
	defer core.Close()
	packFilesRegister(core, &Deps{})
	raw, err := core.Call(context.Background(), "music_pack", []byte(`{"state_root":"`+state+`","pack":"bad"}`))
	if err != nil || string(raw) != `{"error":"plugin is not available","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}
