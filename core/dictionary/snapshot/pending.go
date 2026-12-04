// 词库快照里的输入记录（本地备份恢复，`crates/host-api/src/dictionary_snapshot.rs` 的 `queue_learning_merge`）：把用户从备份里恢复的输入记录挑出来，另存成 `preferences` 下的一份快照文件等键盘空闲时合并。Android 上改工作词库要独占维护权，设置页拿不到，所以只排队；真正合并进本机词库仍由 Rust 的 Engine 完成。
package snapshot

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"path/filepath"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

// 待合并的输入记录在 `preferences_directory` 下的文件名（`PENDING_LEARNING_NAME`）；认领和重试的那两个见 DiscardPendingLearning 里的清单。
const pendingLearningName = "pending-learning-merge.ndjson"

var (
	// errSnapshotUnavailable 是快照文件的读取失败，`queue_learning_merge` 把整份文件的 IO 错误和坏行都报成它。
	errSnapshotUnavailable = errors.New("snapshot file unavailable")
	// errSnapshotDocument 是一行不是快照格式里的严格 JSON 对象。
	errSnapshotDocument = errors.New("invalid snapshot document")
)

// LearningRecordLines 校验快照并返回其中可交给 Engine 合并的学习记录行。
func LearningRecordLines(source string) ([][]byte, Metadata, error) {
	metadata, err := Inspect(source)
	if err != nil {
		return nil, Metadata{}, err
	}
	file, err := storage.OpenPrivateFile(source)
	if err != nil {
		return nil, Metadata{}, errSnapshotUnavailable
	}
	defer file.Close()
	reader := bufio.NewReaderSize(file, MaxLineBytes)
	lines := make([][]byte, 0, metadata.EngineRecords)
	for {
		line, ok, err := readSnapshotLine(reader)
		if err != nil {
			return nil, Metadata{}, err
		}
		if !ok {
			break
		}
		object, ok := strictObject(line)
		if !ok {
			return nil, Metadata{}, errSnapshotDocument
		}
		if isLearningRecord(object) {
			lines = append(lines, append([]byte(nil), line...))
		}
	}
	return lines, metadata, nil
}

// QueueLearningMerge 把 `source`（本地备份里的词库快照）中的输入记录挑出来，另存成一份只有这些记录的快照，放在 `preferences` 下等键盘合并。`source` 先按云端格式完整校验，挑出来的文件写完再校验一遍。返回 `{queued, learning}`：快照里没有输入记录（旧版本导出的备份）时 `queued` 为假，什么也不写。还没被认领的一份会被替换。
func QueueLearningMerge(preferencesDirectory, source string) (map[string]any, error) {
	if !pathtrust.IsAbs(preferencesDirectory) || !pathtrust.IsAbs(source) {
		return nil, errors.New("invalid snapshot path")
	}
	metadata, err := Inspect(source)
	if err != nil {
		return nil, err
	}
	if err := storage.RejectSymlink(source); err != nil {
		return nil, errSnapshotUnavailable
	}
	file, err := storage.OpenPrivateFile(source)
	if err != nil {
		return nil, errSnapshotUnavailable
	}
	defer file.Close()
	header, err := sjson.Marshal(map[string]any{
		"type": "header", "format": "msime-dictionary-snapshot", "version": 1, "revision": metadata.CloudRevision,
	})
	if err != nil {
		return nil, errSnapshotDocument
	}
	body := make([]byte, 0, 64*1024)
	body = append(body, header...)
	body = append(body, '\n')
	learning, err := appendLearningRecords(bufio.NewReaderSize(file, MaxLineBytes), &body)
	if err != nil {
		return nil, err
	}
	if learning == 0 {
		return map[string]any{"queued": false, "learning": 0}, nil
	}
	if body, err = appendSnapshotFooter(body, learning); err != nil {
		return nil, err
	}
	return queueLearningFile(preferencesDirectory, body, learning)
}

// appendLearningRecords 逐行读 `source`，把输入记录原样追加到 body 并返回条数；其他行跳过。行的读法与 `SnapshotFileRecords::read_line` 相同：最后一行可以没有换行符，空行、以 `\r` 结尾的行和过长的行都是坏文件。
func appendLearningRecords(reader *bufio.Reader, body *[]byte) (int, error) {
	learning := 0
	for {
		line, ok, err := readSnapshotLine(reader)
		if err != nil {
			return 0, err
		}
		if !ok {
			return learning, nil
		}
		object, ok := strictObject(line)
		if !ok {
			return 0, errSnapshotDocument
		}
		if isLearningRecord(object) {
			*body = append(*body, line...)
			*body = append(*body, '\n')
			learning++
		}
	}
}

// readSnapshotLine 给出一行（不含 `\n`）。读到文件尾返回 ok=false；空行、以 `\r` 结尾的行、以及一行连同换行符超过 MaxLineBytes 的都是坏文件（没有换行符的最后一行按 MaxLineBytes 之前的长度算）。
func readSnapshotLine(reader *bufio.Reader) ([]byte, bool, error) {
	raw, err := reader.ReadBytes('\n')
	if len(raw) == 0 {
		if err == nil || errors.Is(err, io.EOF) {
			return nil, false, nil
		}
		return nil, false, errSnapshotUnavailable
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false, errSnapshotUnavailable
	}
	if raw[len(raw)-1] == '\n' {
		if len(raw) > MaxLineBytes {
			return nil, false, errSnapshotUnavailable
		}
		line := raw[:len(raw)-1]
		if len(line) == 0 || line[len(line)-1] == '\r' {
			return nil, false, errSnapshotUnavailable
		}
		return line, true, nil
	}
	// 最后一行没有换行符：Rust 读到文件尾时把已攒下的内容当作一行，长度正好到上限也被拒。
	if len(raw) >= MaxLineBytes {
		return nil, false, errSnapshotUnavailable
	}
	return raw, true, nil
}

// appendSnapshotFooter 追加 footer：条数是 header 加输入记录，校验和是前面所有字节（含每行的 `\n`）。
func appendSnapshotFooter(body []byte, learning int) ([]byte, error) {
	checksum := sha256.Sum256(body)
	footer, err := sjson.Marshal(map[string]any{
		"type": "footer", "records": uint64(1 + learning), "sha256": hex.EncodeToString(checksum[:]),
	})
	if err != nil {
		return nil, errSnapshotDocument
	}
	body = append(body, footer...)
	body = append(body, '\n')
	return body, nil
}

// queueLearningFile 校验写好的快照再发布成待合并的文件（`publish_learning_queue`）。
func queueLearningFile(preferencesDirectory string, body []byte, learning int) (map[string]any, error) {
	if _, err := InspectReader(bytes.NewReader(body)); err != nil {
		return nil, err
	}
	if err := storage.ReplacePrivateFile(filepath.Join(preferencesDirectory, pendingLearningName), body); err != nil {
		return nil, errSnapshotUnavailable
	}
	return map[string]any{"queued": true, "learning": learning}, nil
}

// isLearningRecord 判断一份快照里的记录是不是输入记录：学习调权（`user_inserted:false` 的 overlay）、删除记录（`deleted:true` 的 overlay）、固定位置和选词计数。用户自己的词（`entry` 和与它配对的 overlay）不是。
func isLearningRecord(object map[string]any) bool {
	kind, _ := object["type"].(string)
	switch kind {
	case "position", "selection":
		return true
	case "overlay":
		if deleted, ok := object["deleted"].(bool); ok && deleted {
			return true
		}
		data, _ := object["data"].(map[string]any)
		if data != nil {
			if inserted, ok := data["user_inserted"].(bool); ok && !inserted {
				return true
			}
		}
	}
	return false
}
