package catalog

import (
	"bytes"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"

	"golang.org/x/image/webp"
)

var (
	// ErrImageLimit 表示像素数量或尺寸超过交换包解码预算。
	ErrImageLimit = errors.New("image exceeds limits")
	// ErrStrictImageUnsupported 表示仍需原有解码路径验证完整数据。
	ErrStrictImageUnsupported = errors.New("strict image decoder unavailable")
	errInvalidImage           = errors.New("invalid image")
)

// CheckPackageImage 完整校验包内图片，并按逻辑画布和画面数计算整包像素开销。
func CheckPackageImage(contentType string, data []byte, remainingPixels uint64) (uint64, error) {
	var readConfig func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	switch contentType {
	case "image/png":
		readConfig, decode = png.DecodeConfig, png.Decode
	case "image/jpeg":
		if !bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) {
			return 0, errInvalidImage
		}
		readConfig, decode = jpeg.DecodeConfig, jpeg.Decode
	case "image/gif":
		readConfig = gif.DecodeConfig
	case "image/webp":
		if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
			return 0, errInvalidImage
		}
		readConfig = webp.DecodeConfig
	default:
		return 0, ErrStrictImageUnsupported
	}
	config, err := readConfig(bytes.NewReader(data))
	if err != nil {
		return 0, strictImageError(err)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxImageSide || config.Height > maxImageSide {
		return 0, ErrImageLimit
	}
	pixels := uint64(config.Width) * uint64(config.Height)
	if pixels > remainingPixels {
		return 0, ErrImageLimit
	}
	canvas := image.Pt(config.Width, config.Height)
	var frames uint32
	switch contentType {
	case "image/gif":
		frames, err = scanGIFFrames(data, canvas, remainingPixels, true)
	case "image/webp":
		frames, err = scanWebPFrames(data, canvas, remainingPixels, true)
	case "image/png":
		if _, err := decode(bytes.NewReader(data)); err != nil {
			return 0, errInvalidImage
		}
		frames, err = checkAPNG(data[8:], config, remainingPixels)
	case "image/jpeg":
		scan := []byte{0xff, 0xda}
		if bytes.Count(data, scan) > 32 {
			return 0, ErrStrictImageUnsupported
		}
		lastScan := bytes.LastIndex(data, scan)
		if lastScan < 0 || bytes.LastIndex(data, []byte{0xff, 0xd9}) <= lastScan {
			return 0, errInvalidImage
		}
		if _, err := decode(bytes.NewReader(data)); err != nil {
			return 0, strictImageError(err)
		}
		return pixels, nil
	}
	if IsImageLimit(err) {
		return 0, ErrImageLimit
	}
	if err != nil {
		return 0, errInvalidImage
	}
	return pixels * uint64(frames), nil
}

// IsImageLimit 报告目录扫描或严格解码是否因像素或帧数超限而拒绝。
func IsImageLimit(err error) bool {
	return errors.Is(err, errImageDimensions) || errors.Is(err, errTooManyFrames) || errors.Is(err, ErrImageLimit)
}

func strictImageError(err error) error {
	var unsupported jpeg.UnsupportedError
	if errors.As(err, &unsupported) {
		return ErrStrictImageUnsupported
	}
	return errInvalidImage
}
