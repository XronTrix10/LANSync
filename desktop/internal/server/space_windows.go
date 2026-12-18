//go:build windows

package server

import (
	"syscall"
	"unsafe"
)

var (
	kernel32Space     = syscall.NewLazyDLL("kernel32.dll")
	getDiskFreeSpaceW = kernel32Space.NewProc("GetDiskFreeSpaceExW")
)

func getFreeSpaceBytes(path string) (uint64, error) {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var freeBytesAvailable uint64
	ret, _, callErr := getDiskFreeSpaceW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeBytesAvailable)),
		0,
		0,
	)
	if ret == 0 {
		return 0, callErr
	}
	return freeBytesAvailable, nil
}
