//go:build linux && !android

package linux

import (
	"os"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/vocabulary"
)

// This file is crates/settings-host/src/linux_dictionary.rs's linux.read_aloud (:1-81): the 背单词 card's speaker, as the Tauri read_aloud command made it speak. The WebKitGTK of some distributions has no speech synthesis, so the settings run speech-dispatcher's own spd-say instead of linking a speech library. Only the part the shared layer reads as English is spoken (vocabulary.ReadAloudText), and the call returns once spd-say started, without waiting for it to finish. core/svc's linux_shell area answers the method.

const (
	// ReadAloudProgram is speech-dispatcher's command line (linux_dictionary.rs:16-17).
	ReadAloudProgram = "spd-say"
	// ReadAloudMaxTextBytes is the longest text accepted; the shared layer reads at most 64 characters of it anyway (linux_dictionary.rs:19-20).
	ReadAloudMaxTextBytes = 64 * 1024
)

// The failures of linux.read_aloud (linux_dictionary.rs:3).
const (
	// ReadAloudNotEnglish: nothing in the text reads as English.
	ReadAloudNotEnglish = "read_aloud_not_english"
	// ReadAloudUnavailable: no spd-say on PATH.
	ReadAloudUnavailable = "read_aloud_unavailable"
	// ReadAloudFailed: spd-say would not start.
	ReadAloudFailed = "read_aloud_failed"
)

// ReadAloudProgramOnPath is the first executable spd-say in path, a PATH value (program_on_path, linux_dictionary.rs:22-34). Only absolute directories count: an empty or relative entry names the current directory, which the settings app cannot trust. A candidate counts when it is a regular file, following symbolic links, with an execute bit set.
func ReadAloudProgramOnPath(path string) (string, bool) {
	// std::env::split_paths on Unix: every ':' separates, and an empty value is one empty (relative) entry.
	for _, directory := range strings.Split(path, ":") {
		if !pathtrust.IsAbs(directory) {
			continue
		}
		candidate := pathtrust.Join(directory, ReadAloudProgram)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return candidate, true
		}
	}
	return "", false
}

// ReadAloudSpeech is speech (linux_dictionary.rs:42-48): the arguments to speak text with through spd-say, or the code of why it cannot be spoken. found says whether there is an spd-say at all; the text is checked first.
func ReadAloudSpeech(text string, found bool) ([]string, string) {
	english, ok := vocabulary.ReadAloudText(text, "")
	if !ok {
		return nil, ReadAloudNotEnglish
	}
	if !found {
		return nil, ReadAloudUnavailable
	}
	return []string{"-l", "en", english}, ""
}

// ReadAloudStart starts program with arguments and nothing to read or print, and reaps it on a goroutine of its own, so the call returns while it speaks (linux_dictionary.rs:65-80); false when it would not start.
func ReadAloudStart(program string, arguments []string) bool {
	cmd := setupCommand(program, arguments)
	if cmd.Start() != nil {
		return false
	}
	go func() { _ = cmd.Wait() }()
	return true
}
