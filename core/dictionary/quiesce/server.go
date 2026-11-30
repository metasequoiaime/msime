package quiesce

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
)

// The Windows Server's release, asked for over its auxiliary pipe with the UTF-16LE message DictionaryQuiesce and given back with DictionaryResume (platforms/windows/common/AuxMessage.h; quiesce.rs:391-455). It answers "OK" only once its sessions really are gone, so that reply, not a write getting through, is what makes the exclusive lock safe to take. It gives the sessions back by itself 30 seconds after the last DictionaryQuiesce.

const (
	// PipeBaseName is the Server's auxiliary pipe without the \\.\pipe\ prefix and the edition suffix; the same as FANY_IME_AUX_NAMED_PIPE of shared/contracts/windows_ipc.h (quiesce.rs:395).
	PipeBaseName = "FanyImeAuxNamedPipe"
	// VerbQuiesce asks the Server to release its sessions.
	VerbQuiesce = "DictionaryQuiesce"
	// VerbResume gives them back.
	VerbResume = "DictionaryResume"
)

// PipeName is the auxiliary pipe of the edition whose Windows name suffix is nameSuffix (name_suffix in shared/contracts/editions.json, `.<id>` for every edition, full included), for example \\.\pipe\FanyImeAuxNamedPipe.full (server::pipe_name, quiesce.rs:397-402, and WindowsIdentity::pipe_name, crates/client-core/src/edition.rs:134-143). With several editions installed, dictionary maintenance asks only its own edition's Server. An edition without a Windows identity has no pipe; the caller does not ask then.
func PipeName(nameSuffix string) string {
	return `\\.\pipe\` + PipeBaseName + nameSuffix
}

// Message is verb as the Server reads it: UTF-16LE without a terminator (server::message, quiesce.rs:404-406).
func Message(verb string) []byte {
	units := utf16.Encode([]rune(verb))
	out := make([]byte, 0, 2*len(units))
	for _, unit := range units {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}
	return out
}

// Answered reports whether reply is the Server's release: UTF-16LE "OK" and nothing else (server::answered, quiesce.rs:408-411).
func Answered(reply []byte) bool {
	return bytes.Equal(reply, []byte("O\x00K\x00"))
}
