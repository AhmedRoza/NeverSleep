package main

import "testing"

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
