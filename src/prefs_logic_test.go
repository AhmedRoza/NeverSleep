package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCounterStyles(t *testing.T) {
	if len(CounterIDs) != 17 {
		t.Fatalf("expected 17 counter styles, got %d", len(CounterIDs))
	}
	if len(CounterNames) != len(CounterIDs) || len(CounterNamesAr) != len(CounterIDs) {
		t.Fatalf("names are not aligned with the style list")
	}
	for _, bad := range []string{"05", "09", "18", "00", "21", "", "3"} {
		if ValidCounter(bad) {
			t.Fatalf("style %q should not be offered", bad)
		}
	}
	for _, id := range CounterIDs {
		if !ValidCounter(id) {
			t.Fatalf("style %q should be valid", id)
		}
		if CounterNameAr(id) == "" || CounterIndex(id) < 0 {
			t.Fatalf("style %q has no name or index", id)
		}
	}
	if NextCounter("20") != CounterIDs[0] {
		t.Fatalf("the last style should wrap to the first")
	}
	if NextCounter("03") != "04" {
		t.Fatalf("next after 03 should be 04, got %s", NextCounter("03"))
	}
	if NextCounter("nonsense") != CounterIDs[0] {
		t.Fatalf("an unknown style should fall back to the first")
	}
}

func TestSkins(t *testing.T) {
	if len(SkinIDs) != 4 || len(SkinNames) != 4 {
		t.Fatalf("expected four skins")
	}
	for _, k := range SkinIDs {
		if !ValidSkin(k) {
			t.Fatalf("skin %q should be valid", k)
		}
	}
	if ValidSkin("amoled") || ValidSkin("") {
		t.Fatalf("only the four design languages are skins")
	}
}

func TestStartupState(t *testing.T) {
	cases := []struct {
		state string
		last  bool
		want  bool
	}{
		{"on", false, true},
		{"on", true, true},
		{"off", true, false},
		{"off", false, false},
		{"last", true, true},
		{"last", false, false},
	}
	for _, c := range cases {
		if got := ShouldStartAwake(c.state, c.last); got != c.want {
			t.Fatalf("state %q with last=%v: got %v, want %v", c.state, c.last, got, c.want)
		}
	}
	if ValidStartState("sometimes") {
		t.Fatalf("unknown startup state accepted")
	}
	if ValidStartDelay(-1) || ValidStartDelay(121) || !ValidStartDelay(0) || !ValidStartDelay(120) {
		t.Fatalf("startup delay bounds are wrong")
	}
}

func TestWantedSeparatesScreenAndSystem(t *testing.T) {
	base := DefaultSettings()
	// awake, screen kept on, PC kept awake
	on := base
	on.KeepScreenOn = true
	if sys, dsp := Wanted(true, on, false); !sys || !dsp {
		t.Fatalf("expected both requests, got system=%v display=%v", sys, dsp)
	}
	// the screen may sleep while the PC stays awake
	s := on
	s.KeepScreenOn = false
	if sys, dsp := Wanted(true, s, false); !sys || dsp {
		t.Fatalf("screen sleep: expected system only, got system=%v display=%v", sys, dsp)
	}
	// the screen stays on while the PC itself may sleep
	s = on
	s.AllowSysSle = true
	if sys, dsp := Wanted(true, s, false); sys || !dsp {
		t.Fatalf("PC sleep: expected display only, got system=%v display=%v", sys, dsp)
	}
	// both allowed: the app holds nothing
	s = on
	s.AllowSysSle, s.KeepScreenOn = true, false
	if sys, dsp := Wanted(true, s, false); sys || dsp {
		t.Fatalf("expected no requests, got system=%v display=%v", sys, dsp)
	}
	// on battery with acOnly nothing is held
	s = on
	s.AcOnly = true
	if sys, dsp := Wanted(true, s, true); sys || dsp {
		t.Fatalf("acOnly on battery should hold nothing")
	}
	// switched off holds nothing either
	if sys, dsp := Wanted(false, on, false); sys || dsp {
		t.Fatalf("switched off should hold nothing")
	}
}

func TestTransferDetector(t *testing.T) {
	var d TransferDetector
	if d.Sample(10 * 1024) {
		t.Fatalf("a quiet line is not a transfer")
	}
	if d.Sample(900 * 1024) {
		t.Fatalf("one fast sample is not enough on its own")
	}
	if !d.Sample(900 * 1024) {
		t.Fatalf("two fast samples should turn the condition on")
	}
	// a stall between two files must not drop it
	for i := 0; i < transferOffSamples-1; i++ {
		if !d.Sample(0) {
			t.Fatalf("dropped the condition too early at sample %d", i)
		}
	}
	if d.Sample(0) {
		t.Fatalf("a long quiet spell should turn it off")
	}
	// a single mid-range reading resets the counters instead of flipping the state
	d.Reset()
	d.Sample(900 * 1024)
	d.Sample(900 * 1024)
	if !d.Running() {
		t.Fatalf("expected running")
	}
	d.Sample(120 * 1024) // between the two marks
	if !d.Running() {
		t.Fatalf("a mid reading should keep the state")
	}
	d.Reset()
	if d.Running() {
		t.Fatalf("Reset should clear the state")
	}
}

func TestUsageStats(t *testing.T) {
	u := NewUsageStats()
	u.AddRun(3600, "2026-12-16")
	u.AddRun(1800, "2026-12-17")
	if u.TotalAwake != 5400 || u.Runs != 2 || u.Longest != 3600 {
		t.Fatalf("totals wrong: %+v", u)
	}
	if u.Day("2026-12-17") != 1800 || u.Day("2026-12-01") != 0 {
		t.Fatalf("per-day seconds wrong: %+v", u.Days)
	}
	if u.FirstDay != "2026-12-16" || u.LastDay != "2026-12-17" {
		t.Fatalf("day range wrong: %q..%q", u.FirstDay, u.LastDay)
	}
	u.AddRun(0, "2026-12-17")
	if u.Runs != 2 {
		t.Fatalf("a zero-length run should not count")
	}
	u.AddRun(48*3600, "2026-12-17")
	if u.Longest != 24*3600 {
		t.Fatalf("a run longer than a day should be capped, got %d", u.Longest)
	}
	// the bar row always has the asked-for length, oldest first, zeros included
	today := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	bars := u.LastDays(14, today)
	if len(bars) != 14 {
		t.Fatalf("expected 14 bars, got %d", len(bars))
	}
	if bars[len(bars)-1].Day != "2026-12-17" {
		t.Fatalf("the last bar should be today, got %s", bars[len(bars)-1].Day)
	}
	if bars[0].Day != "2026-12-04" {
		t.Fatalf("the first bar should be 13 days back, got %s", bars[0].Day)
	}
	// trimming keeps the history small
	for i := 0; i < 200; i++ {
		u.AddRun(60, time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local).AddDate(0, 0, i).Format("2006-01-02"))
	}
	if len(u.Days) > usageKeepDays {
		t.Fatalf("history should be trimmed to %d days, got %d", usageKeepDays, len(u.Days))
	}
}

func TestUsageFile(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "usage.json")
	u := NewUsageStats()
	u.AddRun(7200, "2026-12-17")
	if err := SaveUsage(f, u); err != nil {
		t.Fatalf("save: %v", err)
	}
	back := LoadUsage(f)
	if back.TotalAwake != 7200 || back.Runs != 1 || back.Day("2026-12-17") != 7200 {
		t.Fatalf("round trip lost data: %+v", back)
	}
	// a broken file must not crash or invent numbers
	if err := os.WriteFile(f, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadUsage(f); got.TotalAwake != 0 || got.Days == nil {
		t.Fatalf("broken file should give a clean history, got %+v", got)
	}
}

func TestSettingsRoundTripWithNewFields(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "settings.json")
	s := DefaultSettings()
	if s.Skin != "cupertino" || s.Counter != "03" || s.StartState != "last" || s.MenuAction != "open" {
		t.Fatalf("defaults are wrong: %+v", s)
	}
	s.Skin = "neumorphic"
	s.Counter = "17"
	s.StartDelay = 5
	s.StartState = "on"
	s.AllowSysSle = true
	s.Download = true
	s.WatchAlways = true
	s.StartMenu = true
	s.MenuAction = "toggle"
	s.LastActive = true
	if err := SaveSettings(f, s); err != nil {
		t.Fatalf("save: %v", err)
	}
	back := LoadSettings(f)
	if back.Skin != "neumorphic" || back.Counter != "17" || back.StartDelay != 5 || back.StartState != "on" ||
		!back.AllowSysSle || !back.Download || !back.WatchAlways || !back.StartMenu || back.MenuAction != "toggle" || !back.LastActive {
		t.Fatalf("round trip lost fields: %+v", back)
	}
	// junk values fall back to defaults instead of sticking
	junk := `{"skin":"amoled","counter":"05","startState":"maybe","startDelay":900,"menuAction":"delete","theme":"light"}`
	if err := os.WriteFile(f, []byte(junk), 0o644); err != nil {
		t.Fatal(err)
	}
	back = LoadSettings(f)
	if back.Skin != "cupertino" || back.Counter != "03" || back.StartState != "last" || back.StartDelay != 0 || back.MenuAction != "open" {
		t.Fatalf("junk should fall back to defaults: %+v", back)
	}
	if back.Theme != "light" {
		t.Fatalf("a valid value next to junk should still load")
	}
}

func TestUsageText(t *testing.T) {
	cases := map[int64]string{
		0:     "0 ثانية",
		45:    "45 ثانية",
		120:   "2 دقيقة",
		3600:  "1 ساعة و 0 دقيقة",
		3660:  "1 ساعة و 1 دقيقة",
		86400: "1 يوم و 0 ساعة",
		90000: "1 يوم و 1 ساعة",
		-100:  "0 ثانية",
	}
	for in, want := range cases {
		if got := UsageText(in); got != want {
			t.Fatalf("UsageText(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestCounterViewSplits(t *testing.T) {
	v := newCounterView(2*3600+14*60+36, 1.4, "شغال بقاله")
	if v.val != "02:14:36" || v.hh != "02" || v.mm != "14" || v.ss != "36" {
		t.Fatalf("bad split: %+v", v)
	}
	if v.prog != 1 {
		t.Fatalf("progress should clamp to 1, got %v", v.prog)
	}
	v = newCounterView(-50, -0.2, "")
	if v.val != "00:00:00" || v.prog != 0 {
		t.Fatalf("negatives should clamp: %+v", v)
	}
}
