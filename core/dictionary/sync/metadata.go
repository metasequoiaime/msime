package sync

func ValidStateMetadata(format uint32, device string) bool {
	return format == 1 && ValidLowerHex(device, 32)
}
