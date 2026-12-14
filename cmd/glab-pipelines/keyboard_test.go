package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestExtendedKeyboardThroughBubbleTea(t *testing.T) {
	for _, tc := range []struct {
		input, want string
	}{
		{"\x1b[104;10u", "ctrl+shift+left"},
		{"\x1b[106;10u", "ctrl+shift+down"},
		{"\x1b[107;10u", "ctrl+shift+up"},
		{"\x1b[108;10u", "ctrl+shift+right"},
		{"\x1b[72;10u", "ctrl+shift+left"},
		{"\x1b[104:72;10u", "ctrl+shift+left"},
		{"\x1b[108;10:2u", "ctrl+shift+right"},
		{"\x1b[104;202u", "ctrl+shift+left"},
		{"\x1b[104;6u", ""},
		{"\x1b[106;6u", ""},
		{"\x1b[107;6u", ""},
		{"\x1b[108;6u", ""},
		{"\x1b[108;9u", ""},
		{"\x1b[108;12u", ""},
		{"\x1b[27;6;104~", ""},
		{"\x1b[27;6;106~", ""},
		{"\x1b[27;6;107~", ""},
		{"\x1b[27;6;108~", ""},
		{"\x1b[1;6D", "ctrl+shift+left"},
		{"\x1b[1;6B", "ctrl+shift+down"},
		{"\x1b[1;6A", "ctrl+shift+up"},
		{"\x1b[1;6C", "ctrl+shift+right"},
		{"\x1b[104;5u", "ctrl+h"},
		{"\x1b[106;5u", "ctrl+j"},
		{"\x1b[107;5u", "ctrl+k"},
		{"\x1b[108;5u", "ctrl+l"},
		{"\x08", "ctrl+h"},
		{"\x0a", "ctrl+j"},
		{"\x0b", "ctrl+k"},
		{"\x0c", "ctrl+l"},
		{"\x1b[99;5u", "ctrl+c"},
		{"\x1b[27u", "esc"},
		{"\x1b[13u", "enter"},
		{"\x1b[127u", "backspace"},
		{"\x1b[57414u", "enter"},
		{"\x1b[57417u", "left"},
		{"\x1b[57419u", "up"},
		{"\x1b[57421u", "pgup"},
		{"\x1b[1;129A", "up"},
		{"\x1b[1;198D", "ctrl+shift+left"},
		{"\x1b[6;129~", "pgdown"},
		{"\x1b[9;2u", "shift+tab"},
		{"\x1b[97;3u", "alt+a"},
		{"\x1b[97;4u", "alt+A"},
		{"\x1b[104;10:3u", ""},
		{"\x1b[?1u", ""},
		{"\x1b[108;14u", ""},
	} {
		t.Run(fmt.Sprintf("%q", tc.input), func(t *testing.T) {
			keys := captureTerminalKeys(t, tc.input)
			if tc.want == "" {
				if len(keys) != 0 {
					t.Fatalf("unexpected keys: %+v", keys)
				}
			} else if len(keys) != 1 || keys[0].String() != tc.want {
				t.Fatalf("keys=%+v want=%s", keys, tc.want)
			}
		})
	}
}

func TestExtendedKeyboardPasteIsNotAResize(t *testing.T) {
	keys := captureTerminalKeys(t, "\x1b[200~\x1b[108;10u\x1b[201~")
	if len(keys) != 1 || !keys[0].Paste || keys[0].Type != tea.KeyRunes {
		t.Fatalf("paste was interpreted as a shortcut: %+v", keys)
	}
}

type keyboardCaptureModel struct{ keys []tea.KeyMsg }

func (m *keyboardCaptureModel) Init() tea.Cmd { return nil }
func (m *keyboardCaptureModel) View() string  { return "" }
func (m *keyboardCaptureModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		if key.String() == "q" {
			return m, tea.Quit
		}
		m.keys = append(m.keys, key)
	}
	return m, nil
}

func captureTerminalKeys(t *testing.T, input string) []tea.KeyMsg {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	m := &keyboardCaptureModel{}
	p := tea.NewProgram(m, tea.WithInput(strings.NewReader(input+"q")), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler(), tea.WithContext(ctx), tea.WithFilter(extendedKeyboardFilter))
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	return m.keys
}

func TestDecodeExtendedKeyRejectsMalformedSequences(t *testing.T) {
	for _, input := range []string{"", "h", "\x1b[", "\x1b[u", "\x1b[no;6u", "\x1b[108;0u", "\x1b[108;-1u", "\x1b[108;257u", "\x1b[108;6:7u", "\x1b[108;6;0u", "\x1b[1114112;6u", "\x1b[55296;6u", "\x1b[27;6~", "\x1b[57344u"} {
		if key, ok := decodeExtendedKey(input); ok {
			t.Errorf("decoded malformed sequence %q as %+v", input, key)
		}
	}
}

func TestKeyboardModeFollowsAlternateScreen(t *testing.T) {
	var out bytes.Buffer
	input := ansi.EnableAltScreenBuffer + "screen" + ansi.DisableAltScreenBuffer + "shell" + ansi.EnableAltScreenBuffer + ansi.DisableAltScreenBuffer
	n, err := writeKeyboardOutput(&out, []byte(input))
	if err != nil || n != len(input) {
		t.Fatalf("write returned %d, %v", n, err)
	}
	want := ansi.EnableAltScreenBuffer + "\x1b[>1uscreen\x1b[<u" + ansi.DisableAltScreenBuffer + "shell" + ansi.EnableAltScreenBuffer + "\x1b[>1u\x1b[<u" + ansi.DisableAltScreenBuffer
	if out.String() != want {
		t.Fatalf("keyboard mode lifecycle: %q, want %q", out.String(), want)
	}
}
