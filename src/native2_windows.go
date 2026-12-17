//go:build windows

package main

// Stage 2 of the native window: devices, timers, program watcher, hotkey, smart sleep,
// appearance, icon picker, contact page and the uninstall dialog.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"net/url"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	n2SetFocus      = nv_user32n.NewProc("SetFocus")
	n2SetWindowText = nv_user32n.NewProc("SetWindowTextW")
	n2GetWindowText = nv_user32n.NewProc("GetWindowTextW")
	n2SendMessage   = nv_user32n.NewProc("SendMessageW")
	n2SetWLP        = nv_user32n.NewProc("SetWindowLongPtrW")
	n2CallWndProc   = nv_user32n.NewProc("CallWindowProcW")
	n2GetKeyState   = nv_user32n.NewProc("GetKeyState")
	n2SetTextColor  = nv_gdi32n.NewProc("SetTextColor")
	n2SetBkColor    = nv_gdi32n.NewProc("SetBkColor")
	n2CreateBrush   = nv_gdi32n.NewProc("CreateSolidBrush")
	n2CreateFont    = nv_gdi32n.NewProc("CreateFontW")
	n2ClipPath      = nv_gdip.NewProc("GdipSetClipPath")
	n2ResetClip     = nv_gdip.NewProc("GdipResetClip")
)

const (
	n2MsgOK     = nv_wmApp + 2
	n2MsgCancel = nv_wmApp + 3
	n2MsgTab    = nv_wmApp + 4
	n2MsgRes    = nv_wmApp + 5
	n2MsgRedraw = nv_wmApp + 6
)

type n2Field struct {
	cap      string
	row, col int
	ncol     int
	max      int
	num, pw  bool
	ltr      bool
	text     string
	hwnd     uintptr
}

type n2Modal struct {
	kind   string
	title  string
	desc   []string
	fields []n2Field
	chips  []string
	err    string
	busy   bool
	extraH float64
	okText string
}

type n2Extra struct {
	mod       *n2Modal
	devs      []Device
	devsOK    bool
	scanning  bool
	photo     *nv_logoImg
	resErr    string
	resClose  bool
	resPend   bool
	rmu       sync.Mutex
	oldEdit   uintptr
	editCB    uintptr
	brush     uintptr
	brushCol  uint32
	hfont     uintptr
	deleted   bool
	procsBusy bool
	stats     StatsJSON
	statsOK   bool
	statsBusy bool
	statsAt   time.Time
	tick      int
	dynR      [][4]float64
}

// ---------- modal plumbing ----------

func (a *nv_nativeApp) n2open(m *n2Modal) {
	a.n2closeModal()
	a.x.mod = m
	pal := makePalNow(a)
	x, y, w, _, rects := a.n2layout(m)
	_ = x
	_ = y
	_ = w
	if a.x.hfont == 0 {
		face := syscall.StringToUTF16Ptr("Segoe UI")
		a.x.hfont, _, _ = n2CreateFont.Call(uintptr(^uint32(0)&uint32(int32(-int(16*a.sc)))), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))
	}
	col := nv_mixc(pal.chip, pal.txt, 0)
	if a.x.brush != 0 {
		nv_pDeleteObject.Call(a.x.brush)
	}
	a.x.brushCol = col
	a.x.brush, _, _ = n2CreateBrush.Call(uintptr(rgbOf(col)))
	if a.x.editCB == 0 {
		a.x.editCB = syscall.NewCallback(n2editProc)
	}
	for i := range m.fields {
		f := &m.fields[i]
		style := uintptr(0x40000000 | 0x10000000 | 0x10000 | 0x80) // child visible tabstop autohscroll
		if !f.ltr {
			style |= 1 // centered
		}
		if f.num {
			style |= 0x2000
		}
		if f.pw {
			style |= 0x20
		}
		r := rects[i]
		eh := 22.0 * a.sc
		h, _, _ := nv_pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(u16("EDIT"))), uintptr(unsafe.Pointer(u16(f.text))), style,
			uintptr(int((r[0]+8)*a.sc)), uintptr(int(r[1]*a.sc+(r[3]*a.sc-eh)/2)), uintptr(int((r[2]-16)*a.sc)), uintptr(int(eh)), a.hwnd, 0, 0, 0)
		f.hwnd = h
		n2SendMessage.Call(h, 0x30, a.x.hfont, 1)
		if f.max > 0 {
			n2SendMessage.Call(h, 0xC5, uintptr(f.max), 0)
		}
		old, _, _ := n2SetWLP.Call(h, ^uintptr(3), a.x.editCB) // GWLP_WNDPROC = -4
		if a.x.oldEdit == 0 {
			a.x.oldEdit = old
		}
	}
	if len(m.fields) > 0 {
		n2SetFocus.Call(m.fields[0].hwnd)
		n2SendMessage.Call(m.fields[0].hwnd, 0xB1, 0, ^uintptr(0)) // select all
	}
	a.redraw()
}

func rgbOf(c uint32) uint32 { return (c>>16)&0xFF | c&0xFF00 | (c&0xFF)<<16 }

func makePalNow(a *nv_nativeApp) nv_palette {
	s, _ := a.snapshot()
	return makePalette(s, a.val("orb"))
}

func (a *nv_nativeApp) n2closeModal() {
	if a.x.mod == nil {
		return
	}
	for _, f := range a.x.mod.fields {
		if f.hwnd != 0 {
			nv_pDestroyWindow.Call(f.hwnd)
		}
	}
	a.x.mod = nil
	n2SetFocus.Call(a.hwnd)
	a.redraw()
}

func n2editProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := nv_app
	switch msg {
	case 0x0100: // keydown
		switch wp {
		case 0x0D:
			nv_pPostMsg.Call(a.hwnd, n2MsgOK, 0, 0)
			return 0
		case 0x1B:
			nv_pPostMsg.Call(a.hwnd, n2MsgCancel, 0, 0)
			return 0
		case 0x09:
			nv_pPostMsg.Call(a.hwnd, n2MsgTab, 0, hwnd)
			return 0
		}
	case 0x0102: // char
		if wp == 0x0D || wp == 0x1B || wp == 0x09 {
			return 0
		}
	}
	r, _, _ := n2CallWndProc.Call(a.x.oldEdit, hwnd, msg, wp, lp)
	return r
}

func (a *nv_nativeApp) n2tab(from uintptr) {
	m := a.x.mod
	if m == nil || len(m.fields) < 2 {
		return
	}
	for i, f := range m.fields {
		if f.hwnd == from {
			n := m.fields[(i+1)%len(m.fields)].hwnd
			n2SetFocus.Call(n)
			n2SendMessage.Call(n, 0xB1, 0, ^uintptr(0))
			return
		}
	}
}

func (a *nv_nativeApp) n2ctlColor(hdc uintptr) uintptr {
	if a.x.mod == nil || a.x.brush == 0 {
		return 0
	}
	pal := makePalNow(a)
	n2SetTextColor.Call(hdc, uintptr(rgbOf(pal.txt)))
	n2SetBkColor.Call(hdc, uintptr(rgbOf(a.x.brushCol)))
	return a.x.brush
}

func (m *n2Modal) text(i int) string {
	var buf [128]uint16
	n2GetWindowText.Call(m.fields[i].hwnd, uintptr(unsafe.Pointer(&buf[0])), 128)
	return strings.TrimSpace(syscall.UTF16ToString(buf[:]))
}

func (a *nv_nativeApp) n2setText(i int, t string) {
	if a.x.mod != nil && i < len(a.x.mod.fields) {
		n2SetWindowText.Call(a.x.mod.fields[i].hwnd, uintptr(unsafe.Pointer(u16(t))))
	}
}

func atoiStrict(s string) (int, bool) {
	if s == "" {
		return 0, true
	}
	v, err := strconv.Atoi(s)
	return v, err == nil && v >= 0
}

func pad2(v int) string { return fmt.Sprintf("%02d", v) }

var hexRe = regexp.MustCompile(`^#?[0-9a-fA-F]{6}$`)

func (a *nv_nativeApp) n2fail(msg string) {
	if a.x.mod != nil {
		a.x.mod.err = msg
		a.x.mod.busy = false
	}
	a.redraw()
}

// background request whose result comes back through n2result
func (a *nv_nativeApp) n2bg(paths []string, okClose bool, failMsg func(body string, code int, err error) string) {
	if a.x.mod != nil {
		a.x.mod.busy = true
		a.x.mod.err = ""
	}
	safeGo("n2bg", func() {
		msg := ""
		for _, p := range paths {
			body, code, err := a.callS(p)
			if err != nil {
				msg = "مقدرتش أكلّم البرنامج"
				break
			}
			if code != 200 {
				msg = failMsg(strings.TrimSpace(body), code, err)
				break
			}
		}
		a.x.rmu.Lock()
		a.x.resErr, a.x.resClose, a.x.resPend = msg, okClose && msg == "", true
		a.x.rmu.Unlock()
		nv_pPostMsg.Call(a.hwnd, n2MsgRes, 0, 0)
		pollOnce()
	})
}

func (a *nv_nativeApp) n2result() {
	a.x.rmu.Lock()
	msg, cl, pend := a.x.resErr, a.x.resClose, a.x.resPend
	a.x.resPend = false
	a.x.rmu.Unlock()
	if !pend {
		return
	}
	if a.x.deleted {
		if a.x.mod != nil {
			a.x.mod.busy = false
			a.x.mod.err = "تم الحذف · Deleted"
		}
		a.redraw()
		return
	}
	if a.x.mod != nil {
		if cl {
			a.n2closeModal()
		} else {
			a.x.mod.busy = false
			a.x.mod.err = msg
			if msg == "" && a.x.mod.kind == "pw" {
				a.x.mod.err = ""
			}
		}
	}
	a.redraw()
}

func (a *nv_nativeApp) n2submit() {
	m := a.x.mod
	if m == nil || m.busy {
		return
	}
	switch m.kind {
	case "dur":
		h, ok1 := atoiStrict(m.text(0))
		mi, ok2 := atoiStrict(m.text(1))
		t := h*60 + mi
		if !(ok1 && ok2 && h <= 99 && mi <= 59 && t >= 1) {
			a.n2fail("اكتب ساعات (0 إلى 99) ودقايق (0 إلى 59)، ومجموعهم دقيقة على الأقل")
			return
		}
		a.n2bg([]string{"/duration?m=" + strconv.Itoa(t)}, true, func(string, int, error) string { return "حصل خطأ" })
	case "until":
		h, ok1 := atoiStrict(m.text(0))
		mi, ok2 := atoiStrict(m.text(1))
		if !(ok1 && ok2 && h <= 23 && mi <= 59) || m.text(0) == "" {
			a.n2fail("اكتب ساعة (0 إلى 23) ودقيقة (0 إلى 59)")
			return
		}
		a.n2bg([]string{"/until?t=" + url.QueryEscape(pad2(h)+":"+pad2(mi))}, true, func(string, int, error) string { return "الوقت ده مش مظبوط" })
	case "smart":
		fh, a1 := atoiStrict(m.text(0))
		fm, a2 := atoiStrict(m.text(1))
		th, a3 := atoiStrict(m.text(2))
		tm, a4 := atoiStrict(m.text(3))
		if !(a1 && a2 && a3 && a4 && fh <= 23 && th <= 23 && fm <= 59 && tm <= 59) {
			a.n2fail("اكتب ساعات (0 إلى 23) ودقايق (0 إلى 59)")
			return
		}
		a.n2bg([]string{"/pref?k=smartFrom&v=" + url.QueryEscape(pad2(fh)+":"+pad2(fm)), "/pref?k=smartTo&v=" + url.QueryEscape(pad2(th)+":"+pad2(tm))}, true,
			func(string, int, error) string { return "حصل خطأ" })
	case "proc":
		v := m.text(0)
		if v == "" {
			a.n2fail("اكتب اسم البرنامج أو اختاره من القائمة")
			return
		}
		a.n2bg([]string{"/watch?name=" + url.QueryEscape(v)}, true, func(b string, c int, e error) string {
			if b == "" {
				return "حصل خطأ"
			}
			return b
		})
	case "delay":
		n, ok := atoiStrict(m.text(0))
		if !ok || !ValidStartDelay(n) {
			a.n2fail("اكتب رقم من 0 لـ 120")
			return
		}
		a.mu.Lock()
		a.S.StartDelay = n
		a.mu.Unlock()
		a.n2bg([]string{"/pref?k=startDelay&v=" + strconv.Itoa(n)}, true, func(string, int, error) string { return "حصل خطأ" })
	case "procset":
		v := strings.TrimSpace(m.text(0))
		if !ValidProcName(v) {
			a.n2fail("اكتب اسم البرنامج زي chrome.exe")
			return
		}
		a.mu.Lock()
		a.S.WatchProc = NormProcName(v)
		a.mu.Unlock()
		a.n2bg([]string{"/pref?k=watchProc&v=" + url.QueryEscape(NormProcName(v))}, true, func(string, int, error) string { return "حصل خطأ" })
	case "accent":
		v := m.text(0)
		if !hexRe.MatchString(v) {
			a.n2fail("اكتب لون بالشكل #RRGGBB")
			return
		}
		v = "#" + strings.ToLower(strings.TrimPrefix(v, "#"))
		a.mu.Lock()
		a.S.Accent = v
		a.mu.Unlock()
		a.n2bg([]string{"/pref?k=accent&v=" + url.QueryEscape(v)}, true, func(string, int, error) string { return "حصل خطأ" })
	case "pw":
		v := m.text(0)
		if v == "" {
			a.n2fail("اكتب كلمة السر · Enter the password")
			return
		}
		m.busy = true
		safeGo("uninstall", func() {
			_, code, err := a.callS("/uninstall?pw=" + url.QueryEscape(v))
			a.x.rmu.Lock()
			a.x.resPend = true
			if err == nil && code == 200 {
				a.x.deleted = true
				a.x.resErr = ""
			} else {
				a.x.resErr = "كلمة السر غلط · Wrong password"
			}
			a.x.resClose = false
			a.x.rmu.Unlock()
			nv_pPostMsg.Call(a.hwnd, n2MsgRes, 0, 0)
			if err == nil && code == 200 {
				time.Sleep(1800 * time.Millisecond)
				nv_pPostMsg.Call(a.hwnd, nv_wmClose, 0, 0)
			}
		})
		// deleted flag set above is checked in n2result; make the screen reflect it here
	}
	a.redraw()
}

// hotkey capture
func (a *nv_nativeApp) n2key(vk uintptr) bool {
	m := a.x.mod
	if m == nil || m.kind != "hotkey" {
		return false
	}
	if vk == 0x1B {
		a.n2closeModal()
		return true
	}
	if vk == 0x10 || vk == 0x11 || vk == 0x12 || vk == 0x5B || vk == 0x5C || vk == 0xA0 || vk == 0xA1 || vk == 0xA2 || vk == 0xA3 || vk == 0xA4 || vk == 0xA5 {
		return true
	}
	down := func(k uintptr) bool { r, _, _ := n2GetKeyState.Call(k); return int16(r) < 0 }
	key := ""
	switch {
	case vk >= 0x41 && vk <= 0x5A, vk >= 0x30 && vk <= 0x39:
		key = string(rune(vk))
	case vk >= 0x70 && vk <= 0x7B:
		key = "F" + strconv.Itoa(int(vk-0x70)+1)
	default:
		m.err = "استخدم حرف أو رقم أو F1 إلى F12"
		a.redraw()
		return true
	}
	ctrl, alt, shift, win := down(0x11), down(0x12), down(0x10), down(0x5B) || down(0x5C)
	if !(ctrl || alt || win) {
		m.err = "لازم تضغط Ctrl أو Alt أو Win مع الحرف"
		a.redraw()
		return true
	}
	var parts []string
	if ctrl {
		parts = append(parts, "Ctrl")
	}
	if alt {
		parts = append(parts, "Alt")
	}
	if shift {
		parts = append(parts, "Shift")
	}
	if win {
		parts = append(parts, "Win")
	}
	parts = append(parts, key)
	hk := strings.Join(parts, "+")
	a.mu.Lock()
	a.S.Hotkey = hk
	a.mu.Unlock()
	a.n2closeModal()
	a.act("/pref?k=hotkey&v=" + url.QueryEscape(hk))
	return true
}

// ---------- modal layout + drawing ----------

// returns box x,y,w,h and each field rect (x,y,w,h) in logical units
func (a *nv_nativeApp) n2layout(m *n2Modal) (float64, float64, float64, float64, [][4]float64) {
	var rc nv_winRect
	nv_pGetClientRect.Call(a.hwnd, uintptr(unsafe.Pointer(&rc)))
	lw, lh := float64(rc.R)/a.sc, float64(rc.B)/a.sc
	if lw == 0 {
		lw, lh = 420, 760
	}
	w := 360.0
	y := 18.0 + 26
	y += float64(len(m.desc)) * 18
	if len(m.desc) > 0 {
		y += 8
	}
	rows := 0
	for _, f := range m.fields {
		if f.row+1 > rows {
			rows = f.row + 1
		}
	}
	top := y
	rowH := 64.0
	y += float64(rows) * rowH
	chipTop := y
	y += m.extraH
	errTop := y
	y += 26
	btnTop := y
	h := y + 44 + 18
	bx := (lw - w) / 2
	by := (lh - h) / 2
	rects := make([][4]float64, len(m.fields))
	for i, f := range m.fields {
		n := f.ncol
		if n < 1 {
			n = 1
		}
		fw := (w - 32 - float64(n-1)*10) / float64(n)
		fx := bx + w - 16 - float64(f.col+1)*fw - float64(f.col)*10
		rects[i] = [4]float64{fx, by + top + float64(f.row)*rowH + 18, fw, 38}
	}
	_ = chipTop
	_ = errTop
	_ = btnTop
	return bx, by, w, h, rects
}

func (a *nv_nativeApp) n2drawModal(p nv_palette, lw, lh float64) {
	m := a.x.mod
	if m == nil {
		return
	}
	a.hits = a.hits[:0]
	a.rr(0, 0, lw, lh, 0, nv_argb(0, 0, 0, 0.62))
	bx, by, w, h, rects := a.n2layout(m)
	a.rr(bx, by, w, h, 20, p.line)
	a.rr(bx+1, by+1, w-2, h-2, 19, p.card1)
	y := by + 18
	a.text(m.title, bx+16, y, w-32, 26, 15.5, true, p.txt, 1, "Segoe UI")
	y += 26
	for _, d := range m.desc {
		a.text(d, bx+16, y, w-32, 18, 11.5, false, p.mut, 1, "Segoe UI")
		y += 18
	}
	if len(m.desc) > 0 {
		y += 8
	}
	for i, f := range m.fields {
		r := rects[i]
		a.text(f.cap, r[0], r[1]-18, r[2], 16, 11.5, false, p.mut, 2, "Segoe UI")
		a.rr(r[0], r[1], r[2], r[3], 11, p.line)
		a.rr(r[0]+1, r[1]+1, r[2]-2, r[3]-2, 10, p.chip)
	}
	rows := 0
	for _, f := range m.fields {
		if f.row+1 > rows {
			rows = f.row + 1
		}
	}
	y += float64(rows) * 64
	if m.kind == "proc" {
		cx, cy := bx+w-16, y+2
		for i, c := range m.chips {
			cwid := a.measure(c, 12.5, false) + 22
			if cx-cwid < bx+16 {
				cx = bx + w - 16
				cy += 36
			}
			if cy > y+m.extraH-30 {
				break
			}
			a.chipSmall(p, fmt.Sprintf("mc_%d", i), c, cx-cwid, cy)
			cx -= cwid + 8
		}
	}
	if m.kind == "hotkey" {
		a.rr(bx+16, y-8, w-32, 44, 12, p.chip)
		a.text("…", bx+16, y-8, w-32, 44, 18, true, p.a, 1, "Segoe UI")
	}
	y += m.extraH
	errc := p.danger
	if m.busy && m.err == "" {
		a.text("لحظة…", bx+16, y, w-32, 22, 12, false, p.mut, 1, "Segoe UI")
	} else {
		a.text(m.err, bx+16, y, w-32, 22, 12, false, errc, 1, "Segoe UI")
	}
	y += 26
	okLbl := m.okText
	if okLbl == "" {
		okLbl = "تمام"
	}
	bw := (w - 42) / 2
	if m.kind == "hotkey" {
		a.button(p, "m_cancel", "إلغاء", bx+16, y, w-32, false)
	} else {
		a.button(p, "m_ok", okLbl, bx+w-16-bw, y, bw, m.kind == "pw")
		a.button(p, "m_cancel", "إلغاء", bx+16, y, bw, false)
	}
}

func (a *nv_nativeApp) chipSmall(p nv_palette, id, label string, x, y float64) {
	w := a.measure(label, 12.5, false) + 22
	a.rr(x, y, w, 30, 15, p.line)
	bg := p.chip
	if a.hover == id {
		bg = nv_mixc(p.chip, p.a, 0.16)
	}
	a.rr(x+1, y+1, w-2, 28, 14, bg)
	a.text(label, x, y, w, 30, 12.5, false, p.txt, 1, "Segoe UI")
	a.addHit(x, y, w, 30, id)
}

// ---------- clicks ----------

func (a *nv_nativeApp) n2click(id string) bool {
	s, _ := a.snapshot()
	switch {
	case id == "m_ok":
		a.n2submit()
	case id == "m_cancel":
		a.n2closeModal()
	case strings.HasPrefix(id, "mc_"):
		i, _ := strconv.Atoi(strings.TrimPrefix(id, "mc_"))
		if a.x.mod != nil && i < len(a.x.mod.chips) {
			a.n2setText(0, a.x.mod.chips[i])
		}
	case id == "dlg_dur":
		a.n2open(&n2Modal{kind: "dur", title: "اكتب المدة", okText: "اضبط", fields: []n2Field{
			{cap: "ساعة", row: 0, col: 0, ncol: 2, max: 2, num: true}, {cap: "دقيقة", row: 0, col: 1, ncol: 2, max: 2, num: true}}})
	case id == "dlg_until":
		a.n2open(&n2Modal{kind: "until", title: "يقفل الساعة كام؟", desc: []string{"اكتب الوقت بنظام 24 ساعة، مثلًا 17 و 30"}, okText: "شغّل لحد كده", fields: []n2Field{
			{cap: "ساعة (0-23)", row: 0, col: 0, ncol: 2, max: 2, num: true, text: hh(s.UntilTime)}, {cap: "دقيقة", row: 0, col: 1, ncol: 2, max: 2, num: true, text: mm(s.UntilTime)}}})
	case id == "dlg_smart":
		a.n2open(&n2Modal{kind: "smart", title: "وقت وضع النوم", desc: []string{"اكتب الوقت بنظام 24 ساعة"}, okText: "حفظ", fields: []n2Field{
			{cap: "من: ساعة", row: 0, col: 0, ncol: 2, max: 2, num: true, text: hh(s.SmartFrom)}, {cap: "من: دقيقة", row: 0, col: 1, ncol: 2, max: 2, num: true, text: mm(s.SmartFrom)},
			{cap: "لحد: ساعة", row: 1, col: 0, ncol: 2, max: 2, num: true, text: hh(s.SmartTo)}, {cap: "لحد: دقيقة", row: 1, col: 1, ncol: 2, max: 2, num: true, text: mm(s.SmartTo)}}})
	case id == "dlg_watch":
		m := &n2Modal{kind: "procset", title: "البرنامج اللي يخليك صاحي", desc: []string{"طول ما البرنامج ده مفتوح، منع السكون شغال"}, okText: "حفظ", extraH: 108,
			chips: []string{"IDMan.exe"}, fields: []n2Field{{cap: "اسم البرنامج", row: 0, col: 0, ncol: 1, max: 60, ltr: true, text: s.WatchProc}}}
		a.n2open(m)
		safeGo("procs", func() {
			body, code, err := a.callS("/procs")
			if err != nil || code != 200 {
				return
			}
			var l []string
			if jsonUnmarshal(body, &l) != nil {
				return
			}
			sort.Strings(l)
			a.mu.Lock()
			if a.x.mod == m {
				for _, n := range l {
					if !strings.EqualFold(n, "idman.exe") && len(m.chips) < 9 {
						m.chips = append(m.chips, n)
					}
				}
			}
			a.mu.Unlock()
			nv_pPostMsg.Call(a.hwnd, n2MsgRedraw, 0, 0)
		})
	case id == "dlg_proc":
		m := &n2Modal{kind: "proc", title: "ابقى صاحي لحد ما برنامج يقفل", desc: []string{"اختار البرنامج، وأول ما يتقفل منع السكون بيقف لوحده"}, okText: "ابدأ", extraH: 108,
			chips: []string{"IDMan.exe"}, fields: []n2Field{{cap: "اسم البرنامج", row: 0, col: 0, ncol: 1, max: 60, ltr: true, text: s.WatchProc}}}
		a.n2open(m)
		safeGo("procs", func() {
			body, code, err := a.callS("/procs")
			if err != nil || code != 200 {
				return
			}
			var l []string
			if jsonUnmarshal(body, &l) != nil {
				return
			}
			sort.Strings(l)
			a.mu.Lock()
			if a.x.mod == m {
				for _, n := range l {
					if !strings.EqualFold(n, "idman.exe") && len(m.chips) < 9 {
						m.chips = append(m.chips, n)
					}
				}
			}
			a.mu.Unlock()
			nv_pPostMsg.Call(a.hwnd, n2MsgRedraw, 0, 0)
		})
	case id == "dlg_accent":
		a.n2open(&n2Modal{kind: "accent", title: "لون مخصص", desc: []string{"اكتب اللون بالشكل #RRGGBB"}, okText: "تمام", fields: []n2Field{{cap: "اللون", row: 0, col: 0, ncol: 1, max: 7, ltr: true, text: s.Accent}}})
	case id == "dlg_pw":
		a.n2open(&n2Modal{kind: "pw", title: "حذف البرنامج نهائيًا", okText: "حذف · Delete",
			desc:   []string{"هيتمسح فولدر البيانات، مفتاح التشغيل مع ويندوز،", "الأيقونة جنب الساعة، وبعدين ملف البرنامج نفسه. مفيش رجوع.", "Removes NeverSleep-data, the startup entry, the tray icon and the exe."},
			fields: []n2Field{{cap: "كلمة السر · Password", row: 0, col: 0, ncol: 1, max: 32, pw: true}}})
	case id == "dlg_hotkey":
		a.n2open(&n2Modal{kind: "hotkey", title: "اختصار التشغيل والإيقاف", desc: []string{"اضغط الاختصار دلوقتي (لازم Ctrl أو Alt أو Win مع حرف)"}, extraH: 36})
	case id == "hk_clear":
		a.mu.Lock()
		a.S.Hotkey = ""
		a.mu.Unlock()
		a.act("/pref?k=hotkey&v=")
	case strings.HasPrefix(id, "warn_"):
		v := strings.TrimPrefix(id, "warn_")
		n, _ := strconv.Atoi(v)
		a.mu.Lock()
		a.S.WarnMin = n
		a.mu.Unlock()
		a.act("/pref?k=warnMin&v=" + v)
	case strings.HasPrefix(id, "ic_"):
		v := strings.TrimPrefix(id, "ic_")
		a.mu.Lock()
		a.S.Icon = v
		a.mu.Unlock()
		a.act("/pref?k=icon&v=" + v)
	case id == "th_amoled" || id == "th_light":
		v := strings.TrimPrefix(id, "th_")
		a.mu.Lock()
		a.S.Theme = v
		a.mu.Unlock()
		a.act("/pref?k=theme&v=" + v)
	case strings.HasPrefix(id, "ac_"):
		v := "#" + strings.TrimPrefix(id, "ac_")
		a.mu.Lock()
		a.S.Accent = v
		a.mu.Unlock()
		a.act("/pref?k=accent&v=" + url.QueryEscape(v))
	case strings.HasPrefix(id, "sk_"):
		v := strings.TrimPrefix(id, "sk_")
		if ValidSkin(v) {
			a.mu.Lock()
			a.S.Skin = v
			a.mu.Unlock()
			a.act("/pref?k=skin&v=" + v)
		}
	case strings.HasPrefix(id, "cnt_"):
		v := strings.TrimPrefix(id, "cnt_")
		if ValidCounter(v) {
			a.mu.Lock()
			a.S.Counter = v
			a.mu.Unlock()
			a.act("/pref?k=counter&v=" + v)
		}
	case strings.HasPrefix(id, "delay_"):
		v := strings.TrimPrefix(id, "delay_")
		a.mu.Lock()
		if n, err := strconv.Atoi(v); err == nil {
			a.S.StartDelay = n
		}
		a.mu.Unlock()
		a.act("/pref?k=startDelay&v=" + v)
	case id == "dlg_delay":
		a.n2open(&n2Modal{kind: "delay", title: "يبدأ بعد كام دقيقة؟", desc: []string{"من 0 لـ 120 دقيقة. صفر يعني على طول."}, okText: "حفظ",
			fields: []n2Field{{cap: "دقيقة", row: 0, col: 0, ncol: 1, max: 3, num: true, text: strconv.Itoa(s.StartDelay)}}})
	case id == "ss_on" || id == "ss_off" || id == "ss_last":
		v := strings.TrimPrefix(id, "ss_")
		a.mu.Lock()
		a.S.StartState = v
		a.mu.Unlock()
		a.act("/pref?k=startState&v=" + v)
	case id == "ma_open" || id == "ma_toggle":
		v := strings.TrimPrefix(id, "ma_")
		a.mu.Lock()
		a.S.MenuAction = v
		a.mu.Unlock()
		a.act("/pref?k=menuAction&v=" + v)
	case id == "statsnow":
		a.mu.Lock()
		busy := a.x.statsBusy
		a.x.statsBusy = true
		a.mu.Unlock()
		if !busy {
			safeGo("stats", a.fetchStats)
		}
	case id == "rescan":
		if !a.x.scanning {
			a.x.scanning = true
			safeGo("rescan", func() {
				body, code, err := a.callS("/devices?fresh=1")
				var l []Device
				if err == nil && code == 200 && jsonUnmarshal(body, &l) == nil {
					a.mu.Lock()
					a.x.devs, a.x.devsOK = l, true
					a.mu.Unlock()
				}
				a.x.scanning = false
				nv_pPostMsg.Call(a.hwnd, n2MsgRedraw, 0, 0)
			})
		}
	case id == "wa" || id == "ig":
		k := map[string]string{"wa": "whatsapp", "ig": "instagram"}[id]
		if u, ok := contactURLs[k]; ok {
			exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
		}
	default:
		return false
	}
	return true
}

func hh(v string) string {
	if p := strings.Split(v, ":"); len(p) == 2 {
		return p[0]
	}
	return ""
}
func mm(v string) string {
	if p := strings.Split(v, ":"); len(p) == 2 {
		return p[1]
	}
	return ""
}

// ---------- devices ----------

func (a *nv_nativeApp) fetchDevices() {
	body, code, err := a.callS("/devices")
	if err != nil || code != 200 {
		return
	}
	var l []Device
	if jsonUnmarshal(body, &l) != nil {
		return
	}
	a.mu.Lock()
	changed := !a.x.devsOK || fmt.Sprint(a.x.devs) != fmt.Sprint(l)
	a.x.devs, a.x.devsOK = l, true
	a.mu.Unlock()
	if changed {
		nv_pPostMsg.Call(a.hwnd, n2MsgRedraw, 0, 0)
	}
}

func devGlyph(kind string) string {
	switch kind {
	case "audio":
		return "\uE7F6"
	case "mouse":
		return "\uE962"
	case "keyboard":
		return "\uE765"
	case "usb":
		return "\uE88E"
	case "bt":
		return "\uE702"
	case "phone":
		return "\uE8EA"
	}
	return "\uE772"
}

func (a *nv_nativeApp) n2devices(s StateJSON, p nv_palette, lw, y, m, cw float64) float64 {
	a.mu.Lock()
	devs := append([]Device(nil), a.x.devs...)
	ok := a.x.devsOK
	a.mu.Unlock()
	rowsN := len(devs)
	if rowsN > 8 {
		rowsN = 8
	}
	body := 30.0
	if rowsN > 0 {
		body = float64(rowsN) * 34
	}
	h := 66 + body + 62 + 14
	a.card(p, m, y, cw, h)
	title := "الأجهزة الموصلة"
	if len(devs) > 0 {
		title += fmt.Sprintf(" (%d)", len(devs))
	}
	a.text(title, m+126, y+12, cw-142, 24, 14, true, p.txt, 2, "Segoe UI")
	lbl := "إعادة فحص"
	if a.x.scanning {
		lbl = "بيدوّر…"
	}
	a.chip(p, "rescan", lbl, m+16, y+6, false)
	a.text("سماعات، ماوس، كيبورد، فلاشة، أي حاجة موصولة", m+16, y+40, cw-32, 18, 11.5, false, p.mut, 2, "Segoe UI")
	dy := y + 66
	if !ok {
		a.text("بيقرا…", m+16, dy, cw-32, 28, 12.5, false, p.mut, 1, "Segoe UI")
	} else if len(devs) == 0 {
		a.text("مفيش أجهزة خارجية موصولة", m+16, dy, cw-32, 28, 12.5, false, p.mut, 1, "Segoe UI")
	}
	for i := 0; i < rowsN; i++ {
		d := devs[i]
		ry := dy + float64(i)*34
		a.rr(m+cw-16-30, ry+2, 30, 30, 15, p.chip)
		a.text(devGlyph(d.Kind), m+cw-16-30, ry+2, 30, 30, 14, false, p.a, 1, "Segoe MDL2 Assets")
		a.text(d.Name, m+16+70, ry, cw-32-30-8-70, 34, 13, false, p.txt, 2, "Segoe UI")
		if d.Battery >= 0 {
			pc := d.Battery
			if pc > 100 {
				pc = 100
			}
			a.text(fmt.Sprintf("%d%%", pc), m+16, ry, 36, 34, 12, true, p.txt, 0, "Segoe UI")
			bx := m + 16 + 38
			a.rr(bx, ry+13, 28, 8, 4, p.line)
			c1, c2 := nv_hexc("#34d27b", 1), nv_hexc("#4be491", 1)
			if pc <= 20 {
				c1, c2 = nv_hexc("#e0566e", 1), nv_hexc("#ee7a8e", 1)
			}
			w := 28.0 * float64(pc) / 100
			if w < 6 {
				w = 6
			}
			a.rrGrad(bx, ry+13, w, 8, 4, c1, c2, false)
		}
	}
	ny := dy + body + 4
	a.text("نسبة البطارية بتظهر للأجهزة اللي ويندوز بيقرالها بنفسه،", m+16, ny, cw-32, 18, 10.5, false, p.mut, 2, "Segoe UI")
	a.text("زي السماعات والماوس البلوتوث.", m+16, ny+17, cw-32, 18, 10.5, false, p.mut, 2, "Segoe UI")
	return y + h + 10
}

// ---------- timer extras ----------

func (a *nv_nativeApp) n2timerExtra(s StateJSON, p nv_palette, lw, y, m, cw float64) float64 {
	a.card(p, m, y, cw, 126)
	a.text("أو حدد المدة بنفسك", m+16, y+12, cw-32, 24, 14, true, p.txt, 2, "Segoe UI")
	bw := (cw - 42) / 2
	a.button(p, "dlg_dur", "اكتب مدة", m+16+bw+10, y+48, bw, false)
	a.button(p, "dlg_until", "وقت الإغلاق", m+16, y+48, bw, s.TimerMode == "until")
	a.text("مدة بالساعات والدقايق، أو وقت محدد يقفل فيه", m+16, y+92, cw-32, 18, 11, false, p.mut, 2, "Segoe UI")
	y += 136

	h := 132.0
	a.card(p, m, y, cw, h)
	a.text("ابقى صاحي لحد ما برنامج يقفل", m+16, y+12, cw-32, 24, 14, true, p.txt, 2, "Segoe UI")
	a.text("اختار البرنامج، وأول ما يتقفل منع السكون بيقف لوحده", m+16, y+36, cw-32, 18, 11.5, false, p.mut, 2, "Segoe UI")
	a.button(p, "dlg_proc", "اختار برنامج", m+16, y+62, cw-32, s.Watch != "")
	cur := ""
	if s.Watch != "" {
		cur = "صاحي لحد ما " + s.Watch + " يتقفل"
	}
	a.text(cur, m+16, y+108, cw-32, 20, 12, false, p.a, 2, "Segoe UI")
	return y + h + 10
}

// ---------- settings ----------

// swRow is one switch row: a title, a one-line explanation, and the switch itself.
func (a *nv_nativeApp) swRow(p nv_palette, id, title, sub string, x, y, w float64) {
	a.text(title, x+76, y+10, w-92, 22, 13.5, true, p.txt, 2, "Segoe UI")
	a.text(sub, x+76, y+32, w-92, 20, 11, false, p.mut, 2, "Segoe UI")
	a.toggle(p, id, x+18, y+18)
}

// chipRow lays out chips right to left and returns the height it used.
func (a *nv_nativeApp) chipRow(p nv_palette, items []struct {
	id, label string
	sel       bool
}, x, y, w float64) float64 {
	cx := x + w
	cy := y
	for _, it := range items {
		cw := a.measure(it.label, 12, false) + 22
		if cx-cw < x && cx < x+w {
			cx = x + w
			cy += 34
		}
		a.chipSized(p, it.id, it.label, cx-cw, cy, cw, 28, it.sel)
		cx -= cw + 6
	}
	return cy - y + 28
}

// chipRows says how many rows chipRow needs for these labels in this width.
func (a *nv_nativeApp) chipRows(labels []string, w float64) int {
	rows, cur := 1, 0.0
	for _, l := range labels {
		cw := a.measure(l, 12, false) + 22
		if cur+cw > w && cur > 0 {
			rows++
			cur = 0
		}
		cur += cw + 6
	}
	return rows
}

func (a *nv_nativeApp) n2settings(s StateJSON, p nv_palette, lw, y0 float64) float64 {
	const m = 16.0
	cw := lw - 2*m
	y := y0 + 16
	a.text("الإعدادات", m, y, cw, 30, 20, true, p.txt, 2, "Segoe UI")
	y += 40

	// start with Windows: the switch, the delay, the state it starts in, the Start-menu command
	delayChips := []struct {
		id, label string
		sel       bool
	}{
		{"delay_0", "0 د", s.StartDelay == 0},
		{"delay_1", "1 د", s.StartDelay == 1},
		{"delay_2", "2 د", s.StartDelay == 2},
		{"delay_5", "5 د", s.StartDelay == 5},
		{"delay_10", "10 د", s.StartDelay == 10},
		{"delay_30", "30 د", s.StartDelay == 30},
		{"dlg_delay", "غير", s.StartDelay != 0 && s.StartDelay != 1 && s.StartDelay != 2 && s.StartDelay != 5 && s.StartDelay != 10 && s.StartDelay != 30},
	}
	delayLabels := make([]string, len(delayChips))
	for i, c := range delayChips {
		delayLabels[i] = c.label
	}
	delayRows := 0
	if s.AutoStart {
		delayRows = a.chipRows(delayLabels, cw-32)
	}
	startH := 12.0 + 62
	if s.AutoStart {
		startH += 26 + float64(delayRows)*34
	}
	startH += 26 + 34 // the startup-state label and its chips
	startH += 8 + 62  // divider and the Start-menu switch
	if s.StartMenu {
		startH += 34
	}
	a.card(p, m, y, cw, startH)
	sy := y + 4
	a.swRow(p, "autoStart", "اشتغل مع النظام", "يفتح لوحده مع ويندوز، في الخلفية من غير نافذة", m, sy, cw)
	sy += 62
	if s.AutoStart {
		a.text("يبدأ بعد (بالدقايق)", m+16, sy+4, cw-32, 20, 12, false, p.mut, 2, "Segoe UI")
		a.chipRow(p, delayChips, m+16, sy+26, cw-32)
		sy += 26 + float64(delayRows)*34
	}
	a.text("منع السكون أول ما يفتح", m+16, sy+6, cw-32, 20, 12, false, p.mut, 2, "Segoe UI")
	a.chipRow(p, []struct {
		id, label string
		sel       bool
	}{
		{"ss_on", "شغال", s.StartState == "on"},
		{"ss_off", "متوقف", s.StartState == "off"},
		{"ss_last", "زي آخر مرة", s.StartState == "last"},
	}, m+16, sy+28, cw-32)
	sy += 26 + 34
	a.rr(m+16, sy+4, cw-32, 1, 0, p.line)
	a.swRow(p, "startMenu", "أمر في قائمة ابدأ", "اختصار في قائمة ابدأ يعمل من غير ما تفتح البرنامج", m, sy+10, cw)
	sy += 10 + 62
	if s.StartMenu {
		a.chipRow(p, []struct {
			id, label string
			sel       bool
		}{
			{"ma_open", "يفتح البرنامج", s.MenuAction == "open"},
			{"ma_toggle", "يبدّل منع السكون", s.MenuAction == "toggle"},
		}, m+16, sy-2, cw-32)
	}
	y += startH + 10

	rows := []struct{ id, t, sub string }{
		{"showElapsed", "عدّاد مدة التشغيل", "يعرض بقاله قد إيه شغال"},
		{"acOnly", "على الشاحن بس", "يوقف لو فصلت الشاحن"},
		{"smartSleep", "وضع النوم الذكي", "يقفل منع السكون لوحده في وقت النوم"},
		{"hoverInfo", "معلومات سريعة جنب الساعة", "نافذة صغيرة تظهر لما تقف على أيقونة الترايه"},
		{"autoUpdate", "تحديث تلقائي من GitHub", "بيشيّك على نسخة جديدة لوحده"},
	}
	extra := 0.0
	if s.SmartSleep {
		extra = 52
	}
	h := float64(len(rows))*62 + 8 + extra + 58
	a.card(p, m, y, cw, h)
	ry := y + 4
	for i, r := range rows {
		if i > 0 {
			a.rr(m+16, ry, cw-32, 1, 0, p.line)
		}
		a.text(r.t, m+76, ry+10, cw-92, 22, 14, true, p.txt, 2, "Segoe UI")
		a.text(r.sub, m+76, ry+32, cw-92, 20, 11.5, false, p.mut, 2, "Segoe UI")
		a.toggle(p, r.id, m+18, ry+18)
		ry += 62
		if r.id == "smartSleep" && s.SmartSleep {
			note := "من " + nv_clk12(s.SmartFrom) + " لحد " + nv_clk12(s.SmartTo)
			if s.SmartOn {
				note = "شغال دلوقتي، هيرجع عادي الساعة " + nv_clk12(s.SmartTo)
			}
			a.text(note, m+16+90, ry, cw-32-90, 34, 12, false, p.a, 2, "Segoe UI")
			a.chip(p, "dlg_smart", "غيّر الوقت", m+16, ry+1, false)
			ry += 52
		}
	}
	a.rr(m+16, ry, cw-32, 1, 0, p.line)
	a.chip(p, "updnow", "شيّك على تحديث دلوقتي", m+cw-16-(a.measure("شيّك على تحديث دلوقتي", 13, false)+26), ry+12, false)
	y += h + 10
	if s.UpdateMsg != "" {
		a.text(s.UpdateMsg, m+4, y, cw-8, 36, 12, false, p.a, 1, "Segoe UI")
		y += 40
	}

	// the automatic program condition, then the two power dimensions on their own: the
	// screen may sleep while the PC stays awake, or the screen stays on while the PC may sleep
	next := y + 68
	if s.WatchAlways {
		next += 36
	}
	ch := next + 126 - y
	a.card(p, m, y, cw, ch)
	a.swRow(p, "watchAlways", "ابقى صاحي طول ما برنامج شغال", "طول ما البرنامج ده مفتوح، منع السكون شغال", m, y+4, cw)
	a.rr(m+16, y+62, cw-32, 1, 0, p.line)
	if s.WatchAlways {
		prog := s.WatchProc
		if prog == "" {
			prog = "اختار برنامج"
		}
		a.chipSized(p, "dlg_watch", prog, m+cw-16-(a.measure(prog, 12, false)+24), y+70, a.measure(prog, 12, false)+24, 28, false)
	}
	a.swRow(p, "keepScreen", "الشاشة تفضل صاحية", "منع السكون يشمل الشاشة كمان، مش الجهاز بس", m, next+2, cw)
	a.rr(m+16, next+60, cw-32, 1, 0, p.line)
	a.swRow(p, "allowSysSleep", "سيب الجهاز ينام والشاشة صاحية", "الشاشة تفضل شغالة، والجهاز مسموح له ينام", m, next+64, cw)
	y += ch + 10

	// hotkey + warning
	h2 := 214.0
	a.card(p, m, y, cw, h2)
	a.text("اختصار التشغيل والإيقاف", m+16, y+10, cw-32, 22, 14, true, p.txt, 2, "Segoe UI")
	a.text("لازم Ctrl أو Alt أو Win معاه", m+16, y+32, cw-32, 18, 11.5, false, p.mut, 2, "Segoe UI")
	hk := s.Hotkey
	if hk == "" {
		hk = "غير مفعّل"
	}
	a.rr(m+16, y+58, cw-32, 40, 12, p.line)
	a.rr(m+17, y+59, cw-34, 38, 11, p.chip)
	a.text(hk, m+16, y+58, cw-32, 40, 14, s.Hotkey != "", p.txt, 1, "Segoe UI")
	a.chip(p, "dlg_hotkey", "تغيير", m+cw-16-(a.measure("تغيير", 13, false)+26), y+106, true)
	a.chip(p, "hk_clear", "مسح", m+cw-16-(a.measure("تغيير", 13, false)+26)-8-(a.measure("مسح", 13, false)+26), y+106, false)
	if s.Hotkey != "" && !s.HotkeyOK {
		a.text("ويندوز رفض الاختصار ده، جرّب اختصار تاني", m+16, y+106, cw-32-140, 32, 11.5, false, p.danger, 0, "Segoe UI")
	}
	a.rr(m+16, y+146, cw-32, 1, 0, p.line)
	a.text("تنبيه قبل ما المدة تخلص", m+16, y+154, cw-32, 20, 13, true, p.txt, 2, "Segoe UI")
	wx := m + cw - 16
	wy := y + 178
	for _, v := range []int{0, 1, 2, 5, 10, 15, 30, 60} {
		l := "بدون"
		if v > 0 {
			l = fmt.Sprintf("%d د", v)
		}
		wd := a.measure(l, 12, false) + 18
		if wx-wd < m+16 {
			break
		}
		a.chipSized(p, fmt.Sprintf("warn_%d", v), l, wx-wd, wy, wd, 28, s.WarnMin == v)
		wx -= wd + 5
	}
	y += h2 + 10
	a.text("Never Sleep v"+s.Version, 0, y+2, lw, 20, 11.5, false, p.mut, 1, "Segoe UI")
	y += 34
	return y - y0
}

func (a *nv_nativeApp) chipSized(p nv_palette, id, label string, x, y, w, h float64, sel bool) {
	fg := p.txt
	if sel {
		fg = p.ink
	}
	a.chipBox(p, id, x, y, w, h, sel)
	a.text(label, x, y, w, h, 12, sel, fg, 1, "Segoe UI")
	a.addHit(x, y, w, h, id)
}

// ---------- appearance ----------

var n2Presets = []string{"5fd3bc", "6fa8e8", "9a86e0", "e394b4", "e07f7f", "e3b25c", "7fd49a", "c9ccd6"}

func (a *nv_nativeApp) n2look(s StateJSON, p nv_palette, lw, y0 float64) float64 {
	const m = 16.0
	cw := lw - 2*m
	y := y0 + 16
	a.text("المظهر", m, y, cw, 30, 20, true, p.txt, 2, "Segoe UI")
	y += 40
	// the icon: eighteen designs, the eight 3D extras under their own heading, then the six
	// letters the app shipped before
	const pvOff = 56.0 // the preview row sits this far below the card top
	const tile, pitch = 46.0, 56.0
	mainRows := float64((len(IconIDs) + 5) / 6)
	bonusRows := float64((len(BonusIconIDs) + 5) / 6)
	mainBottom := 76 + (mainRows-1)*pitch + tile
	bonusLabel := mainBottom + 10
	bonusTop := bonusLabel + 26
	legacyLabel := bonusTop + (bonusRows-1)*pitch + tile + 10
	legacyTop := legacyLabel + 26
	iconH := pvOff + legacyTop + tile + 10
	a.card(p, m, y, cw, iconH)
	a.text("أيقونة البرنامج", m+16, y+10, cw-32, 22, 14, true, p.txt, 2, "Segoe UI")
	a.text("بتتغير فورًا في النافذة وجنب الساعة", m+16, y+32, cw-32, 18, 11, false, p.mut, 2, "Segoe UI")
	pvY := y + pvOff
	// one copy of the chosen icon, in the form it takes while it is keeping the PC awake
	a.rr(m+16, pvY, cw-32, 64, 12, nv_withAlpha(p.txt, 0.05))
	a.logo(s.Icon, m+30, pvY+8, 48, false)
	selName := IconNameAr(s.Icon)
	if selName == "" {
		selName = "الأيقونة"
	}
	a.text(selName, m+30+56, pvY+6, cw-30-56-16, 26, 13, true, p.txt, 2, "Segoe UI")
	a.text("زي ما بتظهر في النافذة وهو شغال", m+30+56, pvY+32, cw-30-56-16, 24, 10.5, false, p.mut, 2, "Segoe UI")
	icell := (cw - 32) / 6
	drawIcon := func(id string, cx, cy, size float64) {
		sel := s.Icon == id
		if sel {
			a.rrGrad(cx-2, cy-2, size+4, size+4, 12, p.a, p.b, false)
			a.rr(cx, cy, size, size, 10, p.card1)
		} else {
			bg := p.line
			if a.hover == "ic_"+id {
				bg = nv_mixc(p.line, p.a, 0.4)
			}
			a.rr(cx, cy, size, size, 10, bg)
			a.rr(cx+1, cy+1, size-2, size-2, 9, p.chip)
		}
		a.logo(id, cx+4, cy+4, size-8, false)
		a.addHit(cx, cy, size, size, "ic_"+id)
	}
	for i, id := range IconIDs {
		col, row := i%6, i/6
		cx := m + cw - 16 - icell*float64(col+1) + (icell-tile)/2
		cy := pvY + 76 + float64(row)*pitch
		drawIcon(id, cx, cy, tile)
	}
	// the 3D extras, a group of their own under the eighteen
	a.rr(m+16, pvY+bonusLabel-4, cw-32, 1, 0, p.line)
	a.text("إضافي · مجموعة 3D", m+16, pvY+bonusLabel, cw-32, 18, 10.5, false, p.mut, 2, "Segoe UI")
	for i, id := range BonusIconIDs {
		col, row := i%6, i/6
		cx := m + cw - 16 - icell*float64(col+1) + (icell-tile)/2
		cy := pvY + bonusTop + float64(row)*pitch
		drawIcon(id, cx, cy, tile)
	}
	a.rr(m+16, pvY+legacyLabel-4, cw-32, 1, 0, p.line)
	a.text("الأيقونات القديمة", m+16, pvY+legacyLabel, cw-32, 18, 10.5, false, p.mut, 2, "Segoe UI")
	for i, id := range LegacyIcons {
		cx := m + cw - 16 - icell*float64(i+1) + (icell-tile)/2
		drawIcon(id, cx, pvY+legacyTop, tile)
	}
	y += iconH + 10

	a.card(p, m, y, cw, 176)
	a.text("الوضع", m+16, y+10, cw-32, 22, 14, true, p.txt, 2, "Segoe UI")
	tw := (cw - 42) / 2
	for i, t := range []struct{ id, l string }{{"amoled", "داكن AMOLED"}, {"light", "أبيض"}} {
		x := m + cw - 16 - tw*float64(i+1) - 10*float64(i)
		sel := (s.Theme == "light") == (t.id == "light")
		if sel {
			a.rrGrad(x-2, y+38, tw+4, 126, 16, p.a, p.b, false)
			a.rr(x, y+40, tw, 122, 14, p.card1)
		} else {
			bd := p.line
			if a.hover == "th_"+t.id {
				bd = nv_mixc(p.line, p.a, 0.5)
			}
			a.rr(x, y+40, tw, 122, 14, bd)
			a.rr(x+1, y+41, tw-2, 120, 13, p.card1)
		}
		bg, cd := nv_hexc("#000000", 1), nv_hexc("#0b0c14", 1)
		if t.id == "light" {
			bg, cd = nv_hexc("#f4f6fc", 1), nv_hexc("#ffffff", 1)
		}
		a.rr(x+10, y+50, tw-20, 64, 10, nv_hexc("#8b90b5", 0.5))
		a.rr(x+11, y+51, tw-22, 62, 9, bg)
		a.rr(x+18, y+60, tw-36, 18, 6, cd)
		a.rrGrad(x+18, y+84, tw-60, 8, 4, p.a, p.b, false)
		a.text(t.l, x, y+122, tw, 34, 13, sel, p.txt, 1, "Segoe UI")
		a.addHit(x, y+40, tw, 122, "th_"+t.id)
	}
	y += 186

	// design language
	a.card(p, m, y, cw, 214)
	a.text("السمة", m+16, y+10, cw-32, 22, 14, true, p.txt, 2, "Segoe UI")
	a.text("شكل البرنامج كله: الحواف والظلال والمساحات", m+16, y+32, cw-32, 18, 11, false, p.mut, 2, "Segoe UI")
	tileW := (cw - 32 - 10) / 2
	for i, id := range SkinIDs {
		col, row := i%2, i/2
		tx := m + cw - 16 - tileW*float64(col+1) - 10*float64(col)
		ty := y + 58 + float64(row)*66
		sel := s.Skin == id
		spec := skinColors(id, p.light)
		rr := 18.0
		switch id {
		case "material3":
			rr = 12
		case "neumorphic":
			rr = 20
		case "baseweb":
			rr = 8
		}
		if sel {
			a.rr(tx-2, ty-2, tileW+4, 60, rr/2+4, p.a)
		}
		a.rr(tx, ty, tileW, 56, rr/2, spec.bg)
		a.rr(tx+8, ty+10, tileW-16, 22, rr/3, spec.card1)
		a.rrGrad(tx+8, ty+38, tileW*0.42, 7, 3.5, p.a, p.b, false)
		a.rr(tx+10+tileW*0.42, ty+40, tileW-28-tileW*0.42, 3, 1.5, nv_withAlpha(spec.mut, 0.5))
		a.text(SkinNames[i], tx, ty+22, tileW, 20, 11.5, sel, spec.txt, 1, "Segoe UI")
		a.addHit(tx, ty, tileW, 56, "sk_"+id)
	}
	y += 224

	// counter style
	rowsN := (len(CounterIDs) + 1) / 2
	a.card(p, m, y, cw, 134+float64(rowsN)*36)
	a.text("شكل العداد", m+16, y+10, cw-32, 22, 14, true, p.txt, 2, "Segoe UI")
	a.text("العداد اللي بيعد وقت ما الجهاز صاحي", m+16, y+32, cw-32, 18, 11, false, p.mut, 2, "Segoe UI")
	cv := newCounterView(2*3600+14*60+36, 0.37, "شغال بقاله")
	a.rr(m+16, y+54, cw-32, counterH+8, 12, nv_withAlpha(p.txt, 0.05))
	a.drawCounter(cv, s.Counter, p, m+22, y+60, cw-44)
	cy := y + 134
	cwid := (cw - 32) / 2
	for i, id := range CounterIDs {
		col, row := i%2, i/2
		bx := m + cw - 16 - cwid*float64(col+1)
		by := cy + float64(row)*36
		sel := s.Counter == id
		lab := id + " · " + CounterNameAr(id)
		a.chipSized(p, "cnt_"+id, lab, bx+3, by, cwid-6, 28, sel)
	}
	y += 144 + float64(rowsN)*36

	a.card(p, m, y, cw, 150)
	a.text("لون التمييز", m+16, y+10, cw-32, 22, 14, true, p.txt, 2, "Segoe UI")
	a.text("بيغيّر لون الزرار والمفاتيح والأزرار المحددة", m+16, y+32, cw-32, 18, 11.5, false, p.mut, 2, "Segoe UI")
	cur := strings.ToLower(strings.TrimPrefix(s.Accent, "#"))
	cell := (cw - 32) / 5
	for i := 0; i < 9; i++ {
		row, col := i/5, i%5
		cx := m + cw - 16 - cell*float64(col) - cell/2
		cy := y + 76 + float64(row)*46
		if i < 8 {
			id := n2Presets[i]
			v, _ := strconv.ParseUint(id, 16, 32)
			c := nv_argb(uint8(v>>16), uint8(v>>8), uint8(v), 1)
			if cur == id {
				a.circle(cx, cy, 19, p.txt)
				a.circle(cx, cy, 16.5, p.card1)
			} else if a.hover == "ac_"+id {
				a.circle(cx, cy, 19, nv_withAlpha(c, 0.5))
			}
			a.circle(cx, cy, 14, c)
			a.addHit(cx-20, cy-20, 40, 40, "ac_"+id)
		} else {
			isCustom := true
			for _, pr := range n2Presets {
				if pr == cur {
					isCustom = false
				}
			}
			bd := p.line
			if isCustom || a.hover == "dlg_accent" {
				bd = p.a
			}
			a.circle(cx, cy, 15, bd)
			a.circle(cx, cy, 14, p.chip)
			a.rr(cx-6, cy-1, 12, 2, 1, p.txt)
			a.rr(cx-1, cy-6, 2, 12, 1, p.txt)
			a.addHit(cx-20, cy-20, 40, 40, "dlg_accent")
		}
	}
	y += 160

	// uninstall
	a.rr(m, y, cw, 150, 18, nv_withAlpha(p.danger, 0.45))
	a.rr(m+1, y+1, cw-2, 148, 17, p.card1)
	a.text("حذف البرنامج · Uninstall", m+16, y+12, cw-32, 22, 14, true, p.danger, 2, "Segoe UI")
	a.text("بيمسح كل حاجة تخص Never Sleep من الجهاز، حتى الملف نفسه.", m+16, y+36, cw-32, 18, 11.5, false, p.mut, 2, "Segoe UI")
	a.text("Removes everything Never Sleep put on this PC, including the exe.", m+16, y+54, cw-32, 18, 11, false, p.mut, 2, "Segoe UI")
	a.button(p, "dlg_pw", "حذف البرنامج نهائيًا · Delete the app", m+16, y+88, cw-32, true)
	y += 160
	return y - y0
}

// ---------- contact ----------

func (a *nv_nativeApp) photoImg() *nv_logoImg {
	if a.x.photo != nil {
		return a.x.photo
	}
	li := &nv_logoImg{}
	a.x.photo = li
	im, err := jpeg.Decode(bytes.NewReader(photoJPG))
	if err != nil {
		return li
	}
	bd := im.Bounds()
	w, h := bd.Dx(), bd.Dy()
	pix := make([]byte, w*h*4)
	for yy := 0; yy < h; yy++ {
		for xx := 0; xx < w; xx++ {
			r, g, b, _ := im.At(bd.Min.X+xx, bd.Min.Y+yy).RGBA()
			o := (yy*w + xx) * 4
			pix[o], pix[o+1], pix[o+2], pix[o+3] = byte(b>>8), byte(g>>8), byte(r>>8), 255
		}
	}
	li.pix = pix
	pGdipBitmapScan0.Call(uintptr(w), uintptr(h), uintptr(w*4), 0x000E200B, uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&li.img)))
	return li
}

func (a *nv_nativeApp) n2about(s StateJSON, p nv_palette, lw, y0 float64) float64 {
	const m = 16.0
	cw := lw - 2*m
	y := y0 + 28
	d := 132.0
	x := (lw - d) / 2
	a.circle(lw/2, y+d/2, d/2+4, nv_withAlpha(p.a, 0.5))
	if li := a.photoImg(); li.img != 0 {
		pts, tys := rrPoints((x)*a.sc, y*a.sc, d*a.sc, d*a.sc, d*a.sc/2)
		var path uintptr
		pGdipCreatePath2.Call(uintptr(unsafe.Pointer(&pts[0])), uintptr(unsafe.Pointer(&tys[0])), uintptr(len(pts)), 0, uintptr(unsafe.Pointer(&path)))
		if path != 0 {
			n2ClipPath.Call(a.g, path, 0)
			pGdipDrawImageRect.Call(a.g, li.img, uintptr(int32(x*a.sc)), uintptr(int32(y*a.sc)), uintptr(int32(d*a.sc)), uintptr(int32(d*a.sc)))
			n2ResetClip.Call(a.g)
			pGdipDeletePath.Call(path)
		}
	}
	y += d + 18
	a.text("Ahmed Roza", 0, y, lw, 34, 24, true, p.txt, 1, "Segoe UI")
	y += 36
	a.text("صنعه أحمد روزا", 0, y, lw, 22, 13, false, p.mut, 1, "Segoe UI")
	y += 40
	a.contactBtn(p, "wa", "واتساب", "Ahmed Roza", m, y, cw, nv_hexc("#34c26b", 1))
	y += 70
	a.contactBtn(p, "ig", "إنستجرام", "ahmed_roza_", m, y, cw, nv_hexc("#d9609a", 1))
	y += 70
	a.text("Never Sleep v"+s.Version, 0, y+10, lw, 20, 11.5, false, p.mut, 1, "Segoe UI")
	y += 44
	return y - y0
}

func (a *nv_nativeApp) contactBtn(p nv_palette, id, label, sub string, x, y, w float64, col uint32) {
	bg := p.card1
	if a.hover == id {
		bg = nv_mixc(p.card1, col, 0.14)
	}
	a.rr(x, y, w, 60, 16, p.line)
	a.rr(x+1, y+1, w-2, 58, 15, bg)
	a.circle(x+w-34, y+30, 18, nv_withAlpha(col, 0.2))
	a.circle(x+w-34, y+30, 7, col)
	a.text(label, x+16, y+10, w-84, 24, 14.5, true, p.txt, 2, "Segoe UI")
	a.text(sub, x+16, y+33, w-84, 20, 11.5, false, p.mut, 2, "Segoe UI")
	a.addHit(x, y, w, 60, id)
}

func jsonUnmarshal(s string, v interface{}) error { return json.Unmarshal([]byte(s), v) }
