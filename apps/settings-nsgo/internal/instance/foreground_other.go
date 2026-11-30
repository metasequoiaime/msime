//go:build !windows

package instance

// allowForeground does nothing where any process may bring its own window to the front.
func allowForeground(int) {}
