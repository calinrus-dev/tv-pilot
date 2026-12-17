package main

import (
	"os/exec"
	"syscall"
)

// Avoid opening a terminal for each ADB key when launched by a desktop client.
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
