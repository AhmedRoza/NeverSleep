package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A fresh install opens in the light variant.
func TestFreshSettingsOpenInLight(t *testing.T) {
	if got := DefaultSettings().Theme; got != "light" {
		t.Fatalf("a fresh install opened in %q, want light", got)
	}
	// and a missing file is the same thing as a fresh install
	missing := filepath.Join(t.TempDir(), "settings.json")
	if got := LoadSettings(missing); got.Theme != "light" {
		t.Fatalf("a missing settings file opened in %q, want light", got.Theme)
	}
}

// Changing the default must not touch the theme he already chose.
func TestASavedDarkThemeIsKept(t *testing.T) {
	f := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(f, []byte(`{"theme": "amoled"}`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := LoadSettings(f).Theme; got != "amoled" {
		t.Fatalf("his dark choice was overwritten with %q", got)
	}
	if err := os.WriteFile(f, []byte(`{"theme": "light"}`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := LoadSettings(f).Theme; got != "light" {
		t.Fatalf("his light choice was overwritten with %q", got)
	}
}

// The icon artwork was drawn for a dark surface, so in the light theme it keeps one. If this
// plate ever went pale, the light glyphs in the 3D set would wash out of the picker.
func TestIconPlateStaysDark(t *testing.T) {
	r := float64((iconPlate >> 16) & 0xff)
	g := float64((iconPlate >> 8) & 0xff)
	b := float64(iconPlate & 0xff)
	if lum := 0.299*r + 0.587*g + 0.114*b; lum > 60 {
		t.Fatalf("the icon plate is too light (%.0f) to carry a light glyph", lum)
	}
}
