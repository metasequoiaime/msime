package snapshot

import (
	"errors"
	"os"
	"path/filepath"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

var pendingLearningFiles = [...]string{
	"pending-learning-merge.ndjson",
	"pending-learning-merge.claimed.ndjson",
	"pending-learning-merge.attempts",
	"pending-habits-merge.ndjson",
	"pending-habits-merge.claimed.ndjson",
	"pending-habits-merge.attempts",
}

// DiscardPendingLearning 删除 reset 前尚未合并的输入记录和输入习惯。
func DiscardPendingLearning(preferencesDirectory string) error {
	if !pathtrust.IsAbs(preferencesDirectory) {
		return ErrInvalid
	}
	if err := storage.RejectSymlink(preferencesDirectory); err != nil {
		return ErrUnavailable
	}
	for _, name := range pendingLearningFiles {
		err := os.Remove(filepath.Join(preferencesDirectory, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return ErrUnavailable
		}
	}
	return nil
}
