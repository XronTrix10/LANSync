//go:build darwin && !cgo

package notify

import (
	"fmt"
	"os/exec"
	"strings"
)

func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func sendPlatform(title, body string) {
	script := fmt.Sprintf(
		`display notification "%s" with title "%s"`,
		escapeAppleScript(body),
		escapeAppleScript(title),
	)
	_ = exec.Command("osascript", "-e", script).Run()
}
