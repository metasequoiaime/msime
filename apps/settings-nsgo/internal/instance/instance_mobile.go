//go:build ios || android

package instance

// Acquire always makes the caller primary on phones, where the host app embeds exactly one settings app and pushes new routes as host events.
func Acquire(string, string) (*Instance, bool, error) { return &Instance{}, true, nil }
