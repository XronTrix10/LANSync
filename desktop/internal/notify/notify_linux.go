//go:build linux

package notify

import "os/exec"

func sendPlatform(title, body string) {
	bin, err := exec.LookPath("notify-send")
	if err != nil {
		return
	}
	args := []string{"--app-name=LANSync"}
	if icon := GetIconPath(); icon != "" {
		args = append(args, "--icon="+icon)
	}
	args = append(args, title, body)
	_ = exec.Command(bin, args...).Run()
}
