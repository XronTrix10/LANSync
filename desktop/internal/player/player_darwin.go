//go:build darwin

package player

import (
	"fmt"
	"net/url"
	"os/exec"
	"strings"
)

func hasMacApp(name string) bool {
	return exec.Command("open", "-Ra", name).Run() == nil
}

func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

// OpenURL launches the stream URL in the best available external media player
// without handing the HTTP URL off to Safari.
func OpenURL(streamURL string) error {
	m3uPath, m3uErr := writeM3U(streamURL)

	// 1. VLC (best codec support, handles .m3u playlists natively)
	if hasMacApp("VLC") {
		if m3uErr == nil {
			if err := exec.Command("open", "-a", "VLC", m3uPath).Start(); err == nil {
				return nil
			}
		}
		if err := exec.Command("open", "-a", "VLC", streamURL).Start(); err == nil {
			return nil
		}
	}

	// 2. IINA (supports official iina://weblink?url= scheme)
	if hasMacApp("IINA") {
		iinaURL := "iina://weblink?url=" + url.QueryEscape(streamURL)
		if err := exec.Command("open", iinaURL).Start(); err == nil {
			return nil
		}
		if m3uErr == nil {
			if err := exec.Command("open", "-a", "IINA", m3uPath).Start(); err == nil {
				return nil
			}
		}
	}

	// 3. Elmedia Video Player (does NOT register http:// URL scheme, MUST use .m3u)
	for _, name := range []string{"Elmedia Video Player", "Elmedia Player"} {
		if hasMacApp(name) {
			if m3uErr == nil {
				if err := exec.Command("open", "-a", name, m3uPath).Start(); err == nil {
					return nil
				}
			}
		}
	}

	// 4. mpv (CLI accepts HTTP URLs directly)
	if path, err := exec.LookPath("mpv"); err == nil {
		if err := exec.Command(path, streamURL).Start(); err == nil {
			return nil
		}
	}
	if hasMacApp("mpv") && m3uErr == nil {
		if err := exec.Command("open", "-a", "mpv", m3uPath).Start(); err == nil {
			return nil
		}
	}

	// 5. QuickTime Player (via AppleScript open URL so it doesn't fall back to Safari)
	if hasMacApp("QuickTime Player") {
		script := fmt.Sprintf(
			`tell application "QuickTime Player"
				activate
				open URL "%s"
			end tell`,
			escapeAppleScript(streamURL),
		)
		if err := exec.Command("osascript", "-e", script).Start(); err == nil {
			return nil
		}
	}

	if m3uErr == nil {
		return exec.Command("open", m3uPath).Start()
	}
	return exec.Command("open", streamURL).Start()
}
