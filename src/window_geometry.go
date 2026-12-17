package main

// The window's own geometry: where it opens, how big it is, and what happens when the place
// it was left no longer exists because a screen was unplugged or the resolution changed.

const (
	// The client area the layout is drawn for, and the smallest one it still fits in.
	DefaultWinW = 420
	DefaultWinH = 680
	MinWinW     = 380
	MinWinH     = 520

	// How much of the window has to be on a screen before it counts as reachable: enough of
	// its width, and enough of the title bar to grab. Below this the window is brought back
	// inside instead of opening where he cannot reach it.
	minVisibleW    = 120
	titleStripH    = 40
	minTitleOnScrn = 20
)

// placeRect is a rectangle in physical pixels: the window frame, or a screen's work area.
type placeRect struct{ X, Y, W, H int }

// placeWindow decides where the window opens. A window that is still reachable on the saved
// screen keeps its exact position. One that would land out of reach, because the screen it was
// on is gone, is moved inside the work area it is nearest to. It never comes back smaller than
// the minimum, and never larger than the screen it is on.
func placeWindow(saved, work placeRect, minW, minH int) placeRect {
	wantW, wantH := saved.W, saved.H
	if saved.W < minW {
		saved.W = minW
	}
	if saved.H < minH {
		saved.H = minH
	}
	if saved.W > work.W {
		saved.W = work.W
	}
	if saved.H > work.H {
		saved.H = work.H
	}
	// A window that kept the size it was saved at and is still reachable stays exactly where
	// he left it, even hanging off an edge on purpose.
	if saved.W == wantW && saved.H == wantH && reachable(saved, work) {
		return saved
	}
	saved.X = clampInt(saved.X, work.X, work.X+work.W-saved.W)
	saved.Y = clampInt(saved.Y, work.Y, work.Y+work.H-saved.H)
	return saved
}

// reachable says whether he could still grab the window where it is: enough of its width on
// the screen, and enough of its title bar to drag it.
func reachable(r, work placeRect) bool {
	return overlap(r.X, r.W, work.X, work.W) >= minVisibleW &&
		overlap(r.Y, titleStripH, work.Y, work.H) >= minTitleOnScrn
}

// overlap is how many pixels of [start, start+size) fall inside [other, other+otherSize).
func overlap(start, size, other, otherSize int) int {
	lo, hi := start, start+size
	if other > lo {
		lo = other
	}
	if other+otherSize < hi {
		hi = other + otherSize
	}
	if hi < lo {
		return 0
	}
	return hi - lo
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// validPlacement reports whether a remembered size is one the window can actually open at.
func validPlacement(w, h int) bool { return w >= MinWinW && h >= MinWinH }
