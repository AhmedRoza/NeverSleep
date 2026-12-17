//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// ownDataFiles are the only files the app ever creates inside NeverSleep-data.
var ownDataFiles = []string{"settings.json", "settings.json.tmp", "usage.json", "usage.json.tmp", "log.txt", "log.txt.old", "stats.txt", ".write-test"}

// Uninstall removes everything the app created, then deletes the exe after this process has
// exited. It only touches: the start-with-Windows value, the NeverSleep-data folder beside the
// exe (known files and the webview cache; the folder itself only if nothing else is inside),
// and the exe file. It never deletes the exe's own folder.
func (e *Engine) Uninstall() {
	logf("uninstall requested")
	self, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Ext(self), ".exe") {
		return
	}
	self = filepath.Clean(self)
	uninstalling = true // from now on nothing is written to disk
	e.mu.Lock()
	e.active = false
	if e.uiCmd != nil && e.uiCmd.Process != nil {
		_ = e.uiCmd.Process.Kill()
	}
	e.applyPowerLocked() // reads engine state, so it runs while the lock is still held
	e.mu.Unlock()
	time.Sleep(600 * time.Millisecond)
	setRunKey(false)
	removeStartMenuLink()
	removeOwnData()
	tipShow(false)
	trayRemove()
	// delayed self-delete: wait for this process to exit, retry while Windows still holds the file
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000200,
		CmdLine: `cmd.exe /C ping -n 3 127.0.0.1 >nul & del /F /Q "` + self + `" & if exist "` + self + `" (ping -n 4 127.0.0.1 >nul & del /F /Q "` + self + `")`}
	_ = cmd.Start()
	os.Exit(0)
}

func removeOwnData() {
	d := dataDir()
	if !strings.EqualFold(filepath.Base(d), dataDirName) || !strings.EqualFold(filepath.Dir(d), exeDir()) {
		return // never act on an unexpected path
	}
	_ = os.RemoveAll(filepath.Join(d, "webview"))
	for _, n := range ownDataFiles {
		_ = os.Remove(filepath.Join(d, n))
	}
	_ = os.Remove(d) // fails (and leaves the folder) if anything else is inside
}
