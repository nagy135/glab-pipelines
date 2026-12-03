package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestSinglePaneFitsAtScrollBoundary(t *testing.T) {
	for _, size := range []struct{ width, height int }{{100, 24}, {180, 56}, {40, 10}} {
		for delta := -1; delta <= 1; delta++ {
			t.Run(fmt.Sprintf("%dx%d/rows%+d", size.width, size.height, delta), func(t *testing.T) {
				m := model{width: size.width, height: size.height, mode: modeDetail}
				// Two header rows and two border rows leave height-4 body rows.
				body := strings.Repeat("job row\n", size.height-4+delta)
				view := m.renderSinglePane(body)
				if got := strings.Count(view, "\n") + 1; got != size.height-2 {
					t.Fatalf("pane has %d rows, want %d", got, size.height-2)
				}
			})
		}
	}
}

func TestViewFitsTerminal(t *testing.T) {
	for _, size := range []struct{ width, height int }{{100, 24}, {180, 56}, {40, 10}, {1, 1}} {
		for _, mode := range []int{modePipelines, modeDetail, modeJobs, modeConfirm, modeLogs, modeCode, modeTheme, modeRefresh, modeLimit} {
			t.Run(fmt.Sprintf("%dx%d/mode%d", size.width, size.height, mode), func(t *testing.T) {
				m := model{width: size.width, height: size.height, mode: mode}
				m.pending = &pendingAction{Verb: "Play", Job: job{Name: "deploy", Status: "manual"}}
				view := m.View()
				lines := strings.Split(view, "\n")
				if len(lines) != size.height {
					t.Errorf("frame has %d rows, want %d", len(lines), size.height)
				}
				for i, line := range lines {
					if got := ansi.StringWidth(line); got != size.width {
						t.Errorf("row %d has %d columns, want %d", i, got, size.width)
						break
					}
				}
			})
		}
	}
}

func TestFillScreenClipsFromBottomAndPreservesANSI(t *testing.T) {
	m := model{width: 6, height: 3}
	view := m.fillScreen("\x1b[31mheader too wide\x1b[m\n界界界界\nlast\ndiscard")
	if got, want := ansi.Strip(view), "header\n界界界\nlast  "; got != want {
		t.Fatalf("frame = %q, want %q", got, want)
	}
	if !strings.Contains(view, "\x1b[31m") {
		t.Fatal("clipping removed the header's color")
	}
}

func TestWrapTopKeybindings(t *testing.T) {
	m := model{width: 76, height: 24, mode: modePipelines, repo: "owner/repo", message: "pipeline body"}
	compact := m.View()
	wantHints := strings.Fields(ansi.Strip(m.topKeyBar()))
	toggle := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'W'}}
	updated, _ := m.Update(toggle)
	wrapped := updated.(model)
	lines := strings.Split(ansi.Strip(wrapped.View()), "\n")
	bodyRow := -1
	for i, line := range lines {
		if strings.Contains(line, m.message) {
			bodyRow = i
			break
		}
	}
	// The compact body starts at row 4, below the title, repo, hints and border.
	if bodyRow <= 4 {
		t.Fatalf("body row = %d, want the wrapped keybindings to move it down", bodyRow)
	}
	hints := strings.Join(lines[2:bodyRow-1], "\n")
	if got := strings.Fields(hints); !slices.Equal(got, wantHints) {
		t.Fatalf("wrapped keybindings = %q, want %q", got, wantHints)
	}
	if wrapped.wrapContent {
		t.Fatal("W toggled wrapping inside the pane")
	}
	updated, _ = wrapped.Update(toggle)
	if updated.View() != compact {
		t.Fatal("pressing W twice did not restore the compact view")
	}
}

func TestWrapTopKeybindingsResizesLogViewport(t *testing.T) {
	m := model{width: 76, height: 24, mode: modeLogs, logs: strings.Repeat("log line\n", 30)}
	m = m.configureLogViewport()
	m.logsViewport.SetContent(m.logs)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'W'}})
	wrapped := updated.(model)
	_, paneHeight := wrapped.logSplitAreaSize()
	if got := wrapped.logsViewport.Height; got >= m.logsViewport.Height || got != paneHeight-3 {
		t.Fatalf("wrapped viewport height = %d, want pane height %d minus three rows", got, paneHeight)
	}

	searching := wrapped.beginLogSearch()
	updated, _ = searching.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'W'}})
	searching = updated.(model)
	if searching.logSearchQuery != "W" || !searching.wrapKeybindings {
		t.Fatal("W did not enter the query while searching")
	}
}
