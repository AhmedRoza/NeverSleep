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
