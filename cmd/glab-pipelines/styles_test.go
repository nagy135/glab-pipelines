package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestAppearanceChangesOnlyNeutralLabels(t *testing.T) {
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	defer lipgloss.SetHasDarkBackground(lipgloss.HasDarkBackground())
	defer applyTheme("default")
	lipgloss.SetColorProfile(termenv.TrueColor)

	for _, theme := range themeOptions {
		t.Run(theme.Name, func(t *testing.T) {
			lipgloss.SetHasDarkBackground(false)
			if _, err := applyTheme(theme.Name); err != nil {
				t.Fatal(err)
			}
			m := model{
				mode: modePipelines, width: 120, height: 15, themeName: theme.Name,
				list: []pipeline{{ID: 1, Status: "running"}, {ID: 2, Status: "success"}},
			}
			light := m.View()
			lightLabels := []string{hintStyle.Render("move"), metaPill("limit", "10"), breadcrumbs("Pipelines", "Jobs")}
			accents := keyStyle.Render("j/k") + activeCrumbStyle.Render("Jobs")

			m.Update(terminalAppearanceMsg{dark: true})
			dark := m.View()
			if ansi.Strip(light) != ansi.Strip(dark) {
				t.Fatal("appearance changed the layout")
			}
			if strings.SplitN(light, "\n", 3)[2] != strings.SplitN(dark, "\n", 3)[2] {
				t.Fatal("appearance changed the table or border")
			}
			if accents != keyStyle.Render("j/k")+activeCrumbStyle.Render("Jobs") {
				t.Fatal("appearance changed key caps or active breadcrumbs")
			}
			darkLabels := []string{hintStyle.Render("move"), metaPill("limit", "10"), breadcrumbs("Pipelines", "Jobs")}
			for i := range lightLabels {
				if (lightLabels[i] == darkLabels[i]) != (theme.Name == "papercolor") {
					t.Errorf("unexpected label colors: light %q, dark %q", lightLabels[i], darkLabels[i])
				}
			}
			m.Update(terminalAppearanceMsg{dark: false})
			if m.View() != light {
				t.Fatal("switching back did not restore the light view")
			}
		})
	}
}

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
