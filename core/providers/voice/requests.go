package voice

import (
	"errors"

	"msime/core/base/text"
)

// The bounds the C ABI exports check before running a transform on a local model's final text (crates/host-api/src/ffi/voice.rs:644-650 and the checks at ffi/voice.rs:801-805 and 834-838). The JSON envelope limit LOCAL_VOICE_REQUEST_LIMIT (1 MiB, ffi/voice.rs:644) belongs to whoever decodes the request.
const (
	// MaxTranscriptChars is MAX_VOICE_CORRECTION_TEXT_CHARS: a final text holds at most this many Unicode scalar values and no NUL.
	MaxTranscriptChars = 10_000
	// maxRequestTagBytes bounds the mode and kind fields, which are single-line text without control characters.
	maxRequestTagBytes = 64
)

var (
	// ErrInvalidPunctuationRequest is the error text of msime_client_voice_punctuation.
	ErrInvalidPunctuationRequest = errors.New("invalid voice punctuation request")
	// ErrInvalidNumbersRequest is the error text of msime_client_voice_normalize_numbers.
	ErrInvalidNumbersRequest = errors.New("invalid voice number normalization request")
)

// PunctuationRequest is msime_client_voice_punctuation after its JSON is decoded: it checks the bounds, then applies the mode parsed with ParsePunctuationMode (an unknown mode keeps the text). A text of punctuation only gives the empty string, which the host treats as nothing recognized.
func PunctuationRequest(transcript, mode string) (string, error) {
	if !text.IsBoundedCharsWithoutNUL(transcript, MaxTranscriptChars) || !text.IsBoundedText(mode, maxRequestTagBytes) {
		return "", ErrInvalidPunctuationRequest
	}
	return ApplyPunctuation(transcript, ParsePunctuationMode(mode)), nil
}

// NormalizeNumbersRequest is msime_client_voice_normalize_numbers after its JSON is decoded: it checks the bounds, then converts the numbers when NumbersApplyToKind(kind) and returns the text unchanged for every other kind.
func NormalizeNumbersRequest(transcript, kind string) (string, error) {
	if !text.IsBoundedCharsWithoutNUL(transcript, MaxTranscriptChars) || !text.IsBoundedText(kind, maxRequestTagBytes) {
		return "", ErrInvalidNumbersRequest
	}
	if NumbersApplyToKind(kind) {
		return ConvertNumbers(transcript), nil
	}
	return transcript, nil
}
