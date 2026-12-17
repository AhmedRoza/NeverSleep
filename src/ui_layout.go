package main

// The numbers the home screen's hero card is built from. They live here so the drawing code
// and the layout tests read the same values: a counter style may never spill out of the card
// and the row under it may never land on top of the counter.

const (
	heroStatusY     = 160.0 // the big "شغال" line
	heroSubY        = 184.0 // the "بيقفل الساعة" line
	heroWhyY        = 206.0 // what is holding keep-awake
	heroCounterY    = 226.0 // top of the counter box
	heroRowNoCountY = 246.0 // the screen row when there is no counter
	heroRowCountY   = 300.0 // the screen row when the counter is showing
	heroRowH        = 42.0  // divider, two lines and the switch
)

// heroCardHeight is the height of the hero card with or without the counter.
func heroCardHeight(withCounter bool) float64 {
	if withCounter {
		return 352
	}
	return 296
}

// heroRowY is where the screen row starts.
func heroRowY(withCounter bool) float64 {
	if withCounter {
		return heroRowCountY
	}
	return heroRowNoCountY
}

// The settings modal is drawn at this width, and the window may never be narrow enough to
// squeeze it: the minimum window width has to leave it this much room on each side.
const (
	modalW    = 360.0
	modalEdge = 10.0
)

// iconPlate is the surface the icon artwork sits on in the light theme. Every icon was drawn
// for a dark background, and several are light glyphs that would wash out on a pale card, so
// the artwork keeps its own dark plate instead of losing the glow that carries it.
const iconPlate = 0xFF14161F
