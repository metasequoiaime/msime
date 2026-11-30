package catalog

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"

	"golang.org/x/image/webp"
)

var errWebPGeometry = errors.New("invalid WebP frame geometry")

type webPFrame struct {
	chunks []byte
	size   image.Point
	alpha  bool
}

// scanWebPFrames 在解码前校验全部嵌套位流的范围，再逐帧确认压缩数据。
func scanWebPFrames(data []byte, canvas image.Point, remainingPixels uint64, strict bool) (uint32, error) {
	if uint64(binary.LittleEndian.Uint32(data[4:8]))+8 != uint64(len(data)) {
		return 0, errWebPGeometry
	}
	canvasPixels := uint64(canvas.X) * uint64(canvas.Y)
	if canvasPixels > remainingPixels {
		return 0, errImageDimensions
	}
	var frames []webPFrame
	staticImage := false
	animationDeclared := false
	seenAnimationHeader := false
	for data := data[12:]; len(data) != 0; {
		kind, body, rest, err := readWebPChunk(data)
		if err != nil {
			return 0, err
		}
		data = rest
		switch kind {
		case "VP8X":
			if len(body) != 10 {
				return 0, errWebPGeometry
			}
			animationDeclared = body[0]&0x02 != 0
		case "ANIM":
			if strict && (len(body) != 6 || seenAnimationHeader || len(frames) != 0 || staticImage) {
				return 0, errWebPGeometry
			}
			seenAnimationHeader = true
		case "ANMF":
			if strict && (!animationDeclared || !seenAnimationHeader) {
				return 0, errWebPGeometry
			}
			if staticImage {
				return 0, errWebPGeometry
			}
			frame, err := readWebPFrame(canvas, body)
			if err != nil {
				return 0, err
			}
			frames = append(frames, frame)
			if len(frames) > maxAnimationFrames || canvasPixels*uint64(len(frames)) > remainingPixels {
				return 0, errImageDimensions
			}
		case "VP8 ", "VP8L":
			if staticImage || len(frames) != 0 {
				return 0, errWebPGeometry
			}
			if err := checkWebPBitstream(kind, body, canvas); err != nil {
				return 0, err
			}
			staticImage = true
		}
	}
	if staticImage {
		if strict {
			if animationDeclared {
				return 0, errWebPGeometry
			}
			if _, err := webp.Decode(bytes.NewReader(data)); err != nil {
				return 0, errInvalidImage
			}
		}
		return 1, nil
	}
	if len(frames) == 0 {
		return 0, errWebPGeometry
	}
	if !animationDeclared {
		return 1, nil
	}
	var decoded uint32
	for _, frame := range frames {
		if err := decodeWebPFrame(frame); err != nil {
			if strict {
				return 0, errInvalidImage
			}
			break
		}
		decoded++
	}
	return max(1, decoded), nil
}

func readWebPFrame(canvas image.Point, data []byte) (webPFrame, error) {
	if len(data) < 16 {
		return webPFrame{}, errWebPGeometry
	}
	size := image.Pt(webPUint24(data[6:])+1, webPUint24(data[9:])+1)
	if webPUint24(data)*2+size.X > canvas.X || webPUint24(data[3:])*2+size.Y > canvas.Y {
		return webPFrame{}, errWebPGeometry
	}
	frame := webPFrame{chunks: data[16:], size: size}
	found := false
	for chunks := frame.chunks; len(chunks) != 0; {
		kind, body, rest, err := readWebPChunk(chunks)
		if err != nil {
			return webPFrame{}, err
		}
		chunks = rest
		switch {
		case kind == "ALPH" && !frame.alpha && !found:
			frame.alpha = true
		case kind == "VP8 " && !found, kind == "VP8L" && !found && !frame.alpha:
			if err := checkWebPBitstream(kind, body, size); err != nil {
				return webPFrame{}, err
			}
			found = true
		default:
			return webPFrame{}, errWebPGeometry
		}
	}
	if !found {
		return webPFrame{}, errWebPGeometry
	}
	return frame, nil
}

func readWebPChunk(data []byte) (kind string, body, rest []byte, err error) {
	if len(data) < 8 {
		return "", nil, nil, errWebPGeometry
	}
	size := uint64(binary.LittleEndian.Uint32(data[4:8]))
	end := 8 + size
	next := end + size%2
	if next > uint64(len(data)) {
		return "", nil, nil, errWebPGeometry
	}
	return string(data[:4]), data[8:end], data[next:], nil
}

func checkWebPBitstream(kind string, data []byte, want image.Point) error {
	var size image.Point
	switch {
	case kind == "VP8 " && len(data) >= 10 && data[0]&1 == 0 && string(data[3:6]) == "\x9d\x01\x2a":
		size = image.Pt(int(binary.LittleEndian.Uint16(data[6:8])&0x3fff), int(binary.LittleEndian.Uint16(data[8:10])&0x3fff))
	case kind == "VP8L" && len(data) >= 5 && data[0] == 0x2f:
		header := binary.LittleEndian.Uint32(data[1:5])
		if header>>29 != 0 {
			return errWebPGeometry
		}
		size = image.Pt(int(header&0x3fff)+1, int(header>>14&0x3fff)+1)
	default:
		return errWebPGeometry
	}
	if size.X > maxImageSide || size.Y > maxImageSide {
		return errImageDimensions
	}
	if size != want || size.X == 0 || size.Y == 0 {
		return errWebPGeometry
	}
	return nil
}

func webPUint24(data []byte) int {
	return int(data[0]) | int(data[1])<<8 | int(data[2])<<16
}

func decodeWebPFrame(frame webPFrame) error {
	var header [30]byte
	copy(header[0:4], "RIFF")
	copy(header[8:12], "WEBP")
	size := 12
	if frame.alpha {
		copy(header[12:16], "VP8X")
		binary.LittleEndian.PutUint32(header[16:20], 10)
		header[20] = 0x10
		putWebPUint24(header[24:27], frame.size.X-1)
		putWebPUint24(header[27:30], frame.size.Y-1)
		size = len(header)
	}
	binary.LittleEndian.PutUint32(header[4:8], uint32(size-8+len(frame.chunks)))
	_, err := webp.Decode(io.MultiReader(bytes.NewReader(header[:size]), bytes.NewReader(frame.chunks)))
	return err
}

func putWebPUint24(data []byte, value int) {
	data[0], data[1], data[2] = byte(value), byte(value>>8), byte(value>>16)
}
