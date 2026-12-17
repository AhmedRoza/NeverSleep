//go:build windows

package main

import (
	"os"
	"os/exec"
	"runtime/debug"
	"time"

	"golang.org/x/sys/windows"
)

func hasArg(a string) bool {
	for _, x := range os.Args[1:] {
		if x == a {
			return true
		}
	}
	return false
}

// repairRunValue points the start-with-Windows entry at this exe when the user has that on.
// It runs before the single-instance check, so moving or renaming the exe and starting it once
// is enough to fix the entry even while an older copy is still running.
func repairRunValue() {
	if !LoadSettings(settingsPath()).AutoStart {
		return
	}
	self, err := os.Executable()
	if err != nil {
		return
	}
	if runKeyPointsAt(self) {
		return
	}
	logf("start-with-Windows entry points elsewhere; pointing it at %s", self)
	setRunKey(true)
}

func main() {
	defer func() {
		if r := recover(); r != nil {
			logf("PANIC in main: %v\n%s", r, debug.Stack())
			msgBox("Never Sleep", "حصل خطأ غير متوقع وقت التشغيل. التفاصيل اتسجلت في:\n"+logPath())
		}
	}()
	logf("start v%s args=%v", Version, os.Args[1:])
	if len(os.Args) >= 4 && os.Args[1] == "--ui" {
		runNativeUI(os.Args[2], os.Args[3])
		return
	}
	if hasArg("--selftest") {
		// used by the updater before it trusts a downloaded build: settings load + power request round trip.
		// The battery and device readers run too, so a build whose new system calls crash would be
		// rejected here instead of after it replaced the working copy.
		_ = LoadSettings(settingsPath())
		if !powerSelfTest() {
			os.Exit(2)
		}
		_ = readBattery()
		_ = devicesCached()
		println2("NeverSleep " + Version + " ok")
		return
	}
	if err := ensureDataDir(); err != nil {
		msgBox("Never Sleep", "المكان اللي فيه البرنامج مش بيسمح بالكتابة، فمقدرش أحفظ الإعدادات.\nانقل Never Sleep.exe لفولدر عادي (زي سطح المكتب أو Documents) وشغّله من هناك.\n\nThis folder is read-only, so settings cannot be saved. Move NeverSleep.exe to a normal folder (Desktop, Documents) and run it again.\n\n"+exeDir()+"\n"+err.Error())
		return
	}
	if hasArg("--diag") {
		runDiag()
		return
	}
	if hasArg("--cleanup-old") {
		cleanupOld()
		return
	}
	if hasArg("--boot") {
		// Started by "start with Windows": wait the delay he set in settings (0 = straight
		// away) so the PC can finish booting first. Nothing is shown or running during the
		// wait: no window, no tray icon, no timers.
		delay := LoadSettings(settingsPath()).StartDelay
		if delay > 0 {
			logf("boot start: waiting %d minutes before starting", delay)
			time.Sleep(time.Duration(delay) * time.Minute)
		}
	}
	name, _ := windows.UTF16PtrFromString(`Local\NeverSleepRozaSingle`)
	// An update restart is launched by the old process just before it quits, so with --relaunch
	// wait (up to ~15 s) for the old instance to release the single-instance lock instead of
	// mistaking it for a second copy and exiting.
	for tries := 0; ; tries++ {
		h, err := windows.CreateMutex(nil, false, name)
		if err == nil {
			break
		}
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		if hasArg("--relaunch") && tries < 50 {
			time.Sleep(300 * time.Millisecond)
			continue
		}
		if hasArg("--toggle") {
			// the start-menu command "switch keep-awake": hand it to the copy that is running
			signalToggle()
			return
		}
		// already running: just bring up its window (unless we were started silently at login)
		if !hasArg("--background") {
			if !signalRunningInstance() {
				// The lock is held but its tray window does not exist: that copy is stuck or
				// half dead. Stop it and take over instead of silently doing nothing.
				logf("lock held but no tray window; replacing stuck instance")
				_ = killOthers().Run()
				time.Sleep(700 * time.Millisecond)
				if !hasArg("--taken-over") {
					args := []string{"--taken-over"}
					for _, a := range os.Args[1:] {
						if a != "--boot" { // the five-minute wait already happened
							args = append(args, a)
						}
					}
					_ = exec.Command(os.Args[0], args...).Start()
				}
			}
		}
		return
	}
	eng = newEngine()
	if err := eng.serve(); err != nil {
		logf("serve failed: %v", err)
		msgBox("Never Sleep", "مش قادر أبدأ: "+err.Error())
		return
	}
	// on a fresh start, restore the autostart entry in the new format if the user had it on
	if eng.s.AutoStart {
		setRunKey(true) // keep the start-with-Windows entry pointing at wherever the exe is now
	}
	safeGo("updater", updaterLoop)
	if hasArg("--toggle") {
		// started by the start-menu command while nothing was running: switch keep-awake on
		// and stay in the tray, no window.
		eng.Toggle()
	}
	showUIOnStart = !hasArg("--background") && !hasArg("--toggle")
	logf("engine up on port %d, entering tray loop", eng.port)
	if os.Getenv("NS_DEBUG") != "" {
		logf("debug token %s", eng.token)
	}
	runTray() // blocks; the whole app lives in the tray, no window unless asked
}

func println2(s string) { os.Stdout.WriteString(s + "\n") }
