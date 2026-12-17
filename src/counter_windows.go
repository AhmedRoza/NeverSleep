//go:build windows

package main

// The elapsed-time counter, in the seventeen styles he picked from the mockups.
//
// Every style draws the same numbers in a box of the same size, so switching the style in
// settings only changes the treatment, never the layout around it. Nothing here runs on a
// timer of its own: the styles are painted on the same 1-second tick that already repaints
// the clock, and the ones that draw dots reuse the same tiny circle primitive.

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"
)

var (
	pGdipCreatePath    = nv_gdip.NewProc("GdipCreatePath")
	pGdipAddPathString = nv_gdip.NewProc("GdipAddPathString")
	pGdipDrawPath      = nv_gdip.NewProc("GdipDrawPath")
	pGdipCreatePen1    = nv_gdip.NewProc("GdipCreatePen1")
	pGdipDeletePen     = nv_gdip.NewProc("GdipDeletePen")
)

const (
	faceMono = "Consolas"
	faceUI   = "Segoe UI"
)

// arcDots draws `count` small dots along an arc. GDI+ arcs need a path and a pen; a row of
// dots costs less and reads the same at this size.
func (a *nv_nativeApp) arcDots(cx, cy, r, fromDeg, toDeg float64, count int, dotR float64, lit int, on, off uint32) {
	if count <= 0 {
		return
	}
	step := (toDeg - fromDeg) / float64(count)
	for i := 0; i < count; i++ {
		ang := (fromDeg + step*float64(i)) * math.Pi / 180
		col := off
		if i < lit {
			col = on
		}
		a.circle(cx+r*math.Cos(ang), cy+r*math.Sin(ang), dotR, col)
	}
}

// tickRing is the thin progress ring (style 02).
func (a *nv_nativeApp) tickRing(p nv_palette, v counterView, x, y, w float64) {
	cx, cy, r := x+w/2, y+counterH/2, 27.0
	a.arcDots(cx, cy, r, -90, 270, 90, 2.1, int(v.prog*90), p.a, nv_withAlpha(p.txt, 0.12))
	a.text(v.val, x, y+14, w, 38, 22, true, p.txt, 1, faceMono)
}

// sevenSegments is the style he chose as the default (03).
func (a *nv_nativeApp) sevenSegments(p nv_palette, v counterView, x, y, w float64) {
	dw, dh, gap := 17.0, 30.0, 5.0
	colonW := 9.0
	total := dw*6 + gap*4 + colonW*2
	sx := x + (w-total)/2
	sy := y + 14
	digits := v.hh + v.mm + v.ss
	di := 0
	for i := 0; i < 8; i++ {
		cx := sx + float64(i)*(dw+gap)
		if i == 2 || i == 5 {
			for _, dy := range []float64{9, 19} {
				a.circle(cx+colonW/2-2.5, sy+dy+2, 2.1, p.a)
			}
			continue
		}
		a.segDigit(digits[di]-'0', cx, sy, dw, dh, p.a)
		di++
	}
}

// segDigit draws one seven-segment digit. Segments: a top, b top-right, c bottom-right,
// d bottom, e bottom-left, f top-left, g middle. Only the lit segments are drawn: a faint
// grid of unlit ones leaves grey blocks behind digits like 1 and 4, and the number has to
// sit on the same surface as the rest of the counter.
func (a *nv_nativeApp) segDigit(d byte, x, y, w, h float64, on uint32) {
	masks := [10]byte{
		0b0111111, 0b0000110, 0b1011011, 0b1001111, 0b1100110,
		0b1101101, 0b1111101, 0b0000111, 0b1111111, 0b1101111,
	}
	m := masks[0]
	if d < 10 {
		m = masks[d]
	}
	t := 3.4 // segment thickness
	mid := y + h/2
	seg := func(bit byte, rx, ry, rw, rh float64) {
		if m&bit == 0 {
			return
		}
		c := on
		if rw < rh {
			a.rr(rx, ry, rw, rh, rw/2, c)
		} else {
			a.rr(rx, ry, rw, rh, rh/2, c)
		}
	}
	seg(1<<0, x+t, y, w-2*t, t)         // a
	seg(1<<1, x+w-t, y+t, t, mid-y-t)   // b
	seg(1<<2, x+w-t, mid, t, y+h-t-mid) // c
	seg(1<<3, x+t, y+h-t, w-2*t, t)     // d
	seg(1<<4, x, mid, t, y+h-t-mid)     // e
	seg(1<<5, x, y+t, t, mid-y-t)       // f
	seg(1<<6, x+t, mid-t/2, w-2*t, t)   // g
}

// flipClock is the split-flap look (04).
func (a *nv_nativeApp) flipClock(p nv_palette, v counterView, x, y, w float64) {
	cw, ch, gap := 24.0, 40.0, 6.0
	total := cw*6 + gap*4 + 12*2
	sx := x + (w-total)/2
	sy := y + 13
	digits := v.hh + v.mm + v.ss
	di := 0
	for i := 0; i < 8; i++ {
		cx := sx + float64(i)*(cw+gap)
		if i == 2 || i == 5 {
			a.text(":", cx, sy, 12, ch, 22, true, p.mut, 1, faceMono)
			continue
		}
		a.rr(cx, sy, cw, ch, 7, nv_mixc(p.card2, p.txt, 0.10))
		a.rr(cx+1, sy+1, cw-2, ch/2-1, 6, nv_mixc(p.card1, p.txt, 0.16))
		a.rr(cx+1, sy+ch/2, cw-2, ch/2-1, 6, nv_mixc(p.card1, p.txt, 0.06))
		a.rr(cx, sy+ch/2-0.5, cw, 1, 0, nv_withAlpha(p.bg, 0.85))
		a.text(string(digits[di]), cx, sy+3, cw, ch-6, 24, true, p.txt, 1, faceMono)
		di++
	}
}

// hairlineOutline is the hollow digits style (06). It strokes the glyph outline; if the
// path API refuses for any reason it falls back to solid accent digits, so the number is
// never lost.
func (a *nv_nativeApp) hairlineOutline(p nv_palette, v counterView, x, y, w float64) {
	if !a.strokeText(v.val, x, y+12, w, 42, 32, p.a, 1.3) {
		a.text(v.val, x, y+12, w, 42, 32, false, p.a, 1, faceMono)
	}
}

// strokeText draws the outline of s with a pen. Returns false when the path could not be
// built, so the caller can draw the text normally instead.
func (a *nv_nativeApp) strokeText(s string, x, y, w, h, size float64, col uint32, width float64) bool {
	if s == "" {
		return false
	}
	var path uintptr
	if r, _, _ := pGdipCreatePath.Call(0, uintptr(unsafe.Pointer(&path))); r != 0 || path == 0 {
		return false
	}
	defer pGdipDeletePath.Call(path)
	u := syscall.StringToUTF16(s)
	lay := nv_rectF{float32(x * a.sc), float32(y * a.sc), float32(w * a.sc), float32(h * a.sc)}
	if r, _, _ := pGdipAddPathString.Call(path, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1),
		a.font(size, false, faceMono), 0, uintptr(unsafe.Pointer(&lay)), a.format(1, false)); r != 0 {
		return false
	}
	var pen uintptr
	if r, _, _ := pGdipCreatePen1.Call(uintptr(col), uintptr(int32(width*a.sc*4)), 0, uintptr(unsafe.Pointer(&pen))); r != 0 || pen == 0 {
		return false
	}
	defer pGdipDeletePen.Call(pen)
	pGdipDrawPath.Call(a.g, pen, path)
	return true
}

// pillReadout is style 07: the value on a full pill with a live dot.
func (a *nv_nativeApp) pillReadout(p nv_palette, v counterView, x, y, w float64) {
	pw := math.Min(w, 220)
	px := x + (w-pw)/2
	a.rr(px, y+12, pw, 42, 21, nv_withAlpha(p.a, 0.16))
	a.rr(px+1, y+13, pw-2, 40, 20, nv_withAlpha(p.chip, 0.92))
	a.circle(px+22, y+33, 4.5, p.a)
	a.text(v.val, px+34, y+14, pw-56, 38, 22, true, p.txt, 1, faceMono)
}

// liftedCard is style 08: digits on a card that sits above the surface.
func (a *nv_nativeApp) liftedCard(p nv_palette, v counterView, x, y, w float64) {
	cw := math.Min(w, 240)
	cx := x + (w-cw)/2
	a.rr(cx+2, y+15, cw, 44, 14, nv_withAlpha(p.bg, 0.55))
	a.rr(cx+1, y+14, cw, 44, 14, nv_withAlpha(p.bg, 0.35))
	a.rr(cx, y+12, cw, 44, 14, p.card2)
	a.rr(cx+0.5, y+12.5, cw-1, 43, 13.5, p.card1)
	a.text(v.val, cx, y+16, cw, 36, 23, true, p.txt, 1, faceMono)
}

// radialArc is style 10: a semicircular gauge with the digits inside.
func (a *nv_nativeApp) radialArc(p nv_palette, v counterView, x, y, w float64) {
	cx, cy, r := x+w/2, y+52, 34.0
	a.arcDots(cx, cy, r, 180, 360, 48, 2.2, int(v.prog*48), p.a, nv_withAlpha(p.txt, 0.13))
	a.text(v.val, x, y+22, w, 30, 20, true, p.txt, 1, faceMono)
}

// fillBar is style 11: the digits over a bar that fills as time passes.
func (a *nv_nativeApp) fillBar(p nv_palette, v counterView, x, y, w float64) {
	bw := math.Min(w, 260)
	bx := x + (w-bw)/2
	a.text(v.val, x, y+4, w, 32, 24, true, p.txt, 1, faceMono)
	a.rr(bx, y+40, bw, 7, 3.5, nv_withAlpha(p.txt, 0.13))
	fw := math.Max(7, bw*v.prog)
	a.rrGrad(bx, y+40, fw, 7, 3.5, p.a, p.b, false)
	a.text("البداية", bx, y+50, 60, 14, 9.5, false, p.mut, 0, faceUI)
	a.text(fmt.Sprintf("%d%%", int(v.prog*100)), bx, y+50, bw, 14, 9.5, false, p.mut, 1, faceUI)
	a.text("النهاية", bx+bw-60, y+50, 60, 14, 9.5, false, p.mut, 2, faceUI)
}

// bareMinimal is style 12: thin digits, nothing else.
func (a *nv_nativeApp) bareMinimal(p nv_palette, v counterView, x, y, w float64) {
	a.text(v.val, x, y+16, w, 38, 30, false, p.txt, 1, faceMono)
}

// typewriter is style 13: mono digits with a caret over a hairline.
func (a *nv_nativeApp) typewriter(p nv_palette, v counterView, x, y, w float64) {
	tw := a.textWidth(v.val, 24, false, faceMono, false)
	sx := x + (w-tw)/2 - 8
	a.text(v.val, sx, y+14, tw+4, 34, 24, false, p.txt, 0, faceMono)
	a.rr(sx+tw+5, y+16, 2, 26, 1, p.a)
	a.rr(x+(w-140)/2, y+52, 140, 1, 0, nv_withAlpha(p.txt, 0.18))
}

// bigUnits is style 14: big digits with small unit labels.
func (a *nv_nativeApp) bigUnits(p nv_palette, v counterView, x, y, w float64) {
	parts := []struct{ n, u string }{{v.hh, "س"}, {v.mm, "د"}, {v.ss, "ث"}}
	dw := a.textWidth("00", 34, true, faceMono, false)
	uw := a.textWidth("س", 11, false, faceUI, false)
	sepW := 14.0
	total := (dw+uw+3)*3 + sepW*2
	sx := x + (w-total)/2
	for i, pt := range parts {
		a.text(pt.n, sx, y+10, dw+2, 40, 34, true, p.txt, 0, faceMono)
		a.text(pt.u, sx+dw+2, y+30, uw+2, 18, 11, false, p.mut, 0, faceUI)
		sx += dw + uw + 5
		if i < 2 {
			a.text(":", sx-2, y+10, sepW, 40, 24, true, nv_withAlpha(p.txt, 0.45), 1, faceMono)
			sx += sepW
		}
	}
}

// dottedLedger is style 15: letter-spaced digits on a dotted baseline.
func (a *nv_nativeApp) dottedLedger(p nv_palette, v counterView, x, y, w float64) {
	chW := a.textWidth("0", 26, false, faceMono, false) + 2.5
	total := chW*float64(len(v.val)) - 2.5
	sx := x + (w-total)/2
	cx := sx
	for _, c := range v.val {
		col := p.txt
		if c == ':' {
			col = nv_withAlpha(p.txt, 0.5)
		}
		a.text(string(c), cx, y+14, chW, 32, 26, false, col, 0, faceMono)
		cx += chW
	}
	for dx := sx; dx < sx+total; dx += 7 {
		a.circle(dx, y+52, 1, nv_withAlpha(p.txt, 0.28))
	}
}

// softEmboss is style 16: engraved digits on a raised panel.
func (a *nv_nativeApp) softEmboss(p nv_palette, v counterView, x, y, w float64) {
	cw := math.Min(w, 250)
	cx := x + (w-cw)/2
	a.rr(cx, y+12, cw, 44, 16, nv_withAlpha(p.txt, 0.06))
	a.rrGrad(cx+1, y+13, cw-2, 42, 15, nv_mixc(p.card1, p.txt, 0.04), p.card2, true)
	light := nv_withAlpha(nv_hexc("#ffffff", 1), 0.5)
	shade := nv_withAlpha(p.bg, 0.85)
	if p.light {
		light = nv_withAlpha(p.bg, 0.8)
		shade = nv_withAlpha(nv_hexc("#ffffff", 1), 0.9)
	}
	a.text(v.val, cx+1, y+17, cw, 36, 24, true, light, 1, faceMono)
	a.text(v.val, cx-1, y+15, cw, 36, 24, true, shade, 1, faceMono)
	a.text(v.val, cx, y+16, cw, 36, 24, true, p.txt, 1, faceMono)
}

// brutalistBlock is style 17: hard border, hard shadow.
func (a *nv_nativeApp) brutalistBlock(p nv_palette, v counterView, x, y, w float64) {
	cw := math.Min(w, 240)
	cx := x + (w-cw)/2
	ink := p.txt
	if !p.light {
		ink = nv_withAlpha(p.txt, 0.9)
	}
	a.rr(cx+5, y+17, cw, 42, 3, ink)       // the hard shadow
	a.rr(cx, y+12, cw, 42, 3, ink)         // the border
	a.rr(cx+2, y+14, cw-4, 38, 2, p.card1) // the block itself
	a.text(v.val, cx, y+16, cw, 34, 23, true, p.txt, 1, faceMono)
}

// dialNeedle is style 19: a 60-tick dial with the needle on the seconds.
func (a *nv_nativeApp) dialNeedle(p nv_palette, v counterView, x, y, w float64) {
	cx, cy, r := x+w-40, y+counterH/2, 28.0
	a.circle(cx, cy, r+3, nv_withAlpha(p.txt, 0.05))
	for i := 0; i < 60; i++ {
		ang := float64(i)*6*math.Pi/180 - math.Pi/2
		long := i%5 == 0
		rr := r
		if !long {
			rr = r - 3
		}
		a.circle(cx+rr*math.Cos(ang), cy+rr*math.Sin(ang), 0.9, nv_withAlpha(p.txt, 0.35))
	}
	// the minute arc
	a.arcDots(cx, cy, r-7, -90, 270, 60, 1.5, int(v.prog*60), p.a, 0)
	// the needle: a short run of dots from the centre out to the current second
	ang := float64(v.secs%60)*6*math.Pi/180 - math.Pi/2
	for d := 5.0; d < r-6; d += 2.2 {
		a.circle(cx+d*math.Cos(ang), cy+d*math.Sin(ang), 1.3, p.a)
	}
	a.circle(cx, cy, 3, p.a)
	a.text(v.val, x, y+16, w-90, 38, 26, true, p.txt, 1, faceMono)
}

// dotRing is style 20: sixty dots, one per second.
func (a *nv_nativeApp) dotRing(p nv_palette, v counterView, x, y, w float64) {
	cx, cy, r := x+w/2, y+counterH/2, 29.0
	lit := int(v.secs % 60)
	a.arcDots(cx, cy, r, -90, 270, 60, 2.0, lit, p.a, nv_withAlpha(p.txt, 0.15))
	a.text(v.val, x, y+18, w, 30, 19, true, p.txt, 1, faceMono)
}

// drawCounter paints one style inside the box and returns the height it used.
func (a *nv_nativeApp) drawCounter(v counterView, style string, p nv_palette, x, y, w float64) float64 {
	switch style {
	case "01":
		a.text(v.val, x, y+12, w, 42, 34, true, p.txt, 1, faceMono)
	case "02":
		a.tickRing(p, v, x, y, w)
	case "03":
		a.sevenSegments(p, v, x, y, w)
	case "04":
		a.flipClock(p, v, x, y, w)
	case "06":
		a.hairlineOutline(p, v, x, y, w)
	case "07":
		a.pillReadout(p, v, x, y, w)
	case "08":
		a.liftedCard(p, v, x, y, w)
	case "10":
		a.radialArc(p, v, x, y, w)
	case "11":
		a.fillBar(p, v, x, y, w)
	case "12":
		a.bareMinimal(p, v, x, y, w)
	case "13":
		a.typewriter(p, v, x, y, w)
	case "14":
		a.bigUnits(p, v, x, y, w)
	case "15":
		a.dottedLedger(p, v, x, y, w)
	case "16":
		a.softEmboss(p, v, x, y, w)
	case "17":
		a.brutalistBlock(p, v, x, y, w)
	case "19":
		a.dialNeedle(p, v, x, y, w)
	case "20":
		a.dotRing(p, v, x, y, w)
	default: // unknown style: the plainest readable one
		a.text(v.val, x, y+12, w, 42, 30, true, p.txt, 1, faceMono)
	}
	return counterH
}

// counterPreview draws a small sample of a style, for the settings picker.
func (a *nv_nativeApp) counterPreview(style string, p nv_palette, x, y, w, h float64) {
	// a fixed sample so the picker reads as a style, not as the running clock
	v := newCounterView(2*3600+14*60+36, 0.37, "شغال بقاله")
	a.drawCounter(v, style, p, x, y+2, w)
}
