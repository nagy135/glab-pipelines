package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const maxTraceRetries = 3

func (m model) Init() tea.Cmd {
	return tea.Batch(fetchPipelinesCmd(m.provider, m.repo, m.status, m.limit, m.listRequest), m.activity.Tick)
}

func newActivitySpinner() spinner.Model {
	return spinner.New(spinner.WithSpinner(spinner.Pulse))
}

func (m model) activityIndicator() string {
	frame := spinner.Dot.Frames[0]
	if len(m.activity.Spinner.Frames) > 0 {
		frame = m.activity.View()
	}
	return yellowStyle.Render(frame)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case terminalAppearanceMsg:
		lipgloss.SetHasDarkBackground(msg.dark)
		return m, nil
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m = m.configureLogViewport()
		if (m.mode == modeLogs || m.mode == modeCode) && m.logs != "" {
			m.logsViewport.SetContent(m.renderLogContent())
			m = m.saveActiveLogPane()
		}
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.activity, cmd = m.activity.Update(msg)
		return m, cmd
	case tea.KeyMsg:
		return m.handleKey(msg)
	case openURLMsg:
		if msg.err != nil {
			m.message = msg.err.Error()
			return m, nil
		}
		m.message = "opened " + msg.url
		return m, nil
	case pipelinesMsg:
		if msg.requestID != m.listRequest {
			return m, nil
		}
		m.loadingList = false
		if msg.err != nil {
			m.message = msg.err.Error()
			return m, nil
		}
		m.list = msg.pipelines
		savePipelineCache(providerScope(m.provider, m.repo), m.status, m.limit, m.list)
		if m.listCursor >= len(m.list) {
			m.listCursor = max(0, len(m.list)-1)
		}
		for i := range m.logPanes {
			if m.logPanes[i].ListCursor >= len(m.list) {
				m.logPanes[i].ListCursor = max(0, len(m.list)-1)
			}
		}
		m.message = ""
		return m, nil
	case detailMsg:
		if msg.requestID != m.detailRequests[msg.pid] || msg.pollID != m.detailPolls[msg.pid] {
			return m, nil
		}
		if msg.err == nil && (msg.detail.Pipeline.CommitTitle == "" || msg.detail.Pipeline.Commit.AuthorName == "") {
			for _, p := range m.list {
				if p.ID == msg.pid {
					if msg.detail.Pipeline.CommitTitle == "" {
						msg.detail.Pipeline.CommitTitle = p.CommitTitle
						msg.detail.Pipeline.Commit.Title = p.Commit.Title
					}
					if msg.detail.Pipeline.Commit.AuthorName == "" {
						msg.detail.Pipeline.Commit.AuthorName = p.Commit.AuthorName
					}
					break
				}
			}
		}
		updatedPane := false
		relevant := m.detailVisible(msg.pid)
		for i := range m.logPanes {
			if m.logPanes[i].Mode == modeDetail && m.logPanes[i].DetailID == msg.pid {
				relevant = true
				break
			}
		}
		if !relevant {
			return m, nil
		}
		pollCmd := tickDetailCmd(msg.pid, msg.pollID, m.refresh)
		var soundCmd tea.Cmd
		var inlineLogsCmd tea.Cmd
		if msg.err == nil {
			m = m.rememberJobDurations(msg.detail.Jobs)
			var sounds []jobSound
			m, sounds = m.observeJobStatuses(msg.detail.Jobs)
			soundCmd = playJobSoundsCmd(sounds)
			m = m.updateLogJobSnapshots(msg.detail.Jobs)
			if m.inlineLogsEnabledForDetail(msg.pid) {
				m, inlineLogsCmd = m.requestInlineLogs(msg.detail.DisplayJobs)
			}
		}
		for i := range m.logPanes {
			if m.logPanes[i].Mode != modeDetail || m.logPanes[i].DetailID != msg.pid {
				continue
			}
			updatedPane = true
			m.logPanes[i].Loading = false
			if msg.err == nil {
				detailCopy := msg.detail
				m.logPanes[i].Detail = &detailCopy
				if m.logPanes[i].JobsCursor >= len(msg.detail.DisplayJobs) {
					m.logPanes[i].JobsCursor = max(0, len(msg.detail.DisplayJobs)-1)
				}
			}
		}
		if !m.detailVisible(msg.pid) {
			if updatedPane && msg.err != nil {
				m.message = msg.err.Error()
			}
			return m, tea.Batch(soundCmd, inlineLogsCmd, pollCmd)
		}
		m.detailLoading = false
		if msg.err != nil {
			if m.mode != modeConfirm {
				m.message = msg.err.Error()
			}
			return m, tea.Batch(soundCmd, inlineLogsCmd, pollCmd)
		}
		m.detail = &msg.detail
		if m.jobsCursor >= len(m.detail.DisplayJobs) {
			m.jobsCursor = max(0, len(m.detail.DisplayJobs)-1)
		}
		if m.mode != modeConfirm {
			m.message = ""
		}
		return m, tea.Batch(soundCmd, inlineLogsCmd, pollCmd)
	case actionMsg:
		action, ok := m.actionsInFlight[msg.requestID]
		if !ok {
			return m, nil
		}
		delete(m.actionsInFlight, msg.requestID)
		if msg.err != nil {
			if action.Target == actionTargetJob {
				if m.jobActionErrors == nil {
					m.jobActionErrors = make(map[int64]string)
				}
				m.jobActionErrors[action.Job.ID] = fmt.Sprintf("%s request failed: %s", action.Verb, msg.err)
				if m.watchesDetail(action.PipelineID) {
					return m, nil
				}
			}
			m.message = msg.err.Error()
			return m, nil
		}
		if action.Target == actionTargetPipeline {
			status := msg.pipeline.Status
			if status == "" {
				status = "canceled"
			}
			for i := range m.list {
				if m.list[i].ID != action.PipelineID {
					continue
				}
				m.list[i].Status = status
				if msg.pipeline.UpdatedAt != "" {
					m.list[i].UpdatedAt = msg.pipeline.UpdatedAt
				}
				if msg.pipeline.Duration != nil {
					m.list[i].Duration = msg.pipeline.Duration
				}
				break
			}
			savePipelineCache(providerScope(m.provider, m.repo), m.status, m.limit, m.list)
			m.message = fmt.Sprintf("Pipeline #%d %s", action.PipelineID, status)
			return m, nil
		}
		if !m.watchesDetail(action.PipelineID) {
			m.message = fmt.Sprintf("%s sent for %s", action.Verb, action.Job.Name)
			return m, nil
		}
		m = m.setDetailLoading(action.PipelineID)
		var cmd tea.Cmd
		m, cmd = m.requestDetail(action.PipelineID, true)
		return m, cmd
	case logsMsg:
		if msg.requestID != m.logRequests[msg.jobID] || msg.pollID != m.logPolls[msg.jobID] {
			return m, nil
		}
		var soundCmd tea.Cmd
		var forceRetry bool
		m, forceRetry = m.recordLogResult(msg.jobID, msg.err)
		if msg.job != nil && m.hasLogJob(msg.jobID) {
			m = m.rememberJobDurations([]job{*msg.job})
			var sounds []jobSound
			m, sounds = m.observeJobStatuses([]job{*msg.job})
			soundCmd = playJobSoundsCmd(sounds)
		}
		if len(m.logPanes) > 0 {
			updated := false
			activeUpdated := false
			for i := range m.logPanes {
				pane := &m.logPanes[i]
				if pane.Mode != modeLogs || pane.Job == nil || pane.Job.ID != msg.jobID {
					continue
				}
				updated = true
				activeUpdated = activeUpdated || pane.ID == m.activeLogPane
				if msg.job != nil {
					pane.Job = cloneJobPtr(msg.job)
				}
				wasBottom := pane.Viewport.AtBottom()
				yOffset := pane.Viewport.YOffset
				pane.Loading = false
				if msg.err != nil {
					if pane.ID == m.activeLogPane {
						m.message = msg.err.Error()
					}
					if pane.Logs == "" {
						pane.Viewport.SetContent(redStyle.Render(msg.err.Error()))
					}
					continue
				}
				pane.Logs = msg.logs
				if strings.TrimSpace(pane.Logs) == "" {
					pane.Logs = "(empty log)"
				}
				if pane.SearchQuery != "" {
					pane.SearchMatches = findLogSearchMatches(pane.Logs, pane.SearchQuery)
					if len(pane.SearchMatches) == 0 {
						pane.SearchIndex = -1
					} else if pane.SearchIndex >= len(pane.SearchMatches) {
						pane.SearchIndex = len(pane.SearchMatches) - 1
					}
				}
				pane.Viewport.SetContent(renderViewerContent(pane.Logs, pane.Mode, pane.SearchMatches, pane.SearchIndex, pane.ShowLineNumbers, pane.WrapContent, pane.Viewport.Width, pane.Viewport.Height))
				if pane.SearchQuery != "" {
					pane.Viewport.SetYOffset(yOffset)
				} else if wasBottom {
					pane.Viewport.GotoBottom()
				} else {
					pane.Viewport.SetYOffset(yOffset)
				}
			}
			if updated {
				if activeUpdated && m.mode == modeLogs {
					idx := m.logPaneIndex(m.activeLogPane)
					if idx >= 0 {
						m = m.restoreLogPane(m.logPanes[idx])
					}
				}
				if msg.statusErr != nil && m.logJob != nil && m.logJob.ID == msg.jobID {
					m.message = msg.statusErr.Error()
				}
				return m, tea.Batch(soundCmd, m.nextLogPoll(msg.jobID, msg.pollID, forceRetry))
			}
		}
		if m.logJob == nil || msg.jobID != m.logJob.ID {
			return m, nil
		}
		if msg.job != nil {
			m.logJob = cloneJobPtr(msg.job)
		}
		wasBottom := m.logsViewport.AtBottom()
		yOffset := m.logsViewport.YOffset
		m.logsLoading = false
		if msg.err != nil {
			m.message = msg.err.Error()
			m = m.configureLogViewport()
			if m.logs == "" {
				m.logsViewport.SetContent(redStyle.Render(msg.err.Error()))
			}
			return m, tea.Batch(soundCmd, m.nextLogPoll(msg.jobID, msg.pollID, forceRetry))
		}
		m.message = ""
		if msg.statusErr != nil {
			m.message = msg.statusErr.Error()
		}
		m.logs = msg.logs
		if strings.TrimSpace(m.logs) == "" {
			m.logs = "(empty log)"
		}
		m = m.configureLogViewport()
		m.logsViewport.SetContent(m.renderLogContent())
		if m.logSearchQuery != "" {
			m = m.refreshLogSearchMatches()
			m.logsViewport.SetContent(m.renderLogContent())
			m.logsViewport.SetYOffset(yOffset)
			m = m.saveActiveLogPane()
			return m, tea.Batch(soundCmd, m.nextLogPoll(msg.jobID, msg.pollID, false))
		}
		if wasBottom {
			m.logsViewport.GotoBottom()
		} else {
			m.logsViewport.SetYOffset(yOffset)
		}
		m = m.saveActiveLogPane()
		return m, tea.Batch(soundCmd, m.nextLogPoll(msg.jobID, msg.pollID, false))
	case codeMsg:
		if msg.requestID != m.codeRequests[msg.jobID] {
			return m, nil
		}
		updated := false
		activeUpdated := false
		for i := range m.logPanes {
			pane := &m.logPanes[i]
			if pane.Mode != modeCode || pane.Job == nil || pane.Job.ID != msg.jobID {
				continue
			}
			updated = true
			activeUpdated = activeUpdated || pane.ID == m.activeLogPane
			pane.Loading = false
			if msg.err != nil {
				if pane.ID == m.activeLogPane {
					m.message = msg.err.Error()
				}
				if pane.Logs == "" {
					pane.Viewport.SetContent(redStyle.Render(msg.err.Error()))
				}
				continue
			}
			pane.Logs = msg.code
			pane.SearchMatches = findLogSearchMatches(pane.Logs, pane.SearchQuery)
			if len(pane.SearchMatches) == 0 {
				pane.SearchIndex = -1
			}
			if pane.SearchIndex >= len(pane.SearchMatches) {
				pane.SearchIndex = len(pane.SearchMatches) - 1
			}
			pane.Viewport.SetContent(renderViewerContent(pane.Logs, pane.Mode, pane.SearchMatches, pane.SearchIndex, pane.ShowLineNumbers, pane.WrapContent, pane.Viewport.Width, pane.Viewport.Height))
			pane.Viewport.GotoTop()
		}
		if updated {
			if activeUpdated && m.mode == modeCode {
				if idx := m.logPaneIndex(m.activeLogPane); idx >= 0 {
					m = m.restoreLogPane(m.logPanes[idx])
				}
			}
			return m, nil
		}
		if m.mode != modeCode || m.logJob == nil || m.logJob.ID != msg.jobID {
			return m, nil
		}
		m.logsLoading = false
		if msg.err != nil {
			m.message = msg.err.Error()
			if m.logs == "" {
				m.logsViewport.SetContent(redStyle.Render(msg.err.Error()))
			}
			return m, nil
		}
		m.message = ""
		m.logs = msg.code
		m = m.refreshLogSearchMatches().configureLogViewport()
		m.logsViewport.SetContent(m.renderLogContent())
		m.logsViewport.GotoTop()
		return m.saveActiveLogPane(), nil
	case inlineLogMsg:
		if msg.pollID != m.inlineLogPollID || msg.requestID != m.inlineLogRequests[msg.jobID] {
			return m, nil
		}
		delete(m.inlineLogsLoading, msg.jobID)
		if msg.err != nil {
			return m, nil
		}
		if m.inlineLogs == nil {
			m.inlineLogs = make(map[int64]inlineLogSnippet)
		}
		m.inlineLogs[msg.jobID] = inlineLogSnippet{
			Lines:  append([]string(nil), msg.lines...),
			Status: msg.status,
		}
		return m, nil
	case tickMsg:
		if msg.pollID != m.detailPolls[msg.pid] || !m.watchesDetail(msg.pid) {
			return m, nil
		}
		m = m.setDetailLoading(msg.pid)
		var cmd tea.Cmd
		m, cmd = m.requestDetail(msg.pid, false)
		return m, cmd
	case logTickMsg:
		if msg.pollID != m.logPolls[msg.jobID] {
			return m, nil
		}
		var pollingJob *job
		if m.mode == modeLogs && m.logJob != nil && msg.jobID == m.logJob.ID && (msg.force || shouldAutoRefreshLogs(m.logJob)) {
			pollingJob = cloneJobPtr(m.logJob)
			m.logsLoading = true
		}
		for i := range m.logPanes {
			pane := &m.logPanes[i]
			if pane.Mode != modeLogs || pane.Job == nil || pane.Job.ID != msg.jobID || (!msg.force && !shouldAutoRefreshLogs(pane.Job)) {
				continue
			}
			if pollingJob == nil {
				pollingJob = cloneJobPtr(pane.Job)
			}
			pane.Loading = true
		}
		if pollingJob == nil {
			return m, nil
		}
		var cmd tea.Cmd
		m, cmd = m.requestLogs(*pollingJob, false)
		return m, cmd
	case inlineLogTickMsg:
		if !m.inlineLogsEnabled() || msg.pollID != m.inlineLogPollID {
			return m, nil
		}
		var cmd tea.Cmd
		m, cmd = m.requestInlineLogs(m.visibleInlineLogJobs())
		return m, tea.Batch(cmd, tickInlineLogsCmd(msg.pollID, m.logRefresh))
	}
	return m, nil
}

func (m model) rememberJobDurations(jobs []job) model {
	scope := providerScope(m.provider, m.repo)
	if m.jobDurations == nil {
		m.jobDurations = loadJobDurations(scope)
	}
	if recordJobDurations(m.jobDurations, jobs) {
		saveJobDurations(scope, m.jobDurations)
	}
	return m
}

func (m model) recordLogResult(jobID int64, err error) (model, bool) {
	if err == nil {
		if m.logFailures != nil {
			delete(m.logFailures, jobID)
		}
		return m, false
	}
	if m.logFailures == nil {
		m.logFailures = make(map[int64]int)
	}
	m.logFailures[jobID]++
	return m, m.logFailures[jobID] <= maxTraceRetries
}

func (m model) watchesDetail(pid int) bool {
	if m.detailVisible(pid) {
		return true
	}
	for _, pane := range m.logPanes {
		if pane.Mode == modeDetail && pane.DetailID == pid {
			return true
		}
	}
	return false
}

func (m model) detailVisible(pid int) bool {
	mode := m.mode
	if mode == modeTheme {
		mode = m.themeBackMode
	}
	if mode == modeRefresh {
		mode = m.refreshBackMode
	}
	if mode == modeConfirm {
		mode = m.confirmBackMode
	}
	return (mode == modeDetail || mode == modeJobs) && m.detailID == pid
}

func (m model) setDetailLoading(pid int) model {
	if m.detailVisible(pid) {
		m.detailLoading = true
	}
	for i := range m.logPanes {
		if m.logPanes[i].Mode == modeDetail && m.logPanes[i].DetailID == pid {
			m.logPanes[i].Loading = true
		}
	}
	return m
}

func (m model) nextLogPoll(jobID int64, pollID int, force bool) tea.Cmd {
	if pollID != m.logPolls[jobID] {
		return nil
	}
	if force && m.hasLogJob(jobID) {
		return tickLogsCmd(jobID, pollID, m.logRefresh, true)
	}
	if m.mode == modeLogs && m.logJob != nil && m.logJob.ID == jobID && shouldAutoRefreshLogs(m.logJob) {
		return tickLogsCmd(jobID, pollID, m.logRefresh, false)
	}
	for _, pane := range m.logPanes {
		if pane.Mode == modeLogs && pane.Job != nil && pane.Job.ID == jobID && shouldAutoRefreshLogs(pane.Job) {
			return tickLogsCmd(jobID, pollID, m.logRefresh, false)
		}
	}
	return nil
}

func (m model) hasLogJob(jobID int64) bool {
	if m.mode == modeLogs && m.logJob != nil && m.logJob.ID == jobID {
		return true
	}
	for _, pane := range m.logPanes {
		if pane.Mode == modeLogs && pane.Job != nil && pane.Job.ID == jobID {
			return true
		}
	}
	return false
}

func (m model) updateLogJobSnapshots(jobs []job) model {
	byID := make(map[int64]job, len(jobs))
	for _, j := range jobs {
		byID[j.ID] = j
	}
	if m.logJob != nil {
		if updated, ok := byID[m.logJob.ID]; ok {
			m.logJob = cloneJobPtr(&updated)
		}
	}
	for i := range m.logPanes {
		pane := &m.logPanes[i]
		if pane.Job == nil {
			continue
		}
		if updated, ok := byID[pane.Job.ID]; ok {
			pane.Job = cloneJobPtr(&updated)
		}
	}
	return m
}

func (m model) visibleInlineLogJobs() []uiJob {
	byID := make(map[int64]uiJob)
	if m.showInlineLogs && m.detail != nil && m.detailVisible(m.detailID) {
		for _, row := range m.detail.DisplayJobs {
			byID[row.Current.ID] = row
		}
	}
	if len(m.logPanes) > 1 {
		for _, pane := range m.logPanes {
			if pane.Mode != modeDetail || pane.Detail == nil || !pane.ShowInlineLogs {
				continue
			}
			for _, row := range pane.Detail.DisplayJobs {
				byID[row.Current.ID] = row
			}
		}
	}
	rows := make([]uiJob, 0, len(byID))
	for _, row := range byID {
		rows = append(rows, row)
	}
	return rows
}

func (m model) inlineLogsEnabled() bool {
	if m.showInlineLogs {
		return true
	}
	for _, pane := range m.logPanes {
		if pane.ShowInlineLogs {
			return true
		}
	}
	return false
}

func (m model) inlineLogsEnabledForDetail(pid int) bool {
	if m.showInlineLogs && m.detailVisible(pid) {
		return true
	}
	if len(m.logPanes) > 1 {
		for _, pane := range m.logPanes {
			if pane.Mode == modeDetail && pane.DetailID == pid && pane.ShowInlineLogs {
				return true
			}
		}
	}
	return false
}

func (m model) configureLogViewport() model {
	if m.width <= 0 || m.height <= 0 {
		return m
	}
	if len(m.logPanes) > 1 {
		rect, ok := m.activeLogPaneRect()
		if !ok {
			return m
		}
		height := rect.Height - 2 - logPaneHeaderHeight
		if height < 1 {
			height = 1
		}
		m.logsViewport.Width = max(1, rect.Width-2)
		m.logsViewport.Height = height
		return m
	}
	_, paneHeight := m.logSplitAreaSize()
	height := paneHeight - 3 // Two borders and the blank row above the content.
	if m.message != "" {
		height--
	}
	if m.logsLoading && m.mode == modeCode {
		height--
	}
	if (m.mode == modeLogs || m.mode == modeCode) && (m.logSearchMode || m.logSearchQuery != "") {
		height--
	}
	if height < 1 {
		height = 1
	}
	m.logsViewport.Width = max(1, m.width-2)
	m.logsViewport.Height = height
	return m
}

func (m model) fillScreen(view string) string {
	if m.height <= 0 || m.width <= 0 {
		return view
	}
	// Place pads to a minimum size; it doesn't clip oversized content. Bubble
	// Tea v1 clips overflowing rows from the top but diffs against the original
	// frame, so oversized frames can leave stale rows behind on later updates.
	lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
	lines = lines[:min(len(lines), m.height)]
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], m.width, "")
		lines[i] += strings.Repeat(" ", max(0, m.width-ansi.StringWidth(lines[i])))
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Left, lipgloss.Top, strings.Join(lines, "\n"))
}
