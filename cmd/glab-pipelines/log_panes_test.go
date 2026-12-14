package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestKeepActiveLogPaneOnlyRetainsFocusedPane(t *testing.T) {
	m := model{
		mode:          modeDetail,
		activeLogPane: 2,
		logPanes: []logPane{
			{ID: 1, Mode: modePipelines, ListCursor: 3},
			{ID: 2, Mode: modeDetail, DetailID: 10, JobsCursor: 4, ShowInlineLogs: true},
			{ID: 3, Mode: modeLogs, Job: &job{ID: 5, Name: "build"}},
		},
		logSplitRoot: &logSplitNode{
			Direction: logSplitHorizontal,
			First:     &logSplitNode{PaneID: 1},
			Second: &logSplitNode{
				Direction: logSplitVertical,
				First:     &logSplitNode{PaneID: 2},
				Second:    &logSplitNode{PaneID: 3},
			},
		},
	}
	m = m.restoreLogPane(m.logPanes[1])
	m = m.keepActiveLogPaneOnly()
	if len(m.logPanes) != 1 || m.logPanes[0].ID != 2 {
		t.Fatalf("remaining panes = %#v", m.logPanes)
	}
	if m.logSplitRoot == nil || !m.logSplitRoot.isLeaf() || m.logSplitRoot.PaneID != 2 {
		t.Fatalf("split root = %#v", m.logSplitRoot)
	}
	if m.mode != modeDetail || m.detailID != 10 || m.jobsCursor != 4 || !m.showInlineLogs {
		t.Fatalf("focused pane state was not restored: %+v", m)
	}
}

func TestResizePaneMovesDividerInAllDirections(t *testing.T) {
	for _, mode := range []int{modePipelines, modeDetail, modeLogs, modeCode} {
		for _, active := range []int{1, 2} {
			for _, tc := range []struct {
				name string
				axis int
				key  tea.KeyType
				want int
			}{
				{"left", logSplitVertical, tea.KeyCtrlShiftLeft, 48},
				{"right", logSplitVertical, tea.KeyCtrlShiftRight, 52},
				{"up", logSplitHorizontal, tea.KeyCtrlShiftUp, 19},
				{"down", logSplitHorizontal, tea.KeyCtrlShiftDown, 21},
			} {
				t.Run(fmt.Sprintf("mode%d/pane%d/%s", mode, active, tc.name), func(t *testing.T) {
					m := resizeTestModel(mode, tc.axis, active)
					updated, _ := m.Update(tea.KeyMsg{Type: tc.key})
					m = updated.(model)
					rects := collectLogPaneRects(m.logSplitRoot, 0, 0, 100, 40)
					first, second := rects[0].Width, rects[1].Width
					total := 100
					if tc.axis == logSplitHorizontal {
						first, second, total = rects[0].Height, rects[1].Height, 40
					}
					if first != tc.want || first+second != total || m.activeLogPane != active {
						t.Fatalf("first=%d second=%d active=%d", first, second, m.activeLogPane)
					}
					rect, _ := m.activeLogPaneRect()
					if m.logsViewport.Width != rect.Width-2 || m.logsViewport.Height != rect.Height-4 {
						t.Fatalf("viewport %dx%d does not fit %+v", m.logsViewport.Width, m.logsViewport.Height, rect)
					}
					view := m.viewLogSplits()
					if lipgloss.Width(view) != 100 || lipgloss.Height(view) != 40 {
						t.Fatalf("rendered size = %dx%d", lipgloss.Width(view), lipgloss.Height(view))
					}
				})
			}
		}
	}
}

func resizeTestModel(mode, axis, active int) model {
	m := model{mode: mode, width: 100, height: 42, logs: "first\nsecond", logsViewport: viewport.New(100, 40)}.initLogPanes()
	m = m.splitActiveLogPane(axis)
	return m.restoreLogPane(m.logPanes[active-1])
}

func TestResizeNestedPaneUsesNearestDividerOnAxis(t *testing.T) {
	m := resizeTestModel(modeLogs, logSplitVertical, 2)
	m = m.splitActiveLogPane(logSplitHorizontal) // pane 3 below pane 2
	m = m.resizeActiveLogPane("h")
	if m.logSplitRoot.Ratio != 0.48 || m.logSplitRoot.Second.Ratio != 0 {
		t.Fatalf("horizontal resize changed wrong divider: %+v", m.logSplitRoot)
	}
	m = m.resizeActiveLogPane("k")
	if m.logSplitRoot.Ratio != 0.48 || m.logSplitRoot.Second.Ratio != 0.475 {
		t.Fatalf("vertical resize changed wrong divider: %+v", m.logSplitRoot.Second)
	}
	m = m.splitActiveLogPane(logSplitVertical) // pane 4 right of pane 3
	m = m.resizeActiveLogPane("h")
	inner := m.logSplitRoot.Second.Second
	first, second := inner.splitSizes(52)
	if first != 24 || second != 28 || m.logSplitRoot.Ratio != 0.48 {
		t.Fatalf("nearest divider not resized: %d/%d outer=%v", first, second, m.logSplitRoot.Ratio)
	}
	for i := 0; i < 100; i++ {
		m = m.resizeActiveLogPane("h")
	}
	first, _ = inner.splitSizes(52)
	if first != 10 || m.logSplitRoot.Ratio != 0.48 {
		t.Fatalf("resize escaped inner limit: first=%d outer=%v", first, m.logSplitRoot.Ratio)
	}
}

func TestResizeMinimumSizesAndTerminalResize(t *testing.T) {
	for _, tc := range []struct {
		axis, total, minimum int
		negative, positive   string
	}{
		{logSplitVertical, 100, 10, "h", "l"},
		{logSplitHorizontal, 40, 5, "k", "j"},
	} {
		m := resizeTestModel(modeLogs, tc.axis, 2)
		for i := 0; i < 100; i++ {
			m = m.resizeActiveLogPane(tc.negative)
		}
		first, second := m.logSplitRoot.splitSizes(tc.total)
		if first != tc.minimum || first+second != tc.total {
			t.Fatalf("minimum sizes = %d/%d", first, second)
		}
		for i := 0; i < 100; i++ {
			m = m.resizeActiveLogPane(tc.positive)
		}
		first, second = m.logSplitRoot.splitSizes(tc.total)
		if second != tc.minimum || first+second != tc.total {
			t.Fatalf("maximum sizes = %d/%d", first, second)
		}
		// A terminal resize preserves the user's ratio, with temporary size clamps.
		ratio := m.logSplitRoot.Ratio
		updated, _ := m.Update(tea.WindowSizeMsg{Width: 20, Height: 12})
		m = updated.(model)
		updated, _ = m.Update(tea.WindowSizeMsg{Width: 200, Height: 82})
		m = updated.(model)
		first, second = m.logSplitRoot.splitSizes(tc.total * 2)
		if m.logSplitRoot.Ratio != ratio || second != tc.minimum*2 || first+second != tc.total*2 {
			t.Fatalf("ratio not preserved: %v sizes=%d/%d", m.logSplitRoot.Ratio, first, second)
		}
	}
}

func TestResizeRespectsNestedMinimumSizes(t *testing.T) {
	m := resizeTestModel(modePipelines, logSplitVertical, 2)
	m = m.splitActiveLogPane(logSplitVertical)
	m = m.focusLogPane("h").focusLogPane("h")
	for i := 0; i < 100; i++ {
		m = m.resizeActiveLogPane("l")
	}
	rects := collectLogPaneRects(m.logSplitRoot, 0, 0, 100, 40)
	if rects[0].Width != 80 || rects[1].Width != 10 || rects[2].Width != 10 {
		t.Fatalf("nested panes lost minimum width: %+v", rects)
	}
}

func TestResizeNoopWithoutDividerAndInDialogs(t *testing.T) {
	m := model{mode: modePipelines, width: 100, height: 42}.initLogPanes()
	m = m.resizeActiveLogPane("l")
	if !m.logSplitRoot.isLeaf() {
		t.Fatal("resizing a single pane created a split")
	}
	m = resizeTestModel(modePipelines, logSplitVertical, 1)
	m = m.resizeActiveLogPane("k")
	if m.logSplitRoot.Ratio != 0 {
		t.Fatal("resized the wrong axis")
	}
	for _, mode := range []int{modeConfirm, modeTheme, modeRefresh, modeLimit, modeLogs, modeCode} {
		m.mode = mode
		m.logSearchMode = mode == modeLogs || mode == modeCode
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlShiftRight})
		m = updated.(model)
		if m.logSplitRoot.Ratio != 0 {
			t.Fatalf("resized while in dialog/search mode %d", mode)
		}
	}
}

func TestResizedPaneRetainsContentFocusAndCloseBehavior(t *testing.T) {
	m := resizeTestModel(modeLogs, logSplitVertical, 1)
	m.logs = strings.Repeat("some log content\n", 100)
	m.logsViewport.SetContent(m.logs)
	m.logsViewport.SetYOffset(12)
	m.logSearchQuery, m.logSearchActive = "content", true
	m = m.resizeActiveLogPane("l")
	if m.logsViewport.YOffset != 12 || m.logSearchQuery != "content" || !m.logSearchActive {
		t.Fatal("resize lost scrolling or search state")
	}
	m = m.focusLogPane("l")
	if m.activeLogPane != 2 || m.logsViewport.Width != 46 {
		t.Fatalf("focus after resize: pane=%d width=%d", m.activeLogPane, m.logsViewport.Width)
	}
	m = m.closeActiveLogPane()
	if m.activeLogPane != 1 || !m.logSplitRoot.isLeaf() || m.logsViewport.YOffset != 12 || m.logsViewport.Width != 98 {
		t.Fatalf("closing resized pane lost state: pane=%d viewport=%+v", m.activeLogPane, m.logsViewport)
	}
}

func TestSplitPipelinePaneShowsRelativeStartTime(t *testing.T) {
	started := time.Now().Add(-12 * time.Minute)
	m := model{
		list: []pipeline{{
			ID:        10,
			Status:    "running",
			Ref:       "main",
			StartedAt: started.Format(time.RFC3339Nano),
		}},
	}
	view := ansi.Strip(m.renderPipelinePane(logPane{Mode: modePipelines}, true, 120, 8))
	if !strings.Contains(view, "STARTED") || !strings.Contains(view, "12m ago") {
		t.Fatalf("split pipeline pane does not show relative start time: %q", view)
	}
}

func TestSplitDetailPaneShowsLastRun(t *testing.T) {
	duration := 75.0
	detail := &detail{
		Pipeline: pipeline{ID: 10},
		DisplayJobs: []uiJob{{Current: job{
			Name:       "selected-job",
			Stage:      "test",
			Status:     "success",
			FinishedAt: time.Now().Add(-2 * time.Minute).Format(time.RFC3339Nano),
			Duration:   &duration,
		}}},
	}
	m := model{detail: detail, jobsCursor: 0}

	view := m.renderDetailPane(logPane{Mode: modeDetail, Detail: detail}, true, 80, 20)
	plain := ansi.Strip(view)
	if !strings.Contains(plain, "last duration 1m 15s") || !strings.Contains(plain, "ran 2m 0s ago") {
		t.Fatalf("split detail pane does not show last-run metadata: %q", plain)
	}
}
