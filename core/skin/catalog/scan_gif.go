package catalog

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/gif"
	"io"
)

// scanGIFFrames 按 GIF 逻辑画布向整包预算计费。逐帧解码可在预算用尽时停止，并避免一次保留整段动画。
func scanGIFFrames(data []byte, canvas image.Point, remainingPixels uint64, strict bool) (uint32, error) {
	const (
		screenHeader    = 13
		imageDescriptor = 10
		// 一幅常驻画布、当前原始帧以及合成画布共用三张 2048² RGBA 位图的限额。
		decodePixels = 3 * maxImageSide * maxImageSide
	)
	canvasPixels := uint64(canvas.X) * uint64(canvas.Y)
	headerEnd := screenHeader + gifColorTableSize(data[10])
	sectionStart := headerEnd
	var frames uint32
framesLoop:
	for cursor := headerEnd; cursor < len(data); {
		switch data[cursor] {
		case 0x21:
			end, ok := gifSubBlockEnd(data, cursor+2)
			if !ok {
				break framesLoop
			}
			cursor = end
		case 0x2c:
			if len(data)-cursor < imageDescriptor {
				break framesLoop
			}
			desc := data[cursor : cursor+imageDescriptor]
			left, top := binary.LittleEndian.Uint16(desc[1:3]), binary.LittleEndian.Uint16(desc[3:5])
			width, height := binary.LittleEndian.Uint16(desc[5:7]), binary.LittleEndian.Uint16(desc[7:9])
			framePixels := uint64(width) * uint64(height)
			if canvasPixels+framePixels > decodePixels {
				return 0, errImageDimensions
			}
			lzwData := cursor + imageDescriptor + gifColorTableSize(desc[9]) + 1
			end, ok := gifSubBlockEnd(data, lzwData)
			if !ok {
				break framesLoop
			}
			if err := decodeGIFFrame(data, headerEnd, sectionStart, cursor, end); err != nil {
				break framesLoop
			}
			if (left != 0 || top != 0 || int(width) != canvas.X || int(height) != canvas.Y) &&
				2*canvasPixels+framePixels > decodePixels {
				return 0, errImageDimensions
			}
			frames++
			if frames > maxAnimationFrames {
				return 0, errTooManyFrames
			}
			if canvasPixels*uint64(frames) > remainingPixels {
				return 0, errImageDimensions
			}
			sectionStart, cursor = end, end
		case 0x3b:
			if strict && frames == 0 {
				return 0, errInvalidImage
			}
			return max(1, frames), nil
		default:
			break framesLoop
		}
	}
	if strict {
		return 0, errInvalidImage
	}
	return max(1, frames), nil
}

// decodeGIFFrame 验证独立帧的像素。旧解码器在合成时裁剪超出逻辑画布的帧，
// 因此这里以帧自身尺寸为临时画布，计费仍由调用方按原画布完成。
func decodeGIFFrame(data []byte, headerEnd, sectionStart, cursor, end int) error {
	header := [13]byte(data[:13])
	desc := [10]byte(data[cursor : cursor+10])
	copy(header[6:10], desc[5:9])
	clear(desc[1:5])
	frame := io.MultiReader(
		bytes.NewReader(header[:]),
		bytes.NewReader(data[len(header):headerEnd]),
		bytes.NewReader(data[sectionStart:cursor]),
		bytes.NewReader(desc[:]),
		bytes.NewReader(data[cursor+len(desc):end]),
	)
	_, err := gif.Decode(frame)
	return err
}

func gifColorTableSize(flags byte) int {
	if flags&0x80 == 0 {
		return 0
	}
	return 3 << ((flags & 7) + 1)
}

func gifSubBlockEnd(data []byte, offset int) (int, bool) {
	for offset < len(data) {
		size := int(data[offset])
		offset++
		if size == 0 {
			return offset, true
		}
		offset += size
	}
	return 0, false
}
