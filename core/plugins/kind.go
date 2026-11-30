// Package plugins 提供插件类型、保留名称和社区条目的共享规则。
package plugins

import (
	"runtime"
	"slices"

	"msime/core/base/text"
)

type Kind string

const (
	Sound        Kind = "sound"
	Music        Kind = "music"
	CommandTable Kind = "command_table"
	Effect       Kind = "effect"
	PhraseTable  Kind = "phrase_table"
	Helpcode     Kind = "helpcode"
	Wordbook     Kind = "wordbook"
	SymbolSet    Kind = "symbol_set"
	Script       Kind = "script"
)

func (Kind) SerdeVariants() []string {
	kinds := []string{"sound", "music", "command_table", "effect", "phrase_table", "helpcode", "wordbook", "symbol_set"}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" || runtime.GOOS == "linux" {
		kinds = append(kinds, "script")
	}
	return kinds
}

func (kind Kind) Supported() bool { return slices.Contains(kind.SerdeVariants(), string(kind)) }

func (kind Kind) ValidExternalID(id string) bool {
	return kind.Supported() && text.SafeID(id) && !IsBuiltin(kind, id)
}

// IsBuiltin 判断插件类型下的保留包名称。
func IsBuiltin(kind Kind, id string) bool {
	switch kind {
	case Sound:
		switch id {
		case "default", "twinkle", "msime-typewriter", "msime-bubble", "msime-8bit", "msime-woodblock",
			"msime-pentatonic", "msime-canon", "msime-ode-to-joy":
			return true
		}
	case Music:
		return id == "msime-music-lofi" || id == "msime-music-ambient"
	case PhraseTable:
		return id == "latex-symbols"
	case Script:
		return id == "uuid"
	}
	return false
}

func IsOfficial(kind Kind, id string) bool {
	return kind != Sound && kind != Music && IsBuiltin(kind, id)
}

func CommunityKindsDeclaration() string {
	declaration := "kinds=phrase_table,helpcode,wordbook,symbol_set"
	if Script.Supported() {
		declaration += ",script"
	}
	return declaration
}
