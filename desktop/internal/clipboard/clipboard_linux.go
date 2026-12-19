//go:build linux

package clipboard

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func isWayland() bool {
	return strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") || os.Getenv("WAYLAND_DISPLAY") != ""
}

func readClipboard() (string, error) {
	candidates := [][]string{}
	if isWayland() {
		candidates = append(candidates, []string{"wl-paste", "--no-newline"})
	}
	candidates = append(candidates,
		[]string{"xclip", "-selection", "clipboard", "-out"},
		[]string{"xsel", "--clipboard", "--output"},
	)
	if !isWayland() {
		candidates = append(candidates, []string{"wl-paste", "--no-newline"})
	}

	var lastErr error
	for _, args := range candidates {
		path, err := exec.LookPath(args[0])
		if err != nil {
			lastErr = err
			continue
		}
		out, err := exec.Command(path, args[1:]...).Output()
		if err == nil {
			return string(out), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		return "", fmt.Errorf("no clipboard tool found (install wl-clipboard or xclip)")
	}
	return "", lastErr
}

func writeClipboard(text string) error {
	candidates := [][]string{}
	if isWayland() {
		candidates = append(candidates, []string{"wl-copy"})
	}
	candidates = append(candidates,
		[]string{"xclip", "-selection", "clipboard", "-in"},
		[]string{"xsel", "--clipboard", "--input"},
	)
	if !isWayland() {
		candidates = append(candidates, []string{"wl-copy"})
	}

	var lastErr error
	for _, args := range candidates {
		path, err := exec.LookPath(args[0])
		if err != nil {
			lastErr = err
			continue
		}
		cmd := exec.Command(path, args[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	if lastErr == nil {
		return fmt.Errorf("no clipboard tool found (install wl-clipboard or xclip)")
	}
	return lastErr
}
