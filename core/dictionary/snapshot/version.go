package snapshot

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io/fs"
	"strings"
	"unicode/utf8"
	"uuid"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

const activationReceiptName = ".msime-snapshot-activation"

// VersionPaths 是版本摘要依次绑定的四个引擎目录。
type VersionPaths struct {
	Resources    string
	UserData     string
	Cache        string
	Dictionaries string
}

// SplitLocalVersion 从队列版本中取出激活代次和原始摘要。
func SplitLocalVersion(value string) (generation, digest string, valid bool) {
	prefix, tail, ok := strings.Cut(value, ":")
	if !ok || prefix != "local-v1" {
		return "", "", false
	}
	generation, digest, ok = strings.Cut(tail, ":")
	if !ok || !isLowerHex(digest, 64) {
		return "", "", false
	}
	if generation != "legacy" {
		id, err := uuid.Parse(generation)
		if err != nil || id.String() != generation {
			return "", "", false
		}
	}
	return generation, digest, true
}

// LocalVersion 组合激活代次和原始摘要，供队列状态文件使用。
func LocalVersion(generation, digest string) (string, error) {
	value := "local-v1:" + generation + ":" + digest
	if _, _, valid := SplitLocalVersion(value); !valid {
		return "", errors.New("invalid snapshot local version")
	}
	return value, nil
}

// ReadLocalVersion 在调用方持有共享词库租约时读取队列版本。引擎负责扫描日志，Go 负责路径摘要和激活回执。
func ReadLocalVersion(paths VersionPaths, readRevision func() (string, error)) (string, error) {
	hash := sha256.New()
	hash.Write([]byte("msime-host-dictionary-version-v1"))
	var size [8]byte
	for _, path := range []string{paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries} {
		if !pathtrust.IsAbs(path) {
			return "", errors.New("invalid snapshot path")
		}
		canonical, err := canonicalVersionPath(path)
		if err != nil {
			return "", errors.New("snapshot path unavailable")
		}
		if !utf8.ValidString(canonical) {
			return "", errors.New("invalid snapshot path")
		}
		binary.BigEndian.PutUint64(size[:], uint64(len(canonical)))
		hash.Write(size[:])
		hash.Write([]byte(canonical))
	}
	revision, err := readRevision()
	if err != nil {
		return "", err
	}
	if !isLowerHex(revision, 64) {
		return "", errors.New("invalid snapshot revision")
	}
	hash.Write([]byte(revision))
	generation, err := readActivationGeneration(paths.UserData)
	if err != nil {
		return "", err
	}
	return LocalVersion(generation, hex.EncodeToString(hash.Sum(nil)))
}

func readActivationGeneration(userData string) (string, error) {
	path := pathtrust.Join(userData, activationReceiptName)
	if storage.RejectSymlink(path) != nil {
		return "", errors.New("snapshot activation receipt unavailable")
	}
	file, err := storage.OpenPrivateFileIn(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "legacy", nil
	}
	if err != nil {
		return "", errors.New("snapshot activation receipt unavailable")
	}
	defer file.Close()
	data, err := boundedio.ReadBounded(file, 36)
	if err != nil {
		return "", errors.New("invalid snapshot activation receipt")
	}
	id, err := uuid.Parse(string(data))
	if err != nil || id.String() != string(data) {
		return "", errors.New("invalid snapshot activation receipt")
	}
	return string(data), nil
}
