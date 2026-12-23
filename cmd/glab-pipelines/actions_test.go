package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func deploymentModel() model {
	return model{
		mode: modeDetail, width: 120, height: 40, detailID: 10,
		detail: &detail{
			Pipeline: pipeline{ID: 10},
			DisplayJobs: []uiJob{
				{Current: job{ID: 11, Name: "prod-api", Stage: "deploy", Status: "manual"}},
				{Current: job{ID: 12, Name: "prod-web", Stage: "deploy", Status: "manual"}},
			},
		},
	}
}

// Hold returned commands until the test chooses to deliver each response.
func sendActionInput(m *model, msg tea.Msg) tea.Cmd {
	next, cmd := m.Update(msg)
	*m = next.(model)
	return cmd
}

func typeJobText(m *model, text string) {
	for _, r := range text {
		sendActionInput(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func TestJobStartKeepsDetailRowsInPlace(t *testing.T) {
	m := deploymentModel()
	webRow := func() int {
		for i, line := range strings.Split(ansi.Strip(m.View()), "\n") {
			if strings.Contains(line, "prod-web") {
				return i
			}
		}
		t.Fatal("prod-web is missing from pipeline details")
		return -1
	}

	before := webRow()
	typeJobText(&m, "Sprod-api")
	sendActionInput(&m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd := sendActionInput(&m, actionMsg{requestID: m.nextRequestID}); cmd == nil {
		t.Fatal("successful start should refresh pipeline details")
	}
	if got := webRow(); got != before {
		t.Fatalf("prod-web moved from row %d to %d before the refresh", before, got)
	}
}

func TestBackToBackProductionDeployments(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
case "$*" in
  "api --method POST projects/:id/jobs/11/play") echo denied >&2; exit 1 ;;
  "api --method POST projects/:id/jobs/12/play") exit 0 ;;
  *) echo "unexpected request $*" >&2; exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "glab"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	m := deploymentModel()
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	typeJobText(&m, "Sprod-api")
	first := sendActionInput(&m, enter)
	if first == nil || m.mode != modeDetail {
		t.Fatal("first deployment was not submitted")
	}
	sendActionInput(&m, tea.KeyMsg{Type: tea.KeyDown})
	typeJobText(&m, "Sprod-web")
	second := sendActionInput(&m, enter)
	if second == nil || m.mode != modeDetail || len(m.actionsInFlight) != 2 {
		t.Fatal("could not submit second deployment before first replied")
	}
	if got := strings.Count(ansi.Strip(m.View()), "sending"); got != 2 {
		t.Fatalf("pending indicators = %d, want 2", got)
	}

	reply := second()
	if sendActionInput(&m, reply) == nil || !m.jobActionInFlight(11) || m.jobActionInFlight(12) {
		t.Fatal("second response should refresh details and release only the second job")
	}
	firstReply := first()
	sendActionInput(&m, firstReply)
	if len(m.actionsInFlight) != 0 || !strings.Contains(m.jobActionErrors[11], "denied") {
		t.Fatalf("late failure was lost: %v", m.jobActionErrors)
	}
	sendActionInput(&m, detailMsg{pid: 10, requestID: m.detailRequests[10], pollID: m.detailPolls[10], detail: *m.detail})
	if view := ansi.Strip(m.View()); !strings.Contains(view, "denied") || strings.Contains(view, "sending") {
		t.Fatalf("unexpected result after refresh: %s", view)
	}

	sendActionInput(&m, tea.KeyMsg{Type: tea.KeyUp})
	typeJobText(&m, "Sprod-api")
	if sendActionInput(&m, enter) == nil || m.jobActionErrors[11] != "" {
		t.Fatal("retry did not clear the previous error")
	}
	sendActionInput(&m, firstReply)
	if !m.jobActionInFlight(11) || m.jobActionErrors[11] != "" {
		t.Fatal("stale response affected the new request")
	}
}

func TestActionReplyDuringConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{{"success", nil}, {"failure", errors.New("denied")}} {
		t.Run(tc.name, func(t *testing.T) {
			m := deploymentModel()
			enter := tea.KeyMsg{Type: tea.KeyEnter}
			typeJobText(&m, "Sprod-api")
			sendActionInput(&m, enter)
			id := m.nextRequestID
			sendActionInput(&m, tea.KeyMsg{Type: tea.KeyDown})
			typeJobText(&m, "Sprod-api")
			if sendActionInput(&m, enter) != nil || m.confirmError == "" {
				t.Fatal("second job accepted the first job's name")
			}
			typeJobText(&m, "prod-")
			sendActionInput(&m, actionMsg{requestID: id, err: tc.err})
			if m.mode != modeConfirm || m.pending == nil || m.pending.Job.ID != 12 || m.confirmText != "prod-" ||
				!strings.Contains(ansi.Strip(m.View()), "confirmation did not match") {
				t.Fatal("background reply disrupted production confirmation")
			}
			typeJobText(&m, "web")
			if sendActionInput(&m, enter) == nil || !m.jobActionInFlight(12) || m.confirmError != "" {
				t.Fatal("could not finish the second confirmation")
			}
		})
	}
}

func TestJobsListAllowsDistinctActionsOnly(t *testing.T) {
	m := deploymentModel()
	m.mode = modeJobs
	m.detail.DisplayJobs[0].Current.Name = "staging-api"
	m.detail.DisplayJobs[1].Current.Name = "staging-web"
	typeJobText(&m, "sy")
	typeJobText(&m, "s")
	if m.mode != modeJobs || m.pending != nil || !strings.Contains(m.message, "already in progress") {
		t.Fatal("duplicate job was not blocked")
	}
	sendActionInput(&m, tea.KeyMsg{Type: tea.KeyDown})
	typeJobText(&m, "sy")
	if m.mode != modeJobs || len(m.actionsInFlight) != 2 || strings.Count(ansi.Strip(m.View()), "sending") != 2 {
		t.Fatal("jobs list did not submit and show both actions")
	}
}

func TestActionConflicts(t *testing.T) {
	first := pendingAction{PipelineID: 10, Job: job{ID: 11}, Endpoint: "play"}
	second := pendingAction{PipelineID: 10, Job: job{ID: 12}, Endpoint: "cancel"}
	rerun := pendingAction{PipelineID: 10, Job: job{ID: 11}, Endpoint: "rerun"}
	cancel := pendingAction{PipelineID: 10, Target: actionTargetPipeline, Endpoint: "cancel"}
	other := pendingAction{PipelineID: 20, Target: actionTargetPipeline, Endpoint: "cancel"}
	for _, tc := range []struct {
		name         string
		provider     ciProvider
		active, next pendingAction
		blocked      bool
	}{
		{"duplicate job", providerGitLab, first, first, true},
		{"cancel different job", providerGitLab, first, second, false},
		{"cancel active pipeline", providerGitLab, first, cancel, true},
		{"start during cancel", providerGitLab, cancel, first, true},
		{"cancel unrelated pipeline", providerGitLab, first, other, false},
		{"cancel workflow from job", providerGitHub, rerun, second, true},
		{"rerun during workflow cancel", providerGitHub, second, rerun, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := model{provider: tc.provider, mode: modeJobs, actionsInFlight: map[int]pendingAction{1: tc.active}}
			m = m.openConfirmation(tc.next)
			if (m.pending == nil) != tc.blocked {
				t.Fatalf("blocked = %v, want %v", m.pending == nil, tc.blocked)
			}
		})
	}
}
