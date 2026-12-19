//go:build darwin

package player

import (
	"os/exec"
)

var macPlayers = []string{
	"VLC",
	"IINA",
	"Elmedia Video Player",
	"Elmedia Player",
	"mpv",
	"QuickTime Player",
}

// OpenURL launches the stream URL in the best available external media player.
func OpenURL(streamURL string) error {
	for _, app := range macPlayers {
		if err := exec.Command("open", "-Ra", app).Run(); err == nil {
			if err := exec.Command("open", "-a", app, streamURL).Start(); err == nil {
				return nil
			}
		}
	}
	return exec.Command("open", streamURL).Start()
}
