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
	if DefaultSettings().Icon != "d11" {
		t.Fatal("the default icon must be his crescent")
	}
	if len(IconIDs) != 18 || len(IconNamesAr) != 18 {
		t.Fatalf("expected eighteen icons, got %d", len(IconIDs))
	}
	for _, bad := range []string{"i04", "i07", "i21", "i00", "i6", "i"} {
		if ValidIcon(bad) {
			t.Fatalf("%q is not part of the set", bad)
		}
	}
	for _, ok := range []string{"i01", "i06", "i20"} {
		if !ValidIcon(ok) || IconNameAr(ok) == "" {
			t.Fatalf("%q should be a valid, named icon", ok)
		}
	}
	for _, ok := range []string{"a", "d", "f"} {
		if !ValidIcon(ok) || !IsLegacyIcon(ok) {
			t.Fatalf("%q is an old icon and must still work", ok)
		}
	}
	if len(BonusIconIDs) != 9 || len(BonusIconNamesAr) != 9 {
		t.Fatalf("expected nine extras (eight 3D plus the crescent), got %d", len(BonusIconIDs))
	}
	if len(BonusIconIDs) > 0 && BonusIconIDs[len(BonusIconIDs)-1] != DefaultIcon {
		t.Fatal("the crescent must be in the extra group")
	}
	for i, ok := range BonusIconIDs {
		if !ValidIcon(ok) || IconNameAr(ok) == "" || IconNameAr(ok) != BonusIconNamesAr[i] {
			t.Fatalf("%q should be a valid, named 3D icon", ok)
		}
		if IconIndex(ok) != -1 {
			t.Fatalf("%q must stay out of the main eighteen", ok)
		}
	}
	if len(AllIconIDs()) != len(IconIDs)+len(BonusIconIDs)+len(LegacyIcons) {
		t.Fatal("AllIconIDs must cover every group once")
	}
	seen := map[string]bool{}
	for _, id := range AllIconIDs() {
		if seen[id] {
			t.Fatalf("%q is listed twice: the picker draws one tile per icon", id)
		}
		seen[id] = true
	}
	for _, bad := range []string{"d05", "d10", "d00", "D01", "d1", "d12", ""} {
		if ValidIcon(bad) {
			t.Fatalf("%q is not part of the 3D set", bad)
		}
	}
	for _, bad := range []string{"", "g", "A", "ab", "../a"} {
		if ValidIcon(bad) {
			t.Fatal(bad)
		}
	}
	f := t.TempDir() + "/s.json"
	// an old settings file (no iconVer) moves to the new default once
	os.WriteFile(f, []byte(`{"icon":"d"}`), 0o600)
	if got := LoadSettings(f).Icon; got != DefaultIcon {
		t.Fatalf("an old file should land on the new default, got %q", got)
	}
	// once the file carries the marker, his own pick is kept, old set or new
	os.WriteFile(f, []byte(`{"icon":"d","iconVer":1}`), 0o600)
	if got := LoadSettings(f).Icon; got != "d" {
		t.Fatalf("a chosen old icon must survive, got %q", got)
	}
	os.WriteFile(f, []byte(`{"icon":"i17","iconVer":1}`), 0o600)
	if got := LoadSettings(f).Icon; got != "i17" {
		t.Fatalf("a chosen new icon must load, got %q", got)
	}
	os.WriteFile(f, []byte(`{"icon":"zz","iconVer":1}`), 0o600)
	if got := LoadSettings(f).Icon; got != DefaultIcon {
		t.Fatalf("a junk icon should fall back to the default, got %q", got)
	}
	// the old default (the lightbulb) follows the default to the crescent
	os.WriteFile(f, []byte(`{"icon":"i06","iconVer":1}`), 0o600)
	if got := LoadSettings(f).Icon; got != "d11" {
		t.Fatalf("the old default should move to the crescent, got %q", got)
	}
	// a design he actually picked is not touched
	os.WriteFile(f, []byte(`{"icon":"i03","iconVer":1}`), 0o600)
	if got := LoadSettings(f).Icon; got != "i03" {
		t.Fatalf("a picked icon must survive, got %q", got)
	}
	os.WriteFile(f, []byte(`{"icon":"d11","iconVer":2}`), 0o600)
	if got := LoadSettings(f).Icon; got != "d11" {
		t.Fatalf("the crescent must load as itself, got %q", got)
	}
	if v := LoadSettings(f).IconVer; v != IconVerCurrent {
		t.Fatalf("the marker should be %d, got %d", IconVerCurrent, v)
	}
}
