//go:build windows

package main

// The Statistics section: its own page in the app, not a card on the home screen.
// Awake-time history from the small usage file, the machine state, and the app's own weight.

import (
	"fmt"
	"time"
)

// fetchStats reads the numbers behind the section. Only the process figures are expensive,
// and they are read when the page opens or on the button, never on a timer.
func (a *nv_nativeApp) fetchStats() {
	body, code, err := a.callS("/stats")
	if err != nil || code != 200 {
		a.mu.Lock()
		a.x.statsBusy = false
		a.mu.Unlock()
		return
	}
	var st StatsJSON
	if jsonUnmarshal(body, &st) != nil {
		return
	}
	a.mu.Lock()
	a.x.stats, a.x.statsOK, a.x.statsBusy, a.x.statsAt = st, true, false, time.Now()
	a.mu.Unlock()
	nv_pPostMsg.Call(a.hwnd, n2MsgRedraw, 0, 0)
}

func (a *nv_nativeApp) n2stats(s StateJSON, p nv_palette, lw, y0 float64) float64 {
	const m = 16.0
	cw := lw - 2*m
	y := y0 + 16
	a.text("الإحصائيات", m, y, cw, 30, 20, true, p.txt, 2, "Segoe UI")
	y += 40

	a.mu.Lock()
	st, okStats, busy, at := a.x.stats, a.x.statsOK, a.x.statsBusy, a.x.statsAt
	a.mu.Unlock()

	nowUnix := time.Now().Unix()
	curRun := int64(0)
	if s.AwakeSince > 0 {
		curRun = nowUnix - s.AwakeSince
		if curRun < 0 {
			curRun = 0
		}
	}
	total := s.TotalAwake + curRun
	today := s.TodaySecs + curRun

	// the big number
	a.card(p, m, y, cw, 214)
	a.text("إجمالي الوقت اللي الجهاز فضل صاحي بسببه", m+16, y+12, cw-32, 22, 13, true, p.txt, 2, "Segoe UI")
	a.text(UsageText(total), m+16, y+34, cw-32, 46, 29, true, p.a, 1, "Segoe UI")
	a.rr(m+16, y+90, cw-32, 1, 0, p.line)
	row := func(i int, label, val string, hot bool) {
		ry := y + 98 + float64(i)*30
		col := p.txt
		if hot {
			col = p.a
		}
		a.text(label, m+16, ry, cw-32-130, 26, 12.5, false, p.mut, 2, "Segoe UI")
		a.text(val, m+16, ry, cw-32, 26, 12.5, true, col, 0, "Segoe UI")
	}
	row(0, "النهاردة", UsageText(today), today > 0)
	row(1, "الجلسة الحالية", UsageText(curRun), curRun > 0)
	row(2, "عدد المرات", fmt.Sprintf("%d", s.Runs), false)
	row(3, "أطول مرة", UsageText(s.Longest), false)
	y += 224

	// the last fourteen days
	a.card(p, m, y, cw, 176)
	a.text("آخر ١٤ يوم", m+16, y+12, cw-32, 22, 14, true, p.txt, 2, "Segoe UI")
	var days []dayBar
	if okStats {
		days = st.Days
	}
	if len(days) == 0 {
		a.text("لسه مفيش تاريخ. أول ما تسيبه شغال هيتسجل هنا.", m+16, y+74, cw-32, 40, 12, false, p.mut, 1, "Segoe UI")
	} else {
		bw := (cw - 32) / float64(len(days))
		maxv := int64(1)
		for _, d := range days {
			if d.Secs > maxv {
				maxv = d.Secs
			}
		}
		base := y + 122
		for i, d := range days {
			h := 62 * float64(d.Secs) / float64(maxv)
			if d.Secs > 0 && h < 3 {
				h = 3
			}
			bx := m + cw - 16 - bw*float64(i+1)
			if h > 0 {
				a.rr(bx+2, base-h, bw-4, h, 3, nv_withAlpha(p.a, 0.85))
			} else {
				a.rr(bx+2, base-3, bw-4, 3, 1.5, nv_withAlpha(p.txt, 0.12))
			}
			if i%3 == 0 || i == len(days)-1 {
				a.text(d.Label, bx-2, base+4, bw+4, 14, 8.5, false, p.mut, 1, "Segoe UI")
			}
		}
	}
	y += 186

	// the machine
	a.card(p, m, y, cw, 122)
	a.text("الجهاز", m+16, y+12, cw-32, 22, 14, true, p.txt, 2, "Segoe UI")
	a.text("ويندوز شغال بقاله", m+16, y+44, cw-32-130, 22, 12.5, false, p.mut, 2, "Segoe UI")
	a.text(nv_spanAr(s.UptimeSecs+int64(time.Since(a.pulledAt()).Seconds())), m+16, y+44, cw-32, 22, 12.5, true, p.txt, 0, "Segoe UI")
	bat := "مفيش بطارية"
	if s.Battery.Have {
		bat = fmt.Sprintf("%d%%", s.Battery.Percent)
		if s.Battery.Charging {
			bat += " وبيشحن"
		} else if s.Battery.OnAC {
			bat += " على الشاحن"
		}
	}
	a.text("البطارية", m+16, y+74, cw-32-130, 22, 12.5, false, p.mut, 2, "Segoe UI")
	a.text(bat, m+16, y+74, cw-32, 22, 12.5, true, p.txt, 0, "Segoe UI")
	y += 132

	// the app's own weight
	rowsN := 0
	if okStats {
		rowsN = len(st.Procs)
	}
	if rowsN == 0 {
		rowsN = 1
	}
	a.card(p, m, y, cw, 110+float64(rowsN)*30)
	a.text("وزن البرنامج نفسه", m+16, y+12, cw-32, 22, 14, true, p.txt, 2, "Segoe UI")
	lbl := "قيس دلوقتي"
	if busy {
		lbl = "بيقيس…"
	}
	a.chipSized(p, "statsnow", lbl, m+16, y+8, a.measure(lbl, 12, false)+24, 28, false)
	py := y + 46
	if !okStats || len(st.Procs) == 0 {
		a.text("اضغط قيس دلوقتي وتشوف الرام والمعالج لكل جزء من البرنامج.", m+16, py, cw-32, 40, 11.5, false, p.mut, 1, "Segoe UI")
	} else {
		var totWork, totCPU float64
		for _, ps := range st.Procs {
			a.text(ps.Label, m+16, py, cw-32-160, 26, 11.5, false, p.txt, 2, "Segoe UI")
			a.text(fmt.Sprintf("%.1f ميجا · %.2f%%", ps.WorkMB, ps.CPUPct), m+16, py, cw-32, 26, 11.5, true, p.mut, 0, "Segoe UI")
			totWork += ps.WorkMB
			totCPU += ps.CPUPct
			py += 30
		}
		a.rr(m+16, py+2, cw-32, 1, 0, p.line)
		a.text("المجموع", m+16, py+8, cw-32-160, 26, 12, true, p.txt, 2, "Segoe UI")
		a.text(fmt.Sprintf("%.1f ميجا · %.2f%%", totWork, totCPU), m+16, py+8, cw-32, 26, 12, true, p.a, 0, "Segoe UI")
		if !at.IsZero() {
			a.text("اتقاس "+nv_clock12(at.Unix()), m+16, py+34, cw-32, 18, 10, false, p.mut, 2, "Segoe UI")
		}
	}
	y += 120 + float64(rowsN)*30

	a.text("الأرقام دي بتتسجل على الجهاز في ملف صغير جنب البرنامج.", m+4, y, cw-8, 18, 10, false, p.mut, 2, "Segoe UI")
	y += 26
	return y - y0
}
