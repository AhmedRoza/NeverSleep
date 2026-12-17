//go:build windows

package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
	esDisplayRequire = 0x00000002
)

var (
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procSetThreadExec = kernel32.NewProc("SetThreadExecutionState")
	procTickCount64   = kernel32.NewProc("GetTickCount64")
)

// uptimeSeconds is how long Windows has been running, straight from the kernel counter.
func uptimeSeconds() int64 {
	r, _, _ := procTickCount64.Call()
	return int64(r) / 1000 // GetTickCount64 is milliseconds
}

type Engine struct {
	mu          sync.Mutex
	s           Settings
	active      bool
	startedAt   time.Time
	endsAt      time.Time // zero = until stopped
	updateMsg   string
	smartIn     bool // inside the smart-sleep window right now
	smartPaused bool // smart sleep turned keep-awake off; cleared by the next manual start
	powerCh     chan powerWant
	wake        chan struct{}
	token       string
	port        int
	uiCmd       *exec.Cmd
	watchName   string // non-empty: awake until this program closes
	warned      bool   // the "ends soon" warning was already shown for the current countdown

	// 2028 round: the program condition that holds keep-awake on its own, and the history.
	autoProg  string    // the chosen program is running right now
	awakeFrom time.Time // when keep-awake last became effective
	awakeCur  int64     // seconds of the current run, already counted in the history
	lastTick  time.Time // when the awake-time bookkeeping last moved forward
	lastAwake bool      // what the tray and window icons are showing right now
	usage     UsageStats
	usageSave time.Time
	wantPage  string // page the window should switch to ("stats" from the tray menu)

	settingsRecovered bool // the settings file was unreadable and has been set aside
	hkUserChanged     bool // he just chose a shortcut and Windows has not accepted it yet
}

var eng *Engine

func newEngine() *Engine {
	st, recovered := LoadSettingsReport(settingsPath())
	e := &Engine{s: st, settingsRecovered: recovered, powerCh: make(chan powerWant, 4), wake: make(chan struct{}, 1)}
	e.smartIn = e.s.SmartSleep && InWindow(time.Now(), e.s.SmartFrom, e.s.SmartTo)
	e.usage = LoadUsage(usagePath())
	// Startup state: on, off, or whatever it was when the app last ran.
	if ShouldStartAwake(e.s.StartState, e.s.LastActive) && !e.smartIn {
		e.active = true
		e.startedAt = time.Now()
		e.endsAt = e.endForLocked(e.startedAt)
		e.awakeFrom = e.startedAt
		logf("startup state: awake (mode %s)", e.s.StartState)
	}
	if e.s.StartMenu && !startMenuInstalled() {
		// the shortcut was deleted by hand: put it back, quietly. Re-writing it on every
		// launch would mean starting PowerShell at every login for nothing.
		safeGo("startmenu", e.applyStartMenu)
	}
	if recovered {
		logf("settings file was unreadable: defaults in force, the old copy is settings.json.bad")
	}
	e.lastAwake = e.awakeLocked()
	safeGo("powerWorker", e.powerWorker)
	safeGo("loop", e.loop)
	return e
}

// Power: one process-wide PowerCreateRequest handle (visible in "powercfg /requests").
// It does not depend on which thread set it. If the API is unavailable we fall back to
// SetThreadExecutionState on one dedicated locked thread that stays alive for the whole process.
type reasonContext struct {
	Version uint32
	Flags   uint32
	Reason  *uint16
	_       uintptr
}

var (
	procPowerCreate = kernel32.NewProc("PowerCreateRequest")
	procPowerSet    = kernel32.NewProc("PowerSetRequest")
	procPowerClear  = kernel32.NewProc("PowerClearRequest")
)

const (
	reqDisplay = 0
	reqSystem  = 1
)

type powerCtl struct {
	h        windows.Handle
	haveReq  bool
	sys, dsp bool
}

func newPowerCtl() *powerCtl {
	c := &powerCtl{}
	rc := reasonContext{Version: 0, Flags: 1, Reason: u16("Never Sleep keeps the PC awake while it is switched on")}
	h, _, _ := procPowerCreate.Call(uintptr(unsafe.Pointer(&rc)))
	if h != 0 && h != uintptr(windows.InvalidHandle) {
		c.h, c.haveReq = windows.Handle(h), true
	}
	return c
}

// powerWant is one instruction for the power thread. force re-asserts a request that is
// already held: after a resume from sleep or a monitor change the request has to be set again
// even though the app's own state did not change.
type powerWant struct{ sys, dsp, force bool }

func (c *powerCtl) set(sys, dsp, force bool) {
	if !c.haveReq {
		return
	}
	do := func(kind uintptr, want, have bool) {
		if !force && want == have {
			return
		}
		if want {
			procPowerSet.Call(uintptr(c.h), kind)
		} else {
			procPowerClear.Call(uintptr(c.h), kind)
		}
	}
	do(reqSystem, sys, c.sys)
	do(reqDisplay, dsp, c.dsp)
	c.sys, c.dsp = sys, dsp
}

func (c *powerCtl) close() {
	c.set(false, false, false)
	if c.haveReq {
		windows.CloseHandle(c.h)
		c.haveReq = false
	}
}

// powerSelfTest checks the power API round trip without keeping anything awake.
func powerSelfTest() bool {
	c := newPowerCtl()
	if !c.haveReq {
		return false
	}
	c.set(true, false, false)
	c.set(false, false, false)
	c.close()
	return true
}

func (e *Engine) powerWorker() {
	runtime.LockOSThread() // never unlocked and never returns: the thread lives as long as the process
	ctl := newPowerCtl()
	for w := range e.powerCh {
		if ctl.haveReq {
			ctl.set(w.sys, w.dsp, w.force)
			continue
		}
		flags := uintptr(esContinuous)
		if w.sys {
			flags |= esSystemRequired
		}
		if w.dsp {
			flags |= esDisplayRequire
		}
		procSetThreadExec.Call(flags)
	}
	ctl.close()
}

func (e *Engine) applyPowerLocked() { e.sendPower(false) }

// isAwake reports whether the app is keeping the PC awake right now.
func (e *Engine) isAwake() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.awakeLocked()
}

// takeHotkeyChange reports, once, that he just chose a shortcut that Windows has not accepted.
func (e *Engine) takeHotkeyChange() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	v := e.hkUserChanged
	e.hkUserChanged = false
	return v
}

// reapplyPower sets the requests again even when the app's own state did not change: Windows
// can drop them across a resume from sleep or a monitor change.
func (e *Engine) reapplyPower() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sendPower(true)
}

func (e *Engine) sendPower(force bool) {
	sys, disp := Wanted(e.awakeLocked(), e.s, !readBattery().OnAC)
	w := powerWant{sys: sys, dsp: disp, force: force}
	select {
	case e.powerCh <- w:
	default:
		select {
		case <-e.powerCh:
		default:
		}
		select {
		case e.powerCh <- w:
		default:
		}
	}
}

// loop is the only timer in the app. It sleeps 20 s while idle, 10 s while a program is
// being watched, and wakes exactly when a countdown ends or a sleep window opens, so a
// switched-off app costs almost nothing.
func (e *Engine) loop() {
	for {
		e.mu.Lock()
		active, ends := e.active, e.endsAt
		watching, warn, warned := e.watchName != "" || (e.s.WatchAlways && e.s.WatchProc != ""), e.s.WarnMin, e.warned
		smart := e.s.SmartSleep
		e.mu.Unlock()
		d := 20 * time.Second
		if watching {
			d = 10 * time.Second // the watched program has to be noticed when it closes
		}
		if active && !ends.IsZero() {
			next := ends
			if warn > 0 && !warned {
				if w := ends.Add(-time.Duration(warn) * time.Minute); w.After(time.Now()) {
					next = w
				}
			}
			if t := time.Until(next) + 150*time.Millisecond; t < d || !watching {
				d = t
			}
			if d < 250*time.Millisecond {
				d = 250 * time.Millisecond
			}
		}
		// Do not sleep past the next sleep-window edge: the window has to switch on time.
		if smart {
			var edge time.Time
			if InWindow(time.Now(), e.s.SmartFrom, e.s.SmartTo) {
				if t, ok := WindowEnd(time.Now(), e.s.SmartFrom, e.s.SmartTo); ok {
					edge = t
				}
			} else if t, ok := NextClock(time.Now(), e.s.SmartFrom); ok {
				edge = t
			}
			if !edge.IsZero() {
				if t := time.Until(edge) + 200*time.Millisecond; t > 0 && t < d {
					d = t
				}
			}
		}
		// A slow heartbeat: it flushes the statistics of a long run and keeps the tooltip
		// honest, at ten wakes an hour at worst.
		if d > 10*time.Minute {
			d = 10 * time.Minute
		}
		select {
		case <-time.After(d):
		case <-e.wake:
		}
		e.tick()
		trayRefresh()
	}
}

// awakeLocked is keep-awake in effect: the manual switch, or a condition holding it.
func (e *Engine) awakeLocked() bool {
	return e.active || e.autoProg != ""
}

// programCondition reads the one automatic reason. It makes a system call, so it runs
// outside the engine lock; the result is stored under it by tick.
func (e *Engine) programCondition() (prog string) {
	e.mu.Lock()
	alwaysOn, wp := e.s.WatchAlways, e.s.WatchProc
	e.mu.Unlock()
	if alwaysOn && wp != "" && processRunning(wp) {
		prog = wp
	}
	return prog
}

// tick applies the clock: conditions, smart-sleep window, countdown end, power requests,
// and the awake-time history.
func (e *Engine) tick() {
	now := time.Now()
	prog := e.programCondition()
	e.mu.Lock()
	in := e.s.SmartSleep && InWindow(now, e.s.SmartFrom, e.s.SmartTo)
	if in && !e.smartIn && e.active {
		e.active = false
		e.endsAt = time.Time{}
		e.smartPaused = true
		e.s.LastActive = false
		e.save()
	}
	e.smartIn = in
	if e.active && !e.endsAt.IsZero() && !now.Before(e.endsAt) {
		e.active = false
		e.endsAt = time.Time{}
		e.s.LastActive = false
		e.save()
	}
	if e.watchName != "" {
		if !e.active {
			e.watchName = ""
		} else if !processRunning(e.watchName) {
			logf("watched program %s closed: stopping", e.watchName)
			e.active = false
			e.watchName = ""
			e.s.LastActive = false
			e.save()
		}
	}
	e.autoProg = prog
	awake := e.awakeLocked()
	if awake && e.awakeFrom.IsZero() {
		e.awakeFrom = now
		e.awakeCur = 0
		e.lastTick = now
	}
	e.accountLocked(now, awake)
	if !awake && !e.awakeFrom.IsZero() {
		e.usage.CountRun(e.awakeCur)
		e.awakeCur = 0
		e.awakeFrom = time.Time{}
		e.saveUsageLocked(now)
	} else if awake && now.Sub(e.usageSave) > 10*time.Minute {
		e.saveUsageLocked(now) // a long run is flushed as it goes, so a crash loses minutes
	}
	iconChanged, icon, iconAwake := awake != e.lastAwake, e.s.Icon, awake
	e.lastAwake = awake
	warn := false
	if e.active && !e.endsAt.IsZero() && e.s.WarnMin > 0 && !e.warned {
		lead := time.Duration(e.s.WarnMin) * time.Minute
		if now.Add(lead).After(e.endsAt) && e.endsAt.Sub(e.startedAt) > lead {
			e.warned = true
			warn = true
		}
	}
	left := time.Until(e.endsAt)
	e.applyPowerLocked()
	e.mu.Unlock()
	if iconChanged {
		// the title bar and the taskbar follow the same two states as the tray
		applyWindowIconState(icon, iconAwake)
		trayRefresh()
	}
	if warn {
		trayBalloon("Never Sleep", "هيقفل منع السكون بعد "+HumanSpanShort(left)+". افتح البرنامج واضغط +1 ساعة لو عايز تكمّل.")
	}
}

// accountLocked moves the awake-time bookkeeping forward by one tick: the stretch since the
// last tick goes to the day it happened in, split at midnight, and a gap too long to be a
// tick is trimmed so a sleep or a frozen process cannot invent awake time.
func (e *Engine) accountLocked(now time.Time, awake bool) {
	if e.lastTick.IsZero() {
		e.lastTick = now
		return
	}
	if awake {
		gap := capGap(now.Sub(e.lastTick))
		if gap > 0 {
			AddSpan(&e.usage, e.lastTick, e.lastTick.Add(gap))
			e.awakeCur += int64(gap / time.Second)
		}
	}
	e.lastTick = now
}

func (e *Engine) poke() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *Engine) save() {
	if uninstalling {
		return
	}
	_ = SaveSettings(settingsPath(), e.s)
}

// saveUsageLocked writes the awake-time history. Called with the engine lock held, and only
// when a run ends or every ten minutes, so it never gets in the way.
func (e *Engine) saveUsageLocked(now time.Time) {
	if uninstalling {
		return
	}
	e.usageSave = now
	_ = SaveUsage(usagePath(), e.usage)
}

// endForLocked is when a start should end: the until-clock if that mode is on, else the duration.
func (e *Engine) endForLocked(now time.Time) time.Time {
	if e.s.TimerMode == "until" {
		if t, ok := NextClock(now, e.s.UntilTime); ok {
			return t
		}
	}
	if e.s.DurationMinutes > 0 {
		return now.Add(time.Duration(e.s.DurationMinutes) * time.Minute)
	}
	return time.Time{}
}

func (e *Engine) Toggle() {
	func() {
		e.mu.Lock()
		defer e.mu.Unlock() // a panic below must never leave the lock held (that froze every later call)
		e.watchName, e.warned = "", false
		if e.active {
			e.active = false
			e.endsAt = time.Time{}
		} else {
			e.active = true
			e.smartPaused = false
			e.startedAt = time.Now()
			e.endsAt = e.endForLocked(e.startedAt)
		}
		logf("toggle: active=%v", e.active)
		e.s.LastActive = e.active
		e.save()
		e.applyPowerLocked()
	}()
	trayRefresh() // runs in the background: Explorer can be slow, the window must not wait for it
	applyWindowIconState(e.Snapshot().Icon, e.isAwake())
}

func (e *Engine) SetDuration(m int) {
	if !ValidDuration(m) {
		m = 0
	}
	e.mu.Lock()
	e.s.DurationMinutes = m
	e.s.TimerMode = "duration"
	e.smartPaused = false
	e.warned = false
	e.s.LastActive = e.active
	if e.active {
		e.watchName = ""
		if m > 0 {
			e.endsAt = time.Now().Add(time.Duration(m) * time.Minute)
		} else {
			e.endsAt = time.Time{}
		}
	}
	e.save()
	e.mu.Unlock()
	trayRefresh()
	e.poke()
}

// SetUntil switches to "awake until HH:MM" and starts keep-awake if it is off.
func (e *Engine) SetUntil(clock string) bool {
	if !ValidClock(clock) {
		return false
	}
	now := time.Now()
	end, ok := NextClock(now, clock)
	if !ok {
		return false
	}
	e.mu.Lock()
	e.s.UntilTime = clock
	e.s.TimerMode = "until"
	e.smartPaused = false
	e.watchName, e.warned = "", false
	e.active = true
	e.s.LastActive = true
	e.startedAt = now
	e.endsAt = end
	e.save()
	e.applyPowerLocked()
	e.mu.Unlock()
	trayRefresh()
	e.poke()
	return true
}

// AddHour pushes the end of a running countdown one hour later (the "+1 hour" button).
func (e *Engine) AddHour() bool {
	e.mu.Lock()
	if !e.active || e.endsAt.IsZero() {
		e.mu.Unlock()
		return false
	}
	e.endsAt = e.endsAt.Add(time.Hour)
	e.warned = false
	e.mu.Unlock()
	trayRefresh()
	e.poke()
	return true
}

// StartWatch keeps the PC awake until the named program is no longer running.
// It returns "" on success, or a short Arabic reason.
func (e *Engine) StartWatch(name string) string {
	if !ValidProcName(name) {
		return "اسم البرنامج مش مظبوط"
	}
	n := NormProcName(name)
	if !processRunning(n) {
		return "البرنامج ده مش شغال دلوقتي. شغّله الأول وبعدين اضغط ابدأ"
	}
	e.mu.Lock()
	e.s.WatchProc = n
	e.watchName = n
	e.warned = false
	e.smartPaused = false
	e.active = true
	e.s.LastActive = true
	e.startedAt = time.Now()
	e.endsAt = time.Time{}
	e.save()
	e.applyPowerLocked()
	e.mu.Unlock()
	logf("watch started: %s", n)
	trayRefresh()
	e.poke()
	return ""
}

// WinPlacement is where the window was left last time: the frame's top-left corner in screen
// pixels and the client area in logical pixels. A zero size means nothing is saved yet.
func (e *Engine) WinPlacement() (x, y, w, h int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.s.WinX, e.s.WinY, e.s.WinW, e.s.WinH
}

// SaveWinPlacement remembers where the window is and how big it is, and writes it with the
// rest of the settings beside the exe.
func (e *Engine) SaveWinPlacement(x, y, w, h int) {
	if !validPlacement(w, h) {
		return
	}
	e.mu.Lock()
	if e.s.WinX == x && e.s.WinY == y && e.s.WinW == w && e.s.WinH == h {
		e.mu.Unlock()
		return
	}
	e.s.WinX, e.s.WinY, e.s.WinW, e.s.WinH = x, y, w, h
	e.save()
	e.mu.Unlock()
}

func (e *Engine) SetPref(k, v string) {
	e.mu.Lock()
	switch {
	case k == "theme" && ValidTheme(v):
		e.s.Theme = v
	case k == "accent" && ValidAccent(v):
		e.s.Accent = strings.ToLower(v)
	case k == "untilTime" && ValidClock(v):
		e.s.UntilTime = v
	case k == "timerMode" && ValidTimerMode(v):
		e.s.TimerMode = v
	case k == "hotkey" && (v == "" || func() bool { _, ok := NormHotkey(v); return ok }()):
		e.hkUserChanged = true
		if v != "" {
			v, _ = NormHotkey(v)
		}
		e.s.Hotkey = v
		defer trayRehotkey()
	case k == "icon" && ValidIcon(v):
		e.s.Icon = v
		defer func() { applyWindowIconState(v, e.isAwake()); trayRefresh() }()
	case k == "warnMin":
		if n, err := strconv.Atoi(v); err == nil && ValidWarn(n) {
			e.s.WarnMin = n
			e.warned = false
		}
	case k == "smartFrom" && ValidClock(v):
		e.s.SmartFrom = v
		e.smartIn = e.s.SmartSleep && InWindow(time.Now(), e.s.SmartFrom, e.s.SmartTo)
	case k == "smartTo" && ValidClock(v):
		e.s.SmartTo = v
		e.smartIn = e.s.SmartSleep && InWindow(time.Now(), e.s.SmartFrom, e.s.SmartTo)
	case k == "skin" && ValidSkin(v):
		e.s.Skin = v
	case k == "counter" && ValidCounter(v):
		e.s.Counter = v
	case k == "startState" && ValidStartState(v):
		e.s.StartState = v
	case k == "menuAction" && ValidStartMenuAction(v):
		e.s.MenuAction = v
		if e.s.StartMenu {
			safeGo("startmenu", e.applyStartMenu)
		}
	case k == "startDelay":
		if n, err := strconv.Atoi(v); err == nil && ValidStartDelay(n) {
			e.s.StartDelay = n
		}
	case k == "watchProc" && ValidProcName(v):
		e.s.WatchProc = NormProcName(v)
	}
	e.save()
	e.mu.Unlock()
	e.poke()
}

func (e *Engine) SetFlag(k string, v bool) {
	e.mu.Lock()
	switch k {
	case "keepScreen":
		e.s.KeepScreenOn = v
	case "acOnly":
		e.s.AcOnly = v
	case "showElapsed":
		e.s.ShowElapsed = v
	case "autoUpdate":
		e.s.AutoUpdate = v
	case "autoStart":
		e.s.AutoStart = v
		setRunKey(v)
	case "smartSleep":
		e.s.SmartSleep = v
		e.smartIn = v && InWindow(time.Now(), e.s.SmartFrom, e.s.SmartTo)
		if !v {
			e.smartPaused = false
		}
	case "allowSysSleep":
		e.s.AllowSysSle = v
	case "watchAlways":
		e.s.WatchAlways = v
		if !v {
			e.autoProg = ""
		}
	case "startMenu":
		e.s.StartMenu = v
		safeGo("startmenu", e.applyStartMenu)
	}
	e.save()
	e.applyPowerLocked()
	e.mu.Unlock()
	if k == "autoUpdate" && v {
		go checkForUpdate()
	}
	trayRefresh()
	e.poke()
}

// CheckUpdate is the "check now" button: it reports back even when there is nothing new.
func (e *Engine) CheckUpdate() {
	e.setMsg("بيشيّك على تحديث…")
	go func() {
		found, err := checkForUpdate()
		if err != nil {
			e.setMsg("مقدرتش أوصل لـ GitHub. اتأكد من النت وجرّب تاني")
			return
		}
		if !found {
			e.setMsg("إنت على آخر نسخة (v" + Version + ")")
			time.AfterFunc(8*time.Second, func() {
				e.mu.Lock()
				if strings.HasPrefix(e.updateMsg, "إنت على آخر نسخة") {
					e.updateMsg = ""
				}
				e.mu.Unlock()
				trayRefresh()
			})
		}
	}()
}

type StateJSON struct {
	Active        bool        `json:"active"`
	KeepScreen    bool        `json:"keepScreen"`
	ShowElapsed   bool        `json:"showElapsed"`
	AcOnly        bool        `json:"acOnly"`
	AutoStart     bool        `json:"autoStart"`
	AutoUpdate    bool        `json:"autoUpdate"`
	DurationMin   int         `json:"durationMin"`
	StartedAt     int64       `json:"startedAt"`
	EndsAt        int64       `json:"endsAt"`
	PausedBattery bool        `json:"pausedBattery"`
	Theme         string      `json:"theme"`
	Accent        string      `json:"accent"`
	Version       string      `json:"version"`
	UpdateMsg     string      `json:"updateMsg"`
	Battery       BatteryInfo `json:"battery"`
	UptimeSecs    int64       `json:"uptimeSecs"`
	TimerMode     string      `json:"timerMode"`
	UntilTime     string      `json:"untilTime"`
	SmartSleep    bool        `json:"smartSleep"`
	SmartFrom     string      `json:"smartFrom"`
	SmartTo       string      `json:"smartTo"`
	SmartOn       bool        `json:"smartOn"`
	SmartPaused   bool        `json:"smartPaused"`
	Hotkey        string      `json:"hotkey"`
	HotkeyOK      bool        `json:"hotkeyOk"`
	WarnMin       int         `json:"warnMin"`
	Watch         string      `json:"watch"`
	WatchProc     string      `json:"watchProc"`
	Icon          string      `json:"icon"`

	// 2028 round
	Skin        string `json:"skin"`
	Counter     string `json:"counter"`
	StartDelay  int    `json:"startDelay"`
	StartState  string `json:"startState"`
	AllowSysSle bool   `json:"allowSysSleep"`
	WatchAlways bool   `json:"watchAlways"`
	StartMenu   bool   `json:"startMenu"`
	MenuAction  string `json:"menuAction"`
	AutoProg    string `json:"autoProg"`
	AwakeSince  int64  `json:"awakeSince"`
	AwakeSecs   int64  `json:"awakeSecs"` // the current run, without the time the PC was asleep
	TotalAwake  int64  `json:"totalAwake"`
	Runs        int    `json:"runs"`
	Longest     int64  `json:"longest"`
	TodaySecs   int64  `json:"todaySecs"`
	WantPage    string `json:"wantPage"`
}

func (e *Engine) Snapshot() StateJSON {
	bat := readBattery()
	e.mu.Lock()
	defer e.mu.Unlock()
	st := StateJSON{Active: e.active, KeepScreen: e.s.KeepScreenOn, ShowElapsed: e.s.ShowElapsed, AcOnly: e.s.AcOnly,
		AutoStart: e.s.AutoStart, AutoUpdate: e.s.AutoUpdate, DurationMin: e.s.DurationMinutes, Version: Version,
		Theme: e.s.Theme, Accent: e.s.Accent, UpdateMsg: e.updateMsg,
		PausedBattery: e.awakeLocked() && e.s.AcOnly && !bat.OnAC,
		Battery:       bat, UptimeSecs: uptimeSeconds(),
		TimerMode: e.s.TimerMode, UntilTime: e.s.UntilTime,
		SmartSleep: e.s.SmartSleep, SmartFrom: e.s.SmartFrom, SmartTo: e.s.SmartTo,
		SmartOn: e.smartIn, SmartPaused: e.smartPaused,
		Hotkey: e.s.Hotkey, HotkeyOK: hotkeyRegistered.Load(), WarnMin: e.s.WarnMin, Watch: e.watchName, WatchProc: e.s.WatchProc, Icon: e.s.Icon,
		Skin: e.s.Skin, Counter: e.s.Counter, StartDelay: e.s.StartDelay, StartState: e.s.StartState,
		AllowSysSle: e.s.AllowSysSle, WatchAlways: e.s.WatchAlways,
		StartMenu: e.s.StartMenu, MenuAction: e.s.MenuAction,
		AutoProg:   e.autoProg,
		TotalAwake: e.usage.TotalAwake, Runs: e.usage.Runs, Longest: e.usage.Longest,
		TodaySecs: e.usage.Day(TodayKey(time.Now())), WantPage: e.wantPage}
	if !e.awakeFrom.IsZero() {
		st.AwakeSince = e.awakeFrom.Unix()
		st.AwakeSecs = e.awakeCur
	}
	if e.active {
		st.StartedAt = e.startedAt.Unix()
		if !e.endsAt.IsZero() {
			st.EndsAt = e.endsAt.Unix()
		}
	}
	return st
}

func (e *Engine) setMsg(m string) {
	e.mu.Lock()
	e.updateMsg = m
	e.mu.Unlock()
	trayRefresh()
}

// Quit releases every power request so Windows sleeps normally again, then exits.
func (e *Engine) Quit() {
	e.mu.Lock()
	if !e.awakeFrom.IsZero() {
		e.accountLocked(time.Now(), true) // the stretch since the last tick still counts
		e.usage.CountRun(e.awakeCur)
		e.awakeCur = 0
		e.awakeFrom = time.Time{}
	}
	e.active = false
	e.autoProg = ""
	e.saveUsageLocked(time.Now())
	if e.uiCmd != nil && e.uiCmd.Process != nil {
		_ = e.uiCmd.Process.Kill() // never leave an orphan window talking to a dead control channel
	}
	e.mu.Unlock()
	e.applyPowerLocked() // active is already false, so the worker clears every request
	select {
	case e.powerCh <- powerWant{force: true}: // and once more with force, in case a tick raced us
	default:
	}
	time.Sleep(300 * time.Millisecond)
	trayRemove()
	// the window's browser cache is the only bulky thing the app creates: do not leave it behind
	time.Sleep(300 * time.Millisecond)
	_ = os.RemoveAll(webviewDir())
	logf("quit")
	os.Exit(0)
}

// ---- local control channel for the UI process (loopback + random token) ----

func (e *Engine) serve() error {
	b := make([]byte, 16)
	rand.Read(b)
	e.token = hex.EncodeToString(b)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	e.port = ln.Addr().(*net.TCPAddr).Port
	mux := http.NewServeMux()
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-NS") != e.token {
				http.Error(w, "no", 403)
				return
			}
			t0 := time.Now()
			defer func() {
				if rec := recover(); rec != nil {
					logf("PANIC in %s: %v\n%s", r.URL.Path, rec, debug.Stack())
					http.Error(w, "err", 500)
					return
				}
				if r.URL.Path != "/state" && r.URL.Path != "/devices" || time.Since(t0) > time.Second {
					logf("%s done in %v", r.URL.Path, time.Since(t0).Round(time.Millisecond))
				}
			}()
			h(w, r)
		}
	}
	mux.HandleFunc("/state", auth(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(e.Snapshot())
	}))
	mux.HandleFunc("/devices", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("fresh") == "1" {
			json.NewEncoder(w).Encode(rescanDevices())
			return
		}
		json.NewEncoder(w).Encode(devicesCached())
	}))
	mux.HandleFunc("/toggle", auth(func(w http.ResponseWriter, r *http.Request) { e.Toggle(); w.Write([]byte("ok")) }))
	mux.HandleFunc("/duration", auth(func(w http.ResponseWriter, r *http.Request) {
		m, _ := strconv.Atoi(r.URL.Query().Get("m"))
		e.SetDuration(m)
		w.Write([]byte("ok"))
	}))
	mux.HandleFunc("/until", auth(func(w http.ResponseWriter, r *http.Request) {
		if !e.SetUntil(r.URL.Query().Get("t")) {
			http.Error(w, "bad time", 400)
			return
		}
		w.Write([]byte("ok"))
	}))
	mux.HandleFunc("/addhour", auth(func(w http.ResponseWriter, r *http.Request) {
		if !e.AddHour() {
			http.Error(w, "no countdown", 400)
			return
		}
		w.Write([]byte("ok"))
	}))
	mux.HandleFunc("/watch", auth(func(w http.ResponseWriter, r *http.Request) {
		if msg := e.StartWatch(r.URL.Query().Get("name")); msg != "" {
			http.Error(w, msg, 400)
			return
		}
		w.Write([]byte("ok"))
	}))
	mux.HandleFunc("/procs", auth(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(runningProcessNames())
	}))
	mux.HandleFunc("/flag", auth(func(w http.ResponseWriter, r *http.Request) {
		k := r.URL.Query().Get("k")
		switch k {
		case "keepScreen", "acOnly", "showElapsed", "autoUpdate", "autoStart", "smartSleep",
			"allowSysSleep", "watchAlways", "startMenu":
			e.SetFlag(k, r.URL.Query().Get("v") == "1")
		}
		w.Write([]byte("ok"))
	}))
	mux.HandleFunc("/winplace", auth(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		x, _ := strconv.Atoi(q.Get("x"))
		y, _ := strconv.Atoi(q.Get("y"))
		qw, _ := strconv.Atoi(q.Get("w"))
		qh, _ := strconv.Atoi(q.Get("h"))
		e.SaveWinPlacement(x, y, qw, qh)
		w.Write([]byte("ok"))
	}))
	mux.HandleFunc("/pref", auth(func(w http.ResponseWriter, r *http.Request) {
		e.SetPref(r.URL.Query().Get("k"), r.URL.Query().Get("v"))
		w.Write([]byte("ok"))
	}))
	mux.HandleFunc("/updatecheck", auth(func(w http.ResponseWriter, r *http.Request) { e.CheckUpdate(); w.Write([]byte("ok")) }))
	mux.HandleFunc("/uninstall", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pw") != uninstallPassword {
			http.Error(w, "wrong password", 403)
			return
		}
		w.Write([]byte("ok"))
		safeGo("uninstall", e.Uninstall)
	}))
	mux.HandleFunc("/page", auth(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		e.wantPage = r.URL.Query().Get("p")
		e.mu.Unlock()
		w.Write([]byte("ok"))
	}))
	mux.HandleFunc("/stats", auth(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(e.StatsSnapshot())
	}))
	mux.HandleFunc("/quit", auth(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")); go e.Quit() }))
	safeGo("http", func() { logf("http serve ended: %v", http.Serve(ln, mux)) })
	return nil
}

func (e *Engine) ShowUI() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.uiCmd != nil {
		focusUI()
		return
	}
	self, _ := os.Executable()
	cmd := exec.Command(self, "--ui", strconv.Itoa(e.port), e.token)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false}
	if err := cmd.Start(); err != nil {
		logf("could not start the window process: %v", err)
		return
	}
	e.uiCmd = cmd
	safeGo("uiwait", func() {
		err := cmd.Wait()
		logf("window process ended: %v", err)
		e.mu.Lock()
		e.uiCmd = nil
		e.mu.Unlock()
	})
}
