package main

import (
	"os"
	"testing"
)

func TestParseHotkey(t *testing.T) {
	good := map[string]string{"ctrl+alt+n": "Ctrl+Alt+N", "Alt+F4": "Alt+F4", "Win+Shift+5": "Shift+Win+5", "Ctrl + Alt + n": "Ctrl+Alt+N", "Ctrl+F12": "Ctrl+F12"}
	for in, want := range good {
		if got, ok := NormHotkey(in); !ok || got != want {
			t.Errorf("%q -> %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "N", "Shift+N", "Ctrl+", "Ctrl+Alt", "Ctrl+F13", "Ctrl+F0", "Ctrl+ñ", "Foo+N", "Ctrl+NN", "Ctrl+Alt+Space"} {
		if _, ok := NormHotkey(in); ok {
			t.Errorf("%q should be rejected", in)
		}
	}
	m, vk, _ := ParseHotkey("Ctrl+Alt+N")
	if m != modCtrl|modAlt || vk != 'N' {
		t.Errorf("bad parse %x %x", m, vk)
	}
	if _, vk, _ := ParseHotkey("Ctrl+F1"); vk != 0x70 {
		t.Errorf("F1 = %x", vk)
	}
}

func TestProcNames(t *testing.T) {
	if !ValidProcName("chrome.exe") || ValidProcName(`C:\x.exe`) || ValidProcName("") || ValidProcName("a*b") {
		t.Error("ValidProcName")
	}
	if NormProcName(" Chrome ") != "chrome.exe" || NormProcName("A.EXE") != "a.exe" {
		t.Error("NormProcName")
	}
	if !ValidWarn(0) || !ValidWarn(120) || ValidWarn(-1) || ValidWarn(121) {
		t.Error("ValidWarn")
	}
}

func TestSettingsNewFieldsRoundTrip(t *testing.T) {
	d := t.TempDir() + "/s.json"
	s := DefaultSettings()
	if s.Hotkey != "Ctrl+Alt+N" || s.WarnMin != 5 {
		t.Fatal("defaults")
	}
	s.Hotkey, s.WarnMin, s.WatchProc, s.DurationMinutes = "", 0, "chrome.exe", 90
	if err := SaveSettings(d, s); err != nil {
		t.Fatal(err)
	}
	g := LoadSettings(d)
	if g.Hotkey != "" || g.WarnMin != 0 || g.WatchProc != "chrome.exe" || g.DurationMinutes != 90 {
		t.Fatalf("%+v", g)
	}
}

func TestIconSetting(t *testing.T) {
	if DefaultSettings().Icon != "a" {
		t.Fatal("default icon must be a")
	}
	for _, ok := range []string{"a", "d", "f"} {
		if !ValidIcon(ok) {
			t.Fatal(ok)
		}
	}
	for _, bad := range []string{"", "g", "A", "ab", "../a"} {
		if ValidIcon(bad) {
			t.Fatal(bad)
		}
	}
	f := t.TempDir() + "/s.json"
	os.WriteFile(f, []byte(`{"icon":"d"}`), 0o600)
	if LoadSettings(f).Icon != "d" {
		t.Fatal("icon not loaded")
	}
	os.WriteFile(f, []byte(`{"icon":"zz"}`), 0o600)
	if LoadSettings(f).Icon != "a" {
		t.Fatal("bad icon not rejected")
	}
}
