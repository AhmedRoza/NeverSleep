//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The start-menu command.
//
// This is the only thing the app ever puts outside its own folder: one .lnk in the user's
// Start Menu, and only while the switch in settings is on. Switching it off (or uninstalling)
// deletes the same file again. The shortcut points at the exe itself, so it keeps working when
// the exe is moved and updated in place.

const startMenuName = "Never Sleep"

func startMenuDir() string {
	app := strings.TrimSpace(os.Getenv("APPDATA"))
	if app == "" {
		return ""
	}
	return filepath.Join(app, "Microsoft", "Windows", "Start Menu", "Programs")
}

func startMenuPath() string {
	d := startMenuDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, startMenuName+".lnk")
}

func startMenuInstalled() bool {
	p := startMenuPath()
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// startMenuArgs is the argument the shortcut passes: nothing opens the window, --toggle
// switches keep-awake on or off without showing anything.
func startMenuArgs(action string) string {
	if action == "toggle" {
		return "--toggle"
	}
	return ""
}

// psQuote wraps a path for a single-quoted PowerShell string.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// writeStartMenuLink creates or replaces the shortcut. It reports a short Arabic error
// string for the window to show, or "" on success.
func writeStartMenuLink(action string) string {
	p := startMenuPath()
	if p == "" {
		return "مش لاقي فولدر قائمة ابدأ"
	}
	self, err := os.Executable()
	if err != nil {
		return "مش لاقي مكان البرنامج"
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "مش قادر أكتب في قائمة ابدأ"
	}
	args := startMenuArgs(action)
	script := "$s=(New-Object -ComObject WScript.Shell).CreateShortcut(" + psQuote(p) + ");" +
		"$s.TargetPath=" + psQuote(self) + ";" +
		"$s.Arguments=" + psQuote(args) + ";" +
		"$s.WorkingDirectory=" + psQuote(filepath.Dir(self)) + ";" +
		"$s.IconLocation=" + psQuote(self+",0") + ";" +
		"$s.Description='Never Sleep';" +
		"$s.Save()"
	c := hidden("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-Command", script)
	done := make(chan error, 1)
	if err := c.Start(); err != nil {
		return "مقدرتش أعمل الاختصار"
	}
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		if err != nil || !startMenuInstalled() {
			logf("start menu shortcut failed: %v", err)
			return "مقدرتش أعمل الاختصار في قائمة ابدأ"
		}
	case <-time.After(20 * time.Second):
		_ = c.Process.Kill()
		return "الاختصار خد وقت طويل، جرّب تاني"
	}
	logf("start menu shortcut written: %s (%s)", p, args)
	return ""
}

// removeStartMenuLink deletes the shortcut. It is called when the switch goes off and when
// the app uninstalls itself.
func removeStartMenuLink() {
	p := startMenuPath()
	if p == "" {
		return
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		logf("could not remove start menu shortcut: %v", err)
		return
	}
	logf("start menu shortcut removed")
}

// applyStartMenu brings the shortcut in line with the settings.
func (e *Engine) applyStartMenu() {
	e.mu.Lock()
	on, action := e.s.StartMenu, e.s.MenuAction
	e.mu.Unlock()
	if !on {
		removeStartMenuLink()
		return
	}
	if msg := writeStartMenuLink(action); msg != "" {
		e.setMsg(msg)
	}
}
