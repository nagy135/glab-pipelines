package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestFormatLogTimestamps(t *testing.T) {
	for _, tt := range []struct {
		name, in, want string
	}{
		{"gitlab stdout", "2026-12-02T10:41:32.997875Z 00O Running with gitlab-runner", "2026-12-02 10:41:32.997875 Running with gitlab-runner"},
		{"gitlab stderr", "2026-12-02T10:46:35.019988Z 01E \x1b[41m FAIL \x1b[49m", "2026-12-02 10:46:35.019988 \x1b[41m FAIL \x1b[49m"},
		{"gitlab continuation", "2026-12-02T10:48:53.637850Z 00O+section_start:1:step_script", "2026-12-02 10:48:53.637850 section_start:1:step_script"},
		{"gitlab empty line", "2026-12-02T10:46:54.206020Z 00O+", "2026-12-02 10:46:54.206020"},
		{"gitlab tag only", "2026-12-02T10:46:54.206020Z 01O", "2026-12-02 10:46:54.206020"},
		{"github", "2026-12-02T10:41:32.9978750Z ##[group]Run tests", "2026-12-02 10:41:32.9978750 ##[group]Run tests"},
		{"no fraction", "2026-12-02T10:41:32Z 00O done", "2026-12-02 10:41:32 done"},
		{"text that looks like a tag", "2026-12-02T10:41:32Z 12E3 items", "2026-12-02 10:41:32 12E3 items"},
		{"no timestamp", "plain line", "plain line"},
		{"local time is not rewritten", "2026-12-02T10:41:32+01:00 x", "2026-12-02T10:41:32+01:00 x"},
		{"partial tail line", "41:32.997875Z 00O x", "41:32.997875Z 00O x"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatLogTimestamps(tt.in); got != tt.want {
				t.Fatalf("formatLogTimestamps(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
	multi := "2026-12-02T10:00:00.1Z 00O a\n2026-12-02T10:00:01.2Z 01E b\n"
	if got := formatLogTimestamps(multi); got != "2026-12-02 10:00:00.1 a\n2026-12-02 10:00:01.2 b\n" {
		t.Fatalf("multi-line = %q", got)
	}
}

func TestRenderLogContentDimsTimestamps(t *testing.T) {
	logs := "2026-12-02 10:41:32.997875 hello\nno stamp"
	rendered := renderLogContentFor(logs, nil, -1)
	if ansi.Strip(rendered) != logs {
		t.Fatalf("rendered text changed: %q", ansi.Strip(rendered))
	}
	wantPrefix := dimStyle.Render("2026-12-02 10:41:32.997875") + " hello"
	if !strings.HasPrefix(rendered, wantPrefix) {
		t.Fatalf("timestamp not dimmed: %q", rendered)
	}

	matches := findLogSearchMatches(logs, "hello")
	rendered = renderLogContentFor(logs, matches, 0)
	if !strings.Contains(rendered, dimStyle.Render("2026-12-02 10:41:32.997875")) || !strings.Contains(rendered, searchHitStyle.Render("hello")) {
		t.Fatalf("search hit line lost dim timestamp or highlight: %q", rendered)
	}
}
