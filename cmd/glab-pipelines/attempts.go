package main

import tea "github.com/charmbracelet/bubbletea"

// attemptIndex returns which run of row is selected, 0 being the newest.
// Selections are keyed by the newest run's job ID, so a new retry resets the
// row back to its latest run.
func (m model) attemptIndex(row uiJob) int {
	if len(row.Attempts) < 2 {
		return 0
	}
	selected, ok := m.jobAttempts[row.Attempts[0].ID]
	if !ok {
		return 0
	}
	for i, attempt := range row.Attempts {
		if attempt.ID == selected {
			return i
		}
	}
	return 0
}

// viewRow returns row as currently displayed, with the selected run in place
// of the newest one.
func (m model) viewRow(row uiJob) uiJob {
	return attemptRow(row, m.attemptIndex(row))
}

func (m model) selectedRowHasAttempts() bool {
	return m.detail != nil && m.jobsCursor >= 0 && m.jobsCursor < len(m.detail.DisplayJobs) && len(m.detail.DisplayJobs[m.jobsCursor].Attempts) > 1
}

// shiftAttempt moves the selected job to an older (delta > 0) or newer
// (delta < 0) run.
func (m model) shiftAttempt(delta int) (model, tea.Cmd) {
	if !m.selectedRowHasAttempts() {
		return m, nil
	}
	row := m.detail.DisplayJobs[m.jobsCursor]
	idx := min(max(m.attemptIndex(row)+delta, 0), len(row.Attempts)-1)
	jobAttempts := make(map[int64]int64, len(m.jobAttempts)+1)
	for latest, selected := range m.jobAttempts {
		jobAttempts[latest] = selected
	}
	if idx == 0 {
		delete(jobAttempts, row.Attempts[0].ID)
	} else {
		jobAttempts[row.Attempts[0].ID] = row.Attempts[idx].ID
	}
	m.jobAttempts = jobAttempts
	if !m.showInlineLogs {
		return m, nil
	}
	return m.requestInlineLogs([]uiJob{row})
}

func (m model) detailArrowHint() string {
	if m.selectedRowHasAttempts() {
		return "runs"
	}
	return "h-scroll"
}
