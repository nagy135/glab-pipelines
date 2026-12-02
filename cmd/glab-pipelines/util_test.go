package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestSanitizeTerminalText(t *testing.T) {
	input := "safe\x1b]52;c;clipboard\a\x1b[31mred\x1b[0m\rforged"
	got := sanitizeTerminalText(input)
	if got != "saferedforged" || strings.ContainsRune(got, '\x1b') {
		t.Fatalf("sanitizeTerminalText() = %q", got)
	}
}

func TestTruncateUsesTerminalCellWidth(t *testing.T) {
	got := truncate("界abc", 4)
	if ansi.StringWidth(got) > 4 || !strings.HasSuffix(got, "~") {
		t.Fatalf("truncate() = %q (width %d)", got, ansi.StringWidth(got))
	}
}

func TestShortTimeConvertsGitLabTimestampToLocalTime(t *testing.T) {
	originalLocal := time.Local
	time.Local = time.FixedZone("CEST", 2*60*60)
	t.Cleanup(func() { time.Local = originalLocal })

	got := shortTime("2026-07-11T12:02:52.123Z")
	if got != "2026-07-11 14:02:52" {
		t.Fatalf("shortTime() = %q, want local time", got)
	}
}

func TestTimeAgo(t *testing.T) {
	now := time.Date(2026, 7, 11, 14, 30, 0, 0, time.UTC)
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "not started", want: "--"},
		{name: "seconds", value: "2026-07-11T14:29:18Z", want: "42s ago"},
		{name: "minutes", value: "2026-07-11T14:18:00Z", want: "12m ago"},
		{name: "hours", value: "2026-07-11T12:15:00Z", want: "2h 15m ago"},
		{name: "days", value: "2026-07-09T11:30:00Z", want: "2d 3h ago"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := timeAgo(tt.value, now); got != tt.want {
				t.Fatalf("timeAgo() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSanitizeLogTextKeepsOnlyColorSequences(t *testing.T) {
	for _, tt := range []struct {
		name, in, want string
	}{
		{"plain", "hello\nworld\n", "hello\nworld\n"},
		{"color with reset", "\x1b[32m✓\x1b[39m ok\n", "\x1b[32m✓\x1b[39m ok\x1b[0m\n"},
		{"ends with reset", "\x1b[31;1mERROR\x1b[0;m\n", "\x1b[31;1mERROR\x1b[0;m\n"},
		{"unterminated last line", "\x1b[2mdim", "\x1b[2mdim\x1b[0m"},
		{"erase line dropped", "\x1b[0Ksection_start:1:step\n", "section_start:1:step\n"},
		{"cursor movement dropped", "a\x1b[2Ab\x1b[?25lc\n", "abc\n"},
		{"osc title dropped", "\x1b]0;title\x07x\n", "x\n"},
		{"osc st dropped", "\x1b]8;;http://e.test\x1b\\link\n", "link\n"},
		{"control chars dropped", "a\rb\x07c\td\n", "abc\td\n"},
		{"lone escape", "x\x1b", "x"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := sanitizeLogText(tt.in); got != tt.want {
				t.Fatalf("sanitizeLogText(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestLogSearchMatchesPlainTextOfColoredLogs(t *testing.T) {
	logs := "\x1b[32m✓\x1b[39m pass\n\x1b[41m FAIL \x1b[49m spec.ts\x1b[0m"
	matches := findLogSearchMatches(logs, "fail")
	if len(matches) != 1 || matches[0].Line != 1 {
		t.Fatalf("matches = %+v, want one on line 1", matches)
	}
	rendered := ansi.Strip(renderLogContentFor(logs, matches, 0))
	if rendered != "✓ pass\n FAIL  spec.ts" {
		t.Fatalf("rendered = %q", rendered)
	}
}
