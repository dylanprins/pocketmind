//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	ttyInMode, ttyOutMode uint32
	procGetMode           = kernel32.NewProc("GetConsoleMode")
	procSetMode           = kernel32.NewProc("SetConsoleMode")
	procScreenInfo        = kernel32.NewProc("GetConsoleScreenBufferInfo")
)

// ttyRaw: keys arrive as they are pressed, arrow keys as escape sequences, and colours work.
func ttyRaw() {
	in, o := syscall.Handle(os.Stdin.Fd()), syscall.Handle(os.Stdout.Fd())
	procGetMode.Call(uintptr(in), uintptr(unsafe.Pointer(&ttyInMode)))
	procGetMode.Call(uintptr(o), uintptr(unsafe.Pointer(&ttyOutMode)))
	procSetMode.Call(uintptr(in), uintptr((ttyInMode&^(0x2|0x4|0x1))|0x200)) // no line input, no echo; virtual terminal input
	procSetMode.Call(uintptr(o), uintptr(ttyOutMode|0x4|0x1))                // virtual terminal output
}

// ttyColours lets the plain Windows console understand the codes that progress lines use.
func ttyColours() {
	var mode uint32
	o := syscall.Handle(os.Stdout.Fd())
	if r, _, _ := procGetMode.Call(uintptr(o), uintptr(unsafe.Pointer(&mode))); r != 0 {
		procSetMode.Call(uintptr(o), uintptr(mode|0x4))
	}
}

func ttyRestore() {
	procSetMode.Call(uintptr(syscall.Handle(os.Stdin.Fd())), uintptr(ttyInMode))
	procSetMode.Call(uintptr(syscall.Handle(os.Stdout.Fd())), uintptr(ttyOutMode))
}

func ttySize() (rows, cols int) {
	var info struct {
		SizeX, SizeY, CurX, CurY int16
		Attr                     uint16
		Left, Top, Right, Bottom int16
		MaxX, MaxY               int16
	}
	r, _, _ := procScreenInfo.Call(uintptr(syscall.Handle(os.Stdout.Fd())), uintptr(unsafe.Pointer(&info)))
	if r == 0 {
		return 24, 80
	}
	rows, cols = int(info.Bottom-info.Top)+1, int(info.Right-info.Left)+1
	if rows < 10 || cols < 40 {
		return 24, 80
	}
	return
}

func ttyUnicode() bool { return os.Getenv("WT_SESSION") != "" } // Windows Terminal draws the block characters; the old console may not

func stdinReady() bool { return false }
