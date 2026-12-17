package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
)

func (m model) View() string {
	switch m.mode {
	case modePipelines:
		return m.fillScreen(m.viewPipelines())
	case modeDetail:
		return m.fillScreen(m.viewDetail())
	case modeJobs:
		return m.fillScreen(m.viewJobs())
	case modeConfirm:
		return m.fillScreen(m.viewConfirm())
	case modeLogs:
		return m.fillScreen(m.viewLogs())
	case modeCode:
		return m.fillScreen(m.viewCode())
	case modeTheme:
		return m.fillScreen(m.viewTheme())
	case modeRefresh:
		return m.fillScreen(m.viewRefresh())
	case modeLimit:
		return m.fillScreen(m.viewLimit())
	}
	return ""
}

func (m model) viewLimit() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	height := m.height
	if height <= 0 {
		height = 24
	}
	contentWidth := max(28, min(44, width-10))

	var b strings.Builder
	b.WriteString(boldStyle.Render("Pipeline limit") + " " + metaPill("current", fmt.Sprintf("%d", m.limit)) + "\n")
	b.WriteString(hintBar(keyHint("j/k", "move"), keyHint("enter", "apply"), keyHint("q", "back")) + "\n\n")
	for i, option := range limitOptions {
		mark := " "
		if option.Value == m.limit {
			mark = "*"
		}
		line := fmt.Sprintf("%s %-8d %s", mark, option.Value, option.Description)
		if i == m.limitCursor {
			b.WriteString(selectedStyle.Render(line) + "\n")
		} else {
			b.WriteString(line + "\n")
		}
	}

	panel := lipgloss.NewStyle().
		Width(contentWidth).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(paneBorderActiveColor).
		Render(strings.TrimRight(b.String(), "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, panel)
}

func (m model) viewRefresh() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	height := m.height
	if height <= 0 {
		height = 24
	}
	contentWidth := max(28, min(44, width-10))

	var b strings.Builder
	b.WriteString(boldStyle.Render("Refetch interval") + " " + metaPill("current", m.refresh.String()) + "\n")
	b.WriteString(hintBar(keyHint("j/k", "move"), keyHint("enter", "apply"), keyHint("q", "back")) + "\n\n")
	for i, option := range refreshOptions {
		mark := " "
		if option.Duration == m.refresh {
			mark = "*"
		}
		line := fmt.Sprintf("%s %-8s %s", mark, option.Duration, option.Description)
		if i == m.refreshCursor {
			b.WriteString(selectedStyle.Render(line) + "\n")
		} else {
			b.WriteString(line + "\n")
		}
	}

	panel := lipgloss.NewStyle().
		Width(contentWidth).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(paneBorderActiveColor).
		Render(strings.TrimRight(b.String(), "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, panel)
}

func (m model) headerLine(line string) string {
	if m.width <= 0 {
		return line
	}
	width := lipgloss.Width(line)
	if width >= m.width {
		return line
	}
	return line + strings.Repeat(" ", m.width-width)
}

func (m model) topKeyBar() string {
	hints := m.topKeyHints()
	if len(hints) == 0 {
		return ""
	}
	hints = append([]string{keyHint("W", "wrap keys")}, hints...)
	if !m.wrapKeybindings || m.width <= 0 {
		return m.headerLine(hintBar(hints...))
	}

	var bar strings.Builder
	rowWidth := 0
	for _, hint := range hints {
		width := ansi.StringWidth(hint)
		if rowWidth > 0 {
			if rowWidth+1+width > m.width {
				bar.WriteByte('\n')
				rowWidth = 0
			} else {
				bar.WriteByte(' ')
				rowWidth++
			}
		}
		if width > m.width {
			hint = ansi.Hardwrap(hint, m.width, true)
			width = ansi.StringWidth(hint[strings.LastIndexByte(hint, '\n')+1:])
		}
		bar.WriteString(hint)
		rowWidth += width
	}
	return bar.String()
}

func (m model) topKeyHints() []string {
	switch m.mode {
	case modePipelines:
		filterHint := "show all"
		if m.status == "all" {
			filterHint = "show " + m.previousPipelineFilter()
		}
		return []string{
			keyHint("a", filterHint), keyHint("j/k", "move"), keyHint("ctrl+npfb", "scroll"),
			keyHint("left/right", "h-scroll"), keyHint("w", "wrap"), keyHint("enter", "details"),
			keyHint("c", "cancel"), keyHint("s/v", "split"), keyHint("ctrl+hjkl", "focus"),
			keyHint("cmd+shift+hjkl", "resize"), keyHint("x", "close"), keyHint("o", "only"),
			keyHint("t", "theme"), keyHint("b", "border"), keyHint("r", "refresh"),
			keyHint("R", "interval"), keyHint("L", "limit"), keyHint("q", "close/quit"),
		}
	case modeDetail:
		startHint, cancelHint := m.jobActionHints()
		inlineHint := "show inline"
		if m.showInlineLogs {
			inlineHint = "hide inline"
		}
		return []string{
			keyHint("j/k", "jobs"), keyHint("ctrl+npfb", "scroll"), keyHint("left/right", m.detailArrowHint()),
			keyHint("w", "wrap"), keyHint("s/v", "split"), keyHint("ctrl+hjkl", "focus"),
			keyHint("cmd+shift+hjkl", "resize"), keyHint("x", "close"), keyHint("o", "only"),
			keyHint("t", "theme"), keyHint("b", "border"), keyHint("l", "logs"), keyHint("C", "code"),
			keyHint("u", "web"), keyHint("L", inlineHint), keyHint("S", startHint), keyHint("c", cancelHint),
			keyHint("r", "refresh"), keyHint("R", "interval"), keyHint("q", "close"), keyHint("esc", "back"),
		}
	case modeJobs:
		startHint, cancelHint := m.jobActionHints()
		return []string{
			keyHint("j/k", "move"), keyHint("ctrl+npfb", "scroll"), keyHint("left/right", "h-scroll"),
			keyHint("w", "wrap"), keyHint("s", startHint), keyHint("c", cancelHint), keyHint("l", "logs"),
			keyHint("C", "code"), keyHint("u", "web"), keyHint("t", "theme"), keyHint("b", "border"),
			keyHint("r", "refresh"), keyHint("R", "interval"), keyHint("q", "back"),
		}
	case modeLogs, modeCode:
		nextHint := keyHint("n/N", "match")
		if m.mode == modeLogs && !m.logSearchActive {
			nextHint = keyHint("n", "next job")
		}
		return []string{
			keyHint("j/k", "scroll"), keyHint("ctrl+npfb", "scroll"), keyHint("left/right", "h-scroll"),
			keyHint("w", "wrap"), keyHint("#", "lines"), keyHint("s/v", "split"), keyHint("ctrl+hjkl", "focus"),
			keyHint("cmd+shift+hjkl", "resize"), keyHint("x", "close"), keyHint("o", "only"),
			keyHint("/", "search"), keyHint("t", "theme"), keyHint("b", "border"), nextHint,
			keyHint("r", "reload"), keyHint("q", "close"), keyHint("esc", "back"),
		}
	}
	return nil
}

func (m model) viewTheme() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	height := m.height
	if height <= 0 {
		height = 24
	}
	panelWidth := min(68, max(36, width-6))
	contentWidth := max(1, panelWidth-4)
	listRows := min(len(themeOptions), max(3, height-8))
	start := m.themeCursor - listRows/2
	if start < 0 {
		start = 0
	}
	if start+listRows > len(themeOptions) {
		start = max(0, len(themeOptions)-listRows)
	}
	end := min(len(themeOptions), start+listRows)

	var b strings.Builder
	b.WriteString(m.headerLine(boldStyle.Render("Theme")+" "+metaPill("current", m.themeName)) + "\n")
	b.WriteString(m.headerLine(hintBar(keyHint("j/k", "move"), keyHint("enter", "apply"), keyHint("q", "back"))) + "\n")
	if m.message != "" {
		b.WriteString(yellowStyle.Render(m.message) + "\n")
	}
	if start > 0 {
		b.WriteString(dimStyle.Render(truncate("...", contentWidth)) + "\n")
	}
	for i := start; i < end; i++ {
		theme := themeOptions[i]
		mark := " "
		if theme.Name == m.themeName {
			mark = "*"
		}
		line := fmt.Sprintf("%s %-18s %s", mark, theme.Name, theme.Description)
		line = truncate(line, contentWidth)
		if i == m.themeCursor {
			b.WriteString(selectedStyle.Render(line) + "\n")
		} else {
			b.WriteString(line + "\n")
		}
	}
	if end < len(themeOptions) {
		b.WriteString(dimStyle.Render(truncate("...", contentWidth)) + "\n")
	}

	panel := lipgloss.NewStyle().
		Width(contentWidth).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(paneBorderActiveColor).
		Render(strings.TrimRight(b.String(), "\n"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, panel)
}

func (m model) viewPipelines() string {
	var b strings.Builder
	label := m.status
	if label == "all" {
		label = "all (including finished)"
	}
	b.WriteString(m.headerLine(breadcrumbs("Pipelines")+" "+metaPill("provider", m.provider.name())+" "+metaPill("status", label)+" "+metaPill("limit", fmt.Sprintf("%d", m.limit))) + "\n")
	if m.repo != "" {
		b.WriteString(m.headerLine(metaPill("repo", m.repo)) + "\n")
	}
	b.WriteString(m.topKeyBar() + "\n")
	if len(m.logPanes) > 1 {
		b.WriteString(m.viewLogSplits())
		return b.String()
	}
	var body strings.Builder
	if m.message != "" {
		body.WriteString(yellowStyle.Render(m.message) + "\n")
	}
	if m.loadingList && len(m.list) == 0 {
		body.WriteString(dimStyle.Render("loading pipelines...") + "\n")
		b.WriteString(m.renderSinglePane(body.String()))
		return b.String()
	}
	if len(m.list) == 0 {
		body.WriteString(yellowStyle.Render("no pipelines found") + "\n")
		b.WriteString(m.renderSinglePane(body.String()))
		return b.String()
	}
	body.WriteString(dimStyle.Render(fmt.Sprintf("%-10s %-16s %-24s %-10s %-14s %-12s %-11s %-24s %s", "ID", "STATUS", "REF", "SHA", "SOURCE", "STARTED", "DURATION", "AUTHOR", "TITLE")) + "\n")
	now := time.Now()
	for i, p := range m.list {
		sha := p.SHA
		if len(sha) > 8 {
			sha = sha[:8]
		}
		line := fmt.Sprintf("%-10s %-16s %-24s %-10s %-14s %-12s %-11s %-24s %s", fmt.Sprintf("#%d", p.ID), stripStatus(p.Status), truncate(p.Ref, 24), sha, truncate(p.Source, 14), timeAgo(p.StartedAt, now), formatPipelineDuration(p.Duration), truncate(p.Commit.AuthorName, 24), truncate(p.CommitTitle, 72))
		if i == m.listCursor {
			line = colorStatusInSelectedLine(line, p.Status)
			body.WriteString(selectedStyle.Render(line) + "\n")
		} else {
			line = colorStatusInLine(line, p.Status)
			body.WriteString(line + "\n")
		}
	}
	b.WriteString(m.renderSinglePane(body.String()))
	return b.String()
}

func (m model) viewDetail() string {
	var b strings.Builder
	title := breadcrumbs("Pipelines", fmt.Sprintf("Pipeline #%d", m.detailID)) + " " + metaPill("refresh", m.refresh.String())
	if m.showInlineLogs {
		title += " " + metaPill("inline logs", "on")
	}
	b.WriteString(m.headerLine(title) + "\n")
	b.WriteString(m.topKeyBar() + "\n")
	if len(m.logPanes) > 1 {
		b.WriteString(m.viewLogSplits())
		return b.String()
	}
	var body strings.Builder
	if m.message != "" {
		body.WriteString(yellowStyle.Render(m.message) + "\n")
	}
	if m.detail == nil {
		body.WriteString(dimStyle.Render(fmt.Sprintf("loading pipeline #%d...", m.detailID)) + "\n")
		b.WriteString(m.renderSinglePane(body.String()))
		return b.String()
	}
	p := m.detail.Pipeline
	fmt.Fprintf(&body, "%s  %s\n", boldStyle.Render(fmt.Sprintf("Pipeline #%d", p.ID)), statusStyle(p.Status).Render(p.Status))
	if p.CommitTitle != "" {
		fmt.Fprintf(&body, "%s %s\n", dimStyle.Render("title"), boldStyle.Render(truncate(p.CommitTitle, max(1, m.width-10))))
	}
	branchMeta := fmt.Sprintf("  %s %s   %s %s", dimStyle.Render("@"), shortSHA(p.SHA), dimStyle.Render("created"), shortTime(p.CreatedAt))
	body.WriteString(lipgloss.JoinHorizontal(lipgloss.Center, dimStyle.Render("branch")+" ", branchBadge(p.Ref, max(5, m.width-42)), branchMeta) + "\n")
	body.WriteString(mutedStyle.Render(p.WebURL) + "\n\n")
	succeeded := 0
	for _, j := range m.detail.DisplayJobs {
		if strings.HasPrefix(combinedStatus(j), "success") {
			succeeded++
		}
	}
	fmt.Fprintf(&body, "%s %d/%d\n\n", dimStyle.Render("jobs succeeded:"), succeeded, len(m.detail.DisplayJobs))
	stages := orderedDisplayStages(m.detail.DisplayJobs)
	now := time.Now()
	for _, stage := range stages {
		body.WriteString(blueStyle.Bold(true).Render(stage) + "\n")
		for i, rawRow := range m.detail.DisplayJobs {
			if rawRow.Current.Stage != stage {
				continue
			}
			attemptIdx := m.attemptIndex(rawRow)
			row := attemptRow(rawRow, attemptIdx)
			j := row.Current
			allow := ""
			if j.Status == "failed" && j.AllowFailure {
				allow = dimStyle.Render(" (allowed to fail)")
			}
			progress := renderJobProgress(j, m.jobDurations[j.Name].Average, now, max(1, m.width-10))
			lastRun := renderJobLastRun(row, now)
			if i == m.jobsCursor {
				name := lipgloss.NewStyle().Width(34).Render(selectedStyle.Render(truncate(j.Name, 32)))
				line := lipgloss.JoinHorizontal(lipgloss.Center, name, m.renderJobStatus(row), allow)
				if lastRun != "" {
					line += "\n" + dimStyle.Render(truncate(lastRun, max(1, m.width-10)))
				}
				if progress != "" {
					line += "\n" + truncate(progress, max(1, m.width-10))
				}
				if header := renderAttemptHeader(row, attemptIdx); header != "" {
					line = header + "\n" + line
				}
				body.WriteString(jobRowCard(line, max(8, m.width-4), true) + "\n")
			} else {
				name := lipgloss.NewStyle().Width(34).Render(cyanStyle.Bold(true).Render(truncate(j.Name, 32)))
				line := lipgloss.JoinHorizontal(lipgloss.Center, name, m.renderJobStatus(row), allow)
				if lastRun != "" {
					line += "\n" + dimStyle.Render(truncate(lastRun, max(1, m.width-10)))
				}
				if progress != "" {
					line += "\n" + truncate(progress, max(1, m.width-10))
				}
				if header := renderAttemptHeader(row, attemptIdx); header != "" {
					line = header + "\n" + line
				}
				body.WriteString(jobRowCard(line, max(8, m.width-4), false) + "\n")
			}
			body.WriteString(m.renderJobActionError(j.ID))
			body.WriteString(m.renderInlineLogLines(j, m.width-4, m.showInlineLogs))
		}
		body.WriteString("\n")
	}
	b.WriteString(m.renderSinglePane(body.String()))
	return b.String()
}

func (m model) renderInlineLogLines(j job, width int, show bool) string {
	if !show || !supportsInlineLogs(j) {
		return ""
	}
	if width <= 0 {
		width = 120
	}
	const prefix = "      | "
	snippet, loaded := m.inlineLogs[j.ID]
	if !loaded || snippet.Status != j.Status {
		if m.inlineLogsLoading[j.ID] {
			return dimStyle.Render(truncate(prefix+"loading latest log lines...", width)) + "\n"
		}
		return ""
	}
	if len(snippet.Lines) == 0 {
		return dimStyle.Render(truncate(prefix+"(empty log)", width)) + "\n"
	}
	var b strings.Builder
	for _, line := range snippet.Lines {
		line = strings.ReplaceAll(line, "\t", "    ")
		b.WriteString(dimStyle.Render(truncate(prefix+line, width)) + "\n")
	}
	return b.String()
}

func (m model) viewJobs() string {
	var b strings.Builder
	b.WriteString(m.headerLine(breadcrumbs("Pipelines", fmt.Sprintf("Pipeline #%d", m.detailID), "Jobs")) + "\n")
	b.WriteString(m.topKeyBar() + "\n")
	var body strings.Builder
	if m.message != "" {
		body.WriteString(yellowStyle.Render(m.message) + "\n")
	}
	if m.detail == nil || len(m.detail.DisplayJobs) == 0 {
		body.WriteString(dimStyle.Render("no jobs loaded") + "\n")
		b.WriteString(m.renderSinglePane(body.String()))
		return b.String()
	}
	for i, row := range m.detail.DisplayJobs {
		j := row.Current
		progress := renderJobProgress(j, m.jobDurations[j.Name].Average, time.Now(), max(1, m.width-4))
		keys := availableKeysForProvider(m.provider, j)
		if m.jobActionInFlight(j.ID) {
			keys = "sending..."
		}
		if logTarget(row).ID != j.ID {
			if keys == "-" {
				keys = ""
			}
			keys = strings.TrimSpace(keys + " l:prev-log")
		}
		if i == m.jobsCursor {
			line := fmt.Sprintf("%-26s %-24s %-18s %s", combinedStatusText(row), keys, truncate(j.Stage, 18), j.Name)
			if progress != "" {
				line += "\n  " + truncate(progress, max(1, m.width-4))
			}
			line = colorCombinedStatusInSelectedLine(line, row)
			body.WriteString(selectedStyle.Render(line) + "\n")
		} else {
			line := fmt.Sprintf("%-26s %-24s %-18s %s", combinedStatusText(row), keys, truncate(j.Stage, 18), j.Name)
			if progress != "" {
				line += "\n  " + truncate(progress, max(1, m.width-4))
			}
			line = colorCombinedStatusInLine(line, row)
			body.WriteString(line + "\n")
		}
		body.WriteString(m.renderJobActionError(j.ID))
	}
	b.WriteString(m.renderSinglePane(body.String()))
	return b.String()
}

func (m model) viewLogs() string {
	var b strings.Builder
	name := "unknown job"
	status := ""
	if m.logJob != nil {
		name = m.logJob.Name
		status = m.logJob.Status
	}
	b.WriteString(m.headerLine(breadcrumbs("Pipelines", fmt.Sprintf("Pipeline #%d", m.detailID), "Jobs", "Logs")+" "+metaPill("job", truncate(name, 28))+" "+metaPill("status", status)+" "+metaPill("live", m.logRefresh.String())) + "\n")
	b.WriteString(m.topKeyBar() + "\n")
	if len(m.logPanes) > 1 {
		b.WriteString(m.viewLogSplits())
		return b.String()
	}
	var body strings.Builder
	if m.message != "" {
		body.WriteString(yellowStyle.Render(m.message) + "\n")
	}
	if status := m.logSearchStatus(); status != "" {
		body.WriteString(status + "\n")
	}
	body.WriteString("\n")
	logViewport := m.logsViewport
	rendered := m.renderLogContent()
	logViewport.SetContent(rendered)
	logWidth := logViewport.Width
	if !m.wrapContent {
		logWidth = max(logWidth, widestLineWidth(rendered))
	}
	logViewport.Width = logWidth
	body.WriteString(renderViewportBody(logViewport.View(), logWidth, logViewport.Height, logViewport.YOffset, logViewport.TotalLineCount()))
	b.WriteString(m.renderSinglePane(body.String()))
	return b.String()
}

func (m model) viewCode() string {
	var b strings.Builder
	name := "unknown job"
	status := ""
	if m.logJob != nil {
		name = m.logJob.Name
		status = m.logJob.Status
	}
	b.WriteString(m.headerLine(breadcrumbs("Pipelines", fmt.Sprintf("Pipeline #%d", m.detailID), "Jobs", "Code")+" "+metaPill("job", truncate(name, 28))+" "+metaPill("status", status)) + "\n")
	b.WriteString(m.topKeyBar() + "\n")
	if len(m.logPanes) > 1 {
		b.WriteString(m.viewLogSplits())
		return b.String()
	}
	var body strings.Builder
	if m.message != "" {
		body.WriteString(yellowStyle.Render(m.message) + "\n")
	}
	if m.logsLoading {
		body.WriteString(dimStyle.Render("loading job code...") + "\n")
	}
	if status := m.logSearchStatus(); status != "" {
		body.WriteString(status + "\n")
	}
	body.WriteString("\n")
	codeViewport := m.logsViewport
	rendered := m.renderLogContent()
	codeViewport.SetContent(rendered)
	codeWidth := codeViewport.Width
	if !m.wrapContent {
		codeWidth = max(codeWidth, widestLineWidth(rendered))
	}
	codeViewport.Width = codeWidth
	body.WriteString(renderViewportBody(codeViewport.View(), codeWidth, codeViewport.Height, codeViewport.YOffset, codeViewport.TotalLineCount()))
	b.WriteString(m.renderSinglePane(body.String()))
	return b.String()
}

func (m model) viewConfirm() string {
	if m.pending == nil {
		return ""
	}
	backgroundModel := m
	backgroundModel.mode = m.confirmBackMode
	var background string
	switch m.confirmBackMode {
	case modePipelines:
		background = backgroundModel.viewPipelines()
	case modeJobs:
		background = backgroundModel.viewJobs()
	default:
		background = backgroundModel.viewDetail()
	}

	var b strings.Builder
	a := *m.pending
	target := "job"
	if a.Target == actionTargetPipeline {
		target = "pipeline"
	} else if m.provider == providerGitHub && a.Endpoint == "cancel" {
		target = "workflow run"
	}
	b.WriteString(boldStyle.Render(a.Verb+" "+target+"?") + "\n")
	if a.Target == actionTargetPipeline {
		b.WriteString(dimStyle.Render(fmt.Sprintf("#%d", a.PipelineID)) + "  " + cyanStyle.Render(a.Pipeline.Ref) + "\n\n")
	} else {
		b.WriteString(dimStyle.Render(fmt.Sprintf("#%d", a.Job.ID)) + "  " + cyanStyle.Render(a.Job.Name) + "\n\n")
	}
	if a.requiresJobName() {
		b.WriteString(redStyle.Bold(true).Render("Production deploy protection") + "\n")
		b.WriteString("Type the exact job name to confirm:\n")
		b.WriteString(boldStyle.Render(a.Job.Name) + "\n")
		// A reverse-video space is a conventional terminal block cursor. An
		// underscore looks like input text and can make the confirmation value
		// appear to be one character longer than it is.
		b.WriteString(cyanStyle.Render(m.confirmText) + cyanStyle.Reverse(true).Render(" ") + "\n\n")
		b.WriteString(hintBar(keyHint("enter", "confirm"), keyHint("esc", "cancel")))
		if m.confirmError != "" {
			b.WriteString("\n" + yellowStyle.Render(m.confirmError))
		}
	} else {
		b.WriteString(fmt.Sprintf("Send this action to %s?\n\n", providerDisplayName(m.provider)))
		b.WriteString(hintBar(keyHint("y", "confirm"), keyHint("n", "cancel")))
	}
	panelWidth := 62
	if m.width > 0 {
		panelWidth = min(panelWidth, m.width)
	}
	padding := 1
	if panelWidth < 8 {
		padding = 0
	}
	contentWidth := max(1, panelWidth-2-(2*padding))
	panel := lipgloss.NewStyle().
		Width(contentWidth).
		Padding(padding).
		Border(activePaneBorder()).
		BorderForeground(paneBorderActiveColor).
		Render(b.String())
	return overlayCentered(background, panel, m.width, m.height)
}

func (m model) jobActionHints() (string, string) {
	if m.provider == providerGitHub {
		return "rerun", "cancel run"
	}
	return "start/retry", "cancel"
}

func overlayCentered(background, foreground string, width, height int) string {
	if width <= 0 || height <= 0 {
		return foreground
	}
	foregroundWidth := min(width, lipgloss.Width(foreground))
	foregroundLines := strings.Split(foreground, "\n")
	foregroundHeight := min(height, len(foregroundLines))
	x := max(0, (width-foregroundWidth)/2)
	y := max(0, (height-foregroundHeight)/2)

	backgroundLines := strings.Split(ansi.Strip(background), "\n")
	lines := make([]string, height)
	for row := range lines {
		base := ""
		if row < len(backgroundLines) {
			base = backgroundLines[row]
		}
		base = cellSlice(base, 0, width)
		if row < y || row >= y+foregroundHeight {
			lines[row] = base
			continue
		}
		modalLine := foregroundLines[row-y]
		modalLine = truncate(modalLine, foregroundWidth)
		modalLine += strings.Repeat(" ", max(0, foregroundWidth-ansi.StringWidth(modalLine)))
		lines[row] = cellSlice(base, 0, x) + modalLine + cellSlice(base, x+foregroundWidth, width)
	}
	return strings.Join(lines, "\n")
}

func cellSlice(value string, start, end int) string {
	if end <= start {
		return ""
	}
	var b strings.Builder
	position := 0
	graphemes := uniseg.NewGraphemes(value)
	for graphemes.Next() {
		width := graphemes.Width()
		next := position + width
		if next <= start {
			position = next
			continue
		}
		if position >= end {
			break
		}
		if position < start || next > end {
			visible := min(next, end) - max(position, start)
			b.WriteString(strings.Repeat(" ", max(0, visible)))
		} else {
			b.WriteString(graphemes.Str())
		}
		position = next
	}
	b.WriteString(strings.Repeat(" ", max(0, end-start-uniseg.StringWidth(b.String()))))
	return b.String()
}
