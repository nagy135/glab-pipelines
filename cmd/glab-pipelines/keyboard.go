package main

import (
	"bytes"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Bubble Tea v1 has no CSI-u key API. Keep this compatibility bridge isolated
// until we migrate to a version with native extended keyboard support. Reading
// its unknown-CSI message preserves Bubble Tea's input buffering and paste handling.
func extendedKeyboardFilter(_ tea.Model, msg tea.Msg) tea.Msg {
	value := reflect.ValueOf(msg)
	if !value.IsValid() || value.Type().PkgPath() != "github.com/charmbracelet/bubbletea" || value.Type().Name() != "unknownCSISequenceMsg" || value.Kind() != reflect.Slice {
		return msg
	}
	if key, ok := decodeExtendedKey(string(value.Bytes())); ok {
		return key
	}
	return msg
}

// Decode CSI-u (kitty and fixterms) and xterm modifyOtherKeys reports.
// Cmd+Shift+hjkl is represented by Bubble Tea's existing modified arrow keys,
// which also remain available as a Ctrl+Shift+arrow fallback.
func decodeExtendedKey(sequence string) (tea.KeyMsg, bool) {
	if !strings.HasPrefix(sequence, "\x1b[") || len(sequence) < 4 {
		return tea.KeyMsg{}, false
	}
	parts := strings.Split(sequence[2:len(sequence)-1], ";")
	suffix := sequence[len(sequence)-1]
	if suffix == '~' && len(parts) == 3 && parts[0] == "27" {
		parts = []string{parts[2], parts[1]}
		suffix = 'u'
	}
	if len(parts) > 2 {
		return tea.KeyMsg{}, false
	}
	codes := strings.Split(parts[0], ":")
	code, err := strconv.Atoi(codes[0])
	if err != nil || code < 0 || code > utf8.MaxRune || !utf8.ValidRune(rune(code)) {
		return tea.KeyMsg{}, false
	}
	modifiers := 1
	if len(parts) == 2 {
		fields := strings.Split(parts[1], ":")
		if len(fields) > 2 || (len(fields) == 2 && fields[1] != "1" && fields[1] != "2") {
			return tea.KeyMsg{}, false // Ignore key releases.
		}
		modifiers, err = strconv.Atoi(fields[0])
		if err != nil || modifiers < 1 || modifiers > 256 {
			return tea.KeyMsg{}, false
		}
	}
	mods := (modifiers - 1) &^ (64 | 128) // Caps/Num Lock don't change shortcuts.
	if suffix == 'u' && mods == 9 {       // Shift (1) + Super/Command (8).
		switch unicode.ToLower(rune(code)) {
		case 'h':
			return tea.KeyMsg{Type: tea.KeyCtrlShiftLeft}, true
		case 'j':
			return tea.KeyMsg{Type: tea.KeyCtrlShiftDown}, true
		case 'k':
			return tea.KeyMsg{Type: tea.KeyCtrlShiftUp}, true
		case 'l':
			return tea.KeyMsg{Type: tea.KeyCtrlShiftRight}, true
		}
	}
	if mods & ^7 != 0 {
		return tea.KeyMsg{}, false
	}
	if suffix != 'u' {
		return extendedNavigationKey(code, suffix, mods)
	}
	// Disambiguation also gives keypad navigation and Enter dedicated codes.
	if code == 57414 {
		code = 13
	} else if code >= 57417 && code <= 57426 {
		codes := []int{1, 1, 1, 1, 5, 6, 1, 1, 2, 3}
		suffixes := "DCAB~~HF~~"
		return extendedNavigationKey(codes[code-57417], suffixes[code-57417], mods)
	}
	r := rune(code)
	if mods == 5 && strings.ContainsRune("hjkl", unicode.ToLower(r)) {
		return tea.KeyMsg{}, false // Retired resize bindings must not become focus keys.
	}
	key := tea.KeyMsg{Alt: mods&2 != 0}
	if mods&4 != 0 {
		r = unicode.ToLower(r)
		switch {
		case r >= 'a' && r <= 'z':
			r -= 'a' - 1
		case r == ' ' || r == '@':
			r = 0
		case r >= '[' && r <= '_':
			r -= '@'
		case r == '?':
			r = 127
		case r > 31 && r != 127:
			return tea.KeyMsg{}, false
		}
	}
	switch {
	case r == '\t' && mods&1 != 0:
		key.Type = tea.KeyShiftTab
	case r < 32 || r == 127:
		key.Type = tea.KeyType(r)
	case r >= 57344 && r <= 63743:
		return tea.KeyMsg{}, false // Unhandled functional keys aren't text.
	default:
		if mods&1 != 0 {
			if len(codes) > 1 && codes[1] != "" {
				shifted, err := strconv.Atoi(codes[1])
				if err != nil || shifted < 32 || shifted > utf8.MaxRune || !utf8.ValidRune(rune(shifted)) {
					return tea.KeyMsg{}, false
				}
				r = rune(shifted)
			} else {
				r = unicode.ToUpper(r)
			}
		}
		key.Type, key.Runes = tea.KeyRunes, []rune{r}
		if r == ' ' {
			key.Type = tea.KeySpace
		}
	}
	return key, true
}

func extendedNavigationKey(code int, suffix byte, mods int) (tea.KeyMsg, bool) {
	var variants [4]tea.KeyType // plain, Shift, Ctrl, Ctrl+Shift
	if code == 1 {
		switch suffix {
		case 'A':
			variants = [4]tea.KeyType{tea.KeyUp, tea.KeyShiftUp, tea.KeyCtrlUp, tea.KeyCtrlShiftUp}
		case 'B':
			variants = [4]tea.KeyType{tea.KeyDown, tea.KeyShiftDown, tea.KeyCtrlDown, tea.KeyCtrlShiftDown}
		case 'C':
			variants = [4]tea.KeyType{tea.KeyRight, tea.KeyShiftRight, tea.KeyCtrlRight, tea.KeyCtrlShiftRight}
		case 'D':
			variants = [4]tea.KeyType{tea.KeyLeft, tea.KeyShiftLeft, tea.KeyCtrlLeft, tea.KeyCtrlShiftLeft}
		case 'H':
			variants = [4]tea.KeyType{tea.KeyHome, tea.KeyShiftHome, tea.KeyCtrlHome, tea.KeyCtrlShiftHome}
		case 'F':
			variants = [4]tea.KeyType{tea.KeyEnd, tea.KeyShiftEnd, tea.KeyCtrlEnd, tea.KeyCtrlShiftEnd}
		default:
			return tea.KeyMsg{}, false
		}
		return tea.KeyMsg{Type: variants[(mods&1)+(mods&4)/2], Alt: mods&2 != 0}, true
	}
	if suffix == '~' && mods&5 == 0 {
		keyType, ok := map[int]tea.KeyType{2: tea.KeyInsert, 3: tea.KeyDelete, 5: tea.KeyPgUp, 6: tea.KeyPgDown, 7: tea.KeyHome, 8: tea.KeyEnd}[code]
		return tea.KeyMsg{Type: keyType, Alt: mods&2 != 0}, ok
	}
	return tea.KeyMsg{}, false
}

// Tie the keyboard mode to the alternate screen, including terminal release and
// restoration. The kitty protocol keeps a separate mode stack for each screen:
// https://sw.kovidgoyal.net/kitty/keyboard-protocol/#quickstart
type keyboardOutput struct{ *os.File }

func (w keyboardOutput) Write(p []byte) (int, error) {
	return writeKeyboardOutput(w.File, p)
}

func (w keyboardOutput) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func writeKeyboardOutput(w io.Writer, p []byte) (int, error) {
	out := bytes.ReplaceAll(p, []byte(ansi.EnableAltScreenBuffer), []byte(ansi.EnableAltScreenBuffer+"\x1b[>1u"))
	out = bytes.ReplaceAll(out, []byte(ansi.DisableAltScreenBuffer), []byte("\x1b[<u"+ansi.DisableAltScreenBuffer))
	n, err := w.Write(out)
	if err != nil {
		return 0, err
	}
	if n != len(out) {
		return 0, io.ErrShortWrite
	}
	return len(p), nil
}
