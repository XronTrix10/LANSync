package player

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func titleFromStreamURL(streamURL string) string {
	u, err := url.Parse(streamURL)
	if err != nil {
		return "LANSync Stream"
	}
	if p := u.Query().Get("path"); p != "" {
		base := filepath.Base(p)
		if base != "" && base != "." && base != "/" {
			return base
		}
	}
	return "LANSync Stream"
}

// writeM3U writes a temporary .m3u playlist pointing at streamURL so players that
// don't register http:// URL schemes (e.g. Elmedia Video Player on macOS) open
// the stream directly instead of handing the URL to the web browser.
func writeM3U(streamURL string) (string, error) {
	title := strings.ReplaceAll(titleFromStreamURL(streamURL), "\n", " ")
	title = strings.ReplaceAll(title, "\r", " ")

	dir := filepath.Join(os.TempDir(), "lansync-streams")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	filePath := filepath.Join(dir, "lansync-stream.m3u")
	content := fmt.Sprintf("#EXTM3U\n#EXTINF:-1,%s\n%s\n", title, streamURL)
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		return "", err
	}
	return filePath, nil
}
