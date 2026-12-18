//go:build !darwin && !linux && !windows

package power

func acquireInhibit() func() {
	return nil
}
