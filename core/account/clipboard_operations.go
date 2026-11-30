package account

import (
	"context"

	"msime/core/base/serde"
	"msime/core/base/text"
)

func (s *Session) Clipboard(ctx context.Context, search string, deviceName *string) (ClipboardPage, error) {
	var page ClipboardPage
	if !text.IsBoundedText(search, 1024) {
		return page, Invalid
	}
	result, err := s.clipboardE2E(ctx, map[string]any{"op": "list", "search": search}, deviceName)
	if err != nil {
		return page, err
	}
	if serde.Parse(result, &page) != nil {
		return page, Unavailable
	}
	return page, validateClipboardPage(page)
}

func (s *Session) AddClipboard(ctx context.Context, value string, deviceName *string) (ClipboardItem, error) {
	var item ClipboardItem
	if err := validateClipboardText(value); err != nil {
		return item, err
	}
	result, err := s.clipboardE2E(ctx, map[string]any{"op": "add", "text": value}, deviceName)
	if err != nil {
		return item, err
	}
	if serde.Parse(result, &item) != nil {
		return item, Unavailable
	}
	return item, validateClipboardItem(item)
}

func (s *Session) ClipboardDevices(ctx context.Context, deviceName *string) (ClipboardDevices, error) {
	return s.clipboardDevicesOperation(ctx, "status", nil, deviceName)
}

func (s *Session) ApproveClipboardDevice(ctx context.Context, id string, deviceName *string) (ClipboardDevices, error) {
	return s.clipboardDevicesOperation(ctx, "approve", &id, deviceName)
}

func (s *Session) RejectClipboardDevice(ctx context.Context, id string, deviceName *string) (ClipboardDevices, error) {
	return s.clipboardDevicesOperation(ctx, "reject", &id, deviceName)
}

func (s *Session) RemoveClipboardDevice(ctx context.Context, id string, deviceName *string) (ClipboardDevices, error) {
	return s.clipboardDevicesOperation(ctx, "remove", &id, deviceName)
}

func (s *Session) ResetClipboard(ctx context.Context, deviceName *string) (ClipboardDevices, error) {
	return s.clipboardDevicesOperation(ctx, "reset", nil, deviceName)
}

func (s *Session) clipboardDevicesOperation(ctx context.Context, operation string, id, deviceName *string) (ClipboardDevices, error) {
	var devices ClipboardDevices
	request := map[string]any{"op": operation}
	if id != nil {
		if !text.IsLowerHex(*id, 32) {
			return devices, Invalid
		}
		request["device_id"] = *id
	}
	result, err := s.clipboardE2E(ctx, request, deviceName)
	if err != nil {
		return devices, err
	}
	if serde.Parse(result, &devices) != nil || len(devices.Devices) > 20 {
		return devices, Unavailable
	}
	return devices, nil
}
