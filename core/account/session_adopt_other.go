//go:build !linux && !android && !darwin && !ios

package account

import "os"

func moveSessionIfAbsent(source, destination string) error {
	if err := os.Link(source, destination); err != nil {
		return err
	}
	return os.Remove(source)
}
