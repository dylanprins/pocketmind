//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// The icon in the Windows system tray (beside the clock): click = open the page, right click = menu.

var (
	user32  = syscall.NewLazyDLL("user32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")
	kernel  = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassEx  = user32.NewProc("RegisterClassExW")
	pCreateWindowEx   = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pGetMessage       = user32.NewProc("GetMessageW")
	pTranslateMessage = user32.NewProc("TranslateMessage")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pLoadImage        = user32.NewProc("LoadImageW")
	pLoadIcon         = user32.NewProc("LoadIconW")
	pCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	pAppendMenu       = user32.NewProc("AppendMenuW")
	pTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	pDestroyMenu      = user32.NewProc("DestroyMenu")
	pGetCursorPos     = user32.NewProc("GetCursorPos")
	pSetForeground    = user32.NewProc("SetForegroundWindow")
	pPostMessage      = user32.NewProc("PostMessageW")
	pRegisterMessage  = user32.NewProc("RegisterWindowMessageW")
	pShellNotifyIcon  = shell32.NewProc("Shell_NotifyIconW")
	pGetModuleHandle  = kernel.NewProc("GetModuleHandleW")
)

type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

const (
	trayMsg     = 0x8000 + 1 // WM_APP + 1: what the icon sends to our window
	nimAdd      = 0
	nimDelete   = 2
	nifMessage  = 1
	nifIcon     = 2
	nifTip      = 4
	wmLButtonUp = 0x0202
	wmRButtonUp = 0x0205
	wmNull      = 0
)

var (
	trayData    notifyIconData
	trayURL     string
	trayShown   bool
	trayRestart uint32 // "TaskbarCreated": Explorer started again and lost our icon
)

func trayProc(hwnd uintptr, m, wParam, lParam uintptr) uintptr {
	msg := uint32(m)
	switch {
	case msg == trayMsg:
		switch uint32(lParam) & 0xFFFF {
		case wmLButtonUp:
			openBrowser(trayURL)
		case wmRButtonUp:
			trayMenu(hwnd)
		}
		return 0
	case trayRestart != 0 && msg == trayRestart:
		pShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&trayData)))
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func trayMenu(hwnd uintptr) {
	m, _, _ := pCreatePopupMenu.Call()
	if m == 0 {
		return
	}
	add := func(id uintptr, text string) {
		t, _ := syscall.UTF16PtrFromString(text)
		pAppendMenu.Call(m, 0, id, uintptr(unsafe.Pointer(t)))
	}
	for _, l := range statsLines(statsView()) { // the live figures, as lines that cannot be clicked
		t, _ := syscall.UTF16PtrFromString(l)
		pAppendMenu.Call(m, 0x0002, 0, uintptr(unsafe.Pointer(t)))
	}
	pAppendMenu.Call(m, 0x800, 0, 0)
	add(1, "Open Pocketmind")
	pAppendMenu.Call(m, 0x800, 0, 0) // a line
	add(2, "Quit")
	add(3, "Quit and stop the model")
	var pt struct{ x, y int32 }
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForeground.Call(hwnd)                                                                     // so the menu closes when the user clicks elsewhere
	cmd, _, _ := pTrackPopupMenu.Call(m, 0x0100|0x0002, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0) // return the choice; right button
	pPostMessage.Call(hwnd, wmNull, 0, 0)
	pDestroyMenu.Call(m)
	switch cmd {
	case 1:
		openBrowser(trayURL)
	case 2:
		go quitProgram(false)
	case 3:
		go quitProgram(true)
	}
}

func startTray(url string) {
	trayURL = url
	go func() {
		runtime.LockOSThread() // a window belongs to the thread that made it
		inst, _, _ := pGetModuleHandle.Call(0)
		name, _ := syscall.UTF16PtrFromString("PocketmindTray")
		wc := wndClassEx{lpfnWndProc: syscall.NewCallback(trayProc), hInstance: inst, lpszClassName: name}
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		if r, _, _ := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
			return
		}
		hwnd, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, inst, 0)
		if hwnd == 0 {
			return
		}
		tc, _ := syscall.UTF16PtrFromString("TaskbarCreated")
		r, _, _ := pRegisterMessage.Call(uintptr(unsafe.Pointer(tc)))
		trayRestart = uint32(r)

		var icon uintptr
		if p := kit("assets", "pocketmind.ico"); exists(p) {
			ip, _ := syscall.UTF16PtrFromString(p)
			icon, _, _ = pLoadImage.Call(0, uintptr(unsafe.Pointer(ip)), 1, 16, 16, 0x0010) // an icon, small, from a file
		}
		if icon == 0 {
			icon, _, _ = pLoadIcon.Call(0, 32512) // the plain program icon of Windows
		}
		trayData = notifyIconData{hWnd: hwnd, uID: 1, uFlags: nifMessage | nifIcon | nifTip, uCallbackMessage: trayMsg, hIcon: icon}
		trayData.cbSize = uint32(unsafe.Sizeof(trayData))
		copy(trayData.szTip[:], syscall.StringToUTF16("Pocketmind"))
		if r, _, _ := pShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&trayData))); r == 0 {
			return
		}
		trayShown = true
		var m winMsg
		for {
			r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
}

// stopTray takes the icon away (Windows would otherwise leave it until the mouse passes over it).
func stopTray() {
	if trayShown {
		trayShown = false
		pShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&trayData)))
	}
}
