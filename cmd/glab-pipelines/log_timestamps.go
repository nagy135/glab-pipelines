package main

import "strings"

// formatLogTimestamps rewrites the timestamp prefix of every log line into a
// readable form:
//
//	2026-12-02T10:41:32.997875Z 00O text  ->  2026-12-02 10:41:32.997875 text
//
// GitLab adds a stream tag after the timestamp (two hex digits for the stream,
// O or E for stdout or stderr, and + for a continued line); it is dropped.
// GitHub lines carry only the timestamp. Other lines are left alone.
func formatLogTimestamps(logs string) string {
	if logs == "" {
		return logs
	}
	lines := strings.Split(logs, "\n")
	for i, line := range lines {
		if formatted, ok := formatLogTimestampLine(line); ok {
			lines[i] = formatted
		}
	}
	return strings.Join(lines, "\n")
}

func formatLogTimestampLine(line string) (string, bool) {
	end, ok := rawLogTimestampEnd(line)
	if !ok {
		return line, false
	}
	stamp := line[:10] + " " + line[11:end-1]
	rest := line[end:]
	if rest == "" {
		return stamp, true
	}
	if rest[0] != ' ' {
		return line, false
	}
	rest = rest[1:]
	if len(rest) >= 3 && isHexDigit(rest[0]) && isHexDigit(rest[1]) && (rest[2] == 'O' || rest[2] == 'E') {
		switch {
		case len(rest) == 3:
			rest = ""
		case rest[3] == '+' || rest[3] == ' ':
			rest = rest[4:]
		}
	}
	if rest == "" {
		return stamp, true
	}
	return stamp + " " + rest, true
}

// rawLogTimestampEnd reports where an RFC 3339 UTC timestamp
// (YYYY-MM-DDTHH:MM:SS[.fraction]Z) at the start of line ends.
func rawLogTimestampEnd(line string) (int, bool) {
	if len(line) < 20 || !isLogDate(line) || line[10] != 'T' || !isLogClock(line[11:19]) {
		return 0, false
	}
	i := 19
	if line[i] == '.' {
		i++
		start := i
		for i < len(line) && isDigit(line[i]) {
			i++
		}
		if i == start {
			return 0, false
		}
	}
	if i >= len(line) || line[i] != 'Z' {
		return 0, false
	}
	return i + 1, true
}

// formattedLogTimestampLen returns the length of a timestamp written by
// formatLogTimestamps at the start of line, or 0 when there is none.
func formattedLogTimestampLen(line string) int {
	if len(line) < 19 || !isLogDate(line) || line[10] != ' ' || !isLogClock(line[11:19]) {
		return 0
	}
	i := 19
	if i < len(line) && line[i] == '.' {
		j := i + 1
		for j < len(line) && isDigit(line[j]) {
			j++
		}
		if j > i+1 {
			i = j
		}
	}
	if i < len(line) && line[i] != ' ' {
		return 0
	}
	return i
}

func isLogDate(s string) bool {
	return len(s) >= 10 && allDigits(s[0:4]) && s[4] == '-' && allDigits(s[5:7]) && s[7] == '-' && allDigits(s[8:10])
}

func isLogClock(s string) bool {
	return len(s) == 8 && allDigits(s[0:2]) && s[2] == ':' && allDigits(s[3:5]) && s[5] == ':' && allDigits(s[6:8])
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return s != ""
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isHexDigit(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// dimLogTimestamps renders the readable timestamp prefix of each line dimmed.
func dimLogTimestamps(lines []string, skip int) {
	for i, line := range lines {
		if i == skip {
			continue
		}
		if n := formattedLogTimestampLen(line); n > 0 {
			lines[i] = dimStyle.Render(line[:n]) + line[n:]
		}
	}
}
