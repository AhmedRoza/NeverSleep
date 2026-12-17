//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const exeName = "Never Sleep.exe"
const uninstKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\NeverSleep`
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func hidden(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	hide(c)
	return c
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// setRunKey is the ONLY registry write the app makes, and only when the user switches
// "start with Windows" on. Switching it off deletes the value again.
func setRunKey(on bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		logf("run key: %v", err)
		return
	}
	defer k.Close()
	if !on {
		_ = k.DeleteValue("NeverSleep")
		return
	}
	self, _ := os.Executable()
	want := runCommand(self)
	if cur, _, err := k.GetStringValue("NeverSleep"); err == nil && cur == want {
		return // already points at this exe: nothing to write
	} else if err == nil {
		logf("start-with-Windows entry pointed at a different path; updating it to %s", self)
	}
	if err := k.SetStringValue("NeverSleep", want); err != nil {
		logf("run key write failed: %v", err)
	}
}

// runKeyPointsAt reports whether the entry already starts this exact exe, so a normal launch
// writes nothing to the registry.
func runKeyPointsAt(self string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	cur, _, err := k.GetStringValue("NeverSleep")
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(cur), runCommand(self))
}

func runKeyOn() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue("NeverSleep")
	return err == nil
}

func msgYesNo(title, text string) bool {
	r, _, _ := pMessageBox.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), 0x4|0x20|0x00100000)
	return r == 6
}

// killOthers stops other running copies (never this process) by image name.
func killOthers() *exec.Cmd {
	name := exeName
	if self, err := os.Executable(); err == nil {
		name = filepath.Base(self)
	}
	return hidden("taskkill", "/F", "/IM", name, "/FI", fmt.Sprintf("PID ne %d", os.Getpid()))
}

// cleanupOld removes everything the older self-installing versions (2.0 to 2.1.3) left on
// this PC. It runs only when the user starts the exe with --cleanup-old and says yes.
func cleanupOld() {
	if !msgYesNo("Never Sleep", "هنمسح آثار النسخ القديمة اللي كانت بتتثبت لوحدها (فولدر Programs\\Never Sleep، الاختصارات، إعدادات AppData، مفتاح التشغيل مع ويندوز). النسخة دي مش هتتمس. نكمّل؟") {
		return
	}
	_ = killOthers().Run()
	time.Sleep(800 * time.Millisecond)
	_ = registry.DeleteKey(registry.CURRENT_USER, uninstKey)
	if k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue("NeverSleep")
		k.Close()
	}
	local, app := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	var targets []string
	if strings.TrimSpace(local) != "" { // an empty variable would turn these into relative paths
		targets = append(targets, filepath.Join(local, "Programs", "Never Sleep"),
			filepath.Join(local, "Programs", "Never Sleep v1 backup"), filepath.Join(local, "NeverSleep"))
	}
	if strings.TrimSpace(app) != "" {
		targets = append(targets, filepath.Join(app, "neversleep"))
	}
	for _, p := range targets {
		if !strings.EqualFold(p, dataDir()) {
			logf("cleanup: removing %s", p)
			_ = os.RemoveAll(p)
		}
	}
	ps := `$d=[Environment]::GetFolderPath('Desktop');Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $d 'Never Sleep.lnk');` +
		`Remove-Item -Recurse -Force -ErrorAction SilentlyContinue (Join-Path ([Environment]::GetFolderPath('Programs')) 'Never Sleep')`
	_ = hidden("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", ps).Run()
	msgBox("Never Sleep", "تم مسح آثار النسخ القديمة.")
}
