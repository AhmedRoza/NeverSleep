package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The drawn UI lives in files tagged for Windows, so these checks read the source instead of
// calling it. They exist because a control that sends a preference the engine does not know
// about fails silently: the click looks like it worked and nothing changes.

func readSrc(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("cannot read %s: %v", name, err)
	}
	return string(b)
}

// TestPrefWiring: every preference the UI sends has a setter in the engine.
func TestPrefWiring(t *testing.T) {
	var sent strings.Builder
	for _, f := range []string{"native2_windows.go", "native_windows.go", "ui_windows.go"} {
		sent.WriteString(readSrc(t, f))
	}
	engine := readSrc(t, "engine_windows.go")

	sendRe := regexp.MustCompile(`/pref\?k=([a-zA-Z0-9_]+)`)
	keys := map[string]bool{}
	for _, m := range sendRe.FindAllStringSubmatch(sent.String(), -1) {
		keys[m[1]] = true
	}
	if len(keys) < 10 {
		t.Fatalf("only found %d preference keys in the UI; the scan is broken", len(keys))
	}

	handled := map[string]bool{}
	for _, m := range regexp.MustCompile(`case k == "([a-zA-Z0-9_]+)"`).FindAllStringSubmatch(engine, -1) {
		handled[m[1]] = true
	}
	for _, m := range regexp.MustCompile(`"([a-zA-Z0-9_]+)"`).FindAllStringSubmatch(
		regexp.MustCompile(`case "([^"]+(?:", "[^"]+)*)"`).FindString(engine), -1) {
		handled[m[1]] = true
	}
	for k := range keys {
		if !handled[k] {
			t.Errorf("the UI sends preference %q but the engine has no setter for it", k)
		}
	}
}

// TestFlagWhitelist: every flag the UI toggles is accepted by the engine's whitelist.
func TestFlagWhitelist(t *testing.T) {
	engine := readSrc(t, "engine_windows.go")
	ui := readSrc(t, "native_windows.go")

	listRe := regexp.MustCompile(`(?s)case ("[a-zA-Z0-9_]+"(?:,\s*"[a-zA-Z0-9_]+")*):\s*e\.SetFlag`)
	m := listRe.FindStringSubmatch(engine)
	if m == nil {
		t.Fatal("could not find the flag whitelist in the engine")
	}
	allowed := map[string]bool{}
	for _, q := range regexp.MustCompile(`"([a-zA-Z0-9_]+)"`).FindAllStringSubmatch(m[1], -1) {
		allowed[q[1]] = true
	}
	sentRe := regexp.MustCompile(`"([a-zA-Z0-9_]+)": s\.[A-Za-z]+`)
	n := 0
	for _, q := range sentRe.FindAllStringSubmatch(ui, -1) {
		n++
		if !allowed[q[1]] {
			t.Errorf("the UI toggles flag %q which the engine will reject", q[1])
		}
	}
	// the switches drawn by the current UI
	for _, q := range regexp.MustCompile(`swRow\(p, "([a-zA-Z0-9_]+)"`).FindAllStringSubmatch(readSrc(t, "native2_windows.go"), -1) {
		n++
		if !allowed[q[1]] {
			t.Errorf("the drawn UI has a switch for %q which the engine will reject", q[1])
		}
	}
	if n == 0 || len(allowed) == 0 {
		t.Fatal("the flag scan found nothing; it needs fixing")
	}
}

// TestPickerDrawsOneTilePerIcon: the grid is driven by the three lists, never by a hardcoded
// icon id, so every icon appears once and only once.
func TestPickerDrawsOneTilePerIcon(t *testing.T) {
	ui := readSrc(t, "native2_windows.go")
	for _, want := range []string{"range IconIDs", "range BonusIconIDs", "range LegacyIcons"} {
		if !strings.Contains(ui, want) {
			t.Errorf("the picker no longer iterates %q", want)
		}
	}
	if strings.Contains(ui, `"ic_`+`i0`) || regexp.MustCompile(`drawIcon\("`).MatchString(ui) {
		t.Error("an icon tile is hardcoded in the picker; it must come from the lists")
	}
	if strings.Count(ui, "a.logo(s.Icon,") != 1 {
		t.Errorf("the preview must draw the chosen icon once, found %d", strings.Count(ui, "a.logo(s.Icon,"))
	}
}

// The checks below are about behaviour that only exists on Windows: the message handlers and
// the icon swaps cannot be called from a Linux test, so the source is checked instead.

func TestResumeAndDisplayChangeHandled(t *testing.T) {
	tray := readSrc(t, "tray_windows.go")
	for _, want := range []string{"case wmPowerBroadcast:", "case wmDisplayChange:", "func onResume()", "func onDisplayChange()"} {
		if !strings.Contains(tray, want) {
			t.Errorf("the tray window no longer handles %q", want)
		}
	}
	// both must put the power requests back and the shortcut too
	start := strings.Index(tray, "func onResume()")
	end := strings.Index(tray[start:], "\n}")
	body := tray[start : start+end]
	for _, want := range []string{"reapplyPower()", "trayRehotkey()", "trayRefresh()"} {
		if !strings.Contains(body, want) {
			t.Errorf("onResume does not call %s", want)
		}
	}
	if !strings.Contains(tray[strings.Index(tray, "func onDisplayChange()"):], "reapplyPower()") {
		t.Error("onDisplayChange does not re-apply the display request")
	}
}

func TestWindowIconFollowsEveryState(t *testing.T) {
	eng := readSrc(t, "engine_windows.go")
	icons := readSrc(t, "icons_windows.go")
	if !strings.Contains(eng, "if iconChanged {") || !strings.Contains(eng, "applyWindowIconState(icon, iconAwake)") {
		t.Error("a state change no longer updates the window and taskbar icon")
	}
	if !strings.Contains(eng, "applyWindowIconState(e.Snapshot().Icon, e.isAwake())") {
		t.Error("the hotkey toggle no longer updates the window icon")
	}
	if !strings.Contains(eng, "applyWindowIconState(v, e.isAwake())") {
		t.Error("picking an icon no longer re-states the window icon in the current state")
	}
	if !strings.Contains(icons, "func applyWindowIconState(id string, awake bool)") {
		t.Error("applyWindowIconState is missing")
	}
	for _, f := range []string{"engine_windows.go", "icons_windows.go", "ui_windows.go", "native_windows.go"} {
		if strings.Contains(readSrc(t, f), "applyWindowIcon(") {
			t.Errorf("%s still calls the old one-state applyWindowIcon", f)
		}
	}
}

func TestHotkeyRefusalIsReported(t *testing.T) {
	tray := readSrc(t, "tray_windows.go")
	if !strings.Contains(tray, "takeHotkeyChange()") {
		t.Error("a refused shortcut is not reported to him")
	}
	if !strings.Contains(tray, "رفض الاختصار") {
		t.Error("the refusal message is missing")
	}
	if !strings.Contains(readSrc(t, "engine_windows.go"), "hkUserChanged = true") {
		t.Error("the engine does not record that he chose a new shortcut")
	}
}

func TestSettingsRecoveryIsReported(t *testing.T) {
	if !strings.Contains(readSrc(t, "tray_windows.go"), "settingsRecovered") {
		t.Error("a broken settings file is not mentioned to him")
	}
	if !strings.Contains(readSrc(t, "logic.go"), `file + ".bad"`) {
		t.Error("the broken settings file is not kept")
	}
}

func TestReadmeTellsTheTruthAboutAppData(t *testing.T) {
	readme := readSrc(t, "../README.md")
	if strings.Contains(readme, "Nothing is written to `C:`, AppData") {
		t.Fatal("the README still claims nothing goes to AppData, but the start-menu shortcut does")
	}
	if !strings.Contains(readme, `%APPDATA%\Microsoft\Windows\Start Menu`) {
		t.Fatal("the README must list the start-menu shortcut it writes")
	}
}

func TestContactSection(t *testing.T) {
	n2 := readSrc(t, "native2_windows.go")
	ui := readSrc(t, "ui_windows.go")
	html := readSrc(t, "ui.html")

	// no photo, no placeholder circle, no silhouette
	for name, body := range map[string]string{"native2_windows.go": n2, "ui_windows.go": ui, "ui.html": html} {
		if strings.Contains(body, "photo.jpg") || strings.Contains(body, "{{PHOTO}}") || strings.Contains(body, "photoImg") {
			t.Errorf("%s still references his photo", name)
		}
	}
	if strings.Contains(html, `class="ph"`) {
		t.Error("the placeholder circle is still in the contact page")
	}

	// his name takes the photo's place, in the wordmark's face
	start := strings.Index(n2, "func (a *nv_nativeApp) n2about(")
	end := start + strings.Index(n2[start:], "\n}\n")
	about := n2[start : end+2]
	if !strings.Contains(about, `"Ahmed Roza"`) || !strings.Contains(about, `"Segoe Script"`) {
		t.Error("his name must be drawn in the wordmark's face")
	}
	if strings.Contains(about, "circle(") {
		t.Error("the avatar circle is still drawn in the contact section")
	}
	if !strings.Contains(html, "Segoe Script") {
		t.Error("the contact page's name no longer uses the wordmark face")
	}

	// the three links, exactly, through the app's own browser handling
	for _, want := range []string{
		`"github":    "https://github.com/AhmedRoza"`,
		`"whatsapp":  "https://wa.me/201095064150"`,
		`"instagram": "https://www.instagram.com/ahmed_roza_"`,
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("missing link %s", want)
		}
	}
	if !strings.Contains(n2, `"gh": "github"`) {
		t.Error("the GitHub button is not wired to the app's link handler")
	}
	if !strings.Contains(n2, `exec.Command("rundll32", "url.dll,FileProtocolHandler", u)`) {
		t.Error("links must open in the default browser, not inside the app")
	}
	for _, id := range []string{`"gh", "GitHub"`, `"wa", "واتساب"`, `"ig", "إنستجرام"`} {
		if !strings.Contains(about, id) {
			t.Errorf("the contact section is missing the %s button", id)
		}
	}
}
