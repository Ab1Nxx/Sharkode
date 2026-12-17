package main

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

func runWakePolicy(ch <-chan string) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	kernel := syscall.NewLazyDLL("kernel32.dll")
	set := kernel.NewProc("SetThreadExecutionState")
	const continuous = 0x80000000
	defer set.Call(continuous)
	mode := "system"
	timer := time.NewTicker(4 * time.Second)
	defer timer.Stop()
	for {
		select {
		case v, ok := <-ch:
			if !ok {
				return
			}
			mode = v
		case <-timer.C:
		}
		var power [12]byte
		ok, _, _ := kernel.NewProc("GetSystemPowerStatus").Call(uintptr(unsafe.Pointer(&power[0])))
		flags := uintptr(continuous)
		if mode == "always" || (mode == "ac" && ok != 0 && power[0] == 1) {
			flags |= 3
		}
		set.Call(flags)
	}
}

var viewWake struct {
	sync.Mutex
	last time.Time
}

func wakeDisplayForView() {
	viewWake.Lock()
	defer viewWake.Unlock()
	now := time.Now()
	idle := now.Sub(viewWake.last)
	viewWake.last = now
	if idle > 3*time.Second {
		// A one-shot display request leaves the user's persistent power policy intact.
		syscall.NewLazyDLL("kernel32.dll").NewProc("SetThreadExecutionState").Call(2)
	}
}
