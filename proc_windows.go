//go:build windows

package main

import (
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	getConsoleWindow = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleWindow")
	messageBoxW      = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
)

const (
	createNoWindow  = 0x08000000 // CREATE_NO_WINDOW
	mbIconError     = 0x00000010 // MB_ICONERROR
	mbSetForeground = 0x00010000 // MB_SETFOREGROUND
)

func hasConsole() bool {
	h, _, _ := getConsoleWindow.Call()
	return h != 0
}

// noConsole evita que un proceso hijo abra su propia ventana de consola.
func noConsole(cmd *exec.Cmd) {
	if !hasConsole() {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	}
}

// alert muestra un error en una ventana del sistema: sin consola no hay dónde
// imprimirlo.
func alert(text string) {
	t, _ := syscall.UTF16PtrFromString("Aerodramus")
	m, _ := syscall.UTF16PtrFromString(text)
	messageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError|mbSetForeground)
}
