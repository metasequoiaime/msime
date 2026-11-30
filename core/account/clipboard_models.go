package account

import (
	"strings"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

type ClipboardItem struct {
	_         serde.Serde `serde:"AccountClipboardItem"`
	ID        string      `json:"id" serde:"id"`
	Text      string      `json:"text" serde:"text"`
	UpdatedAt string      `json:"updated_at" serde:"updated_at"`
	Pinned    bool        `json:"pinned" serde:"pinned,default"`
	Device    string      `json:"device" serde:"device,default"`
}

type ClipboardE2EStatus string

const (
	ClipboardReady    ClipboardE2EStatus = "ready"
	ClipboardPending  ClipboardE2EStatus = "pending"
	ClipboardDisabled ClipboardE2EStatus = "disabled"
)

func (ClipboardE2EStatus) SerdeVariants() []string { return []string{"ready", "pending", "disabled"} }

type ClipboardE2E struct {
	_              serde.Serde        `serde:"AccountClipboardE2e"`
	Status         ClipboardE2EStatus `json:"status" serde:"status"`
	Code           string             `json:"code" serde:"code"`
	PendingDevices uint               `json:"pending_devices" serde:"pending_devices"`
	Undecryptable  uint               `json:"undecryptable" serde:"undecryptable"`
}

type ClipboardPage struct {
	_             serde.Serde     `serde:"AccountClipboardPage"`
	Enabled       bool            `json:"enabled" serde:"enabled"`
	RetentionDays int64           `json:"retention_days" serde:"retention_days,default"`
	Items         []ClipboardItem `json:"items" serde:"items"`
	E2E           ClipboardE2E    `json:"e2e" serde:"e2e"`
}

type ClipboardDevice struct {
	_         serde.Serde `serde:"AccountClipboardDevice"`
	DeviceID  string      `json:"device_id" serde:"device_id"`
	Name      string      `json:"name" serde:"name"`
	CreatedAt string      `json:"created_at" serde:"created_at"`
	Approved  bool        `json:"approved" serde:"approved"`
	Current   bool        `json:"current" serde:"current"`
	Code      string      `json:"code" serde:"code"`
}

type ClipboardDevices struct {
	_        serde.Serde        `serde:"AccountClipboardDevices"`
	Enabled  bool               `json:"enabled" serde:"enabled"`
	Status   ClipboardE2EStatus `json:"status" serde:"status"`
	DeviceID string             `json:"device_id" serde:"device_id"`
	Code     string             `json:"code" serde:"code"`
	Devices  []ClipboardDevice  `json:"devices" serde:"devices"`
}

type ClipboardDriverError struct {
	_      serde.Serde `serde:"DriverError"`
	Status uint16      `json:"status" serde:"status"`
	Code   string      `json:"code" serde:"code"`
}

// ClipboardError 保留驱动错误码；账号、存储和传输错误继续使用原 Error。
type ClipboardError struct{ Driver ClipboardDriverError }

func (e ClipboardError) Error() string { return "cloud clipboard operation failed: " + e.Driver.Code }

func (e ClipboardError) Code() string {
	if code, known := CloudClipboardErrorCode(e.Driver.Code); known {
		return code
	}
	body, _ := sjson.Marshal(map[string]any{"error": map[string]any{"code": e.Driver.Code}})
	return ErrorFromHTTPResponse(e.Driver.Status, body).Code()
}

func CloudClipboardErrorCode(code string) (string, bool) {
	switch code {
	case "clipboard_device_pending", "clipboard_identity_missing", "clipboard_sync_disabled", "clipboard_key_conflict", "clipboard_keystore_conflict", "clipboard_device_limit", "clipboard_e2e_required", "invalid_clipboard_device", "invalid_clipboard_key", "invalid_clipboard_ciphertext", "invalid_clipboard_text", "invalid_device_id", "invalid_search", "invalid_response", "invalid_state", "not_found", "account_invalid", "account_unauthorized", "account_rate_limited", "account_storage", "account_cancelled", "account_conflict", "account_unavailable", "account_banned", "clipboard_full", "relay_unauthorized", "relay_not_configured", "relay_unavailable", "relay_storage":
		return code, true
	default:
		return "", false
	}
}

func validateClipboardText(value string) error {
	if strings.TrimSpace(value) == "" || !text.IsBoundedUTF16(value, 4000) || strings.ContainsRune(value, 0) || text.HasDisallowedControl(value) {
		return Invalid
	}
	return nil
}

func validateClipboardItem(value ClipboardItem) error {
	if !text.IsLowerHex(value.ID, 64) {
		return Invalid
	}
	if err := validateClipboardText(value.Text); err != nil {
		return err
	}
	if value.UpdatedAt == "" || !text.IsBoundedText(value.UpdatedAt, 128) {
		return Unavailable
	}
	return nil
}

func validateClipboardPage(value ClipboardPage) error {
	if len(value.Items) > 50 {
		return Unavailable
	}
	for _, item := range value.Items {
		if err := validateClipboardItem(item); err != nil {
			return err
		}
	}
	return nil
}
