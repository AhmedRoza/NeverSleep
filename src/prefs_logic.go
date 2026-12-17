package main

import (
	"sort"
	"strings"
	"time"
)

// ---- skins (the four design languages he picked) ----

// SkinIDs are the design languages, in the order the settings page shows them.
var SkinIDs = []string{"cupertino", "material3", "neumorphic", "baseweb"}

// SkinNames are the Arabic labels for the same order.
var SkinNames = []string{"Cupertino", "Material 3", "Neumorphic", "Base Web"}

func ValidSkin(s string) bool {
	for _, k := range SkinIDs {
		if s == k {
			return true
		}
	}
	return false
}

// ---- counter styles ----

// CounterIDs are the seventeen elapsed-time counter styles he picked, in his order.
// 05, 09 and 18 were not picked and are not in the app.
var CounterIDs = []string{"01", "02", "03", "04", "06", "07", "08", "10", "11", "12", "13", "14", "15", "16", "17", "19", "20"}

// CounterNames is the short English name of each style, same order as CounterIDs.
var CounterNames = []string{
	"Plain mono", "Progress ring", "Seven segment", "Flip clock", "Hairline outline",
	"Pill readout", "Lifted card", "Radial arc", "Fill bar", "Bare minimal",
	"Typewriter", "Big with units", "Dotted ledger", "Soft emboss", "Brutalist block",
	"Dial needle", "Dot ring",
}

// CounterNamesAr is the short Arabic name of each style, same order as CounterIDs.
var CounterNamesAr = []string{
	"مونو عادي", "حلقة تقدم", "سبع شرائح", "ساعة قلب", "خط رفيع",
	"كبسولة", "كارت مرتفع", "قوس دائري", "شريط امتلاء", "بسيط جدًا",
	"آلة كاتبة", "أرقام كبيرة", "سطر منقّط", "نقش ناعم", "بلوك حاد",
	"قرص ومؤشر", "حلقة نقط",
}

func CounterNameAr(id string) string {
	if i := CounterIndex(id); i >= 0 && i < len(CounterNamesAr) {
		return CounterNamesAr[i]
	}
	return ""
}

func ValidCounter(s string) bool {
	for _, k := range CounterIDs {
		if s == k {
			return true
		}
	}
	return false
}

// CounterIndex is the position of a style in CounterIDs, or -1.
func CounterIndex(s string) int {
	for i, k := range CounterIDs {
		if s == k {
			return i
		}
	}
	return -1
}

// NextCounter returns the style after s (wrapping), for the "next style" arrow in settings.
func NextCounter(s string) string {
	i := CounterIndex(s)
	if i < 0 {
		return CounterIDs[0]
	}
	return CounterIDs[(i+1)%len(CounterIDs)]
}

// ---- start with Windows ----

// ValidStartState accepts the three startup choices: always on, always off, or whatever
// the app was doing when it last ran.
func ValidStartState(s string) bool { return s == "on" || s == "off" || s == "last" }

// ShouldStartAwake resolves the startup choice. last is the state saved on the previous run.
func ShouldStartAwake(state string, last bool) bool {
	switch state {
	case "on":
		return true
	case "off":
		return false
	}
	return last
}

// ValidStartDelay: minutes to wait after login before the app starts (0 = straight away).
func ValidStartDelay(m int) bool { return m >= 0 && m <= 120 }

// ---- start menu command ----

func ValidStartMenuAction(s string) bool { return s == "open" || s == "toggle" }

// ---- transfer detection ----

// A download or file transfer counts as running while the machine is pulling data at a
// steady rate. Two samples above the high mark turn it on; six quiet samples turn it off,
// so a stall between two files does not drop the PC back to sleep.
const (
	transferOnBps      = 200 * 1024 // bytes per second
	transferOffBps     = 40 * 1024
	transferOnSamples  = 2
	transferOffSamples = 6
)

// TransferDetector turns byte-rate samples into "a transfer is running".
type TransferDetector struct {
	above   int
	below   int
	running bool
}

// Sample feeds one reading in bytes per second and reports the current state.
func (d *TransferDetector) Sample(bps float64) bool {
	switch {
	case bps >= transferOnBps:
		d.above++
		d.below = 0
		if d.above >= transferOnSamples {
			d.running = true
		}
	case bps < transferOffBps:
		d.below++
		d.above = 0
		if d.below >= transferOffSamples {
			d.running = false
		}
	default:
		d.above, d.below = 0, 0
	}
	return d.running
}

func (d *TransferDetector) Running() bool { return d.running }

// Reset forgets the history, for when the switch goes off.
func (d *TransferDetector) Reset() { *d = TransferDetector{} }

// ---- usage statistics ----

// UsageStats is the small history the Statistics section shows: how long the PC was kept
// awake in total, how many runs, the longest run, and the last fourteen days.
type UsageStats struct {
	TotalAwake int64            `json:"totalAwake"` // seconds
	Runs       int              `json:"runs"`
	Longest    int64            `json:"longest"` // seconds
	FirstDay   string           `json:"firstDay"`
	LastDay    string           `json:"lastDay"`
	Days       map[string]int64 `json:"days"` // "2006-01-02" → seconds
}

const usageKeepDays = 60

func NewUsageStats() UsageStats { return UsageStats{Days: map[string]int64{}} }

// AddRun folds one finished (or still running) keep-awake period into the history.
func (u *UsageStats) AddRun(seconds int64, day string) {
	if u.Days == nil {
		u.Days = map[string]int64{}
	}
	if seconds <= 0 {
		return
	}
	if seconds > 24*3600 {
		seconds = 24 * 3600
	}
	u.TotalAwake += seconds
	u.Runs++
	if seconds > u.Longest {
		u.Longest = seconds
	}
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}
	u.Days[day] += seconds
	if u.FirstDay == "" || day < u.FirstDay {
		u.FirstDay = day
	}
	if day > u.LastDay {
		u.LastDay = day
	}
	u.trim()
}

// trim keeps the history small: it is a portable app, its data file should stay tiny.
func (u *UsageStats) trim() {
	if len(u.Days) <= usageKeepDays {
		return
	}
	keys := make([]string, 0, len(u.Days))
	for k := range u.Days {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys[:len(keys)-usageKeepDays] {
		delete(u.Days, k)
	}
}

// Day returns the seconds recorded for one "2006-01-02" day.
func (u *UsageStats) Day(day string) int64 { return u.Days[day] }

// LastDays returns the last n days oldest first, as (day, seconds) pairs. Days with no
// record come back as zero so the section can draw a steady row of bars.
func (u *UsageStats) LastDays(n int, today time.Time) []struct {
	Day   string
	Secs  int64
	Label string
} {
	out := make([]struct {
		Day   string
		Secs  int64
		Label string
	}, 0, n)
	for i := n - 1; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		k := d.Format("2006-01-02")
		out = append(out, struct {
			Day   string
			Secs  int64
			Label string
		}{k, u.Days[k], d.Format("02/01")})
	}
	return out
}

// SpanDays is how many separate days the app has been used.
func (u *UsageStats) SpanDays() int { return len(u.Days) }

// ---- wake reasons (shown to the user) ----

// WakeReason names why the PC is being kept awake right now.
type WakeReason struct {
	Manual   bool
	Download bool
	Program  string // non-empty: the watched program is running
}

func (w WakeReason) Any() bool { return w.Manual || w.Download || w.Program != "" }

// Key is a stable identifier for the reason, so the UI only repaints when it changes.
func (w WakeReason) Key() string {
	b := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	return b(w.Manual) + b(w.Download) + strings.ToLower(w.Program)
}
