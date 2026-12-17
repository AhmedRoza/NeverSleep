//go:build windows

package main

import (
	"embed"
	"encoding/base64"
	"fmt"
	"sync/atomic"
)

//go:embed assets/icons/*.png
var iconFS embed.FS

// iconFile picks the file for a requested pixel size: the exact size when it exists, then
// the next size up, then the largest. The old six-letter icons ship as a single 64 px file.
func iconFile(id string, on bool, size int) string {
	if !ValidIcon(id) {
		id = DefaultIcon
	}
	state := "off"
	if on {
		state = "on"
	}
	if IsLegacyIcon(id) {
		return fmt.Sprintf("assets/icons/%s-%s.png", id, state)
	}
	for _, s := range []int{size, 16, 32, 48, 128} {
		if s < size {
			continue
		}
		p := fmt.Sprintf("assets/icons/%s-%s-%d.png", id, state, s)
		if _, err := iconFS.ReadFile(p); err == nil {
			return p
		}
	}
	return fmt.Sprintf("assets/icons/%s-%s-128.png", id, state)
}

// iconBytesAt is the PNG for one icon in one state at (about) one size.
func iconBytesAt(id string, on bool, size int) []byte {
	b, _ := iconFS.ReadFile(iconFile(id, on, size))
	return b
}

// iconBytes is the general-purpose copy, big enough for the window logo and the previews.
func iconBytes(id string, on bool) []byte { return iconBytesAt(id, on, 128) }

var windowHwnd atomic.Uintptr

// iconDataURIs feeds the webview fallback's picker (small PNGs, built once on demand).
func iconDataURIs() map[string]string {
	m := map[string]string{}
	for _, id := range AllIconIDs() {
		if b := iconBytesAt(id, true, 48); len(b) > 0 {
			m[id] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
		}
	}
	return m
}

// applyWindowIconState sets the title-bar/taskbar icon of the open window to the state the app
// is in right now: his chosen icon in colour while it is keeping the PC awake, the grey one
// while it is not. Posted to the window, so it never blocks.
func applyWindowIconState(id string, awake bool) {
	h := windowHwnd.Load()
	if h == 0 {
		return
	}
	big := loadPNGIcon(iconBytesAt(id, awake, 48), 48)
	small := loadPNGIcon(iconBytesAt(id, awake, 16), 16)
	pPostMessage.Call(h, 0x80, 1, uintptr(big))
	pPostMessage.Call(h, 0x80, 0, uintptr(small))
}
