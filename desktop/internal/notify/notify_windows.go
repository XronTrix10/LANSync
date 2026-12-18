//go:build windows

package notify

import (
	"fmt"
	"html"
	"os/exec"
	"strings"
	"syscall"
)

const createNoWindow = 0x08000000

func sendPlatform(title, body string) {
	iconTag := ""
	if icon := GetIconPath(); icon != "" {
		uri := "file:///" + strings.ReplaceAll(icon, `\`, `/`)
		iconTag = fmt.Sprintf(`<image placement="appLogoOverride" src="%s"/>`, html.EscapeString(uri))
	}

	safeTitle := html.EscapeString(title)
	safeBody := html.EscapeString(body)

	psScript := fmt.Sprintf(`
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] > $null
$template = @"
<toast>
  <visual>
    <binding template="ToastGeneric">
      %s
      <text>%s</text>
      <text>%s</text>
    </binding>
  </visual>
</toast>
"@
$xml = New-Object Windows.Data.Xml.Dom.XmlDocument
$xml.LoadXml($template)
$toast = [Windows.UI.Notifications.ToastNotification]::new($xml)
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier("LANSync").Show($toast)
`, iconTag, safeTitle, safeBody)

	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", psScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	_ = cmd.Run()
}
