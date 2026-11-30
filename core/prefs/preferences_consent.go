package prefs

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"msime/core/base/sjson"
)

// The value type of Preferences.UsageReportingConsent and its lenient reading (crates/client-core/src/preferences/reporting_consent.rs:8-49). NewUsageReportingConsent creates one; keeping it in step with the switch belongs to the store.

// UsageReportingConsent is the local identity of the continuing reporting consent (reporting_consent.rs:8-13), #[serde(deny_unknown_fields)]: a random epoch and the Unix time in milliseconds it began.
type UsageReportingConsent struct {
	_           sjson.DenyUnknownFields
	Epoch       UsageReportingEpoch `json:"epoch"`
	SinceUnixMS uint64              `json:"since_unix_ms"`
}

// Valid is UsageReportingConsent::valid (reporting_consent.rs:31-35): a version 4 RFC 4122 epoch and a start within 1 to 253402300799999 ms (the end of year 9999).
func (c UsageReportingConsent) Valid() bool {
	return c.Epoch[6]>>4 == 4 && c.Epoch[8]&0xc0 == 0x80 && c.SinceUnixMS >= 1 && c.SinceUnixMS <= 253_402_300_799_999
}

// UsageReportingEpoch is a uuid::Uuid as serde writes and reads it in JSON: written as the lowercase hyphenated form, read from a string in any of the forms Uuid::try_parse accepts (uuid 1.29.0 parser.rs:147-167): 32 hex digits, the hyphenated form, the hyphenated form in braces, or a urn:uuid: prefix (case-insensitive) before the hyphenated form; hex digits in either case. No UUID module is in go.mod, so the parsing is here.
type UsageReportingEpoch [16]byte

// String is the hyphenated lowercase form.
func (e UsageReportingEpoch) String() string {
	var b strings.Builder
	for i, octet := range e {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			b.WriteByte('-')
		}
		b.WriteString(hex.EncodeToString([]byte{octet}))
	}
	return b.String()
}

func (e UsageReportingEpoch) MarshalText() ([]byte, error) { return []byte(e.String()), nil }

var preferencesErrUUID = errors.New("UUID parsing failed")

// ParseUsageReportingEpoch is Uuid::try_parse.
func ParseUsageReportingEpoch(text string) (UsageReportingEpoch, error) {
	switch {
	case len(text) == 32:
		return preferencesDecodeUUIDHex(text)
	case len(text) == 36:
		return preferencesParseHyphenatedUUID(text)
	case len(text) == 38 && text[0] == '{' && text[37] == '}':
		return preferencesParseHyphenatedUUID(text[1:37])
	case len(text) == 45 && strings.EqualFold(text[:9], "urn:uuid:"):
		return preferencesParseHyphenatedUUID(text[9:])
	}
	return UsageReportingEpoch{}, preferencesErrUUID
}

func preferencesParseHyphenatedUUID(text string) (UsageReportingEpoch, error) {
	if text[8] != '-' || text[13] != '-' || text[18] != '-' || text[23] != '-' {
		return UsageReportingEpoch{}, preferencesErrUUID
	}
	return preferencesDecodeUUIDHex(text[:8] + text[9:13] + text[14:18] + text[19:23] + text[24:])
}

func preferencesDecodeUUIDHex(digits string) (UsageReportingEpoch, error) {
	var epoch UsageReportingEpoch
	// hex.DecodeString accepts both cases and nothing else, like decode_hex32.
	decoded, err := hex.DecodeString(digits)
	if err != nil || len(decoded) != len(epoch) {
		return UsageReportingEpoch{}, preferencesErrUUID
	}
	copy(epoch[:], decoded)
	return epoch, nil
}

// UnmarshalJSON reads a JSON string only, as the human-readable Uuid visitor through deserialize_str does.
func (e *UsageReportingEpoch) UnmarshalJSON(data []byte) error {
	var text string
	if err := sjson.Unmarshal(data, &text); err != nil {
		return err
	}
	epoch, err := ParseUsageReportingEpoch(text)
	if err != nil {
		return err
	}
	*e = epoch
	return nil
}

// preferencesLenientConsent is reporting_consent::deserialize (reporting_consent.rs:37-49): any JSON value is accepted, and one that is not a valid consent reads as nil, so damaged metadata voids the consent history without failing the document.
type preferencesLenientConsent struct{ consent *UsageReportingConsent }

func (c *preferencesLenientConsent) UnmarshalJSON(data []byte) error {
	c.consent = nil
	var value any
	if err := sjson.Unmarshal(data, &value); err != nil {
		// Not a JSON value serde_json::Value reads (the outer reader has already checked the syntax).
		return err
	}
	var consent UsageReportingConsent
	if sjson.Unmarshal(data, &consent) == nil && consent.Valid() {
		c.consent = &consent
	}
	return nil
}

// NewUsageReportingConsent is UsageReportingConsent::new (crates/client-core/src/preferences/reporting_consent.rs:15-29): a random version 4 epoch (uuid::Uuid::new_v4) beginning at now in Unix milliseconds. A clock outside what Valid accepts is an error.
func NewUsageReportingConsent(now time.Time) (UsageReportingConsent, error) {
	var epoch UsageReportingEpoch
	if _, err := rand.Read(epoch[:]); err != nil {
		return UsageReportingConsent{}, err
	}
	epoch[6] = epoch[6]&0x0f | 0x40
	epoch[8] = epoch[8]&0x3f | 0x80
	millis := now.UnixMilli()
	if millis < 0 {
		// SystemTime::duration_since(UNIX_EPOCH) fails with this SystemTimeError.
		return UsageReportingConsent{}, errors.New("second time provided was later than self")
	}
	consent := UsageReportingConsent{Epoch: epoch, SinceUnixMS: uint64(millis)}
	if !consent.Valid() {
		return UsageReportingConsent{}, errors.New("invalid reporting consent clock")
	}
	return consent, nil
}
