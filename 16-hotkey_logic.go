package main

import "strings"

// Windows modifier flags for RegisterHotKey.
const (
	modAlt   = 0x1
	modCtrl  = 0x2
	modShift = 0x4
	modWin   = 0x8
)

// ParseHotkey reads "Ctrl+Alt+N" into modifier flags and a virtual-key code.
// Letters, digits and F1 to F12 are accepted. At least one of Ctrl, Alt or Win is required,
// so a plain letter or Shift+letter can never be taken away from normal typing.
func ParseHotkey(s string) (mods uint32, vk uint32, ok bool) {
	parts := strings.Split(strings.TrimSpace(s), "+")
	if len(parts) < 2 {
		return 0, 0, false
	}
	key := strings.ToUpper(strings.TrimSpace(parts[len(parts)-1]))
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(p)) {
		case "ctrl", "control":
			mods |= modCtrl
		case "alt":
			mods |= modAlt
		case "shift":
			mods |= modShift
		case "win", "windows":
			mods |= modWin
		default:
			return 0, 0, false
		}
	}
	if mods&(modCtrl|modAlt|modWin) == 0 {
		return 0, 0, false
	}
	switch {
	case len(key) == 1 && key[0] >= 'A' && key[0] <= 'Z', len(key) == 1 && key[0] >= '0' && key[0] <= '9':
		vk = uint32(key[0])
	case len(key) >= 2 && len(key) <= 3 && key[0] == 'F':
		n := 0
		for _, c := range key[1:] {
			if c < '0' || c > '9' {
				return 0, 0, false
			}
			n = n*10 + int(c-'0')
		}
		if n < 1 || n > 12 {
			return 0, 0, false
		}
		vk = uint32(0x70 + n - 1)
	default:
		return 0, 0, false
	}
	return mods, vk, true
}

// NormHotkey returns the canonical spelling ("Ctrl+Alt+Shift+Win+Key") of a valid shortcut.
func NormHotkey(s string) (string, bool) {
	mods, _, ok := ParseHotkey(s)
	if !ok {
		return "", false
	}
	parts := strings.Split(strings.TrimSpace(s), "+")
	out := ""
	for _, m := range []struct {
		f uint32
		n string
	}{{modCtrl, "Ctrl"}, {modAlt, "Alt"}, {modShift, "Shift"}, {modWin, "Win"}} {
		if mods&m.f != 0 {
			out += m.n + "+"
		}
	}
	return out + strings.ToUpper(strings.TrimSpace(parts[len(parts)-1])), true
}

// ValidWarn: minutes of warning before a countdown ends (0 turns it off).
func ValidWarn(m int) bool { return m >= 0 && m <= 120 }

// ValidProcName accepts a bare program file name such as "chrome.exe" (no folders, no wildcards).
func ValidProcName(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if c < 32 || strings.ContainsRune(`\/:*?"<>|`, c) {
			return false
		}
	}
	return true
}

// NormProcName makes "Chrome" and "chrome.exe" the same thing.
func NormProcName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s != "" && !strings.HasSuffix(s, ".exe") {
		s += ".exe"
	}
	return s
}
