package main

import (
	"embed"
	"encoding/base64"
	"sync/atomic"
)

//go:embed assets/icons/*.png
var iconFS embed.FS

var iconBytes = func(letter string, on bool) []byte {
	n := "off"
	if on {
		n = "on"
	}
	b, _ := iconFS.ReadFile("assets/icons/" + letter + "-" + n + ".png")
	return b
}

var windowHwnd atomic.Uintptr

// iconDataURIs feeds the picker and the window logo (small PNGs, built once on demand).
func iconDataURIs() map[string]string {
	m := map[string]string{}
	for _, l := range []string{"a", "b", "c", "d", "e", "f"} {
		if b := iconBytes(l, true); len(b) > 0 {
			m[l] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
		}
	}
	return m
}

// applyWindowIcon sets the title-bar/taskbar icon of the open window (posted, never blocks).
func applyWindowIcon(letter string) {
	h := windowHwnd.Load()
	if h == 0 {
		return
	}
	b := iconBytes(letter, true)
	if len(b) == 0 {
		return
	}
	big := loadPNGIcon(b, 48)
	small := loadPNGIcon(b, 16)
	pPostMessage.Call(h, 0x80, 1, uintptr(big))
	pPostMessage.Call(h, 0x80, 0, uintptr(small))
}
