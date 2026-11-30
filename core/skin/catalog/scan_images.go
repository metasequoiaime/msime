package catalog

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"path/filepath"

	"golang.org/x/image/webp"

	"msime/core/base/boundedio"
	"msime/core/base/storage"
)

const (
	maxImageSide       = 2048
	maxPackagePixels   = 8_000_000
	maxAnimationFrames = 120
)

var (
	errImageUnavailable = errors.New("image is unavailable")
	errImageTooLarge    = errors.New("image is too large")
	errImageDimensions  = errors.New("image dimensions exceed limits")
	errTooManyFrames    = errors.New("animated image has too many frames")
)

type scanImageMetrics struct {
	width, height  int
	frames, images uint32
}

func scanWindowImages(root, folder string, summary *SkinSummary) error {
	if summary.Preview != nil && isImageResource(*summary.Preview) && summary.DecorationTopDip > 0 && summary.DecorationImage == nil {
		summary.DecorationImage = summary.Preview
	}
	if summary.DecorationImage == nil && summary.DecorationCandidate != nil {
		return errors.New("candidate overlay requires a decoration image and dimensions")
	}
	var pixels uint64
	for _, path := range summary.ImagePaths() {
		metrics, err := scanImageFile(filepath.Join(root, folder, path), maxPackagePixels-pixels)
		if err != nil {
			return err
		}
		if summary.DecorationImage != nil && path == *summary.DecorationImage {
			summary.DecorationFrames = metrics.frames
		}
		pixels += uint64(metrics.width) * uint64(metrics.height) * uint64(metrics.images)
		if pixels > maxPackagePixels {
			return errImageDimensions
		}
	}
	return nil
}

// ImagePaths 返回清单生效且去重的图片引用，按目录扫描的计费顺序排列。
func (summary *SkinSummary) ImagePaths() []string {
	paths := make([]string, 0, 3)
	if summary.DecorationImage != nil {
		paths = append(paths, *summary.DecorationImage)
	}
	if summary.Background != nil {
		paths = append(paths, summary.Background.Image)
	}
	if summary.Preview != nil && isImageResource(*summary.Preview) {
		paths = append(paths, *summary.Preview)
	}
	if summary.BorderImage != nil {
		paths = append(paths, summary.BorderImage.Source)
		if summary.BorderImage.LightSource != nil {
			paths = append(paths, *summary.BorderImage.LightSource)
		}
	}
	for _, decoration := range summary.Decorations {
		paths = append(paths, decoration.Image)
	}
	if summary.ToolbarImage != nil {
		paths = summary.ToolbarImage.appendImagePaths(paths)
	}
	seen := make(map[string]bool, len(paths))
	unique := paths[:0]
	for _, path := range paths {
		if !seen[path] {
			seen[path] = true
			unique = append(unique, path)
		}
	}
	return unique
}

func scanImageFile(path string, remainingPixels uint64) (scanImageMetrics, error) {
	file, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		return scanImageMetrics{}, errImageUnavailable
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFileWith(file, MaxResourceBytes, func() error { return errImageTooLarge }, func(error) error { return errImageUnavailable })
	if err != nil {
		return scanImageMetrics{}, err
	}
	return scanImage(data, remainingPixels)
}

func scanImage(data []byte, remainingPixels uint64) (scanImageMetrics, error) {
	var config image.Config
	var err error
	isPNG := bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n"))
	isGIF := bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))
	isWebP := len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
	switch {
	case isPNG:
		config, err = png.DecodeConfig(bytes.NewReader(data))
	case isGIF:
		config, err = gif.DecodeConfig(bytes.NewReader(data))
	case isWebP:
		config, err = webp.DecodeConfig(bytes.NewReader(data))
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		config, err = jpeg.DecodeConfig(bytes.NewReader(data))
	default:
		return scanImageMetrics{frames: 1}, nil
	}
	if err != nil {
		return scanImageMetrics{frames: 1}, nil
	}
	if config.Width <= 0 || config.Width > maxImageSide || config.Height <= 0 || config.Height > maxImageSide {
		return scanImageMetrics{}, errImageDimensions
	}
	metrics := scanImageMetrics{width: config.Width, height: config.Height, frames: 1, images: 1}
	switch {
	case isPNG:
		metrics.frames, metrics.images, err = scanPNGFrames(data[8:], config)
	case isGIF:
		metrics.frames, err = scanGIFFrames(data, image.Pt(config.Width, config.Height), remainingPixels, false)
		metrics.images = metrics.frames
	case isWebP:
		metrics.frames, err = scanWebPFrames(data, image.Pt(config.Width, config.Height), remainingPixels, false)
		metrics.images = metrics.frames
	}
	return metrics, err
}

// scanPNGFrames 读到第一块 IDAT 时即可确定默认图片是否占用动画预算。PNG 解码配置不解压像素。
func scanPNGFrames(chunks []byte, config image.Config) (frames, images uint32, err error) {
	var declared uint32
	var defaultIsFrame bool
	for len(chunks) >= 12 {
		size := uint64(binary.BigEndian.Uint32(chunks[:4]))
		kind := string(chunks[4:8])
		if kind == "IDAT" {
			if declared == 0 {
				return 1, 1, nil
			}
			if declared > maxAnimationFrames {
				return 0, 0, errTooManyFrames
			}
			if defaultIsFrame {
				return declared, declared, nil
			}
			return declared, declared + 1, nil
		}

		if size+12 > uint64(len(chunks)) {
			break
		}
		end := int(size) + 8
		body := chunks[8:end]
		if crc32.ChecksumIEEE(chunks[4:end]) != binary.BigEndian.Uint32(chunks[end:]) {
			return 1, 1, nil
		}
		switch kind {
		case "acTL":
			if len(body) != 8 || declared != 0 {
				return 1, 1, nil
			}
			declared = binary.BigEndian.Uint32(body)
			if declared == 0 {
				return 1, 1, nil
			}
		case "fcTL":
			if declared == 0 || defaultIsFrame || !validPNGDefaultFrame(body, config) {
				return 1, 1, nil
			}
			defaultIsFrame = true
		case "IHDR", "PLTE":
		case "IEND", "fdAT":
			return 1, 1, nil
		default:
			if kind[0]&0x20 == 0 {
				return 1, 1, nil
			}
		}
		chunks = chunks[end+4:]
	}
	return 1, 1, nil
}

func validPNGDefaultFrame(body []byte, config image.Config) bool {
	return len(body) == 26 &&
		binary.BigEndian.Uint32(body[0:4]) == 0 &&
		binary.BigEndian.Uint32(body[4:8]) == uint32(config.Width) &&
		binary.BigEndian.Uint32(body[8:12]) == uint32(config.Height) &&
		binary.BigEndian.Uint64(body[12:20]) == 0 &&
		body[24] <= 2 && body[25] <= 1
}
