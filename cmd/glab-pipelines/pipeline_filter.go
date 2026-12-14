package main

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

func (m model) previousPipelineFilter() string {
	if m.filteredStatus == "" {
		return "active"
	}
	return m.filteredStatus
}

func (m model) togglePipelineFilter() (tea.Model, tea.Cmd) {
	if m.status == "all" {
		m.status = m.previousPipelineFilter()
	} else {
		m.filteredStatus = m.status
		m.status = "all"
	}
	m.listRequest++
	m.loadingList = true
	m.message = fmt.Sprintf("showing %s pipelines...", m.status)
	if m.status == "all" {
		m.message = "showing all pipelines, including finished runs..."
	}
	m.list, _ = loadPipelineCache(providerScope(m.provider, m.repo), m.status, m.limit)
	m.listCursor = 0
	m.scrollOffset = 0
	m.horizontalOffset = 0
	for i := range m.logPanes {
		if m.logPanes[i].Mode == modePipelines {
			m.logPanes[i].ListCursor = 0
			m.logPanes[i].ScrollOffset = 0
			m.logPanes[i].HorizontalOffset = 0
		}
	}
	m = m.saveActiveLogPane()
	return m, fetchPipelinesCmd(m.provider, m.repo, m.status, m.limit, m.listRequest)
}
