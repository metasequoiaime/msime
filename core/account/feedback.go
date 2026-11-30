package account

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

const maxFeedbackRequestBytes = 4 * 1024 * 1024

type FeedbackInput struct {
	Kind        string
	Text        string
	Platform    string
	AppVersion  string
	Edition     string
	Diagnostics map[string]string
	Screenshots []string
}

type Feedback struct {
	body        []byte
	contentType string
}

type FeedbackReceipt struct {
	_      serde.Serde `serde:"AccountFeedbackReceipt"`
	ID     string      `serde:"id" json:"id"`
	Status string      `serde:"status" json:"status"`
}

func PrepareFeedback(input FeedbackInput) (Feedback, error) {
	const maxText = 500
	message := strings.TrimSpace(input.Text)
	if !validFeedbackKind(input.Kind) || message == "" || !text.IsBoundedUTF16(message, maxText) ||
		text.HasDisallowedControlWithAllowed(message, []rune{'\n', '\t'}) ||
		!validFeedbackPlatform(input.Platform) || strings.TrimSpace(input.AppVersion) == "" ||
		!text.IsBoundedChars(input.AppVersion, 64) || len(input.Edition) > 32 ||
		!text.IsASCIILowercaseIdentifierWithDots(input.Edition) || len(input.Screenshots) > 3 {
		return Feedback{}, Invalid
	}
	for _, path := range input.Screenshots {
		if len(path) > 16*1024 || !pathtrust.IsAbs(path) {
			return Feedback{}, Invalid
		}
	}
	payload, err := sjson.Marshal(struct {
		Kind        string            `json:"type"`
		Text        string            `json:"text"`
		Platform    string            `json:"platform"`
		AppVersion  string            `json:"app_version"`
		Edition     string            `json:"edition"`
		Diagnostics map[string]string `json:"diagnostics"`
	}{input.Kind, message, input.Platform, input.AppVersion, input.Edition, cleanFeedbackDiagnostics(input.Diagnostics)})
	if err != nil {
		return Feedback{}, Invalid
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := writeAccountMultipartPart(form, "payload", "", "application/json", payload); err != nil {
		return Feedback{}, Invalid
	}
	for index, path := range input.Screenshots {
		screenshot, err := readFeedbackScreenshot(path)
		if err != nil {
			return Feedback{}, err
		}
		extension := ".jpg"
		if screenshot.ContentType == "image/png" {
			extension = ".png"
		}
		filename := "screenshot-" + strconv.Itoa(index+1) + extension
		if err := writeAccountMultipartPart(form, "screenshots", filename, screenshot.ContentType, screenshot.Bytes); err != nil {
			return Feedback{}, Invalid
		}
	}
	if err := form.Close(); err != nil {
		return Feedback{}, Invalid
	}
	return Feedback{body: body.Bytes(), contentType: form.FormDataContentType()}, nil
}

func validFeedbackKind(kind string) bool {
	switch kind {
	case "bug", "suggestion", "dictionary":
		return true
	default:
		return false
	}
}

func validFeedbackPlatform(platform string) bool {
	switch platform {
	case "android", "ios", "macos", "windows", "linux", "harmony":
		return true
	default:
		return false
	}
}

func cleanFeedbackDiagnostics(input map[string]string) map[string]string {
	result := make(map[string]string)
	for _, key := range [...]string{"device", "os", "app_version", "edition", "scheme", "keyboard_layout", "skin", "ime_enabled", "ime_default"} {
		value := strings.Map(func(c rune) rune {
			if unicode.IsControl(c) {
				return ' '
			}
			return c
		}, input[key])
		if len(value) > 256 {
			end := 256
			for !utf8.RuneStart(value[end]) {
				end--
			}
			value = value[:end]
		}
		if strings.TrimSpace(value) != "" {
			result[key] = value
		}
	}
	return result
}

func readFeedbackScreenshot(path string) (AvatarImage, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return AvatarImage{}, Invalid
	}
	if info.Size() > MaxAvatarUploadBytes {
		return AvatarImage{}, TooLarge()
	}
	screenshot, err := ReadAvatarUpload(path)
	if err != nil {
		return AvatarImage{}, err
	}
	var config image.Config
	if screenshot.ContentType == "image/png" {
		config, err = png.DecodeConfig(bytes.NewReader(screenshot.Bytes))
	} else {
		config, err = jpeg.DecodeConfig(bytes.NewReader(screenshot.Bytes))
	}
	if err != nil || config.Width == 0 || config.Height == 0 {
		return AvatarImage{}, Invalid
	}
	if config.Width > 8192 || config.Height > 8192 || config.Width*config.Height > 8<<20 {
		return AvatarImage{}, TooLarge()
	}
	return screenshot, nil
}

func writeAccountMultipartPart(form *multipart.Writer, name, filename, contentType string, data []byte) error {
	fields := map[string]string{"name": name}
	if filename != "" {
		fields["filename"] = filename
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", mime.FormatMediaType("form-data", fields))
	header.Set("Content-Type", contentType)
	part, err := form.CreatePart(header)
	if err != nil {
		return err
	}
	_, err = part.Write(data)
	return err
}

func (c *BackendClient) SendFeedback(ctx context.Context, feedback Feedback, token string) (FeedbackReceipt, error) {
	if !text.IsLowerHex(token, 64) || feedback.contentType == "" {
		return FeedbackReceipt{}, Invalid
	}
	policy := jsonPolicy()
	policy.requestLimit = maxFeedbackRequestBytes
	policy.timeout = 60 * time.Second
	request, err := c.prepare(ctx, http.MethodPost, "/v1/feedback", &token, feedback.body, policy)
	if err != nil {
		return FeedbackReceipt{}, err
	}
	request.Header.Set("Content-Type", feedback.contentType)
	response, err := c.send(request, policy.timeout)
	if err != nil {
		return FeedbackReceipt{}, err
	}
	body, err := readDetailedResponse(response, policy.responseLimit)
	if err != nil {
		return FeedbackReceipt{}, err
	}
	var receipt FeedbackReceipt
	if serde.Parse(body, &receipt) != nil || !text.IsBoundedASCIIIdentifier(receipt.ID, 64) || !text.IsBoundedText(receipt.Status, 32) {
		return FeedbackReceipt{}, Unavailable
	}
	return receipt, nil
}
