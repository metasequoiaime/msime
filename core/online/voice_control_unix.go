//go:build unix

package online

import (
	"net"
	"time"
)

func VoiceControl(socketPath string, generation uint64, kind string) bool {
	if generation == 0 || !validSocketPath(socketPath) || !safeSocket(socketPath) || (kind != "voice_cancel" && kind != "voice_stop") {
		return false
	}
	request := []byte(`{"version":1,"kind":"` + kind + `","query":{"generation":` + formatUint(generation) + `}}`)
	connection, err := net.DialTimeout("unix", socketPath, 500*time.Millisecond)
	if err != nil {
		return false
	}
	defer connection.Close()
	return len(request) <= 4096 && writeRequest(connection, request) == nil
}

func formatUint(value uint64) string {
	const digits = "0123456789"
	var buffer [20]byte
	index := len(buffer)
	for value > 0 {
		index--
		buffer[index] = digits[value%10]
		value /= 10
	}
	return string(buffer[index:])
}
