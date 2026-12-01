package account

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"mime/multipart"
	"strings"
	"unicode/utf8"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

const (
	maxVoiceAudioBytes   = 2 * 1024 * 1024
	maxVoiceEncodedBytes = (maxVoiceAudioBytes + 2) / 3 * 4
	maxVoicePayloadBytes = 16 * 1024
)

type VoiceContribution struct {
	form           accountMultipart
	durationMillis uint64
}

type VoiceContributionResult struct {
	DurationMillis uint64 `json:"duration_ms"`
	ID             string `json:"id"`
}

func PrepareVoiceContribution(language, provider, transcript, appVersion, encodedAudio string) (VoiceContribution, error) {
	if len(encodedAudio) > maxVoiceEncodedBytes {
		return VoiceContribution{}, TooLarge()
	}
	if strings.ContainsAny(encodedAudio, "\r\n") {
		return VoiceContribution{}, Invalid
	}
	audio, err := base64.StdEncoding.Strict().DecodeString(encodedAudio)
	if err != nil {
		return VoiceContribution{}, Invalid
	}
	if len(audio) > maxVoiceAudioBytes {
		return VoiceContribution{}, TooLarge()
	}
	transcript = strings.TrimSpace(transcript)
	if !diagnosticLabelPattern.MatchString(language) || !diagnosticLabelPattern.MatchString(provider) ||
		!diagnosticLabelPattern.MatchString(appVersion) || transcript == "" || utf8.RuneCountInString(transcript) > 2000 ||
		text.HasDisallowedControlWithAllowed(transcript, []rune{'\n', '\t'}) {
		return VoiceContribution{}, Invalid
	}
	duration := voiceWAVDuration(audio)
	if duration == 0 || duration > 60000 {
		return VoiceContribution{}, Invalid
	}
	payload, err := sjson.Marshal(struct {
		Language       string `json:"language"`
		Provider       string `json:"provider"`
		DurationMillis uint64 `json:"duration_ms"`
		Transcript     string `json:"transcript"`
		AppVersion     string `json:"app_version"`
	}{language, provider, duration, transcript, appVersion})
	if err != nil {
		return VoiceContribution{}, Invalid
	}
	if len(payload) > maxVoicePayloadBytes {
		return VoiceContribution{}, TooLarge()
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := writeAccountMultipartPart(form, "payload", "", "application/json", payload); err != nil {
		return VoiceContribution{}, Invalid
	}
	if err := writeAccountMultipartPart(form, "audio", "voice.wav", "audio/wav", audio); err != nil {
		return VoiceContribution{}, Invalid
	}
	if err := form.Close(); err != nil {
		return VoiceContribution{}, Invalid
	}
	return VoiceContribution{form: accountMultipart{body: body.Bytes(), contentType: form.FormDataContentType()}, durationMillis: duration}, nil
}

// voiceWAVDuration 按 RIFF 块校验格式和数据对齐，返回向下取整的毫秒数。0 表示不符合上传要求。
func voiceWAVDuration(audio []byte) uint64 {
	if len(audio) < 44 || string(audio[:4]) != "RIFF" || string(audio[8:12]) != "WAVE" ||
		uint64(binary.LittleEndian.Uint32(audio[4:8]))+8 != uint64(len(audio)) {
		return 0
	}
	var align, byteRate uint32
	var dataBytes uint64
	for chunks := audio[12:]; len(chunks) != 0; {
		if len(chunks) < 8 {
			return 0
		}
		size := uint64(binary.LittleEndian.Uint32(chunks[4:8]))
		padded := size + size%2
		if padded > uint64(len(chunks)-8) {
			return 0
		}
		switch string(chunks[:4]) {
		case "fmt ":
			if byteRate != 0 || size < 16 {
				return 0
			}
			align, byteRate = voiceWAVFormat(chunks[8:24])
			if byteRate == 0 {
				return 0
			}
		case "data":
			if dataBytes != 0 || size == 0 {
				return 0
			}
			dataBytes = size
		}
		chunks = chunks[8+int(padded):]
	}
	if byteRate == 0 || dataBytes%uint64(align) != 0 {
		return 0
	}
	return dataBytes * 1000 / uint64(byteRate)
}

func voiceWAVFormat(format []byte) (align, byteRate uint32) {
	encoding := binary.LittleEndian.Uint16(format[0:2])
	channels := uint32(binary.LittleEndian.Uint16(format[2:4]))
	sampleRate := binary.LittleEndian.Uint32(format[4:8])
	byteRate = binary.LittleEndian.Uint32(format[8:12])
	align = uint32(binary.LittleEndian.Uint16(format[12:14]))
	bits := uint32(binary.LittleEndian.Uint16(format[14:16]))
	validBits := encoding == 1 && bits >= 8 && bits <= 32 && bits%8 == 0 || encoding == 3 && (bits == 32 || bits == 64)
	if !validBits || channels < 1 || channels > 8 || sampleRate < 8000 || sampleRate > 192000 ||
		align != channels*(bits/8) || byteRate != sampleRate*align {
		return 0, 0
	}
	return align, byteRate
}

func (s *Session) SubmitVoiceContribution(ctx context.Context, contribution VoiceContribution) (VoiceContributionResult, error) {
	type receipt struct {
		_  serde.Serde `serde:"AccountVoiceContributionReceipt"`
		ID string      `serde:"id"`
	}
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(c *BackendClient, token string) (receipt, error) {
		result, err := sendAccountMultipart[receipt](ctx, c, "/v1/voice/contributions", token, contribution.form)
		if err == nil && !text.IsLowerHex(result.ID, 64) {
			err = Unavailable
		}
		return result, err
	})
	if err != nil {
		return VoiceContributionResult{}, err
	}
	return VoiceContributionResult{DurationMillis: contribution.durationMillis, ID: value.ID}, nil
}

func (c *BackendClient) SubmitVoiceContributionWithToken(ctx context.Context, contribution VoiceContribution, token string) (VoiceContributionResult, error) {
	type receipt struct {
		_  serde.Serde `serde:"AccountVoiceContributionReceipt"`
		ID string      `serde:"id"`
	}
	result, err := sendAccountMultipart[receipt](ctx, c, "/v1/voice/contributions", token, contribution.form)
	if err == nil && !text.IsLowerHex(result.ID, 64) {
		err = Unavailable
	}
	if err != nil {
		return VoiceContributionResult{}, err
	}
	return VoiceContributionResult{DurationMillis: contribution.durationMillis, ID: result.ID}, nil
}
