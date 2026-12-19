//go:build windows

package player

import (
	"os"
	"os/exec"
	"path/filepath"
)

func findWindowsPlayer() string {
	for _, bin := range []string{"mpv", "vlc"} {
		if path, err := exec.LookPath(bin); err == nil {
			return path
		}
	}
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles"), "VideoLAN", "VLC", "vlc.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "VideoLAN", "VLC", "vlc.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "mpv", "mpv.exe"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// OpenURL launches the stream URL in the best available external media player.
func OpenURL(streamURL string) error {
	if bin := findWindowsPlayer(); bin != "" {
		if err := exec.Command(bin, streamURL).Start(); err == nil {
			return nil
		}
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", streamURL).Start()
}
