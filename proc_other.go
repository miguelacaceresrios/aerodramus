//go:build !windows

package main

import "os/exec"

// Fuera de Windows los errores siempre tienen una terminal o un log donde ir.

func hasConsole() bool { return true }

func noConsole(*exec.Cmd) {}

func alert(string) {}
