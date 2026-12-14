package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestAppearanceReportsThroughBubbleTea(t *testing.T) {
	m := captureTerminalInput(t, "\x1b[?997;2n\x1b[C\x1b[?997;1n\x1b[?997;3n")
	if len(m.appearances) != 2 || m.appearances[0].dark || !m.appearances[1].dark {
		t.Fatalf("unexpected appearance reports: %+v", m.appearances)
	}
	if len(m.keys) != 1 || m.keys[0].String() != "right" {
		t.Fatalf("appearance reports interfered with shortcuts: %+v", m.keys)
	}
	paste := captureTerminalInput(t, "\x1b[200~\x1b[?997;2n\x1b[201~")
	if len(paste.appearances) != 0 || len(paste.keys) != 1 || !paste.keys[0].Paste {
		t.Fatal("pasted appearance report was interpreted as terminal input")
	}
}

type appearanceCaptureModel struct {
	keys        []tea.KeyMsg
	appearances []terminalAppearanceMsg
}

func (m *appearanceCaptureModel) Init() tea.Cmd { return nil }
func (m *appearanceCaptureModel) View() string  { return "" }
func (m *appearanceCaptureModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if appearance, ok := msg.(terminalAppearanceMsg); ok {
		m.appearances = append(m.appearances, appearance)
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		if key.String() == "q" {
			return m, tea.Quit
		}
		m.keys = append(m.keys, key)
	}
	return m, nil
}

func captureTerminalInput(t *testing.T, input string) *appearanceCaptureModel {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	m := &appearanceCaptureModel{}
	p := tea.NewProgram(m, tea.WithInput(strings.NewReader(input+"q")), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler(), tea.WithContext(ctx), tea.WithFilter(appearanceFilter))
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAppearanceModeFollowsAlternateScreen(t *testing.T) {
	var out bytes.Buffer
	input := ansi.EnableAltScreenBuffer + "screen" + ansi.DisableAltScreenBuffer + "shell" + ansi.EnableAltScreenBuffer + ansi.DisableAltScreenBuffer
	n, err := writeAppearanceOutput(&out, []byte(input))
	if err != nil || n != len(input) {
		t.Fatalf("write returned %d, %v", n, err)
	}
	enter := ansi.EnableAltScreenBuffer + "\x1b[?2031h\x1b[?996n"
	leave := "\x1b[?2031l" + ansi.DisableAltScreenBuffer
	want := enter + "screen" + leave + "shell" + enter + leave
	if out.String() != want {
		t.Fatalf("appearance mode lifecycle: %q, want %q", out.String(), want)
	}
}
