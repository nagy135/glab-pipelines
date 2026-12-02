package main

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestThemeDimColorsSitBetweenBackgroundAndForeground(t *testing.T) {
	if got := blendColor("#2d353b", "#d3c6aa", dimForegroundShare); got != lipgloss.Color("#6f6f67") {
		t.Fatalf("everforest dim = %q", got)
	}
	for name, palette := range themePalettes {
		if palette.dim == palette.muted {
			t.Errorf("%s: dim and muted are both %q", name, palette.dim)
		}
		if _, ok := parseHexColor(string(palette.dim)); !ok {
			t.Errorf("%s: dim %q is not a hex color", name, palette.dim)
		}
	}
	if got := blendColor("#eeeeee", "#444444", 0.5); got != lipgloss.Color("#999999") {
		t.Fatalf("light theme blend = %q", got)
	}
}
