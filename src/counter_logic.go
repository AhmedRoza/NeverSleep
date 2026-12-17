package main

// The value the counter shows, split into the parts the styles need. Kept free of any
// drawing so the arithmetic can be tested on its own.

import (
	"fmt"
	"math"
)

// counterH is the height of the counter box in every style, so switching styles never moves
// the card around it.
const counterH = 66.0

// fmtHMS renders seconds as HH:MM:SS (hours may pass 24 for a long run).
func fmtHMS(secs int64) string {
	if secs < 0 {
		secs = 0
	}
	return fmt.Sprintf("%02d:%02d:%02d", secs/3600, secs/60%60, secs%60)
}

// counterView is everything a style needs: the text, the split parts, and how far through
// the period we are (for the ring, arc, bar, dial and dot styles).
type counterView struct {
	val   string // "02:14:36"
	hh    string
	mm    string
	ss    string
	prog  float64 // 0..1
	label string  // "شغال بقاله" / "المتبقي"
	secs  int64
}

func newCounterView(secs int64, prog float64, label string) counterView {
	if secs < 0 {
		secs = 0
	}
	return counterView{
		val:   fmtHMS(secs),
		hh:    fmt.Sprintf("%02d", secs/3600),
		mm:    fmt.Sprintf("%02d", secs/60%60),
		ss:    fmt.Sprintf("%02d", secs%60),
		prog:  math.Max(0, math.Min(1, prog)),
		label: label,
		secs:  secs,
	}
}
