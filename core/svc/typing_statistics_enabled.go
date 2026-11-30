package svc

import (
	"errors"
	"io/fs"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/wire"
)

const (
	typingStatisticsEnabledDirectoryLimit = 16 * 1024
	typingStatisticsEnabledDocumentLimit  = 64 * 1024 * 1024
	typingStatisticsEnabledLockName       = "typing-statistics.lock"
	typingStatisticsEnabledFileName       = "typing-statistics.json"
)

type typingStatisticsEnabledDocument struct {
	Enabled bool `json:"enabled"`
}

func init() { addArea("typing_statistics_enabled", typingStatisticsEnabledRegister) }

func typingStatisticsEnabledRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "typing_statistics_enabled",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "directory", Enc: wire.EncText}},
		Ret:   "i32",
	}, typingStatisticsEnabled)
}

func typingStatisticsEnabled(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "directory", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	directory := args[0].(string)
	if len(directory) > typingStatisticsEnabledDirectoryLimit || !pathtrust.IsAbs(directory) {
		return Err("invalid", nil)
	}
	enabled, ok := typingStatisticsEnabledRead(directory)
	if !ok {
		return Err("invalid", nil)
	}
	return OK(enabled)
}

func typingStatisticsEnabledRead(directory string) (int32, bool) {
	if real, err := storage.CreateDirectoryAndCheck(directory); err != nil || !real {
		return -1, false
	}
	root, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return -1, false
	}
	defer root.Close()
	lockFile, err := root.OpenLockFile(typingStatisticsEnabledLockName)
	if err != nil {
		return -1, false
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return -1, false
	}
	defer lock.Release()
	file, err := root.OpenFile(typingStatisticsEnabledFileName)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, true
	}
	if err != nil {
		return -1, false
	}
	data, err := boundedio.ReadBoundedFile(file, typingStatisticsEnabledDocumentLimit, func() error {
		return errors.New("typing statistics document too large")
	})
	file.Close()
	if err != nil {
		return -1, false
	}
	var document typingStatisticsEnabledDocument
	if err := sjson.Unmarshal(data, &document); err != nil {
		return -1, false
	}
	if document.Enabled {
		return 1, true
	}
	return 0, true
}
