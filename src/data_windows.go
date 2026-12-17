//go:build windows

package main

import (
	"os"
	"path/filepath"
	"sync"
)

// Everything the app writes (settings, log, stats, the window's browser cache) lives in one
// folder next to the exe: "<folder of NeverSleep.exe>\NeverSleep-data". Nothing goes to
// AppData, ProgramData or the user profile, and the app copies itself nowhere.
const dataDirName = "NeverSleep-data"

var (
	dataOnce sync.Once
	dataPath string
)

func exeDir() string {
	self, err := os.Executable()
	if err != nil {
		return "."
	}
	if r, err := filepath.EvalSymlinks(self); err == nil {
		self = r
	}
	return filepath.Dir(self)
}

func dataDir() string {
	dataOnce.Do(func() { dataPath = filepath.Join(exeDir(), dataDirName) })
	return dataPath
}

// ensureDataDir creates the data folder and proves it is writable. A read-only location
// (Program Files, a locked USB stick, a zip preview) is reported instead of silently
// writing somewhere else.
func ensureDataDir() error {
	d := dataDir()
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	probe := filepath.Join(d, ".write-test")
	if err := os.WriteFile(probe, []byte("x"), 0o644); err != nil {
		return err
	}
	return os.Remove(probe)
}

func settingsPath() string { return filepath.Join(dataDir(), "settings.json") }
func usagePath() string    { return filepath.Join(dataDir(), "usage.json") }
func logPath() string      { return filepath.Join(dataDir(), "log.txt") }
func webviewDir() string   { return filepath.Join(dataDir(), "webview") }
