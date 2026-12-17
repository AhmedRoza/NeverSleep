package main

import (
	"strings"
	"testing"
	"time"
)

// The app must never report how long it has been running, or that the machine is on the
// charger, at the user on its own: not as a balloon, not as a toast, and not as a line in
// the tray tooltip either.
func TestTrayTipHasNoElapsedOrPowerSource(t *testing.T) {
	now := time.Now()
	tip := tipInfo{Active: true, AutoProg: "", EndsAt: 0}
	joined := strings.Join(tipLinesFor(tip, now), "\n")
	for _, bad := range []string{"بقاله", "الشاحن", "بيشحن", "على البطارية", "فاضل", "%"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("hover popup still says %q: %q", bad, joined)
		}
	}
	if !strings.Contains(joined, "شغال") {
		t.Fatalf("hover popup lost the running state: %q", joined)
	}
	text, on := tipTextFor(tip)
	if !on {
		t.Fatalf("tray icon should read as awake")
	}
	for _, bad := range []string{"بقاله", "الشاحن", "بيشحن", "فاضل", "%"} {
		if strings.Contains(text, bad) {
			t.Fatalf("classic tooltip still says %q: %q", bad, text)
		}
	}
}

// Remaining time is not elapsed time, and it stays: it is what the user needs when he looks
// at the icon in the middle of a countdown.
func TestTrayTipKeepsRemainingTime(t *testing.T) {
	now := time.Now()
	tip := tipInfo{Active: true, EndsAt: now.Add(42 * time.Minute).Unix()}
	joined := strings.Join(tipLinesFor(tip, now), "\n")
	if !strings.Contains(joined, "متبقي") {
		t.Fatalf("remaining time disappeared: %q", joined)
	}
	if strings.Contains(joined, "بقاله") {
		t.Fatalf("elapsed time came back: %q", joined)
	}
	if text, _ := tipTextFor(tip); !strings.Contains(text, "متبقي") {
		t.Fatalf("classic tooltip lost the remaining time: %q", text)
	}
}

// The update notice and the sleep window are still shown, so removing the two lines did not
// quietly take anything else with it.
func TestTrayTipKeepsOtherLines(t *testing.T) {
	now := time.Now()
	tip := tipInfo{Active: true, SmartLine: "وضع النوم لحد ٧:٠٠ ص", UpdateLine: "⬆ فيه تحديث جديد: 2028.1.0"}
	joined := strings.Join(tipLinesFor(tip, now), "\n")
	for _, want := range []string{"وضع النوم لحد", "فيه تحديث جديد", "شيّك على تحديث"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("lost %q: %q", want, joined)
		}
	}
}
