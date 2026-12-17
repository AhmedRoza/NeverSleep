package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Every settings file the app may meet: the published 2027.1.0, the first 2028 builds, and a
// broken one.

const file2027 = `{
 "keepScreenOn": true,
 "durationMinutes": 90,
 "acOnly": true,
 "autoStart": false,
 "showElapsed": false,
 "autoUpdate": false,
 "theme": "light",
 "accent": "#E394B4",
 "timerMode": "until",
 "untilTime": "05:30",
 "smartSleep": true,
 "smartFrom": "23:00",
 "smartTo": "06:30",
 "hoverInfo": false,
 "hotkey": "Ctrl+Alt+K",
 "warnMin": 10,
 "watchProc": "chrome.exe",
 "icon": "d"
}`

func writeTemp(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSettingsFrom2027File(t *testing.T) {
	p := writeTemp(t, "settings.json", file2027)
	s, recovered := LoadSettingsReport(p)
	if recovered {
		t.Fatal("a 2027 file is readable, not corrupt")
	}
	if !s.KeepScreenOn || s.DurationMinutes != 90 || !s.AcOnly || s.ShowElapsed || s.AutoUpdate {
		t.Fatalf("booleans and the duration must carry over: %+v", s)
	}
	if s.Theme != "light" || s.Accent != "#e394b4" || s.TimerMode != "until" || s.UntilTime != "05:30" {
		t.Fatalf("theme, accent and timer must carry over: %+v", s)
	}
	if !s.SmartSleep || s.SmartFrom != "23:00" || s.SmartTo != "06:30" || s.HoverInfo {
		t.Fatalf("smart sleep and hover must carry over: %+v", s)
	}
	if s.Hotkey != "Ctrl+Alt+K" || s.WarnMin != 10 || s.WatchProc != "chrome.exe" {
		t.Fatalf("hotkey, warning and the watched program must carry over: %+v", s)
	}
	// the letter icon of 2027 gives way to the crescent, because it was a default-era icon
	if s.Icon != DefaultIcon {
		t.Fatalf("a 2027 file lands on the crescent, got %q", s.Icon)
	}
	// and the 2028-only settings take their defaults
	if s.Skin != "cupertino" || s.Counter != "03" || s.StartState != "last" || s.StartDelay != 0 {
		t.Fatalf("the 2028 settings must start from their defaults: %+v", s)
	}
	if s.IconVer != IconVerCurrent {
		t.Fatalf("the marker must be written as %d, got %d", IconVerCurrent, s.IconVer)
	}
}

func TestSettingsFromEarly2028File(t *testing.T) {
	body := `{"icon":"i13","iconVer":1,"skin":"neumorphic","counter":"07","startState":"on",
	 "startDelay":5,"autoStart":true,"startMenu":true,"menuAction":"toggle","allowSysSleep":true,
	 "watchAlways":true,"watchProc":"Code.exe","lastActive":true,"hotkey":"Win+Alt+N"}`
	p := writeTemp(t, "settings.json", body)
	s, recovered := LoadSettingsReport(p)
	if recovered {
		t.Fatal("readable file")
	}
	if s.Icon != "i13" {
		t.Fatalf("an icon he picked must survive, got %q", s.Icon)
	}
	if s.Skin != "neumorphic" || s.Counter != "07" || s.StartState != "on" || s.StartDelay != 5 {
		t.Fatalf("2028 choices must survive: %+v", s)
	}
	if !s.AutoStart || !s.StartMenu || s.MenuAction != "toggle" || !s.AllowSysSle || !s.WatchAlways {
		t.Fatalf("switches must survive: %+v", s)
	}
	// the shortcut keeps working and comes back in the canonical modifier order
	if s.WatchProc != "Code.exe" || !s.LastActive || s.Hotkey != "Alt+Win+N" {
		t.Fatalf("program, last state and hotkey must survive: %+v", s)
	}
}

func TestCorruptSettingsKept(t *testing.T) {
	p := writeTemp(t, "settings.json", `{"icon": "i01", "skin": `)
	s, recovered := LoadSettingsReport(p)
	if !recovered {
		t.Fatal("a broken file must be reported, not swallowed")
	}
	if s.Icon != DefaultIcon || s.Skin != "cupertino" {
		t.Fatalf("defaults must be in force, got %+v", s)
	}
	bad, err := os.ReadFile(p + ".bad")
	if err != nil {
		t.Fatalf("the broken file must be kept beside the settings: %v", err)
	}
	if len(bad) == 0 {
		t.Fatal("the kept copy is empty")
	}
	var probe map[string]json.RawMessage
	if json.Unmarshal(bad, &probe) == nil {
		t.Fatal("the kept copy should be the broken bytes, not valid json")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("the broken file should have been moved aside so a fresh one can be written")
	}
}

func TestGoodSettingsLeaveNoBadCopy(t *testing.T) {
	p := writeTemp(t, "settings.json", `{"icon":"d11","iconVer":2}`)
	if _, recovered := LoadSettingsReport(p); recovered {
		t.Fatal("a good file must not be reported as broken")
	}
	if _, err := os.Stat(p + ".bad"); !os.IsNotExist(err) {
		t.Fatal("no copy should be made for a good file")
	}
}

func TestRunCommand(t *testing.T) {
	got := runCommand(`C:\Users\Ahmed\Desktop\Never Sleep\Never Sleep.exe`)
	want := `"C:\Users\Ahmed\Desktop\Never Sleep\Never Sleep.exe" --background --boot`
	if got != want {
		t.Fatalf("want %q, got %q", want, got)
	}
}
