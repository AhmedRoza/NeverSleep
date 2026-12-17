package main

import (
	"os"
	"path/filepath"
	"testing"
)

var work = placeRect{X: 0, Y: 0, W: 1920, H: 1040} // a 1080p screen without the taskbar

// A window he left in the middle of the screen opens exactly there.
func TestPlaceWindowKeepsAReachableWindow(t *testing.T) {
	saved := placeRect{X: 600, Y: 200, W: 420, H: 680}
	got := placeWindow(saved, work, 380, 520)
	if got != saved {
		t.Fatalf("a reachable window moved: %+v want %+v", got, saved)
	}
}

// A window he left on a second screen that has since been unplugged comes back on the screen
// that is actually there, not off in space.
func TestPlaceWindowBringsBackAWindowFromAMissingScreen(t *testing.T) {
	saved := placeRect{X: 2400, Y: 300, W: 420, H: 680} // a screen to the right, now gone
	got := placeWindow(saved, work, 380, 520)
	if got.X+got.W > work.X+work.W || got.X < work.X {
		t.Fatalf("window still off the screen horizontally: %+v", got)
	}
	if got.Y+got.H > work.Y+work.H || got.Y < work.Y {
		t.Fatalf("window still off the screen vertically: %+v", got)
	}
	if got.W != saved.W || got.H != saved.H {
		t.Fatalf("size changed while moving back: %+v", got)
	}
}

// Same thing for a window left above the top of the screen, or to the left of it.
func TestPlaceWindowHandlesNegativeCoordinates(t *testing.T) {
	for _, saved := range []placeRect{
		{X: -900, Y: 200, W: 420, H: 680},
		{X: 600, Y: -500, W: 420, H: 680},
	} {
		got := placeWindow(saved, work, 380, 520)
		if got.X < work.X || got.Y < work.Y || got.X+got.W > work.X+work.W || got.Y+got.H > work.Y+work.H {
			t.Fatalf("%+v landed outside the screen: %+v", saved, got)
		}
	}
}

// A window saved on a big screen does not open bigger than the screen it comes back on.
func TestPlaceWindowShrinksToTheScreenItIsOn(t *testing.T) {
	saved := placeRect{X: 100, Y: 100, W: 1200, H: 900}
	small := placeRect{X: 0, Y: 0, W: 800, H: 600}
	got := placeWindow(saved, small, 380, 520)
	if got.W > small.W || got.H > small.H {
		t.Fatalf("window is bigger than the screen: %+v", got)
	}
	if got.X < small.X || got.Y < small.Y || got.X+got.W > small.X+small.W || got.Y+got.H > small.Y+small.H {
		t.Fatalf("window does not fit the screen: %+v", got)
	}
}

// The layout's minimum is honoured on the way back, whatever was saved.
func TestPlaceWindowHonoursTheMinimumSize(t *testing.T) {
	got := placeWindow(placeRect{X: 100, Y: 100, W: 200, H: 200}, work, MinWinW, MinWinH)
	if got.W != MinWinW || got.H != MinWinH {
		t.Fatalf("small saved size was not raised to the minimum: %+v", got)
	}
}

// The remembered placement survives a save and a load, which is the whole point.
func TestSettingsKeepTheWindowPlacement(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "settings.json")
	s := DefaultSettings()
	s.WinX, s.WinY, s.WinW, s.WinH = 312, 88, 470, 720
	if err := SaveSettings(f, s); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, recovered := LoadSettingsReport(f)
	if recovered {
		t.Fatalf("settings were reported as recovered")
	}
	if got.WinX != 312 || got.WinY != 88 || got.WinW != 470 || got.WinH != 720 {
		t.Fatalf("placement did not survive: %+v", got)
	}
}

// A first run has nothing saved, and nonsense in the file is ignored rather than opening a
// window nobody can use.
func TestSettingsIgnoreAnImpossiblePlacement(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "settings.json")
	body := `{"winX": 40, "winY": 40, "winW": 12, "winH": 9000}`
	if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	got := LoadSettings(f)
	if got.WinW != 0 || got.WinH != 0 || got.WinX != 0 || got.WinY != 0 {
		t.Fatalf("an impossible size was kept: %+v", got)
	}
	if validPlacement(0, 0) {
		t.Fatalf("nothing saved must not read as a placement")
	}
}

// The window may be resized, so the smallest size it allows has to leave the settings modal
// its room: the modal is drawn at a fixed width and would otherwise hang over the edge.
func TestSmallestWindowFitsTheModal(t *testing.T) {
	if modalW+2*modalEdge > MinWinW {
		t.Fatalf("the modal is %.0f wide but the smallest window is %d", modalW, MinWinW)
	}
	if MinWinW > DefaultWinW || MinWinH > DefaultWinH {
		t.Fatalf("the minimum is larger than the size the window opens at")
	}
}

// The window process reads the placement without any of the repair LoadSettings does: reading
// it must never move or rename the settings file the engine owns.
func TestReadWinPlacementDoesNotTouchTheFile(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(f, []byte(`{"winX": 12, "winY": 34, "winW": 500, "winH": 640}`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	x, y, w, h := ReadWinPlacement(f)
	if x != 12 || y != 34 || w != 500 || h != 640 {
		t.Fatalf("read %d,%d %dx%d", x, y, w, h)
	}
	if err := os.WriteFile(f, []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if x, y, w, h := ReadWinPlacement(f); x != 0 || y != 0 || w != 0 || h != 0 {
		t.Fatalf("a broken file gave a placement: %d,%d %dx%d", x, y, w, h)
	}
	if _, err := os.Stat(f + ".bad"); err == nil {
		t.Fatalf("reading renamed the settings file")
	}
}
