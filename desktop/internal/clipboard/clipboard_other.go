//go:build !linux

package clipboard

import "github.com/atotto/clipboard"

func readClipboard() (string, error) {
	return clipboard.ReadAll()
}

func writeClipboard(text string) error {
	return clipboard.WriteAll(text)
}
