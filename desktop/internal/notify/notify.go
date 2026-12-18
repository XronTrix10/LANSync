package notify

import (
	"os"
	"path/filepath"
	"sync"
)

var (
	initOnce sync.Once
	iconPath string
)

// Init persists the embedded app icon once so OS notification daemons can display it.
func Init(iconData []byte) {
	if len(iconData) == 0 {
		return
	}
	initOnce.Do(func() {
		p := filepath.Join(os.TempDir(), "lansync-icon.png")
		if err := os.WriteFile(p, iconData, 0644); err == nil {
			iconPath = p
		}
	})
}

// GetIconPath returns the extracted icon path, or empty string if unavailable.
func GetIconPath() string {
	return iconPath
}

// Send dispatches a native OS notification asynchronously.
func Send(title, body string) {
	go sendPlatform(title, body)
}
