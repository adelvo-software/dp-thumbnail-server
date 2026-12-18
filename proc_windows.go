//go:build windows

package main

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// hideWindow: ffmpeg/ffprobe are console programs. Started from the tray app
// (GUI subsystem, no console) Windows would open a console window for every
// call. CREATE_NO_WINDOW + SW_HIDE prevents that.
func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}

// shellOpen opens a URL or file with its default handler (no child process).
func shellOpen(target string) {
	verb, _ := windows.UTF16PtrFromString("open")
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return
	}
	windows.ShellExecute(0, verb, t, nil, nil, windows.SW_SHOWNORMAL)
}
