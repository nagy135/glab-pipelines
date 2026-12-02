package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func retriedTestJobs() []job {
	return []job{
		{ID: 10, Name: "test", Stage: "test", Status: "failed", Retried: true, FinishedAt: "2026-12-02T10:00:00Z"},
		{ID: 30, Name: "test", Stage: "test", Status: "running"},
		{ID: 20, Name: "test", Stage: "test", Status: "failed", Retried: true, FinishedAt: "2026-12-02T10:20:00Z"},
		{ID: 40, Name: "lint", Stage: "test", Status: "success"},
	}
}

func TestBuildDisplayJobsListsAttemptsNewestFirst(t *testing.T) {
	rows := buildDisplayJobs(retriedTestJobs())
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	var ids []int64
	for _, attempt := range rows[0].Attempts {
		ids = append(ids, attempt.ID)
	}
	if len(ids) != 3 || ids[0] != 30 || ids[1] != 20 || ids[2] != 10 {
		t.Fatalf("attempt IDs = %v, want [30 20 10]", ids)
	}
	if len(rows[1].Attempts) != 0 {
		t.Fatalf("single-run job has attempts %v", rows[1].Attempts)
	}
}

func TestBuildDisplayJobsSkipsUnstartedAttempts(t *testing.T) {
	rows := buildDisplayJobs([]job{
		{ID: 1, Name: "deploy", Stage: "deploy", Status: "created", Retried: true},
		{ID: 2, Name: "deploy", Stage: "deploy", Status: "pending"},
	})
	if len(rows[0].Attempts) != 0 {
		t.Fatalf("attempts = %v, want none", rows[0].Attempts)
	}
}

func attemptTestModel() model {
	return model{
		mode:     modeDetail,
		width:    120,
		detailID: 7,
		detail: &detail{
			Pipeline:    pipeline{ID: 7, Status: "running"},
			DisplayJobs: buildDisplayJobs(retriedTestJobs()),
		},
	}
}

func pressDetailKey(t *testing.T, m model, key tea.KeyMsg) model {
	t.Helper()
	updated, _ := m.handleDetailKey(key)
	return updated.(model)
}

func TestArrowKeysSwitchBetweenRuns(t *testing.T) {
	m := attemptTestModel()
	right := tea.KeyMsg{Type: tea.KeyRight}
	left := tea.KeyMsg{Type: tea.KeyLeft}

	m = pressDetailKey(t, m, right)
	if got := m.viewRow(m.detail.DisplayJobs[0]).Current.ID; got != 20 {
		t.Fatalf("after right selected job %d, want 20", got)
	}
	m = pressDetailKey(t, pressDetailKey(t, m, right), right)
	if got := m.viewRow(m.detail.DisplayJobs[0]).Current.ID; got != 10 {
		t.Fatalf("right past oldest selected job %d, want 10", got)
	}
	if m.horizontalOffset != 0 {
		t.Fatalf("arrow keys scrolled horizontally to %d", m.horizontalOffset)
	}
	if got := logTarget(m.viewRow(m.detail.DisplayJobs[0])).ID; got != 10 {
		t.Fatalf("log target = %d, want 10", got)
	}
	m = pressDetailKey(t, pressDetailKey(t, pressDetailKey(t, m, left), left), left)
	if got := m.viewRow(m.detail.DisplayJobs[0]).Current.ID; got != 30 {
		t.Fatalf("left back to newest selected job %d, want 30", got)
	}
}

func TestArrowKeysScrollWhenJobHasOneRun(t *testing.T) {
	m := attemptTestModel()
	m.jobsCursor = 1
	m = pressDetailKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	if m.horizontalOffset == 0 {
		t.Fatal("right did not scroll horizontally for a single-run job")
	}
	if len(m.jobAttempts) != 0 {
		t.Fatalf("attempt selection changed: %v", m.jobAttempts)
	}
}

func TestNewRunResetsSelectionToLatest(t *testing.T) {
	m := attemptTestModel()
	m = pressDetailKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	if got := m.viewRow(m.detail.DisplayJobs[0]).Current.ID; got != 20 {
		t.Fatalf("selected job %d, want 20", got)
	}
	jobs := retriedTestJobs()
	jobs[1].Status = "failed"
	jobs[1].Retried = true
	jobs = append(jobs, job{ID: 50, Name: "test", Stage: "test", Status: "pending"})
	m.detail.DisplayJobs = buildDisplayJobs(jobs)
	if got := m.viewRow(m.detail.DisplayJobs[0]).Current.ID; got != 50 {
		t.Fatalf("after retry selected job %d, want newest 50", got)
	}
}

func TestDetailViewShowsRunHeaderAndSelectedRun(t *testing.T) {
	m := attemptTestModel()
	view := ansi.Strip(m.viewDetail())
	if !strings.Contains(view, "run 3/3 latest") {
		t.Fatalf("detail view lacks latest run header: %q", view)
	}
	if !strings.Contains(view, "left/right") || !strings.Contains(view, "runs") {
		t.Fatalf("hint bar does not advertise run switching: %q", view)
	}
	if strings.Count(view, "‹") != 1 {
		t.Fatalf("single-run job rendered a run header: %q", view)
	}

	m = pressDetailKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	view = ansi.Strip(m.viewDetail())
	if !strings.Contains(view, "run 2/3 older") {
		t.Fatalf("detail view lacks older run header: %q", view)
	}
	if !strings.Contains(view, "failed") {
		t.Fatalf("older run status not shown: %q", view)
	}
}

func TestSwitchingRunRequestsItsInlineLogs(t *testing.T) {
	m := attemptTestModel()
	m.showInlineLogs = true
	updated, cmd := m.handleDetailKey(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(model)
	if cmd == nil || !m.inlineLogsLoading[20] {
		t.Fatalf("older run inline logs not requested: loading=%v", m.inlineLogsLoading)
	}
	m.inlineLogs = map[int64]inlineLogSnippet{20: {Lines: []string{"exit code 1"}, Status: "failed"}}
	if view := ansi.Strip(m.viewDetail()); !strings.Contains(view, "exit code 1") {
		t.Fatalf("older run inline logs not rendered: %q", view)
	}
}

func TestJobURLKeyOpensSelectedRun(t *testing.T) {
	m := attemptTestModel()
	m.detail.DisplayJobs[0].Attempts[1].WebURL = "https://gitlab.example.com/jobs/20"
	m = pressDetailKey(t, m, tea.KeyMsg{Type: tea.KeyRight})
	updated, cmd := m.handleDetailKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	if cmd == nil || updated.(model).message != "" {
		t.Fatalf("u did not open the selected run's URL: message=%q", updated.(model).message)
	}
}
