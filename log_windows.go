//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"
)

var logMu sync.Mutex

// uninstalling stops every write to disk once the delete-the-app flow has started.
var uninstalling bool

// logf appends one line to NeverSleep-data\log.txt beside the exe (trimmed when it grows past 200 KB).
// It never fails loudly: logging must not be able to break the app.
func logf(format string, a ...interface{}) {
	defer func() { _ = recover() }()
	if uninstalling {
		return
	}
	logMu.Lock()
	defer logMu.Unlock()
	p := logPath()
	if _, err := os.Stat(filepath.Dir(p)); err != nil {
		return // the data folder is created once at startup; logging never creates folders
	}
	if st, err := os.Stat(p); err == nil && st.Size() > 200*1024 {
		_ = os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	role := "main"
	if len(os.Args) > 1 && os.Args[1] == "--ui" {
		role = "ui"
	}
	fmt.Fprintf(f, "%s [%s %d] %s\r\n", time.Now().Format("2006-01-02 15:04:05"), role, os.Getpid(), fmt.Sprintf(format, a...))
}

// safeGo runs fn in a goroutine that logs a panic instead of taking the process down.
func safeGo(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logf("PANIC in %s: %v\n%s", name, r, debug.Stack())
			}
		}()
		fn()
	}()
}
