//go:build windows

package power

import (
	"runtime"
	"syscall"
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

var (
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	setThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")
)

func acquireInhibit() func() {
	done := make(chan struct{})
	go func() {
		// SetThreadExecutionState is per-thread, so acquire and clear on the same OS thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		_, _, _ = setThreadExecutionState.Call(uintptr(esContinuous | esSystemRequired))
		<-done
		_, _, _ = setThreadExecutionState.Call(uintptr(esContinuous))
	}()
	return func() {
		close(done)
	}
}
