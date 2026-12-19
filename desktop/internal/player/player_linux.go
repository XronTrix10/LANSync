//go:build linux

package player

import "os/exec"

var linuxPlayers = []string{
	"mpv",
	"vlc",
	"celluloid",
	"totem",
}

// OpenURL launches the stream URL in the best available external media player.
func OpenURL(streamURL string) error {
	for _, bin := range linuxPlayers {
		if path, err := exec.LookPath(bin); err == nil {
			if err := exec.Command(path, streamURL).Start(); err == nil {
				return nil
			}
		}
	}
	if m3uPath, err := writeM3U(streamURL); err == nil {
		return exec.Command("xdg-open", m3uPath).Start()
	}
	return exec.Command("xdg-open", streamURL).Start()
}
