package sync

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	Root       = "msime-dictionary/"
	V1         = "msime-dictionary/v1/"
	FormatFile = "msime-dictionary/v1/format.json"
)

func EpochDir(epoch uint64) string {
	return fmt.Sprintf("%sepoch-%06d/", V1, epoch)
}

func EventPath(epoch, seq uint64) string {
	return fmt.Sprintf("%se-%012d.json", EpochDir(epoch), seq)
}

func CheckpointPath(epoch uint64) string {
	return EpochDir(epoch) + "checkpoint.json"
}

func ParseEpochName(name string) (uint64, bool) {
	if !strings.HasPrefix(name, "epoch-") {
		return 0, false
	}
	return parseDigits(strings.TrimPrefix(name, "epoch-"), 6)
}

func ParseEventName(name string) (uint64, bool) {
	if !strings.HasPrefix(name, "e-") || !strings.HasSuffix(name, ".json") {
		return 0, false
	}
	digits := strings.TrimSuffix(strings.TrimPrefix(name, "e-"), ".json")
	return parseDigits(digits, 12)
}

func parseDigits(value string, length int) (uint64, bool) {
	if len(value) != length || value == "" {
		return 0, false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return 0, false
		}
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	return parsed, err == nil
}
