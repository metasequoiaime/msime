package catalog

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
)

type apngFrame struct {
	width, height uint32
	compressed    []byte
}

// checkAPNG 逐帧校验 APNG，默认 IDAT 已由调用方完整解码。
func checkAPNG(chunks []byte, canvas image.Config, remainingPixels uint64) (uint32, error) {
	var declared, frames, sequence uint32
	var seenIDAT, defaultIsFrame bool
	var header []byte
	var palette []byte
	var frame *apngFrame
	for len(chunks) >= 12 {
		size := uint64(binary.BigEndian.Uint32(chunks[:4]))
		if size+12 > uint64(len(chunks)) {
			return 0, errInvalidImage
		}
		end := int(size) + 8
		chunk := chunks[:end+4]
		chunks = chunks[len(chunk):]
		kind, data := string(chunk[4:8]), chunk[8:end]
		switch kind {
		case "IHDR":
			header = data
		case "PLTE", "tRNS":
			if !seenIDAT {
				palette = append(palette, chunk...)
			}
		case "acTL":
			if declared != 0 || seenIDAT || len(data) != 8 || !validPNGChunkCRC(chunk) {
				return 0, errInvalidImage
			}
			declared = binary.BigEndian.Uint32(data)
			if declared == 0 {
				return 0, errInvalidImage
			}
			if declared > maxAnimationFrames {
				return 0, errTooManyFrames
			}
		case "fcTL":
			if declared == 0 || len(data) != 26 || !validPNGChunkCRC(chunk) || binary.BigEndian.Uint32(data) != sequence {
				return 0, errInvalidImage
			}
			if frame != nil && !frame.decode(header, palette) {
				return 0, errInvalidImage
			}
			sequence++
			frames++
			if frames > declared {
				return 0, errInvalidImage
			}
			if !seenIDAT {
				if frames != 1 || !validPNGDefaultFrame(data, canvas) {
					return 0, errInvalidImage
				}
				defaultIsFrame = true
				continue
			}
			width, height := binary.BigEndian.Uint32(data[4:8]), binary.BigEndian.Uint32(data[8:12])
			x, y := binary.BigEndian.Uint32(data[12:16]), binary.BigEndian.Uint32(data[16:20])
			if width == 0 || height == 0 || uint64(x)+uint64(width) > uint64(canvas.Width) ||
				uint64(y)+uint64(height) > uint64(canvas.Height) || data[24] > 2 || data[25] > 1 {
				return 0, errInvalidImage
			}
			frame = &apngFrame{width: width, height: height}
		case "IDAT":
			if frame != nil {
				return 0, errInvalidImage
			}
			seenIDAT = true
			if declared == 0 {
				continue
			}
			images := declared
			if !defaultIsFrame {
				images++
			}
			if uint64(canvas.Width)*uint64(canvas.Height)*uint64(images) > remainingPixels {
				return 0, errImageDimensions
			}
		case "fdAT":
			if frame == nil || len(data) < 4 || !validPNGChunkCRC(chunk) || binary.BigEndian.Uint32(data) != sequence {
				return 0, errInvalidImage
			}
			sequence++
			frame.compressed = append(frame.compressed, data[4:]...)
		case "IEND":
			if declared == 0 {
				return 1, nil
			}
			if !seenIDAT || declared != frames || (frame != nil && !frame.decode(header, palette)) {
				return 0, errInvalidImage
			}
			if !defaultIsFrame {
				frames++
			}
			return frames, nil
		}
	}
	return 0, errInvalidImage
}

func validPNGChunkCRC(chunk []byte) bool {
	end := len(chunk) - 4
	return crc32.ChecksumIEEE(chunk[4:end]) == binary.BigEndian.Uint32(chunk[end:])
}

// decode 把帧的压缩像素包装成同一种色型的独立 PNG，交给标准解码器校验。
func (frame *apngFrame) decode(canvasHeader, palette []byte) bool {
	if len(canvasHeader) != 13 || len(frame.compressed) == 0 {
		return false
	}
	var header [13]byte
	copy(header[:], canvasHeader)
	binary.BigEndian.PutUint32(header[:4], frame.width)
	binary.BigEndian.PutUint32(header[4:8], frame.height)
	data := appendPNGChunk([]byte("\x89PNG\r\n\x1a\n"), "IHDR", header[:])
	data = append(data, palette...)
	data = appendPNGChunk(data, "IDAT", frame.compressed)
	data = appendPNGChunk(data, "IEND", nil)
	_, err := png.Decode(bytes.NewReader(data))
	return err == nil
}

func appendPNGChunk(out []byte, kind string, data []byte) []byte {
	out = binary.BigEndian.AppendUint32(out, uint32(len(data)))
	start := len(out)
	out = append(out, kind...)
	out = append(out, data...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[start:]))
}
