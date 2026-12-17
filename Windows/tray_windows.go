package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"unsafe"
)

// NOTIFYICONDATAW, version 2. Keep the original callback convention.
type trayData struct {
	size               uint32
	hwnd               uintptr
	id, flags, message uint32
	icon               uintptr
	tip                [128]uint16
	state, mask        uint32
	info               [256]uint16
	timeout            uint32
	title              [64]uint16
	infoFlags          uint32
}

func installTray(hwnd uintptr) error {
	const trayMessage = 0x8000 + 91
	shellNotify := windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	controls := windows.NewLazySystemDLL("comctl32.dll")
	def := controls.NewProc("DefSubclassProc")
	icon, _, _ := user.NewProc("SendMessageW").Call(hwnd, 0x7f, 1, 0)
	if icon == 0 {
		icon, _, _ = user.NewProc("GetClassLongPtrW").Call(hwnd, ^uintptr(13))
	}
	if icon == 0 {
		icon, _, _ = user.NewProc("LoadIconW").Call(0, 32512)
	}
	data := trayData{hwnd: hwnd, id: 1, flags: 7, message: trayMessage, icon: icon}
	data.size = uint32(unsafe.Offsetof(data.infoFlags)) + 4
	copy(data.tip[:], windows.StringToUTF16("Sharkode"))
	notify := func(action uintptr) bool {
		ok, _, _ := shellNotify.Call(action, uintptr(unsafe.Pointer(&data)))
		return ok != 0
	}
	restore := func() {
		user.NewProc("ShowWindow").Call(hwnd, 9)
		user.NewProc("SetForegroundWindow").Call(hwnd)
	}
	created, _, _ := user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated"))))
	installed := false
	var callback uintptr
	callback = windows.NewCallback(func(w, msg, wp, lp, id, ref uintptr) uintptr {
		switch msg {
		case 0x10: // WM_CLOSE
			if keep, _ := keepRunningSetting(nil); keep {
				if !installed {
					installed = notify(0)
				}
				if installed {
					user.NewProc("ShowWindow").Call(w, 0)
				} else {
					user.NewProc("ShowWindow").Call(w, 6)
				}
				return 0
			}
		case trayMessage:
			switch lp {
			case 0x202, 0x203:
				restore()
			case 0x205:
				menu, _, _ := user.NewProc("CreatePopupMenu").Call()
				if menu == 0 {
					restore()
					return 0
				}
				defer user.NewProc("DestroyMenu").Call(menu)
				language := readLanguage()
				for i, label := range []string{"打开 Sharkode", "退出 Sharkode"} {
					text := windows.StringToUTF16Ptr(panelText(language, label))
					user.NewProc("AppendMenuW").Call(menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(text)))
				}
				var pt [2]int32
				user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
				user.NewProc("SetForegroundWindow").Call(w)
				choice, _, _ := user.NewProc("TrackPopupMenu").Call(menu, 0x102, uintptr(pt[0]), uintptr(pt[1]), 0, w, 0)
				user.NewProc("PostMessageW").Call(w, 0, 0, 0)
				switch choice {
				case 1:
					restore()
				case 2:
					user.NewProc("DestroyWindow").Call(w)
				}
			}
			return 0
		case 0x82: // WM_NCDESTROY
			if installed {
				notify(2)
			}
			controls.NewProc("RemoveWindowSubclass").Call(w, callback, id)
		case created:
			if created != 0 {
				installed = notify(0)
				if !installed {
					restore()
				}
			}
		}
		result, _, _ := def.Call(w, msg, wp, lp)
		return result
	})
	if ok, _, _ := controls.NewProc("SetWindowSubclass").Call(hwnd, callback, 1, 0); ok == 0 {
		return errors.New("无法初始化 Sharkode 托盘，请重新启动。")
	}
	installed = notify(0)
	return nil
}
