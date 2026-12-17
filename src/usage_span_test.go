package main

import (
	"testing"
	"time"
)

// The history has to survive a run that crosses midnight and a machine that slept through it.

func day(s string) string { return s }

func TestAddSpanSplitsAtMidnight(t *testing.T) {
	u := NewUsageStats()
	from := time.Date(2026, 12, 16, 23, 40, 0, 0, time.Local)
	to := from.Add(40 * time.Minute) // 00:20 the next day
	AddSpan(&u, from, to)

	if got := u.Day("2026-12-16"); got != 20*60 {
		t.Fatalf("the day before midnight should get 20 minutes, got %d", got)
	}
	if got := u.Day("2026-12-17"); got != 20*60 {
		t.Fatalf("the day after midnight should get 20 minutes, got %d", got)
	}
	if u.TotalAwake != 40*60 {
		t.Fatalf("the total must be the whole span, got %d", u.TotalAwake)
	}
	if u.Runs != 0 {
		t.Fatalf("accounting ticks must not count as runs, got %d", u.Runs)
	}
}

func TestAddSpanAcrossTwoMidnights(t *testing.T) {
	u := NewUsageStats()
	from := time.Date(2026, 12, 15, 22, 0, 0, 0, time.Local)
	AddSpan(&u, from, from.Add(50*time.Hour)) // ends 2026-12-18 00:00
	want := map[string]int64{
		"2026-12-15": 2 * 3600,
		"2026-12-16": 24 * 3600,
		"2026-12-17": 24 * 3600,
	}
	for d, secs := range want {
		if got := u.Day(d); got != secs {
			t.Fatalf("%s: want %d seconds, got %d", d, secs, got)
		}
	}
	if u.TotalAwake != 50*3600 {
		t.Fatalf("total must be 50 hours, got %d", u.TotalAwake)
	}
}

func TestAddSpanIgnoresEmptyAndBackwards(t *testing.T) {
	u := NewUsageStats()
	now := time.Now()
	AddSpan(&u, now, now)
	AddSpan(&u, now, now.Add(-time.Hour))
	if u.TotalAwake != 0 || len(u.Days) != 0 {
		t.Fatalf("nothing should be recorded, got %+v", u)
	}
}

func TestCapGap(t *testing.T) {
	if got := capGap(-time.Minute); got != 0 {
		t.Fatalf("a negative gap is zero, got %v", got)
	}
	if got := capGap(5 * time.Minute); got != 5*time.Minute {
		t.Fatalf("an ordinary tick gap is kept, got %v", got)
	}
	if got := capGap(3 * time.Hour); got != MaxTickGap {
		t.Fatalf("a stretch that long means the PC slept: want %v, got %v", MaxTickGap, got)
	}
}

func TestCountRunSeparateFromSpan(t *testing.T) {
	u := NewUsageStats()
	u.addSeconds(600, "2026-12-16")
	if u.Runs != 0 || u.Longest != 0 {
		t.Fatal("adding accounted time must not count a run")
	}
	u.CountRun(600)
	if u.Runs != 1 || u.Longest != 600 {
		t.Fatalf("one run of ten minutes expected, got runs=%d longest=%d", u.Runs, u.Longest)
	}
}
