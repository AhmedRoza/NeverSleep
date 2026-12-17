//go:build windows

package main

// Native window (no WebView2). Drawn with GDI+ into a memory bitmap, so the window process
// stays at a few MB and does nothing between events. Animations only run while something moves.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	nv_gdip             = windows.NewLazySystemDLL("gdiplus.dll")
	nv_gdi32n           = windows.NewLazySystemDLL("gdi32.dll")
	nv_user32n          = windows.NewLazySystemDLL("user32.dll")
	nv_dwmapi           = windows.NewLazySystemDLL("dwmapi.dll")
	pGdiplusStartup     = nv_gdip.NewProc("GdiplusStartup")
	pGdipCreateFromHDC  = nv_gdip.NewProc("GdipCreateFromHDC")
	pGdipDeleteGraphics = nv_gdip.NewProc("GdipDeleteGraphics")
	pGdipSetSmoothing   = nv_gdip.NewProc("GdipSetSmoothingMode")
	pGdipSetTextHint    = nv_gdip.NewProc("GdipSetTextRenderingHint")
	pGdipSetInterp      = nv_gdip.NewProc("GdipSetInterpolationMode")
	pGdipSetPixelOff    = nv_gdip.NewProc("GdipSetPixelOffsetMode")
	pGdipSolidFill      = nv_gdip.NewProc("GdipCreateSolidFill")
	pGdipDeleteBrush    = nv_gdip.NewProc("GdipDeleteBrush")
	pGdipCreatePath2    = nv_gdip.NewProc("GdipCreatePath2")
	pGdipDeletePath     = nv_gdip.NewProc("GdipDeletePath")
	pGdipFillPath       = nv_gdip.NewProc("GdipFillPath")
	pGdipLineBrushI     = nv_gdip.NewProc("GdipCreateLineBrushI")
	pGdipFontFromLF     = nv_gdip.NewProc("GdipCreateFontFromLogfontW")
	pGdipDeleteFont     = nv_gdip.NewProc("GdipDeleteFont")
	pGdipNewFormat      = nv_gdip.NewProc("GdipCreateStringFormat")
	pGdipFmtAlign       = nv_gdip.NewProc("GdipSetStringFormatAlign")
	pGdipFmtLineAlign   = nv_gdip.NewProc("GdipSetStringFormatLineAlign")
	pGdipFmtTrim        = nv_gdip.NewProc("GdipSetStringFormatTrimming")
	pGdipDrawString     = nv_gdip.NewProc("GdipDrawString")
	pGdipMeasureString  = nv_gdip.NewProc("GdipMeasureString")
	pGdipBitmapScan0    = nv_gdip.NewProc("GdipCreateBitmapFromScan0")
	pGdipDrawImageRect  = nv_gdip.NewProc("GdipDrawImageRectI")
	pGdipDisposeImage   = nv_gdip.NewProc("GdipDisposeImage")

	nv_pCreateCompatDC  = nv_gdi32n.NewProc("CreateCompatibleDC")
	nv_pCreateCompatBmp = nv_gdi32n.NewProc("CreateCompatibleBitmap")
	nv_pSelectObject    = nv_gdi32n.NewProc("SelectObject")
	nv_pDeleteObject    = nv_gdi32n.NewProc("DeleteObject")
	nv_pDeleteDC        = nv_gdi32n.NewProc("DeleteDC")
	nv_pBitBlt          = nv_gdi32n.NewProc("BitBlt")

	nv_pRegisterClassEx = nv_user32n.NewProc("RegisterClassExW")
	nv_pCreateWindowEx  = nv_user32n.NewProc("CreateWindowExW")
	nv_pShowWindow      = nv_user32n.NewProc("ShowWindow")
	nv_pGetMessage      = nv_user32n.NewProc("GetMessageW")
	nv_pTranslateMsg    = nv_user32n.NewProc("TranslateMessage")
	nv_pDispatchMsg     = nv_user32n.NewProc("DispatchMessageW")
	nv_pDefWindowProc   = nv_user32n.NewProc("DefWindowProcW")
	nv_pPostQuit        = nv_user32n.NewProc("PostQuitMessage")
	nv_pBeginPaint      = nv_user32n.NewProc("BeginPaint")
	nv_pEndPaint        = nv_user32n.NewProc("EndPaint")
	nv_pInvalidate      = nv_user32n.NewProc("InvalidateRect")
	nv_pSetTimer        = nv_user32n.NewProc("SetTimer")
	nv_pKillTimer       = nv_user32n.NewProc("KillTimer")
	nv_pLoadCursor      = nv_user32n.NewProc("LoadCursorW")
	nv_pSetCursor       = nv_user32n.NewProc("SetCursor")
	nv_pGetClientRect   = nv_user32n.NewProc("GetClientRect")
	nv_pAdjustRectEx    = nv_user32n.NewProc("AdjustWindowRectEx")
	nv_pGetDpiForWindow = nv_user32n.NewProc("GetDpiForWindow")
	nv_pTrackMouse      = nv_user32n.NewProc("TrackMouseEvent")
	nv_pPostMsg         = nv_user32n.NewProc("PostMessageW")
	nv_pDestroyWindow   = nv_user32n.NewProc("DestroyWindow")
	nv_pIsIconic        = nv_user32n.NewProc("IsIconic")
	nv_pGetSysMetrics   = nv_user32n.NewProc("GetSystemMetrics")
	nv_pDwmSetAttr      = nv_dwmapi.NewProc("DwmSetWindowAttribute")
	nv_pGetWindowRect   = nv_user32n.NewProc("GetWindowRect")
	nv_pIsZoomed        = nv_user32n.NewProc("IsZoomed")

	nv_pMonitorFromRect = nv_user32n.NewProc("MonitorFromRect")
	nv_pGetMonitorInfo  = nv_user32n.NewProc("GetMonitorInfoW")
)

const (
	nv_wmDestroy    = 0x0002
	nv_wmSize       = 0x0005
	nv_wmPaint      = 0x000F
	nv_wmClose      = 0x0010
	nv_wmErase      = 0x0014
	nv_wmSetCursor  = 0x0020
	nv_wmMouseMove  = 0x0200
	nv_wmLDown      = 0x0201
	nv_wmLUp        = 0x0202
	nv_wmWheel      = 0x020A
	nv_wmMouseLeave = 0x02A3
	nv_wmTimer      = 0x0113
	nv_wmApp        = 0x8000
	nv_wmState      = nv_wmApp + 1

	nv_wmExitSizeMove = 0x0232 // the user let go of the window's edge or title bar
)

// nvWinStyle is the window style: caption, system menu, minimize box, maximize box, resize
// border. The style has to be the same one the window is created with for the size
// arithmetic below to be right.
const nvWinStyle = 0x00C00000 | 0x00080000 | 0x00020000 | 0x00010000 | 0x00040000

// nv_monitorInfo is MONITORINFO: the screen's rectangle and the work area inside it.
type nv_monitorInfo struct {
	Size    uint32
	Monitor nv_winRect
	Work    nv_winRect
	Flags   uint32
}

// nvWorkArea is the usable area of the screen nearest r, without the taskbar.
func nvWorkArea(r nv_winRect) nv_winRect {
	mon, _, _ := nv_pMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), 2) // MONITOR_DEFAULTTONEAREST
	if mon != 0 {
		mi := nv_monitorInfo{Size: uint32(unsafe.Sizeof(nv_monitorInfo{}))}
		if ok, _, _ := nv_pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			return mi.Work
		}
	}
	sw, _, _ := nv_pGetSysMetrics.Call(0)
	sh, _, _ := nv_pGetSysMetrics.Call(1)
	return nv_winRect{0, 0, int32(sw), int32(sh)}
}

// nvFrameSize is the whole window, frame included, for a client area of cw x ch pixels.
func nvFrameSize(cw, ch int) (int, int) {
	rc := nv_winRect{0, 0, int32(cw), int32(ch)}
	nv_pAdjustRectEx.Call(uintptr(unsafe.Pointer(&rc)), nvWinStyle, 0, 0)
	return int(rc.R - rc.L), int(rc.B - rc.T)
}

// applySavedPlacement puts the window back where he left it, and brings it back on screen if
// that place no longer exists. sc is the display scaling the window was created at.
func applySavedPlacement(h uintptr, sc float64) {
	// The window runs in its own process, so the placement is read straight from the settings
	// file beside the exe; only the engine process ever writes it.
	x, y, w, hgt := ReadWinPlacement(settingsPath())
	if !validPlacement(w, hgt) {
		return // nothing saved yet: the centred default stands
	}
	if sc <= 0 {
		sc = 1
	}
	ww, wh := nvFrameSize(int(math.Round(float64(w)*sc)), int(math.Round(float64(hgt)*sc)))
	minW, minH := nvFrameSize(int(math.Round(MinWinW*sc)), int(math.Round(MinWinH*sc)))
	work := nvWorkArea(nv_winRect{int32(x), int32(y), int32(x + ww), int32(y + wh)})
	p := placeWindow(
		placeRect{x, y, ww, wh},
		placeRect{int(work.L), int(work.T), int(work.R - work.L), int(work.B - work.T)},
		minW, minH)
	nv_pSetWindowPos.Call(h, 0, uintptr(p.X), uintptr(p.Y), uintptr(p.W), uintptr(p.H), 0x0004|0x0010)
	logf("window placement restored: %d,%d %dx%d", p.X, p.Y, p.W, p.H)
}

// savePlacement writes the window's current corner and client size into the settings. A
// maximised or minimised window keeps the placement it had, so a maximise does not overwrite
// the size he actually chose.
func (a *nv_nativeApp) savePlacement() {
	if a.hwnd == 0 {
		return
	}
	if r, _, _ := nv_pIsZoomed.Call(a.hwnd); r != 0 {
		return
	}
	if r, _, _ := nv_pIsIconic.Call(a.hwnd); r != 0 {
		return
	}
	var wr, cr nv_winRect
	nv_pGetWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&wr)))
	nv_pGetClientRect.Call(a.hwnd, uintptr(unsafe.Pointer(&cr)))
	if cr.R <= 0 || cr.B <= 0 {
		return
	}
	sc := a.sc
	if sc <= 0 {
		sc = 1
	}
	x, y := int(wr.L), int(wr.T)
	w, h := int(math.Round(float64(cr.R)/sc)), int(math.Round(float64(cr.B)/sc))
	if !validPlacement(w, h) {
		return
	}
	// The engine owns the settings file, so the window asks it to remember the placement
	// rather than writing the file itself.
	path := fmt.Sprintf("/winplace?x=%d&y=%d&w=%d&h=%d", x, y, w, h)
	safeGo("save window placement", func() { a.call(path) })
}

type nv_wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}
type nv_winPoint struct{ X, Y int32 }
type nv_winRect struct{ L, T, R, B int32 }
type nv_winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      nv_winPoint
}
type nv_paintStruct struct {
	Hdc       uintptr
	Erase     int32
	Paint     nv_winRect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}
type nv_trackMouse struct {
	Size, Flags uint32
	Hwnd        uintptr
	Hover       uint32
}
type nv_rectF struct{ X, Y, W, H float32 }
type nv_ptF struct{ X, Y float32 }
type nv_ptI struct{ X, Y int32 }
type nv_logFont struct {
	Height, Width, Esc, Orient, Weight                                          int32
	Italic, Underline, Strike, CharSet, OutPrec, ClipPrec, Quality, PitchFamily byte
	Face                                                                        [32]uint16
}

// ---------- nv_app state shared with the poller ----------

type nv_nativeApp struct {
	hwnd   uintptr
	mu     sync.Mutex
	S      StateJSON
	have   bool
	pulled time.Time
	call   func(string) (string, error)
	callS  func(string) (string, int, error)
	x      n2Extra
	last   int

	// drawing
	memDC, memBmp, oldBmp uintptr
	bw, bh                int
	g                     uintptr
	sc                    float64
	fonts                 map[string]uintptr
	fmts                  map[int]uintptr
	logos                 map[string]*nv_logoImg

	// interaction
	hits    []nv_hit
	hover   string
	down    string
	tracked bool
	page    string
	scroll  float64
	maxScr  float64
	tweens  map[string]*nv_tween
	timerOn bool
	vals    map[string]float64
	msg     string
	fails   int
	seeded  bool
}

type nv_logoImg struct {
	img uintptr
	pix []byte
}
type nv_hit struct {
	x0, y0, x1, y1 float64
	id             string
}
type nv_tween struct {
	from, to float64
	start    time.Time
	dur      time.Duration
}

var nv_app = &nv_nativeApp{page: "home", tweens: map[string]*nv_tween{}, vals: map[string]float64{}, fonts: map[string]uintptr{}, fmts: map[int]uintptr{}, logos: map[string]*nv_logoImg{}}

func (a *nv_nativeApp) setTarget(id string, to float64, d time.Duration, snap bool) {
	cur, ok := a.vals[id]
	if !ok || snap {
		a.vals[id] = to
		delete(a.tweens, id)
		return
	}
	if cur == to && a.tweens[id] == nil {
		return
	}
	if t := a.tweens[id]; t != nil && t.to == to {
		return
	}
	a.tweens[id] = &nv_tween{from: cur, to: to, start: time.Now(), dur: d}
	a.startTimer()
}

func (a *nv_nativeApp) val(id string) float64 { return a.vals[id] }

func (a *nv_nativeApp) stepTweens() bool {
	now := time.Now()
	for id, t := range a.tweens {
		p := float64(now.Sub(t.start)) / float64(t.dur)
		if p >= 1 {
			a.vals[id] = t.to
			delete(a.tweens, id)
			continue
		}
		e := 1 - math.Pow(1-p, 3) // ease out
		a.vals[id] = t.from + (t.to-t.from)*e
	}
	return len(a.tweens) > 0
}

func (a *nv_nativeApp) startTimer() {
	if !a.timerOn {
		a.timerOn = true
		nv_pSetTimer.Call(a.hwnd, 1, 16, 0)
	}
}

// ---------- entry point ----------

func runNativeUI(port, token string) {
	defer func() {
		if r := recover(); r != nil {
			logf("PANIC in native window: %v\n%s", r, debug.Stack())
			logf("falling back to the WebView window")
			runUI(port, token)
		}
	}()
	runtime.LockOSThread()
	logf("native window process starting")
	base := "http://127.0.0.1:" + port
	cli := &http.Client{Timeout: 4 * time.Second}
	nv_app.callS = func(path string) (string, int, error) {
		req, _ := http.NewRequest("GET", base+path, nil)
		req.Header.Set("X-NS", token)
		resp, err := cli.Do(req)
		if err != nil {
			return "", 0, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b), resp.StatusCode, nil
	}
	nv_app.call = func(path string) (string, error) {
		req, _ := http.NewRequest("GET", base+path, nil)
		req.Header.Set("X-NS", token)
		resp, err := cli.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		nv_app.last = resp.StatusCode
		b, _ := io.ReadAll(resp.Body)
		return string(b), nil
	}

	var tok uintptr
	in := struct {
		Version  uint32
		Callback uintptr
		NoThread int32
		NoCodec  int32
	}{Version: 1}
	if r, _, _ := pGdiplusStartup.Call(uintptr(unsafe.Pointer(&tok)), uintptr(unsafe.Pointer(&in)), 0); r != 0 {
		msgBox("Never Sleep", "GDI+ failed to start.")
		return
	}

	cls := u16("NeverSleepNativeWnd")
	cur, _, _ := nv_pLoadCursor.Call(0, 32512)
	wc := nv_wndClassEx{Size: uint32(unsafe.Sizeof(nv_wndClassEx{})), Style: 0x3, WndProc: syscall.NewCallback(nativeProc), Cursor: cur, ClassName: cls}
	nv_pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))

	// logical client size 420 x 760, scaled for the screen
	dpi := 96.0
	if nv_pGetDpiForWindow.Find() == nil {
		// no window yet: use the system value through a throw-away query below
	}
	const style = nvWinStyle | 0x02000000 // plus WS_CLIPCHILDREN
	cw, ch := DefaultWinW, DefaultWinH
	rc := nv_winRect{0, 0, int32(cw), int32(ch)}
	nv_pAdjustRectEx.Call(uintptr(unsafe.Pointer(&rc)), style, 0, 0)
	sw, _, _ := nv_pGetSysMetrics.Call(0)
	sh, _, _ := nv_pGetSysMetrics.Call(1)
	ww, wh := int(rc.R-rc.L), int(rc.B-rc.T)
	x, y := (int(sw)-ww)/2, (int(sh)-wh)/2
	if y < 0 {
		y = 0
	}
	h, _, _ := nv_pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("Never Sleep"))), style|0x10000000, uintptr(x), uintptr(y), uintptr(ww), uintptr(wh), 0, 0, 0, 0)
	if h == 0 {
		logf("native window create failed")
		panic("native window create failed")
	}
	nv_app.hwnd = h
	windowHwnd.Store(h)
	defer windowHwnd.Store(0)
	setWindowIcon(h)
	if nv_pGetDpiForWindow.Find() == nil {
		d, _, _ := nv_pGetDpiForWindow.Call(h)
		if d > 0 {
			dpi = float64(d)
		}
	}
	nv_app.sc = dpi / 96
	if nv_app.sc != 1 { // re-size the window so the client area keeps its logical size
		rc = nv_winRect{0, 0, int32(math.Round(float64(cw) * nv_app.sc)), int32(math.Round(float64(ch) * nv_app.sc))}
		nv_pAdjustRectEx.Call(uintptr(unsafe.Pointer(&rc)), style, 0, 0)
		nv_pSetWindowPos.Call(h, 0, uintptr(x), uintptr(y), uintptr(rc.R-rc.L), uintptr(rc.B-rc.T), 0x0006)
	}
	applySavedPlacement(h, nv_app.sc)
	// dark title bar, rounded corners on Windows 11 (ignored where unsupported)
	one := int32(1)
	if nv_pDwmSetAttr.Find() == nil {
		nv_pDwmSetAttr.Call(h, 20, uintptr(unsafe.Pointer(&one)), 4)
	}
	round := int32(2)
	if nv_pDwmSetAttr.Find() == nil {
		nv_pDwmSetAttr.Call(h, 33, uintptr(unsafe.Pointer(&round)), 4)
	}

	nv_pShowWindow.Call(h, 5)
	nv_pSetTimer.Call(h, 2, 1000, 0)
	safeGo("poller", func() { pollLoop() })
	pollOnce()

	var m nv_winMsg
	for {
		r, _, _ := nv_pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		nv_pTranslateMsg.Call(uintptr(unsafe.Pointer(&m)))
		nv_pDispatchMsg.Call(uintptr(unsafe.Pointer(&m)))
	}
	logf("native window closed")
}

var nv_pSetWindowPos = nv_user32n.NewProc("SetWindowPos")

func pollOnce() {
	s, err := nv_app.call("/state")
	if err != nil {
		nv_app.mu.Lock()
		nv_app.fails++
		f := nv_app.fails
		nv_app.mu.Unlock()
		if f >= 3 {
			recoverEngine()
		}
		return
	}
	var st StateJSON
	if json.Unmarshal([]byte(s), &st) != nil {
		return
	}
	nv_app.mu.Lock()
	nv_app.fails = 0
	changed := !nv_app.have || stateKey(nv_app.S) != stateKey(st)
	nv_app.S, nv_app.have, nv_app.pulled = st, true, time.Now()
	nv_app.mu.Unlock()
	if changed {
		nv_pPostMsg.Call(nv_app.hwnd, nv_wmState, 0, 0)
	}
}

func pollLoop() {
	nv_app.fetchDevices()
	n := 0
	for {
		time.Sleep(3 * time.Second)
		n++
		if n%6 == 0 {
			nv_app.fetchDevices()
		}
		if r, _, _ := nv_pIsIconic.Call(nv_app.hwnd); r != 0 {
			time.Sleep(4 * time.Second)
			continue
		}
		pollOnce()
	}
}

func (a *nv_nativeApp) act(path string) {
	safeGo("act", func() {
		a.call(path)
		pollOnce()
	})
}

// ---------- window procedure ----------

func nativeProc(hwnd, msg, wp, lp uintptr) uintptr {
	defer func() {
		if r := recover(); r != nil {
			logf("PANIC in wndproc: %v\n%s", r, debug.Stack())
		}
	}()
	a := nv_app
	switch msg {
	case nv_wmErase:
		return 1
	case 0x0024: // WM_GETMINMAXINFO: smallest allowed window
		mm := (*[10]int32)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
		var r nv_winRect = nv_winRect{0, 0, int32(math.Round(MinWinW * a.sc)), int32(math.Round(MinWinH * a.sc))}
		nv_pAdjustRectEx.Call(uintptr(unsafe.Pointer(&r)), nvWinStyle, 0, 0)
		mm[6], mm[7] = r.R-r.L, r.B-r.T
		return 0
	case nv_wmSize:
		if wp != 1 { // not minimized
			a.freeBuffer()
			a.clampScroll()
			a.redraw()
		}
		return 0
	case nv_wmPaint:
		a.paint()
		return 0
	case nv_wmState:
		a.onState()
		return 0
	case nv_wmTimer:
		if wp == 1 {
			if !a.stepTweens() {
				nv_pKillTimer.Call(hwnd, 1)
				a.timerOn = false
			}
			a.redraw()
		} else if wp == 2 {
			if r, _, _ := nv_pIsIconic.Call(hwnd); r == 0 && a.needTick() {
				a.invalidateDyn() // clock text only
			}
		}
		return 0
	case nv_wmMouseMove:
		x, y := float64(int16(lp&0xFFFF)), float64(int16((lp>>16)&0xFFFF))
		id := a.hitAt(x, y)
		if !a.tracked {
			tm := nv_trackMouse{Size: uint32(unsafe.Sizeof(nv_trackMouse{})), Flags: 2, Hwnd: hwnd}
			nv_pTrackMouse.Call(uintptr(unsafe.Pointer(&tm)))
			a.tracked = true
		}
		if id != a.hover {
			a.hover = id
			a.redraw()
		}
		return 0
	case nv_wmMouseLeave:
		a.tracked = false
		if a.hover != "" {
			a.hover = ""
			a.redraw()
		}
		return 0
	case nv_wmSetCursor:
		if a.hover != "" && uint32(lp&0xFFFF) == 1 {
			c, _, _ := nv_pLoadCursor.Call(0, 32649)
			nv_pSetCursor.Call(c)
			return 1
		}
	case nv_wmLDown:
		a.down = a.hitAt(float64(int16(lp&0xFFFF)), float64(int16((lp>>16)&0xFFFF)))
		return 0
	case nv_wmLUp:
		id := a.hitAt(float64(int16(lp&0xFFFF)), float64(int16((lp>>16)&0xFFFF)))
		if id != "" && id == a.down {
			a.click(id)
		}
		a.down = ""
		return 0
	case nv_wmWheel:
		if a.x.mod != nil {
			return 0
		}
		d := float64(int16(wp>>16)) / 120
		a.scroll -= d * 70
		a.clampScroll()
		a.redraw()
		return 0
	case 0x0100, 0x0104:
		if a.n2key(wp) {
			return 0
		}
	case 0x0133:
		if r := a.n2ctlColor(wp); r != 0 {
			return r
		}
	case n2MsgRedraw:
		a.redraw()
		return 0
	case n2MsgOK:
		a.n2submit()
		return 0
	case n2MsgCancel:
		a.n2closeModal()
		return 0
	case n2MsgTab:
		a.n2tab(lp)
		return 0
	case n2MsgRes:
		a.n2result()
		return 0
	case nv_wmExitSizeMove:
		a.savePlacement()
		return 0
	case nv_wmClose:
		a.savePlacement()
		nv_pDestroyWindow.Call(hwnd)
		return 0
	case nv_wmDestroy:
		nv_pPostQuit.Call(0)
		return 0
	}
	r, _, _ := nv_pDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

func (a *nv_nativeApp) redraw() { nv_pInvalidate.Call(a.hwnd, 0, 0) }
func (a *nv_nativeApp) clampScroll() {
	if a.scroll > a.maxScr {
		a.scroll = a.maxScr
	}
	if a.scroll < 0 {
		a.scroll = 0
	}
}

func (a *nv_nativeApp) hitAt(x, y float64) string {
	for i := len(a.hits) - 1; i >= 0; i-- {
		h := a.hits[i]
		if x >= h.x0 && x <= h.x1 && y >= h.y0 && y <= h.y1 {
			return h.id
		}
	}
	return ""
}

func (a *nv_nativeApp) snapshot() (StateJSON, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.S, a.have
}

func (a *nv_nativeApp) onState() {
	s, ok := a.snapshot()
	if !ok {
		return
	}
	if s.WantPage != "" && s.WantPage != a.page {
		a.page = s.WantPage
		a.scroll = 0
		a.act("/page?p=")
		if a.page == "stats" {
			a.mu.Lock()
			a.x.statsBusy = true
			a.mu.Unlock()
			safeGo("stats", a.fetchStats)
		}
	}
	b := func(v bool) float64 {
		if v {
			return 1
		}
		return 0
	}
	d := 220 * time.Millisecond
	first := a.vals["orb"] == 0 && a.tweens["orb"] == nil && !a.seeded
	a.seeded = true
	a.setTarget("orb", b(s.Active), 380*time.Millisecond, first)
	for k, v := range map[string]bool{"keepScreen": s.KeepScreen, "showElapsed": s.ShowElapsed, "acOnly": s.AcOnly, "autoStart": s.AutoStart,
		"smartSleep": s.SmartSleep, "autoUpdate": s.AutoUpdate,
		"allowSysSleep": s.AllowSysSle, "watchAlways": s.WatchAlways,
		"startMenu": s.StartMenu} {
		a.setTarget("sw_"+k, b(v), d, first)
	}
	a.redraw()
}

func (a *nv_nativeApp) click(id string) {
	s, _ := a.snapshot()
	flag := func(k string, cur bool) {
		nv := "1"
		if cur {
			nv = "0"
		}
		a.mu.Lock()
		switch k {
		case "keepScreen":
			a.S.KeepScreen = !cur
		case "showElapsed":
			a.S.ShowElapsed = !cur
		case "acOnly":
			a.S.AcOnly = !cur
		case "autoStart":
			a.S.AutoStart = !cur
		case "smartSleep":
			a.S.SmartSleep = !cur
		case "autoUpdate":
			a.S.AutoUpdate = !cur
		case "allowSysSleep":
			a.S.AllowSysSle = !cur
		case "watchAlways":
			a.S.WatchAlways = !cur
		case "startMenu":
			a.S.StartMenu = !cur
		}
		a.mu.Unlock()
		a.setTarget("sw_"+k, map[bool]float64{true: 0, false: 1}[cur], 200*time.Millisecond, false)
		a.act("/flag?k=" + k + "&v=" + nv)
	}
	switch {
	case strings.HasPrefix(id, "nav_"):
		np := strings.TrimPrefix(id, "nav_")
		if np != a.page {
			a.page = np
			a.scroll = 0
			if np == "stats" {
				a.mu.Lock()
				a.x.statsBusy = true
				a.mu.Unlock()
				safeGo("stats", a.fetchStats)
			}
			a.vals["slide"] = 1
			delete(a.tweens, "slide")
			a.setTarget("slide", 0, 260*time.Millisecond, false)
		}
	case id == "orb":
		a.setTarget("orb", map[bool]float64{true: 0, false: 1}[s.Active], 380*time.Millisecond, false)
		a.act("/toggle")
	case id == "t_keepScreen":
		flag("keepScreen", s.KeepScreen)
	case id == "t_showElapsed":
		flag("showElapsed", s.ShowElapsed)
	case id == "t_acOnly":
		flag("acOnly", s.AcOnly)
	case id == "t_autoStart":
		flag("autoStart", s.AutoStart)
	case id == "t_smartSleep":
		flag("smartSleep", s.SmartSleep)
	case id == "t_autoUpdate":
		flag("autoUpdate", s.AutoUpdate)
	case id == "t_allowSysSleep":
		flag("allowSysSleep", s.AllowSysSle)
	case id == "t_watchAlways":
		flag("watchAlways", s.WatchAlways)
	case id == "t_startMenu":
		flag("startMenu", s.StartMenu)
	case strings.HasPrefix(id, "dur_"):
		a.act("/duration?m=" + strings.TrimPrefix(id, "dur_"))
	case id == "plus1":
		a.act("/addhour")
	case id == "updnow":
		a.act("/updatecheck")
	case a.n2click(id):
	case id == "hide":
		nv_pPostMsg.Call(a.hwnd, nv_wmClose, 0, 0)
	case id == "quit":
		safeGo("quit", func() {
			a.call("/quit")
			nv_pPostMsg.Call(a.hwnd, nv_wmClose, 0, 0)
		})
	}
	a.redraw()
}

// ---------- buffer + GDI+ helpers ----------

func (a *nv_nativeApp) freeBuffer() {
	if a.g != 0 {
		pGdipDeleteGraphics.Call(a.g)
		a.g = 0
	}
	if a.memDC != 0 {
		nv_pSelectObject.Call(a.memDC, a.oldBmp)
		nv_pDeleteObject.Call(a.memBmp)
		nv_pDeleteDC.Call(a.memDC)
		a.memDC, a.memBmp = 0, 0
	}
}

func (a *nv_nativeApp) ensureBuffer(hdc uintptr, w, h int) {
	if a.memDC != 0 && a.bw == w && a.bh == h {
		return
	}
	a.freeBuffer()
	a.memDC, _, _ = nv_pCreateCompatDC.Call(hdc)
	a.memBmp, _, _ = nv_pCreateCompatBmp.Call(hdc, uintptr(w), uintptr(h))
	a.oldBmp, _, _ = nv_pSelectObject.Call(a.memDC, a.memBmp)
	a.bw, a.bh = w, h
	pGdipCreateFromHDC.Call(a.memDC, uintptr(unsafe.Pointer(&a.g)))
	pGdipSetSmoothing.Call(a.g, 4)
	pGdipSetTextHint.Call(a.g, 4)
	pGdipSetInterp.Call(a.g, 7)
	pGdipSetPixelOff.Call(a.g, 2)
}

func nv_argb(r, g, b uint8, al float64) uint32 {
	if al < 0 {
		al = 0
	}
	if al > 1 {
		al = 1
	}
	return uint32(math.Round(al*255))<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}
func nv_hexc(h string, al float64) uint32 {
	v, _ := strconv.ParseUint(strings.TrimPrefix(h, "#"), 16, 32)
	return nv_argb(uint8(v>>16), uint8(v>>8), uint8(v), al)
}
func nv_mixc(c1, c2 uint32, t float64) uint32 {
	ch := func(s uint) float64 { return float64((c1 >> s) & 255) }
	ch2 := func(s uint) float64 { return float64((c2 >> s) & 255) }
	f := func(s uint) uint32 { return uint32(math.Round(ch(s)+(ch2(s)-ch(s))*t)) & 255 }
	return f(24)<<24 | f(16)<<16 | f(8)<<8 | f(0)
}
func nv_withAlpha(c uint32, al float64) uint32 {
	return uint32(math.Round(al*float64(c>>24)))<<24 | c&0xFFFFFF
}

func (a *nv_nativeApp) fillPath(pts []nv_ptF, types []byte, brush uintptr) {
	var path uintptr
	pGdipCreatePath2.Call(uintptr(unsafe.Pointer(&pts[0])), uintptr(unsafe.Pointer(&types[0])), uintptr(len(pts)), 0, uintptr(unsafe.Pointer(&path)))
	if path != 0 {
		pGdipFillPath.Call(a.g, brush, path)
		pGdipDeletePath.Call(path)
	}
}

func rrPoints(x, y, w, h, r float64) ([]nv_ptF, []byte) {
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	k := 0.5523 * r
	f := func(px, py float64) nv_ptF { return nv_ptF{float32(px), float32(py)} }
	p := []nv_ptF{
		f(x+r, y), f(x+w-r, y),
		f(x+w-r+k, y), f(x+w, y+r-k), f(x+w, y+r),
		f(x+w, y+h-r),
		f(x+w, y+h-r+k), f(x+w-r+k, y+h), f(x+w-r, y+h),
		f(x+r, y+h),
		f(x+r-k, y+h), f(x, y+h-r+k), f(x, y+h-r),
		f(x, y+r),
		f(x, y+r-k), f(x+r-k, y), f(x+r, y),
	}
	t := []byte{0, 1, 3, 3, 3, 1, 3, 3, 3, 1, 3, 3, 3, 1, 3, 3, 3 | 0x80}
	return p, t
}

// rr fills a rounded rectangle given in logical units (before the screen scale and scroll).
func (a *nv_nativeApp) rr(x, y, w, h, r float64, col uint32) {
	if col>>24 == 0 {
		return
	}
	var br uintptr
	pGdipSolidFill.Call(uintptr(col), uintptr(unsafe.Pointer(&br)))
	s := a.sc
	p, t := rrPoints(x*s, y*s, w*s, h*s, r*s)
	a.fillPath(p, t, br)
	pGdipDeleteBrush.Call(br)
}

func (a *nv_nativeApp) rrGrad(x, y, w, h, r float64, c1, c2 uint32, vertical bool) {
	s := a.sc
	p1 := nv_ptI{int32(x * s), int32(y * s)}
	p2 := nv_ptI{int32((x + w) * s), int32((y + h) * s)}
	if vertical {
		p2.X = p1.X
	}
	if p1 == p2 {
		p2.Y++
	}
	var br uintptr
	pGdipLineBrushI.Call(uintptr(unsafe.Pointer(&p1)), uintptr(unsafe.Pointer(&p2)), uintptr(c1), uintptr(c2), 0, uintptr(unsafe.Pointer(&br)))
	if br == 0 {
		return
	}
	p, t := rrPoints(x*s, y*s, w*s, h*s, r*s)
	a.fillPath(p, t, br)
	pGdipDeleteBrush.Call(br)
}

func (a *nv_nativeApp) rrGradRef(x, y, w, h, r float64, c1, c2 uint32, rx, ry, rw, rh float64) {
	sc := a.sc
	p1 := nv_ptI{int32(rx * sc), int32(ry * sc)}
	p2 := nv_ptI{int32((rx + rw) * sc), int32((ry + rh) * sc)}
	var br uintptr
	pGdipLineBrushI.Call(uintptr(unsafe.Pointer(&p1)), uintptr(unsafe.Pointer(&p2)), uintptr(c1), uintptr(c2), 0, uintptr(unsafe.Pointer(&br)))
	if br == 0 {
		return
	}
	pp, t := rrPoints(x*sc, y*sc, w*sc, h*sc, r*sc)
	a.fillPath(pp, t, br)
	pGdipDeleteBrush.Call(br)
}

func (a *nv_nativeApp) circle(cx, cy, r float64, col uint32) { a.rr(cx-r, cy-r, 2*r, 2*r, r, col) }

func (a *nv_nativeApp) font(size float64, bold bool, face string) uintptr {
	key := fmt.Sprintf("%s|%.1f|%v|%.2f", face, size, bold, a.sc)
	if f, ok := a.fonts[key]; ok {
		return f
	}
	lf := nv_logFont{Height: -int32(math.Round(size * a.sc)), Weight: 400, CharSet: 1, Quality: 5}
	if bold {
		lf.Weight = 700
	}
	for i, c := range syscall.StringToUTF16(face) {
		if i < 31 {
			lf.Face[i] = c
		}
	}
	var f uintptr
	pGdipFontFromLF.Call(a.memDC, uintptr(unsafe.Pointer(&lf)), uintptr(unsafe.Pointer(&f)))
	a.fonts[key] = f
	return f
}

func (a *nv_nativeApp) format(align int, rtl bool) uintptr {
	key := align
	if rtl {
		key += 10
	}
	if f, ok := a.fmts[key]; ok {
		return f
	}
	flags := 0x1000 | 0x4000 // no wrap, no clip
	if rtl {
		flags |= 1
	}
	var f uintptr
	pGdipNewFormat.Call(uintptr(flags), 0, uintptr(unsafe.Pointer(&f)))
	pGdipFmtAlign.Call(f, uintptr(align))
	pGdipFmtLineAlign.Call(f, 1)
	pGdipFmtTrim.Call(f, 3)
	a.fmts[key] = f
	return f
}

func nv_isRTLText(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Arabic, r) || unicode.Is(unicode.Hebrew, r) {
			return true
		}
	}
	return false
}

// text draws s inside the box. align is physical: 0 left, 1 center, 2 right.
func (a *nv_nativeApp) text(s string, x, y, w, h, size float64, bold bool, col uint32, align int, face string) {
	if s == "" {
		return
	}
	rtl := nv_isRTLText(s)
	na := 1
	switch align {
	case 0:
		na = 0
		if rtl {
			na = 2
		}
	case 2:
		na = 2
		if rtl {
			na = 0
		}
	}
	var br uintptr
	pGdipSolidFill.Call(uintptr(col), uintptr(unsafe.Pointer(&br)))
	u := syscall.StringToUTF16(s)
	sc := a.sc
	// Place the text by its measured width so left/right alignment never depends on how the
	// GDI+ build treats "near" in right-to-left mode.
	tw := a.textWidth(s, size, bold, face, rtl)
	if tw+3 <= w {
		bw := tw + 3
		bx := x
		switch align {
		case 1:
			bx = x + (w-bw)/2
		case 2:
			bx = x + w - bw
		}
		rc := nv_rectF{float32(bx * sc), float32(y * sc), float32(bw * sc), float32(h * sc)}
		pGdipDrawString.Call(a.g, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), a.font(size, bold, face), uintptr(unsafe.Pointer(&rc)), a.format(0, rtl), br)
	} else {
		rc := nv_rectF{float32(x * sc), float32(y * sc), float32(w * sc), float32(h * sc)}
		pGdipDrawString.Call(a.g, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), a.font(size, bold, face), uintptr(unsafe.Pointer(&rc)), a.format(na, rtl), br)
	}
	pGdipDeleteBrush.Call(br)
}

func (a *nv_nativeApp) textWidth(s string, size float64, bold bool, face string, rtl bool) float64 {
	u := syscall.StringToUTF16(s)
	lay := nv_rectF{0, 0, 4000, 200}
	var bb nv_rectF
	var cp, ln int32
	pGdipMeasureString.Call(a.g, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), a.font(size, bold, face), uintptr(unsafe.Pointer(&lay)), a.format(0, rtl),
		uintptr(unsafe.Pointer(&bb)), uintptr(unsafe.Pointer(&cp)), uintptr(unsafe.Pointer(&ln)))
	return float64(bb.W) / a.sc
}

func (a *nv_nativeApp) measure(s string, size float64, bold bool) float64 {
	if s == "" {
		return 0
	}
	u := syscall.StringToUTF16(s)
	lay := nv_rectF{0, 0, 4000, 200}
	var bb nv_rectF
	var cp, ln int32
	pGdipMeasureString.Call(a.g, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), a.font(size, bold, "Segoe UI"), uintptr(unsafe.Pointer(&lay)), a.format(0, nv_isRTLText(s)),
		uintptr(unsafe.Pointer(&bb)), uintptr(unsafe.Pointer(&cp)), uintptr(unsafe.Pointer(&ln)))
	return float64(bb.W) / a.sc
}

func (a *nv_nativeApp) logo(id string, x, y, size float64, gray bool) {
	// the source copy is chosen by how big it will be drawn, so the picker's twenty-four
	// tiles stay a few kilobytes instead of megabytes
	src := 128
	if size <= 52 {
		src = 48
	}
	key := fmt.Sprintf("%s|%d|%v", id, src, gray)
	li := a.logos[key]
	if li == nil {
		b := iconBytesAt(id, !gray, src)
		if len(b) == 0 {
			return
		}
		im, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			return
		}
		bd := im.Bounds()
		w, h := bd.Dx(), bd.Dy()
		pix := make([]byte, w*h*4)
		for yy := 0; yy < h; yy++ {
			for xx := 0; xx < w; xx++ {
				r, g, bl, al := im.At(bd.Min.X+xx, bd.Min.Y+yy).RGBA() // premultiplied 16-bit
				o := (yy*w + xx) * 4
				pix[o], pix[o+1], pix[o+2], pix[o+3] = byte(bl>>8), byte(g>>8), byte(r>>8), byte(al>>8)
			}
		}
		li = &nv_logoImg{pix: pix}
		pGdipBitmapScan0.Call(uintptr(w), uintptr(h), uintptr(w*4), 0x000E200B, uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&li.img)))
		a.logos[key] = li
	}
	if li.img != 0 {
		s := a.sc
		pGdipDrawImageRect.Call(a.g, li.img, uintptr(int32(x*s)), uintptr(int32(y*s)), uintptr(int32(size*s)), uintptr(int32(size*s)))
	}
}

// ---------- nv_palette ----------

type nv_palette struct {
	bg, glow, card1, card2, line, txt, mut, a, b, ink, chip, danger, swoff, knob uint32
	light                                                                        bool

	// design language
	skin                  string
	radius, chipRadius    float64
	border                uint32 // hairline around surfaces; 0 = none
	flat, shadow, neu     bool
	toggleStyle, navStyle int
}

func nv_hslToRGB(h, s, l float64) (uint8, uint8, uint8) {
	h = math.Mod(h, 360) / 360
	if s == 0 {
		v := uint8(math.Round(l * 255))
		return v, v, v
	}
	q := l + s - l*s
	if l < 0.5 {
		q = l * (1 + s)
	}
	p := 2*l - q
	hue := func(t float64) float64 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	return uint8(math.Round(hue(h+1.0/3) * 255)), uint8(math.Round(hue(h) * 255)), uint8(math.Round(hue(h-1.0/3) * 255))
}

func nv_rgbToHSL(r, g, b uint8) (float64, float64, float64) {
	rf, gf, bf := float64(r)/255, float64(g)/255, float64(b)/255
	mx, mn := math.Max(rf, math.Max(gf, bf)), math.Min(rf, math.Min(gf, bf))
	l := (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	s := d / (1 - math.Abs(2*l-1))
	var h float64
	switch mx {
	case rf:
		h = math.Mod((gf-bf)/d, 6)
	case gf:
		h = (bf-rf)/d + 2
	default:
		h = (rf-gf)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, l
}

// ---------- text helpers (Arabic, same wording as the old window) ----------

func nv_fmtHMS(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	t := int64(sec)
	return fmt.Sprintf("%02d:%02d:%02d", t/3600, t/60%60, t%60)
}
func nv_clock12(unix int64) string {
	t := time.Unix(unix, 0)
	h := t.Hour()
	sfx := " ص"
	if h >= 12 {
		sfx = " م"
	}
	h %= 12
	if h == 0 {
		h = 12
	}
	return fmt.Sprintf("%d:%02d%s", h, t.Minute(), sfx)
}
func nv_clk12(v string) string {
	p := strings.Split(v, ":")
	if len(p) != 2 {
		return v
	}
	h, e1 := strconv.Atoi(p[0])
	m, e2 := strconv.Atoi(p[1])
	if e1 != nil || e2 != nil {
		return v
	}
	sfx := " ص"
	if h >= 12 {
		sfx = " م"
	}
	h %= 12
	if h == 0 {
		h = 12
	}
	return fmt.Sprintf("%d:%02d%s", h, m, sfx)
}
func nv_spanAr(sec int64) string {
	d, h, m := sec/86400, sec/3600%24, sec/60%60
	if d > 0 {
		return fmt.Sprintf("%d يوم و %d ساعة", d, h)
	}
	return fmt.Sprintf("%d ساعة و %d دقيقة", h, m)
}
func nv_hhmmAr(sec int) string {
	h, m := sec/3600, sec/60%60
	if h > 0 {
		return fmt.Sprintf("%d س %d د", h, m)
	}
	return fmt.Sprintf("%d د", m)
}

// ---------- painting ----------

type nv_cursorY struct{ y float64 }

func (a *nv_nativeApp) paint() {
	var ps nv_paintStruct
	hdc, _, _ := nv_pBeginPaint.Call(a.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer nv_pEndPaint.Call(a.hwnd, uintptr(unsafe.Pointer(&ps)))
	var rc nv_winRect
	nv_pGetClientRect.Call(a.hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := int(rc.R), int(rc.B)
	if w <= 0 || h <= 0 {
		return
	}
	a.ensureBuffer(hdc, w, h)
	pr := ps.Paint
	partial := pr.R > pr.L && pr.B > pr.T && (pr.R-pr.L < int32(w) || pr.B-pr.T < int32(h))
	if partial {
		nv_pSetClipRect.Call(a.g, uintptr(pr.L), uintptr(pr.T), uintptr(pr.R-pr.L), uintptr(pr.B-pr.T), 0)
	} else {
		pr = nv_winRect{0, 0, int32(w), int32(h)}
		nv_pResetClip.Call(a.g)
	}
	a.stepTweensQuiet()
	s, have := a.snapshot()
	pal := makePalette(s, a.val("orb"))
	a.hits = a.hits[:0]
	lw, lh := float64(w)/a.sc, float64(h)/a.sc

	// background
	a.rr(0, 0, lw, lh, 0, pal.bg)
	a.rrGrad(0, 0, lw, 260, 0, nv_withAlpha(pal.glow, 1), pal.bg, true)
	if !have {
		a.text("بيحمّل…", 0, lh/2-12, lw, 24, 14, false, pal.mut, 1, "Segoe UI")
		nv_pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), a.memDC, 0, 0, 0x00CC0020)
		return
	}
	navH := 58.0
	slide := a.val("slide") * 18
	var contentH float64
	if a.page == "settings" {
		contentH = a.n2settings(s, pal, lw, -a.scroll+slide)
	} else if a.page == "stats" {
		contentH = a.n2stats(s, pal, lw, -a.scroll+slide)
	} else if a.page == "look" {
		contentH = a.n2look(s, pal, lw, -a.scroll+slide)
	} else if a.page == "about" {
		contentH = a.n2about(s, pal, lw, -a.scroll+slide)
	} else {
		contentH = a.drawHome(s, pal, lw, -a.scroll+slide)
	}
	a.maxScr = math.Max(0, contentH+12-(lh-navH))
	a.clampScroll()

	// fixed bottom bar
	a.rr(0, lh-navH, lw, navH, 0, pal.bg)
	a.rr(0, lh-navH, lw, 1, 0, pal.line)
	tabs := []struct{ id, label string }{
		{"home", "الرئيسية"}, {"stats", "الإحصائيات"}, {"settings", "الإعدادات"},
		{"look", "المظهر"}, {"about", "Contact"},
	}
	tw := lw / float64(len(tabs))
	for i, t := range tabs {
		x := lw - tw*float64(i+1) // right to left
		on := a.page == t.id
		col := pal.mut
		if on {
			col = pal.a
		} else if a.hover == "nav_"+t.id {
			col = pal.txt
		}
		switch pal.navStyle {
		case 1: // Material: a pill behind the active label
			if on {
				a.rr(x+tw/2-30, lh-navH+10, 60, 28, 14, nv_withAlpha(pal.a, 0.20))
				col = pal.a
			}
		case 2: // Neumorphic: a raised tab
			if on {
				a.rr(x+tw/2-30, lh-navH+10, 60, 28, 14, nv_mixc(pal.bg, hx("#000000"), 0.5))
				a.rr(x+tw/2-31, lh-navH+9, 60, 28, 14, nv_mixc(pal.bg, hx("#ffffff"), 0.14))
				a.rr(x+tw/2-30, lh-navH+10, 60, 27, 13, nv_mixc(pal.card1, pal.a, 0.18))
			}
		case 3: // Base Web: a short square underline
			if on {
				a.rr(x+tw/2-16, lh-navH+40, 32, 2, 0, pal.a)
			}
		default: // Cupertino: the gradient underline
			if on {
				a.rrGrad(x+tw*0.3, lh-navH, tw*0.4, 3, 1.5, pal.a, pal.b, false)
			}
		}
		a.text(t.label, x, lh-navH+8, tw, 40, 12.5, on, col, 1, "Segoe UI")
		a.hits = append(a.hits, nv_hit{x * a.sc, (lh - navH) * a.sc, (x + tw) * a.sc, lh * a.sc, "nav_" + t.id})
	}
	a.n2drawModal(pal, lw, lh)
	nv_pBitBlt.Call(hdc, uintptr(pr.L), uintptr(pr.T), uintptr(pr.R-pr.L), uintptr(pr.B-pr.T), a.memDC, uintptr(pr.L), uintptr(pr.T), 0x00CC0020)
}

func (a *nv_nativeApp) stepTweensQuiet() {
	if len(a.tweens) > 0 {
		a.stepTweens()
	}
}

func (a *nv_nativeApp) addHit(x, y, w, h float64, id string) {
	s := a.sc
	a.hits = append(a.hits, nv_hit{x * s, y * s, (x + w) * s, (y + h) * s, id})
}

// card draws a surface in the current design language: a graded glass card for Cupertino,
// a flat tonal one for Material, a raised one on the same colour for Neumorphic, and a
// hairline-outlined flat one for Base Web.
func (a *nv_nativeApp) card(p nv_palette, x, y, w, h float64) {
	r := p.radius
	if p.neu {
		lightC := nv_mixc(p.bg, hx("#ffffff"), 0.16)
		darkC := nv_mixc(p.bg, hx("#000000"), 0.55)
		if p.light {
			lightC = hx("#ffffff")
			darkC = nv_mixc(p.bg, hx("#8d97ab"), 0.55)
		}
		a.rr(x+2, y+2, w, h, r, darkC)
		a.rr(x-1, y-1, w+1, h+1, r+1, lightC)
		a.rr(x, y, w, h, r, p.card1)
		return
	}
	if p.shadow {
		a.rr(x+1, y+3, w, h, r, nv_withAlpha(p.bg, 0.55))
		a.rr(x+0.5, y+1.5, w, h, r, nv_withAlpha(p.bg, 0.35))
	}
	if p.border != 0 {
		a.rr(x, y, w, h, r, p.border)
		a.rr(x+1, y+1, w-2, h-2, r-1, p.card1)
		if !p.flat {
			a.rrGrad(x+1, y+1, w-2, h-2, r-1, p.card1, p.card2, true)
		}
		return
	}
	a.rr(x, y, w, h, r, p.line)
	if p.flat {
		a.rr(x+1, y+1, w-2, h-2, r-1, p.card1)
	} else {
		a.rrGrad(x+1, y+1, w-2, h-2, r-1, p.card1, p.card2, true)
	}
}

func (a *nv_nativeApp) toggle(p nv_palette, id string, x, y float64) {
	t := a.val("sw_" + id)
	switch p.toggleStyle {
	case 1: // Material: outlined when off, filled when on, wide knob
		track := nv_mixc(p.card1, p.a, t)
		a.rr(x, y, 46, 26, 13, nv_mixc(p.swoff, p.a, t))
		a.rr(x+1.4, y+1.4, 43.2, 23.2, 11.6, track)
		kx := x + 13 + 20*t
		a.circle(kx, y+14.5, 9.5, nv_withAlpha(p.bg, 0.25))
		a.circle(kx, y+13, 9.5, p.knob)
	case 2: // Neumorphic: an inset track with a raised knob
		a.rr(x, y, 46, 26, 13, nv_mixc(p.bg, hx("#000000"), 0.28))
		a.rr(x+1, y+1, 44, 24, 12, nv_mixc(p.bg, hx("#ffffff"), 0.05))
		a.rr(x+2, y+2, 42, 22, 11, nv_mixc(p.card1, p.a, t*0.85))
		kx := x + 13 + 20*t
		a.circle(kx+1, y+14, 9.5, nv_withAlpha(p.bg, 0.55))
		a.circle(kx, y+13, 9.5, nv_mixc(p.knob, p.ink, t))
		a.circle(kx-1.5, y+11, 5, nv_withAlpha(hx("#ffffff"), 0.12))
	case 3: // Base Web: small and squared off
		bx, bw := x+3, 40.0
		a.rr(bx, y+3, bw, 20, 4, nv_mixc(p.swoff, p.a, t))
		a.rr(bx+1, y+4, bw-2, 18, 3, nv_mixc(p.chip, p.a, t))
		a.rr(bx+2+22*t, y+6, 14, 16, 3, p.knob)
	default: // Cupertino
		track := nv_mixc(p.swoff, p.a, t)
		a.rr(x, y, 46, 26, 13, track)
		if t > 0.5 {
			a.rrGrad(x, y, 46, 26, 13, nv_withAlpha(p.a, 1), nv_withAlpha(p.b, 1), false)
			a.rr(x, y, 46, 26, 13, nv_withAlpha(track, 1-(t-0.5)*2))
		}
		kc := nv_mixc(p.knob, nv_hexc("#ffffff", 1), t)
		a.circle(x+13+20*t, y+13, 10, kc)
	}
	a.addHit(x-6, y-6, 58, 38, "t_"+id)
}

// chipBox paints the shape of a chip in the current design language.
func (a *nv_nativeApp) chipBox(p nv_palette, id string, x, y, w, h float64, sel bool) {
	r := p.chipRadius
	if sel {
		if p.flat {
			a.rr(x, y, w, h, r, p.a)
		} else {
			a.rrGrad(x, y, w, h, r, p.a, p.b, false)
		}
		return
	}
	fill := p.chip
	if a.hover == id {
		fill = nv_mixc(p.chip, p.a, 0.14)
	}
	switch {
	case p.neu:
		a.rr(x+1.5, y+1.5, w, h, r, nv_mixc(p.bg, hx("#000000"), 0.5))
		a.rr(x-0.5, y-0.5, w+1, h+1, r+1, nv_mixc(p.bg, hx("#ffffff"), 0.10))
		a.rr(x, y, w, h, r, fill)
	case p.border != 0:
		a.rr(x, y, w, h, r, p.line)
		a.rr(x+1, y+1, w-2, h-2, r-1, fill)
	default:
		a.rr(x, y, w, h, r, p.line)
		a.rr(x+1, y+1, w-2, h-2, r-1, fill)
	}
}

func (a *nv_nativeApp) chip(p nv_palette, id, label string, x, y float64, sel bool) float64 {
	w := a.measure(label, 13, false) + 26
	fg := p.txt
	if sel {
		fg = p.ink
	}
	a.chipBox(p, id, x, y, w, 32, sel)
	a.text(label, x, y, w, 32, 13, sel, fg, 1, "Segoe UI")
	a.addHit(x, y, w, 32, id)
	return w
}

func (a *nv_nativeApp) drawHome(s StateJSON, p nv_palette, lw, y0 float64) float64 {
	a.x.dynR = a.x.dynR[:0]
	const m = 16.0
	cw := lw - 2*m
	y := y0 + 14
	// header
	word := "Never Sleep"
	ww := a.measureFace(word, 30, true, "Segoe Script")
	total := 40 + 10 + ww
	x := (lw - total) / 2
	if s.Icon != "" {
		if p.light {
			// some of the artwork is a light glyph for a dark surface: keep it on one
			a.rr(x-4, y-4, 48, 48, 12, iconPlate)
		}
		a.logo(s.Icon, x, y, 40, !s.Active)
	}
	a.text(word, x+50, y-2, ww+8, 44, 30, true, p.txt, 0, "Segoe Script")
	y += 46
	a.text("لابتوبك صاحي طول ما إنت عايز", 0, y, lw, 20, 12.5, false, p.mut, 1, "Segoe UI")
	y += 30

	if s.UpdateMsg != "" {
		a.rr(m, y, cw, 38, 12, nv_withAlpha(p.a, 0.14))
		a.text(s.UpdateMsg, m+12, y, cw-24, 38, 12, false, p.a, 1, "Segoe UI")
		y += 48
	}

	// hero card
	now := float64(time.Now().Unix())
	awake := (s.Active || s.AutoProg != "") && !s.PausedBattery
	var cv counterView
	haveCounter := false
	if awake {
		var secs int64
		prog := 0.0
		lbl := ""
		if s.EndsAt > 0 {
			left := float64(s.EndsAt) - now
			secs = int64(math.Max(0, left))
			lbl = "المتبقي"
			if s.StartedAt > 0 && s.EndsAt > s.StartedAt {
				total := float64(s.EndsAt - s.StartedAt)
				if total > 0 {
					prog = 1 - left/total
				}
			}
		} else if s.ShowElapsed {
			since := s.StartedAt
			if s.AwakeSince > 0 {
				since = s.AwakeSince
			}
			el := now - float64(since)
			if el < 0 {
				el = 0
			}
			secs = int64(el)
			lbl = "شغال بقاله"
			prog = math.Mod(el, 6*3600) / (6 * 3600) // a six-hour lap, like the mockups
		}
		if lbl != "" {
			cv = newCounterView(secs, prog, lbl)
			haveCounter = true
		}
	}
	hh := heroCardHeight(haveCounter)
	a.card(p, m, y, cw, hh)
	orb := a.val("orb")
	cx, cy, r := lw/2, y+88, 56.0
	// soft glow
	for i := 0; i < 5; i++ {
		a.circle(cx, cy, r+26-float64(i)*5, nv_withAlpha(p.a, 0.035*orb))
	}
	a.circle(cx, cy, r+8, nv_withAlpha(p.a, 0.10+0.18*orb)) // ring
	a.circle(cx, cy, r+5, p.card1)
	hov := 0.0
	if a.hover == "orb" {
		hov = 0.10
	}
	off1, off2 := nv_mixc(nv_hexc("#1b1e30", 1), nv_hexc("#e6e9f5", 1), nv_b2f(p.light)), nv_mixc(nv_hexc("#10121f", 1), nv_hexc("#d4d9ec", 1), nv_b2f(p.light))
	c1 := nv_mixc(off1, nv_mixc(p.a, nv_hexc("#ffffff", 1), 0.18), orb)
	c2 := nv_mixc(off2, p.b, orb)
	a.rrGrad(cx-r, cy-r, 2*r, 2*r, r, nv_mixc(c1, nv_hexc("#ffffff", 1), hov), c2, false)
	// power glyph: ring with a gap on top plus a bar (filled shapes only)
	gc := nv_mixc(p.mut, p.ink, orb)
	a.circle(cx, cy+3, 21, gc)
	oc1 := nv_mixc(c1, nv_hexc("#ffffff", 1), hov)
	a.rrGradRef(cx-17, cy+3-17, 34, 34, 17, oc1, c2, cx-r, cy-r, 2*r, 2*r)
	a.rrGradRef(cx-9, cy-26, 18, 24, 0, oc1, c2, cx-r, cy-r, 2*r, 2*r)
	a.rr(cx-3, cy-24, 6, 25, 3, gc)
	a.addHit(cx-r-6, cy-r-6, 2*r+12, 2*r+12, "orb")

	st := "متوقف"
	switch {
	case s.PausedBattery:
		st = "متوقف مؤقتًا (على البطارية)"
	case !awake && s.SmartPaused:
		st = "متوقف تلقائيًا (وضع النوم)"
	case awake && s.KeepScreen && !s.AllowSysSle:
		st = "شغال: اللابتوب والشاشة صاحيين"
	case awake && s.KeepScreen:
		st = "شغال: الشاشة صاحية، والجهاز مسموح ينام"
	case awake && s.AllowSysSle:
		st = "شغال: الشاشة والجهاز مسموح يناموا"
	case awake:
		st = "شغال: اللابتوب صاحي"
	}
	stc := p.txt
	if awake {
		stc = p.a
	}
	a.text(st, m, y+heroStatusY, cw, 24, 16, true, stc, 1, "Segoe UI")
	sub := ""
	if s.Active {
		if s.EndsAt > 0 {
			sub = "بيقفل الساعة " + nv_clock12(s.EndsAt)
		}
	} else if s.SmartPaused {
		sub = "وضع النوم قفله لحد " + nv_clk12(s.SmartTo)
	}
	a.text(sub, m, y+heroSubY, cw, 18, 12, false, p.mut, 1, "Segoe UI")
	if haveCounter {
		// what is holding keep-awake, in the corner above the counter
		why := cv.label
		if s.AutoProg != "" {
			why = "بسبب " + s.AutoProg
		}
		a.text(why, m+16, y+heroWhyY, cw-32, 16, 10.5, false, p.mut, 1, "Segoe UI")
		a.dyn(m+6, y+heroCounterY-4, cw-12, counterH+8)
		a.drawCounter(cv, s.Counter, p, m+8, y+heroCounterY, cw-16)
	}
	// screen row
	rowY := y + heroRowY(haveCounter)
	a.rr(m+16, rowY, cw-32, 1, 0, p.line)
	a.text("الشاشة صاحية", m+76, rowY+6, cw-92, 20, 14, true, p.txt, 2, "Segoe UI")
	a.text("تفضل الشاشة شغالة", m+76, rowY+24, cw-92, 18, 11.5, false, p.mut, 2, "Segoe UI")
	a.toggle(p, "keepScreen", m+18, rowY+11)
	y += hh + 10

	// countdown warning
	left := float64(s.EndsAt) - now
	if s.Active && s.EndsAt > 0 && s.WarnMin > 0 && left <= float64(s.WarnMin*60) && left > 0 {
		a.rr(m, y, cw, 46, 14, nv_withAlpha(p.danger, 0.16))
		a.dyn(m, y, cw, 46)
		a.text(fmt.Sprintf("هيقفل بعد %d دقيقة", int(math.Max(1, math.Ceil(left/60)))), m+120, y, cw-134, 46, 13, true, p.danger, 2, "Segoe UI")
		a.chip(p, "plus1", "زوّد ساعة", m+12, y+7, true)
		y += 56
	}

	// battery card
	if s.Battery.Have {
		a.card(p, m, y, cw, 128)
		pct := s.Battery.Percent
		bx, by := m+cw-16-76, y+16
		a.rr(bx, by, 76, 38, 11, p.line)
		a.rr(bx+3, by+3, 70, 32, 8, p.card2)
		a.rr(bx+77, by+12, 5, 14, 2, p.line)
		fp := float64(pct)
		if pct < 0 {
			fp = 0
		}
		fw := math.Max(6, 64*fp/100)
		fc1, fc2 := nv_hexc("#34d27b", 1), nv_hexc("#4be491", 1)
		if s.Battery.Low {
			fc1, fc2 = nv_hexc("#e0566e", 1), nv_hexc("#ee7a8e", 1)
		}
		a.rrGrad(bx+6, by+6, fw, 26, 6, fc1, fc2, false)
		pt := "—"
		if pct >= 0 {
			pt = fmt.Sprintf("%d%%", pct)
		}
		a.text(pt, m+16, y+12, cw-32-76-18, 30, 24, true, p.txt, 2, "Segoe UI")
		bs := "على البطارية"
		if s.Battery.Charging {
			bs = "بيشحن"
			if s.Battery.FullSecs > 0 {
				bs += " · فاضل " + nv_hhmmAr(s.Battery.FullSecs)
			}
		} else if s.Battery.OnAC {
			bs = "على الشاحن"
		} else if s.Battery.LeftSecs > 0 {
			bs += " · فاضل " + nv_hhmmAr(s.Battery.LeftSecs)
		}
		a.text(bs, m+16, y+44, cw-32-76-18, 20, 12, false, p.mut, 2, "Segoe UI")
		a.rr(m+16, y+76, cw-32, 1, 0, p.line)
		a.dyn(m+16, y+88, cw-32, 24)
		a.text("ويندوز شغال بقاله", m+16, y+88, cw-32, 24, 13, true, p.txt, 2, "Segoe UI")
		up := nv_spanAr(s.UptimeSecs + int64(time.Since(a.pulledAt()).Seconds()))
		a.text(up, m+16, y+88, cw-32, 24, 13, false, p.mut, 0, "Segoe UI")
		y += 138
	} else {
		a.card(p, m, y, cw, 54)
		a.dyn(m+16, y+14, cw-32, 24)
		a.text("ويندوز شغال بقاله", m+16, y+14, cw-32, 24, 13, true, p.txt, 2, "Segoe UI")
		a.text(nv_spanAr(s.UptimeSecs+int64(time.Since(a.pulledAt()).Seconds())), m+16, y+14, cw-32, 24, 13, false, p.mut, 0, "Segoe UI")
		y += 64
	}

	y = a.n2devices(s, p, lw, y, m, cw)
	// timer chips
	durMode := s.TimerMode != "until"
	opts := []struct {
		m int
		l string
	}{{0, "لحد ما أوقفه"}, {60, "ساعة"}, {120, "ساعتين"}, {240, "٤ ساعات"}, {360, "٦ ساعات"}}
	// measure the flow first
	rows := 1
	cur := 0.0
	for _, o := range opts {
		wc := a.measure(o.l, 13, false) + 26
		if cur+wc > cw-32 && cur > 0 {
			rows++
			cur = 0
		}
		cur += wc + 8
	}
	th := 48 + float64(rows)*40 + 26
	a.card(p, m, y, cw, th)
	a.text("يفضل صاحي قد إيه؟", m+16, y+12, cw-32, 24, 14, true, p.txt, 2, "Segoe UI")
	cx2, cy2 := m+cw-16, y+44
	for _, o := range opts {
		wc := a.measure(o.l, 13, false) + 26
		if cx2-wc < m+16 {
			cx2 = m + cw - 16
			cy2 += 40
		}
		a.chip(p, fmt.Sprintf("dur_%d", o.m), o.l, cx2-wc, cy2, durMode && s.DurationMin == o.m)
		cx2 -= wc + 8
	}
	curTxt := "الحالي: لحد ما أوقفه"
	if !durMode {
		curTxt = "الحالي: لحد الساعة " + nv_clk12(s.UntilTime)
	} else if s.DurationMin > 0 {
		if s.DurationMin%60 == 0 {
			curTxt = fmt.Sprintf("الحالي: %d ساعة", s.DurationMin/60)
		} else if s.DurationMin >= 60 {
			curTxt = fmt.Sprintf("الحالي: %d ساعة و %d دقيقة", s.DurationMin/60, s.DurationMin%60)
		} else {
			curTxt = fmt.Sprintf("الحالي: %d دقيقة", s.DurationMin)
		}
	}
	a.text(curTxt, m+16, cy2+38, cw-32, 20, 12, false, p.mut, 2, "Segoe UI")
	y += th + 10

	y = a.n2timerExtra(s, p, lw, y, m, cw)
	// buttons
	bw := (cw - 10) / 2
	a.button(p, "hide", "تصغير جنب الساعة", m+bw+10, y, bw, false)
	a.button(p, "quit", "إيقاف وخروج", m, y, bw, true)
	y += 54
	return y - y0
}

func nv_b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func (a *nv_nativeApp) measureFace(s string, size float64, bold bool, face string) float64 {
	u := syscall.StringToUTF16(s)
	lay := nv_rectF{0, 0, 4000, 200}
	var bb nv_rectF
	var cp, ln int32
	pGdipMeasureString.Call(a.g, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), a.font(size, bold, face), uintptr(unsafe.Pointer(&lay)), a.format(0, false),
		uintptr(unsafe.Pointer(&bb)), uintptr(unsafe.Pointer(&cp)), uintptr(unsafe.Pointer(&ln)))
	return float64(bb.W) / a.sc
}

func (a *nv_nativeApp) button(p nv_palette, id, label string, x, y, w float64, danger bool) {
	border := p.line
	fg := p.txt
	if danger {
		border = nv_withAlpha(p.danger, 0.55)
		fg = p.danger
	}
	bg := p.card1
	if a.hover == id {
		bg = nv_mixc(p.card1, p.a, 0.12)
		if danger {
			bg = nv_mixc(p.card1, p.danger, 0.12)
		}
	}
	br := p.radius - 4
	if br < 4 {
		br = 4
	}
	if br > 14 {
		br = 14
	}
	a.rr(x, y, w, 44, br, border)
	a.rr(x+1, y+1, w-2, 42, br-1, bg)
	a.text(label, x, y, w, 44, 13.5, true, fg, 1, "Segoe UI")
	a.addHit(x, y, w, 44, id)
}

func (a *nv_nativeApp) drawSettings(s StateJSON, p nv_palette, lw, y0 float64) float64 {
	const m = 16.0
	cw := lw - 2*m
	y := y0 + 16
	a.text("الإعدادات", m, y, cw, 30, 20, true, p.txt, 2, "Segoe UI")
	y += 42
	rows := []struct{ id, t, sub string }{
		{"showElapsed", "عدّاد مدة التشغيل", "يعرض بقاله قد إيه شغال"},
		{"acOnly", "على الشاحن بس", "يوقف لو فصلت الشاحن"},
		{"autoStart", "تشغيل مع ويندوز", "يفتح في الخلفية جنب الساعة من غير نافذة"},
		{"smartSleep", "وضع النوم الذكي", "يقفل منع السكون لوحده في وقت النوم"},
		{"autoUpdate", "تحديث تلقائي من GitHub", "بيشيّك على نسخة جديدة لوحده"},
	}
	h := float64(len(rows))*62 + 8
	a.card(p, m, y, cw, h)
	for i, r := range rows {
		ry := y + 4 + float64(i)*62
		if i > 0 {
			a.rr(m+16, ry, cw-32, 1, 0, p.line)
		}
		a.text(r.t, m+76, ry+10, cw-92, 22, 14, true, p.txt, 2, "Segoe UI")
		a.text(r.sub, m+76, ry+32, cw-92, 20, 11.5, false, p.mut, 2, "Segoe UI")
		a.toggle(p, r.id, m+18, ry+18)
	}
	y += h + 10
	if s.SmartSleep {
		note := "وضع النوم من " + nv_clk12(s.SmartFrom) + " لحد " + nv_clk12(s.SmartTo)
		if s.SmartOn {
			note = "وضع النوم شغال دلوقتي، هيرجع عادي الساعة " + nv_clk12(s.SmartTo)
		}
		a.text(note, m+4, y, cw-8, 20, 12, false, p.mut, 2, "Segoe UI")
		y += 28
	}
	a.button(p, "updnow", "شيّك على تحديث دلوقتي", m, y, cw, false)
	y += 54
	if s.UpdateMsg != "" {
		a.text(s.UpdateMsg, m+4, y, cw-8, 40, 12, false, p.a, 1, "Segoe UI")
		y += 44
	}
	a.text("Never Sleep v"+s.Version, 0, y+6, lw, 20, 11.5, false, p.mut, 1, "Segoe UI")
	y += 40
	return y - y0
}

var _ = url.QueryEscape
var _ = exec.Command

func (a *nv_nativeApp) pulledAt() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pulled
}

// stateKey ignores the fields that change every poll without changing what is drawn.
func stateKey(s StateJSON) string {
	s.UptimeSecs = 0
	return fmt.Sprintf("%+v", s)
}

// needTick says whether the 1 s timer has anything to repaint: only the Home page has a clock.
func (a *nv_nativeApp) needTick() bool {
	if a.x.mod != nil {
		return false
	}
	s, ok := a.snapshot()
	if !ok {
		return false
	}
	a.x.tick++
	awake := (s.Active || s.AutoProg != "") && !s.PausedBattery
	if a.page == "stats" {
		return a.x.tick%5 == 0 // the current run and the machine lines move slowly
	}
	if a.page != "home" {
		return false
	}
	if awake && (s.EndsAt > 0 || s.ShowElapsed) {
		return true // the counter has to move every second
	}
	return a.x.tick%30 == 0 // uptime and battery text change slowly
}

var (
	nv_pSetClipRect = nv_gdip.NewProc("GdipSetClipRectI")
	nv_pResetClip   = nv_gdip.NewProc("GdipResetClip")
	nv_pInvRect     = nv_user32n.NewProc("InvalidateRect")
)

func (a *nv_nativeApp) dyn(x, y, w, h float64) {
	a.x.dynR = append(a.x.dynR, [4]float64{x - 4, y - 2, w + 8, h + 4})
}

func (a *nv_nativeApp) invalidateDyn() {
	if len(a.x.dynR) == 0 {
		a.redraw()
		return
	}
	for _, r := range a.x.dynR {
		rc := nv_winRect{int32(r[0] * a.sc), int32(r[1] * a.sc), int32((r[0] + r[2]) * a.sc), int32((r[1] + r[3]) * a.sc)}
		nv_pInvRect.Call(a.hwnd, uintptr(unsafe.Pointer(&rc)), 0)
	}
}
