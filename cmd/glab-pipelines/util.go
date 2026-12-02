package main

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func shortTime(value string) string {
	if value == "" {
		return "--"
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.In(time.Local).Format("2006-01-02 15:04:05")
	}
	value = strings.TrimSuffix(value, "Z")
	if i := strings.Index(value, "."); i >= 0 {
		value = value[:i]
	}
	return strings.Replace(value, "T", " ", 1)
}

func timeAgo(value string, now time.Time) string {
	if value == "" {
		return "--"
	}
	started, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return "--"
	}
	elapsed := now.Sub(started)
	if elapsed < 0 {
		elapsed = 0
	}
	seconds := int(elapsed / time.Second)
	if seconds < 60 {
		return fmt.Sprintf("%ds ago", seconds)
	}
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%dm ago", minutes)
	}
	hours := minutes / 60
	if hours < 24 {
		return fmt.Sprintf("%dh %dm ago", hours, minutes%60)
	}
	return fmt.Sprintf("%dd %dh ago", hours/24, hours%24)
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	if sha == "" {
		return "--"
	}
	return sha
}

func formatDuration(d *float64) string {
	if d == nil {
		return "--"
	}
	s := int(*d)
	h := s / 3600
	m := (s % 3600) / 60
	sec := s % 60
	if h > 0 {
		return fmt.Sprintf("%dh%02dm", h, m)
	}
	if m > 0 {
		return fmt.Sprintf("%dm%02ds", m, sec)
	}
	return fmt.Sprintf("%ds", sec)
}

func formatPipelineDuration(d *float64) string {
	if d == nil {
		return "--"
	}
	s := int(*d)
	h := s / 3600
	m := (s % 3600) / 60
	sec := s % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm %ds", h, m, sec)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, sec)
	}
	return fmt.Sprintf("%ds", sec)
}

func truncate(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if ansi.StringWidth(value) <= limit {
		return value
	}
	if limit == 1 {
		return ansi.Truncate(value, limit, "")
	}
	return ansi.Truncate(value, limit, "~")
}

func moveUp(cursor, count int) int {
	if count == 0 {
		return 0
	}
	if cursor <= 0 {
		return count - 1
	}
	return cursor - 1
}

func moveDown(cursor, count int) int {
	if count == 0 {
		return 0
	}
	if cursor >= count-1 {
		return 0
	}
	return cursor + 1
}

func openURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return fmt.Errorf("refusing to open invalid web URL")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawURL)
	case "linux":
		cmd = exec.Command("xdg-open", rawURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	default:
		return fmt.Errorf("opening URLs is not supported on %s", runtime.GOOS)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open URL: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func sanitizeTerminalText(value string) string {
	value = ansi.Strip(value)
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
}

// sanitizeLogText is sanitizeTerminalText for job logs, except that it keeps
// SGR color and style sequences (ESC [ ... m). Every other escape sequence and
// control character is removed. Each line that contains a color sequence ends
// with a reset so styles never leak into the next line or the UI around it.
func sanitizeLogText(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	lineHasSGR := false
	for i := 0; i < len(value); {
		c := value[i]
		if c == 0x1b {
			end, keep := scanEscapeSequence(value, i)
			if keep {
				b.WriteString(value[i:end])
				lineHasSGR = !isSGRReset(value[i:end])
			}
			i = end
			continue
		}
		r, size := utf8.DecodeRuneInString(value[i:])
		i += size
		if r == '\n' {
			if lineHasSGR {
				b.WriteString(ansiReset)
				lineHasSGR = false
			}
			b.WriteRune(r)
			continue
		}
		if r == '\t' || !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	if lineHasSGR {
		b.WriteString(ansiReset)
	}
	return b.String()
}

const ansiReset = "\x1b[0m"

func isSGRReset(seq string) bool {
	params := strings.Trim(seq[2:len(seq)-1], "0;")
	return params == ""
}

// scanEscapeSequence returns the end of the escape sequence starting at
// value[start] (an ESC byte) and whether it is an SGR sequence worth keeping.
func scanEscapeSequence(value string, start int) (int, bool) {
	i := start + 1
	if i >= len(value) {
		return i, false
	}
	switch value[i] {
	case '[':
		i++
		paramsOnly := true
		for i < len(value) {
			c := value[i]
			switch {
			case c >= 0x40 && c <= 0x7e:
				return i + 1, paramsOnly && c == 'm'
			case (c >= '0' && c <= '9') || c == ';' || c == ':':
			case c >= 0x20 && c <= 0x3f:
				paramsOnly = false
			default:
				// Malformed sequence: drop the introducer and keep scanning
				// the rest as text.
				return i, false
			}
			i++
		}
		return i, false
	case ']', 'P', 'X', '^', '_':
		// OSC, DCS, SOS, PM and APC strings end with BEL or ST (ESC \).
		for i++; i < len(value); i++ {
			if value[i] == 0x07 {
				return i + 1, false
			}
			if value[i] == 0x1b && i+1 < len(value) && value[i+1] == '\\' {
				return i + 2, false
			}
		}
		return i, false
	default:
		_, size := utf8.DecodeRuneInString(value[i:])
		return i + size, false
	}
}
