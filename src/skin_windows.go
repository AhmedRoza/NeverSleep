//go:build windows

package main

// The four design languages he picked from the concepts, as palettes and as the few
// decisions the shared drawing primitives need: corner radius, whether surfaces are flat or
// graded, whether cards carry a hairline border, whether they sit on a soft shadow, and how
// switches and chips are drawn. Cupertino is the default and is the look the app shipped
// with, so nothing changes for him until he picks another one.

import (
	"math"
	"strconv"
)

// skinSpec is one design language's colours in one mode (dark or light).
type skinSpec struct {
	bg, glow, card1, card2, line, txt, mut, chip uint32
	swoff, knob                                  uint32
}

func hx(s string) uint32 { return nv_hexc(s, 1) }

func skinColors(skin string, light bool) skinSpec {
	switch skin {
	case "material3":
		if light {
			return skinSpec{bg: hx("#fef7ff"), glow: hx("#f3e8ff"), card1: hx("#f7f2fa"), card2: hx("#f7f2fa"),
				line: hx("#ded8e1"), txt: hx("#1d1b20"), mut: hx("#49454f"), chip: hx("#e8def8"),
				swoff: hx("#cac4d0"), knob: hx("#ffffff")}
		}
		return skinSpec{bg: hx("#101014"), glow: hx("#1d1b26"), card1: hx("#1d1b20"), card2: hx("#1d1b20"),
			line: hx("#49454f"), txt: hx("#e6e0e9"), mut: hx("#cac4d0"), chip: hx("#36343b"),
			swoff: hx("#49454f"), knob: hx("#e6e0e9")}
	case "neumorphic":
		if light {
			return skinSpec{bg: hx("#e7eaf0"), glow: hx("#f2f5fa"), card1: hx("#e7eaf0"), card2: hx("#e2e6ee"),
				line: hx("#c7cdd9"), txt: hx("#262a33"), mut: hx("#69707e"), chip: hx("#e7eaf0"),
				swoff: hx("#cfd5e0"), knob: hx("#f7f9fc")}
		}
		return skinSpec{bg: hx("#1e2126"), glow: hx("#23272e"), card1: hx("#1e2126"), card2: hx("#1b1e23"),
			line: hx("#14171b"), txt: hx("#e8ebf0"), mut: hx("#98a0ae"), chip: hx("#1e2126"),
			swoff: hx("#262a31"), knob: hx("#31363f")}
	case "baseweb":
		if light {
			return skinSpec{bg: hx("#ffffff"), glow: hx("#f7f8fa"), card1: hx("#ffffff"), card2: hx("#ffffff"),
				line: hx("#d7dbe0"), txt: hx("#16181d"), mut: hx("#5e6470"), chip: hx("#f3f5f7"),
				swoff: hx("#c8ccd4"), knob: hx("#ffffff")}
		}
		return skinSpec{bg: hx("#0e0f12"), glow: hx("#15171c"), card1: hx("#16181d"), card2: hx("#16181d"),
			line: hx("#2a2d35"), txt: hx("#f5f6f7"), mut: hx("#9aa0aa"), chip: hx("#1f2229"),
			swoff: hx("#3a3f49"), knob: hx("#f5f6f7")}
	}
	// cupertino
	if light {
		return skinSpec{bg: hx("#f4f6fc"), glow: hx("#e6ebff"), card1: hx("#ffffff"), card2: hx("#fbfcff"),
			line: hx("#dde2f1"), txt: hx("#161a33"), mut: hx("#6a7096"), chip: hx("#eef1fb"),
			swoff: hx("#cfd5e8"), knob: hx("#ffffff")}
	}
	return skinSpec{bg: hx("#000000"), glow: hx("#14162b"), card1: hx("#0b0c14"), card2: hx("#07080e"),
		line: hx("#1d2036"), txt: hx("#eef0ff"), mut: hx("#8b90b5"), chip: hx("#0f1120"),
		swoff: hx("#23263d"), knob: hx("#6c7194")}
}

// skinGeometry is the shape side of each design language.
func skinGeometry(p *nv_palette, skin string) {
	p.skin = skin
	switch skin {
	case "material3":
		p.radius, p.border, p.flat, p.shadow = 14, 0, true, true
		p.chipRadius, p.toggleStyle, p.navStyle = 9, 1, 1
	case "neumorphic":
		p.radius, p.border, p.flat, p.shadow = 22, 0, true, false
		p.chipRadius, p.toggleStyle, p.navStyle = 16, 2, 2
		p.neu = true
	case "baseweb":
		p.radius, p.border, p.flat, p.shadow = 8, p.line, true, false
		p.chipRadius, p.toggleStyle, p.navStyle = 6, 3, 3
	default: // cupertino
		p.radius, p.border, p.flat, p.shadow = 18, 0, false, false
		p.chipRadius, p.toggleStyle, p.navStyle = 16, 0, 0
	}
}

// makePalette builds the colours for the current skin, mode and accent.
func makePalette(s StateJSON, orb float64) nv_palette {
	p := nv_palette{}
	skin := s.Skin
	if !ValidSkin(skin) {
		skin = "cupertino"
	}
	light := s.Theme == "light"
	p.light = light
	c := skinColors(skin, light)
	p.bg, p.glow, p.card1, p.card2 = c.bg, c.glow, c.card1, c.card2
	p.line, p.txt, p.mut, p.chip = c.line, c.txt, c.mut, c.chip
	p.swoff, p.knob = c.swoff, c.knob
	p.danger = hx("#e8687f")
	if skin == "material3" {
		p.danger = hx("#e46962")
	}
	acc := s.Accent
	if len(acc) != 7 || acc[0] != '#' {
		acc = "#5fd3bc"
	}
	v, _ := strconv.ParseUint(acc[1:], 16, 32)
	h, sat, l := nv_rgbToHSL(uint8(v>>16), uint8(v>>8), uint8(v))
	ss := math.Min(sat, 0.5)
	var ll float64
	if light {
		ll = math.Min(l, 0.44)
	} else {
		ll = math.Max(0.6, math.Min(l, 0.7))
	}
	ar, ag, ab := nv_hslToRGB(h, ss, ll)
	d := -0.06
	if light {
		d = 0.06
	}
	br, bg2, bb := nv_hslToRGB(h+22, ss, ll+d)
	onA, onB := nv_argb(ar, ag, ab, 1), nv_argb(br, bg2, bb, 1)
	ink := hx("#0b1412")
	if light {
		ink = hx("#ffffff")
	}
	offA, offB, offInk := hx("#a3a8b2"), hx("#6e737d"), hx("#0c0d10")
	if light {
		offA, offB, offInk = hx("#4b5160"), hx("#7b8190"), hx("#ffffff")
	}
	p.a, p.b, p.ink = nv_mixc(offA, onA, orb), nv_mixc(offB, onB, orb), nv_mixc(offInk, ink, orb)
	skinGeometry(&p, skin)
	return p
}
