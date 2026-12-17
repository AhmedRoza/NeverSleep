package main

import (
	"testing"
	"unsafe"
)

// The transfer detector reads InOctets out of the MIB_IF_ROW2 array Windows hands back. If
// the struct in this build ever stopped matching the documented layout, the numbers would
// come from the wrong offsets, so the sampler checks the same things at run time and turns
// itself off instead of reporting rubbish. These tests check them here, on any platform.
func TestMIBIFRow2Layout(t *testing.T) {
	if got := unsafe.Sizeof(mibIfRow2{}); got != mibIfRow2Size {
		t.Fatalf("MIB_IF_ROW2 size = %d, want %d", got, mibIfRow2Size)
	}
	if got := unsafe.Offsetof(mibIfRow2{}.InOctets); got != mibIfInOctetsOffset {
		t.Fatalf("InOctets offset = %d, want %d", got, mibIfInOctetsOffset)
	}
	if got := unsafe.Offsetof(mibIfTable2{}.Table); got != 8 {
		t.Fatalf("the first row must start after the ULONG count and its padding, got offset %d", got)
	}
}

// The counter has to fit the hero card with the screen row still below it, in every style,
// and the row has to stay inside the card. These are the numbers the home screen draws with.
func TestHeroCardFitsCounter(t *testing.T) {
	counterBottom := heroCounterY + counterH
	if counterBottom > heroRowCountY {
		t.Fatalf("the counter ends at %.0f but the screen row starts at %.0f", counterBottom, heroRowCountY)
	}
	withCounter := heroCardHeight(true)
	if heroRowCountY+heroRowH > withCounter {
		t.Fatalf("the screen row ends at %.0f, past the card height %.0f", heroRowCountY+heroRowH, withCounter)
	}
	if heroRowNoCountY+heroRowH > heroCardHeight(false) {
		t.Fatalf("the card without a counter is too short for the screen row")
	}
	if heroWhyY+16 > heroCounterY {
		t.Fatalf("the reason line would run into the counter")
	}
	if heroSubY+18 > heroWhyY {
		t.Fatalf("the sub line would run into the reason line")
	}
	if heroStatusY+24 > heroSubY {
		t.Fatalf("the status line would run into the sub line")
	}
}
