//go:build !darwin && !linux && !windows

package notify

func sendPlatform(title, body string) {}
