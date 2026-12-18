//go:build linux

package power

import (
	"os/exec"
)

func acquireInhibit() func() {
	path, err := exec.LookPath("systemd-inhibit")
	if err != nil {
		return nil
	}
	cmd := exec.Command(
		path,
		"--what=idle:sleep",
		"--who=LANSync",
		"--why=Active file transfer",
		"sleep", "infinity",
	)
	if err := cmd.Start(); err != nil {
		return nil
	}
	return func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	}
}
