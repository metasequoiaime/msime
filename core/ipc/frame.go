// Package ipc 实现 core-ipc/v1：有界的长度前缀 JSON，经同用户本机通道传输 wire v1 信封。
package ipc

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"
)

const MaxFrame = 1 << 20

var (
	ErrFrame         = errors.New("core ipc: invalid frame")
	ErrFrameTooLarge = errors.New("core ipc: frame exceeds 1 MiB")
	ErrClosed        = errors.New("core ipc: connection closed")
	ErrProtocol      = errors.New("core ipc: invalid protocol message")
	ErrInUse         = errors.New("core ipc: endpoint is in use")
	ErrPeer          = errors.New("core ipc: peer is not the current user")
	ErrUnsupported   = errors.New("core ipc: local transport is unavailable on this platform")
	ErrBusy          = errors.New("core ipc: request capacity reached")
)

func readFrame(reader io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(reader, header[:]); err != nil {
		return nil, err
	}
	length := binary.LittleEndian.Uint32(header[:])
	if length > MaxFrame {
		return nil, ErrFrameTooLarge
	}
	if length == 0 {
		return nil, ErrFrame
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(reader, data); err != nil {
		return nil, err
	}
	if !utf8.Valid(data) || !json.Valid(data) {
		return nil, ErrFrame
	}
	return data, nil
}

func writeFrame(writer io.Writer, data []byte) error {
	if len(data) > MaxFrame {
		return ErrFrameTooLarge
	}
	if len(data) == 0 || !utf8.Valid(data) || !json.Valid(data) {
		return ErrFrame
	}
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], uint32(len(data)))
	for _, part := range [][]byte{header[:], data} {
		for len(part) > 0 {
			n, err := writer.Write(part)
			if n > 0 {
				part = part[n:]
			}
			if err != nil {
				return err
			}
			if n == 0 {
				return io.ErrShortWrite
			}
		}
	}
	return nil
}
