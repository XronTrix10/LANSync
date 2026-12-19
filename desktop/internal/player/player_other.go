//go:build !darwin && !linux && !windows

package player

import "fmt"

func OpenURL(streamURL string) error {
	return fmt.Errorf("external player not supported on this platform")
}
