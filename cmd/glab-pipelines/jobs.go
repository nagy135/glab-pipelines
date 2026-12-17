package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
)

func (a pendingAction) affectsPipeline(provider ciProvider) bool {
	// GitHub cancels the entire workflow run even from a job row.
	return a.Target == actionTargetPipeline || (provider == providerGitHub && a.Endpoint == "cancel")
}

func (a pendingAction) requiresJobName() bool {
	return a.Endpoint == "play" && strings.Contains(strings.ToLower(a.Job.Name), "prod")
}

func resolveAction(provider ciProvider, key string, j job) (pendingAction, bool) {
	if key == "s" {
		if provider == providerGitHub {
			switch j.Status {
			case "failed", "success", "canceled", "cancelled", "neutral", "skipped":
				return pendingAction{Job: j, Endpoint: "rerun", Verb: "Rerun"}, true
			}
			return pendingAction{}, false
		}
		switch j.Status {
		case "manual":
			return pendingAction{Job: j, Endpoint: "play", Verb: "Play"}, true
		case "failed", "success", "canceled", "cancelled":
			return pendingAction{Job: j, Endpoint: "retry", Verb: "Retry"}, true
		}
	}
	if key == "c" {
		switch j.Status {
		case "running", "pending", "created", "preparing", "waiting_for_resource":
			return pendingAction{Job: j, Endpoint: "cancel", Verb: "Cancel"}, true
		}
	}
	return pendingAction{}, false
}

func resolvePipelineAction(key string, p pipeline) (pendingAction, bool) {
	if key != "c" {
		return pendingAction{}, false
	}
	switch p.Status {
	case "running", "pending", "created", "preparing", "waiting_for_resource", "waiting_for_callback", "manual", "scheduled":
		return pendingAction{
			Target:     actionTargetPipeline,
			Pipeline:   p,
			PipelineID: p.ID,
			Endpoint:   "cancel",
			Verb:       "Cancel",
		}, true
	}
	return pendingAction{}, false
}

func availableKeys(j job) string {
	return availableKeysForProvider(providerGitLab, j)
}

func availableKeysForProvider(provider ciProvider, j job) string {
	var keys []string
	if provider == providerGitHub {
		switch j.Status {
		case "failed", "success", "canceled", "cancelled", "neutral", "skipped":
			keys = append(keys, "s:rerun")
		}
	} else {
		switch j.Status {
		case "manual":
			keys = append(keys, "s:play")
		case "failed", "success", "canceled", "cancelled":
			keys = append(keys, "s:retry")
		}
	}
	switch j.Status {
	case "running", "pending", "created", "preparing", "waiting_for_resource":
		keys = append(keys, "c:cancel")
	}
	if len(keys) == 0 {
		return "-"
	}
	return strings.Join(keys, " ")
}

func buildDisplayJobs(jobs []job) []uiJob {
	byKey := map[string]int{}
	var rows []uiJob
	for _, j := range jobs {
		key := j.Stage + "\x00" + j.Name
		idx, ok := byKey[key]
		if !ok {
			byKey[key] = len(rows)
			rows = append(rows, uiJob{Current: j})
			continue
		}

		row := rows[idx]
		switch {
		case !j.Retried && (row.Current.Retried || j.ID > row.Current.ID):
			row.Previous = betterPrevious(row.Previous, row.Current)
			row.Current = j
		case j.Status == "manual" && j.ID > row.Current.ID:
			row.Previous = betterPrevious(row.Previous, row.Current)
			row.Current = j
		default:
			row.Previous = betterPrevious(row.Previous, j)
		}
		rows[idx] = row
	}
	for _, j := range jobs {
		idx := byKey[j.Stage+"\x00"+j.Name]
		if j.ID == rows[idx].Current.ID || !isAttempt(j) {
			continue
		}
		rows[idx].Attempts = append(rows[idx].Attempts, j)
	}
	for i := range rows {
		if len(rows[i].Attempts) == 0 {
			continue
		}
		older := rows[i].Attempts
		sort.SliceStable(older, func(a, b int) bool { return older[a].ID > older[b].ID })
		rows[i].Attempts = append([]job{rows[i].Current}, older...)
	}
	return rows
}

func isAttempt(j job) bool {
	return !(j.Status == "manual" && !jobHasRun(j)) && j.Status != "created"
}

// attemptRow returns the row as it looks when attempt idx (0 = newest) is
// selected. Older attempts are shown as plain jobs.
func attemptRow(row uiJob, idx int) uiJob {
	if idx <= 0 || idx >= len(row.Attempts) {
		return row
	}
	return uiJob{Current: row.Attempts[idx], Attempts: row.Attempts}
}

func renderAttemptHeader(row uiJob, idx int) string {
	n := len(row.Attempts)
	if n < 2 {
		return ""
	}
	idx = min(max(idx, 0), n-1)
	newer, older := dimStyle, dimStyle
	if idx > 0 {
		newer = cyanStyle.Bold(true)
	}
	if idx < n-1 {
		older = cyanStyle.Bold(true)
	}
	label := fmt.Sprintf("run %d/%d", n-idx, n)
	if idx == 0 {
		label += " latest"
	} else {
		label += " older"
	}
	return newer.Render("‹") + " " + metaStyle.Render(label) + " " + older.Render("›")
}

func betterPrevious(existing *job, candidate job) *job {
	if (candidate.Status == "manual" && !jobHasRun(candidate)) || candidate.Status == "created" {
		return existing
	}
	if existing == nil || candidate.ID > existing.ID {
		c := candidate
		return &c
	}
	return existing
}

func jobHasRun(j job) bool {
	return j.StartedAt != "" || j.FinishedAt != "" || j.Duration != nil
}

func shouldAutoRefreshLogs(j *job) bool {
	return j != nil && j.Status == "running"
}

func supportsInlineLogs(j job) bool {
	return j.Status == "running" || j.Status == "failed"
}

func jobSoundForTransition(previous, current string) (jobSound, bool) {
	if previous == "" || previous == current || isSoundTerminalStatus(previous) {
		return 0, false
	}
	switch current {
	case "success":
		return jobSoundSuccess, true
	case "failed":
		return jobSoundFailure, true
	default:
		return 0, false
	}
}

func isSoundTerminalStatus(status string) bool {
	return status == "success" || status == "failed"
}

func (m model) observeJobStatuses(jobs []job) (model, []jobSound) {
	if m.jobStatuses == nil {
		m.jobStatuses = make(map[int64]string)
	}
	var sounds []jobSound
	for _, j := range jobs {
		previous := m.jobStatuses[j.ID]
		if isSoundTerminalStatus(previous) {
			continue
		}
		if sound, ok := jobSoundForTransition(previous, j.Status); ok {
			sounds = append(sounds, sound)
		}
		m.jobStatuses[j.ID] = j.Status
	}
	return m, sounds
}

func augmentPreviousRuns(rows []uiJob, history []job, p pipeline) {
	for i := range rows {
		if rows[i].Current.Status != "manual" {
			continue
		}
		for _, candidate := range history {
			if candidate.ID == rows[i].Current.ID || candidate.Name != rows[i].Current.Name || candidate.Stage != rows[i].Current.Stage || !samePipelineJob(candidate, p) {
				continue
			}
			rows[i].Previous = betterPrevious(rows[i].Previous, candidate)
		}
	}
}

func logTarget(row uiJob) job {
	if row.Current.Status == "manual" && row.Previous != nil {
		return *row.Previous
	}
	return row.Current
}

func renderJobLastRun(row uiJob, now time.Time) string {
	last := row.Current
	if row.Previous != nil && last.FinishedAt == "" {
		last = *row.Previous
	}
	parts := make([]string, 0, 2)
	if last.Duration != nil {
		parts = append(parts, "last duration "+formatPipelineDuration(last.Duration))
	}
	if ran := detailedTimeAgo(last.FinishedAt, now); ran != "" {
		parts = append(parts, "ran "+ran)
	}
	return strings.Join(parts, "   ")
}

func detailedTimeAgo(value string, now time.Time) string {
	finished, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return ""
	}
	elapsed := now.Sub(finished)
	if elapsed < 0 {
		elapsed = 0
	}
	seconds := elapsed.Seconds()
	return formatPipelineDuration(&seconds) + " ago"
}

func renderJobProgress(j job, typical float64, now time.Time, width int) string {
	if j.Status != "running" || j.StartedAt == "" || typical <= 0 || width <= 0 {
		return ""
	}
	started, err := time.Parse(time.RFC3339Nano, j.StartedAt)
	if err != nil {
		return ""
	}
	elapsed := now.Sub(started).Seconds()
	if elapsed < 0 {
		elapsed = 0
	}
	barWidth := min(24, max(8, width-30))
	bar := progress.New(progress.WithWidth(barWidth), progress.WithSolidFill(string(statusCyanColor)))
	bar.EmptyColor = string(statusMutedColor)
	elapsedSeconds := elapsed
	return bar.ViewAs(elapsed/typical) + "  " + dimStyle.Render(formatDuration(&elapsedSeconds)+" / usually "+formatDuration(&typical))
}

func combinedStatus(row uiJob) string {
	if row.Current.Status == "manual" && row.Previous != nil {
		return previousStatus(*row.Previous) + " + manual"
	}
	return row.Current.Status
}

func previousStatus(j job) string {
	if j.Status == "manual" && jobHasRun(j) {
		return "ran"
	}
	return j.Status
}

func combinedStatusText(row uiJob) string {
	status := combinedStatus(row)
	if strings.Contains(status, " + ") {
		parts := strings.Split(status, " + ")
		for i, part := range parts {
			parts[i] = stripStatus(part)
		}
		return strings.Join(parts, "+")
	}
	return stripStatus(status)
}

func (m model) jobActionInFlight(id int64) bool {
	for _, action := range m.actionsInFlight {
		if action.Target == actionTargetJob && action.Job.ID == id {
			return true
		}
	}
	return false
}

func (m model) renderJobStatus(row uiJob) string {
	if m.jobActionInFlight(row.Current.ID) {
		return m.activityIndicator() + " sending"
	}
	if row.Current.Status == "manual" && row.Previous != nil {
		prev := previousStatus(*row.Previous)
		return statusStyle(prev).Render(prev) + dimStyle.Render(" + ") + statusStyle("manual").Render("manual")
	}
	return statusStyle(row.Current.Status).Render(row.Current.Status)
}

func (m model) renderJobActionError(id int64) string {
	if message := m.jobActionErrors[id]; message != "" {
		return redStyle.Render(message) + "\n"
	}
	return ""
}

func colorCombinedStatusInLine(line string, row uiJob) string {
	if row.Current.Status == "manual" && row.Previous != nil {
		prev := previousStatus(*row.Previous)
		needle := stripStatus(prev) + "+" + stripStatus("manual")
		repl := statusStyle(prev).Render(stripStatus(prev)) + dimStyle.Render("+") + statusStyle("manual").Render(stripStatus("manual"))
		return strings.Replace(line, needle, repl, 1)
	}
	return colorStatusInLine(line, row.Current.Status)
}

func colorCombinedStatusInSelectedLine(line string, row uiJob) string {
	if row.Current.Status == "manual" && row.Previous != nil {
		prev := previousStatus(*row.Previous)
		needle := stripStatus(prev) + "+" + stripStatus("manual")
		repl := selectedStatusStyle(prev).Render(stripStatus(prev)) + dimStyle.Render("+") + selectedStatusStyle("manual").Render(stripStatus("manual"))
		return strings.Replace(line, needle, repl, 1)
	}
	return colorStatusInSelectedLine(line, row.Current.Status)
}

func orderedDisplayStages(jobs []uiJob) []string {
	seen := map[string]bool{}
	var stages []string
	for _, j := range jobs {
		if seen[j.Current.Stage] {
			continue
		}
		seen[j.Current.Stage] = true
		stages = append(stages, j.Current.Stage)
	}
	return stages
}

func detailJobOrder(jobs []uiJob) []int {
	stages := orderedDisplayStages(jobs)
	order := make([]int, 0, len(jobs))
	for _, stage := range stages {
		for i, job := range jobs {
			if job.Current.Stage == stage {
				order = append(order, i)
			}
		}
	}
	return order
}

func moveDetailJobCursor(cursor int, jobs []uiJob, delta int) int {
	order := detailJobOrder(jobs)
	if len(order) == 0 {
		return 0
	}
	pos := 0
	for i, idx := range order {
		if idx == cursor {
			pos = i
			break
		}
	}
	pos = (pos + delta) % len(order)
	if pos < 0 {
		pos += len(order)
	}
	return order[pos]
}
