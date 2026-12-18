package main

import (
	"os"
	"path/filepath"
	stdruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) createMenu() *menu.Menu {
	appMenu := menu.NewMenu()
	isMac := stdruntime.GOOS == "darwin"

	// On macOS, the first menu MUST be the application menu (named "LANSync" by the OS).
	if isMac {
		appMenu.Append(menu.AppMenu())
	}

	// ── File ──
	fileMenu := appMenu.AddSubmenu("File")
	fileMenu.AddText("Settings…", keys.CmdOrCtrl(","), func(_ *menu.CallbackData) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "menu:open_settings")
		}
	})
	fileMenu.AddText("Open Downloads Folder", nil, func(_ *menu.CallbackData) {
		a.openDownloadsFolder()
	})
	if !isMac {
		fileMenu.AddSeparator()
		fileMenu.AddText("Quit", keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
			if a.ctx != nil {
				runtime.Quit(a.ctx)
			}
		})
	}

	// ── Edit (enables Cut/Copy/Paste/Select All in inputs across all OSes) ──
	appMenu.Append(menu.EditMenu())

	// ── Device ──
	deviceMenu := appMenu.AddSubmenu("Device")
	deviceMenu.AddText("Refresh Network", keys.CmdOrCtrl("r"), func(_ *menu.CallbackData) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "menu:refresh_network")
		}
	})
	deviceMenu.AddText("Share Clipboard", keys.Combo("v", keys.CmdOrCtrlKey, keys.ShiftKey), func(_ *menu.CallbackData) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "menu:share_clipboard")
		}
	})
	deviceMenu.AddText("Cancel Active Transfers", nil, func(_ *menu.CallbackData) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "menu:cancel_transfers")
		}
	})
	deviceMenu.AddSeparator()
	deviceMenu.AddText("Disconnect Active Device", nil, func(_ *menu.CallbackData) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "menu:disconnect")
		}
	})

	// ── View ──
	viewMenu := appMenu.AddSubmenu("View")
	viewMenu.AddText("Reload File List", nil, func(_ *menu.CallbackData) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "menu:reload_files")
		}
	})
	fullscreenShortcut := keys.Key("f11")
	if isMac {
		fullscreenShortcut = keys.Combo("f", keys.ControlKey, keys.CmdOrCtrlKey)
	}
	viewMenu.AddText("Toggle Fullscreen", fullscreenShortcut, func(_ *menu.CallbackData) {
		if a.ctx == nil {
			return
		}
		if runtime.WindowIsFullscreen(a.ctx) {
			runtime.WindowUnfullscreen(a.ctx)
		} else {
			runtime.WindowFullscreen(a.ctx)
		}
	})

	// ── Window ──
	if isMac {
		appMenu.Append(menu.WindowMenu())
	} else {
		winMenu := appMenu.AddSubmenu("Window")
		winMenu.AddText("Minimize", keys.CmdOrCtrl("m"), func(_ *menu.CallbackData) {
			if a.ctx != nil {
				runtime.WindowMinimise(a.ctx)
			}
		})
		winMenu.AddText("Toggle Maximize", nil, func(_ *menu.CallbackData) {
			if a.ctx != nil {
				runtime.WindowToggleMaximise(a.ctx)
			}
		})
		winMenu.AddSeparator()
		winMenu.AddText("Bring to Front", nil, func(_ *menu.CallbackData) {
			if a.ctx != nil {
				runtime.WindowUnminimise(a.ctx)
				runtime.WindowShow(a.ctx)
			}
		})
	}

	// ── Help ──
	helpMenu := appMenu.AddSubmenu("Help")
	helpMenu.AddText("About LANSync", nil, func(_ *menu.CallbackData) {
		if a.ctx == nil {
			return
		}
		_, _ = runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
			Type:    runtime.InfoDialog,
			Title:   "About LANSync",
			Message: "LANSync\n\nFast, private local-network file, folder, and clipboard synchronization across Desktop and Android.",
		})
	})

	return appMenu
}

func (a *App) openDownloadsFolder() {
	if a.ctx == nil {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	dir := filepath.Join(home, "Downloads", "LANSync")
	_ = os.MkdirAll(dir, 0755)
	runtime.BrowserOpenURL(a.ctx, "file://"+filepath.ToSlash(dir))
}
