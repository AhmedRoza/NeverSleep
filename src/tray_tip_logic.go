package main

import (
	"time"
)

// tipInfo is the small, platform-neutral picture the tray needs to describe the app.
// It has no field for elapsed running time and no battery field on purpose: the app must
// never report how long it has been running, or that the machine is on the charger, at the
// user on its own. That running time lives in the window, where he goes looking for it.
type tipInfo struct {
	Active        bool
	PausedBattery bool
	SmartPaused   bool
	AutoProg      string
	EndsAt        int64
	SmartLine     string // "وضع النوم لحد ٧:٠٠ ص", empty when the sleep window is off
	UpdateLine    string // the new-version notice, empty when there is none
}

// tipLinesFor builds the hover popup's lines.
func tipLinesFor(t tipInfo, now time.Time) []string {
	out := []string{Clock12(now)}
	switch {
	case t.PausedBattery:
		out = append(out, "متوقف مؤقتًا (على البطارية)")
	case t.AutoProg != "" && !t.Active:
		out = append(out, "شغال · "+t.AutoProg+" مفتوح")
	case t.Active && t.EndsAt > 0:
		out = append(out, "شغال · متبقي "+HumanSpanShort(time.Until(time.Unix(t.EndsAt, 0))))
	case t.Active:
		out = append(out, "شغال")
	default:
		out = append(out, "متوقف")
	}
	if t.AutoProg != "" && t.Active {
		out = append(out, "و"+t.AutoProg+" مفتوح")
	}
	if t.SmartLine != "" {
		out = append(out, t.SmartLine)
	}
	if t.UpdateLine != "" {
		out = append(out, t.UpdateLine, "كليك يمين ← شيّك على تحديث")
	}
	return out
}

// tipTextFor is the classic tooltip, used only when the hover popup is switched off.
func tipTextFor(t tipInfo) (string, bool) {
	on := (t.Active || t.AutoProg != "") && !t.PausedBattery
	var s string
	switch {
	case t.PausedBattery:
		s = "Never Sleep: متوقف مؤقتًا (على البطارية)"
	case t.AutoProg != "" && !t.Active:
		s = "Never Sleep: شغال، " + t.AutoProg + " مفتوح"
	case t.Active && t.EndsAt > 0:
		s = "Never Sleep: شغال، متبقي " + HumanSpanShort(time.Until(time.Unix(t.EndsAt, 0)))
	case t.Active:
		s = "Never Sleep: شغال"
	case t.SmartPaused:
		s = "Never Sleep: متوقف (وضع النوم)"
	default:
		s = "Never Sleep: متوقف"
	}
	return s, on
}
