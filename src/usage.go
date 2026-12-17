package main

import (
	"encoding/json"
	"os"
	"time"
)

// The usage history lives in one small JSON file beside the settings. It is written when a
// keep-awake run ends, at most every ten minutes during a long run, and on quit.

// LoadUsage reads the history; a missing or broken file just means a fresh start.
func LoadUsage(file string) UsageStats {
	u := NewUsageStats()
	b, err := os.ReadFile(file)
	if err != nil {
		return u
	}
	var raw UsageStats
	if json.Unmarshal(b, &raw) != nil {
		return u
	}
	if raw.Days == nil {
		raw.Days = map[string]int64{}
	}
	return raw
}

// SaveUsage writes the history through a temp file, so a crash mid-write cannot corrupt it.
func SaveUsage(file string, u UsageStats) error {
	if u.Days == nil {
		u.Days = map[string]int64{}
	}
	b, err := json.MarshalIndent(u, "", " ")
	if err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// MaxTickGap is the longest stretch between two ticks that still counts as awake time. The
// loop wakes at least every ten minutes, so anything longer means the machine was asleep or
// the process was frozen, and that stretch is not awake time.
const MaxTickGap = 12 * time.Minute

// capGap trims a measured gap to what can honestly be counted as awake time.
func capGap(gap time.Duration) time.Duration {
	switch {
	case gap <= 0:
		return 0
	case gap > MaxTickGap:
		return MaxTickGap
	}
	return gap
}

// AddSpan adds a stretch of awake time, splitting it at local midnight, so a run that crosses
// the day boundary lands on both days instead of all on the day it started.
func AddSpan(u *UsageStats, from, to time.Time) {
	for from.Before(to) {
		midnight := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location()).AddDate(0, 0, 1)
		end := to
		if midnight.Before(to) {
			end = midnight
		}
		if secs := int64(end.Sub(from) / time.Second); secs > 0 {
			u.addSeconds(secs, TodayKey(from))
		}
		from = end
	}
}

// UsageText formats a span of seconds the way the statistics section shows it.
func UsageText(secs int64) string {
	if secs < 0 {
		secs = 0
	}
	d := secs / 86400
	h := secs % 86400 / 3600
	m := secs % 3600 / 60
	switch {
	case d > 0:
		return itoa(int(d)) + " يوم و " + itoa(int(h)) + " ساعة"
	case h > 0:
		return itoa(int(h)) + " ساعة و " + itoa(int(m)) + " دقيقة"
	case m > 0:
		return itoa(int(m)) + " دقيقة"
	}
	return itoa(int(secs)) + " ثانية"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// TodayKey is the day key used by the history.
func TodayKey(t time.Time) string { return t.Format("2006-01-02") }
