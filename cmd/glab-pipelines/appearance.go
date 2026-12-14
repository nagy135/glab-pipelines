package main

import (
	"bytes"
	"io"
	"reflect"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

type terminalAppearanceMsg struct{ dark bool }

// Bubble Tea v1 exposes unrecognized CSI reports as a private byte slice.
// Inspect only that message so normal keys and bracketed paste pass through.
func appearanceFilter(_ tea.Model, msg tea.Msg) tea.Msg {
	value := reflect.ValueOf(msg)
	if !value.IsValid() || value.Type().PkgPath() != "github.com/charmbracelet/bubbletea" || value.Type().Name() != "unknownCSISequenceMsg" || value.Kind() != reflect.Slice {
		return msg
	}
	sequence := string(value.Bytes())
	switch sequence {
	case "\x1b[?997;1n":
		return terminalAppearanceMsg{dark: true}
	case "\x1b[?997;2n":
		return terminalAppearanceMsg{dark: false}
	}
	return msg
}

// Keep the terminal file descriptor available to Bubble Tea for resize events.
type appearanceOutput struct{ term.File }

func (w appearanceOutput) Write(p []byte) (int, error) {
	return writeAppearanceOutput(w.File, p)
}

func writeAppearanceOutput(w io.Writer, p []byte) (int, error) {
	// Subscribe to color scheme changes and request the current appearance
	// on entry and resume. Lip Gloss already probes the startup background
	// for terminals that don't implement mode 2031.
	const enable = ansi.EnableAltScreenBuffer + "\x1b[?2031h\x1b[?996n"
	const disable = "\x1b[?2031l" + ansi.DisableAltScreenBuffer
	out := bytes.ReplaceAll(p, []byte(ansi.EnableAltScreenBuffer), []byte(enable))
	out = bytes.ReplaceAll(out, []byte(ansi.DisableAltScreenBuffer), []byte(disable))
	n, err := w.Write(out)
	if err != nil {
		return 0, err
	}
	if n != len(out) {
		return 0, io.ErrShortWrite
	}
	return len(p), nil
}
