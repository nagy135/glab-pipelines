package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestPipelineFilterToggleRestoresPreviousStatus(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, status := range []string{"active", "running", "failed"} {
		t.Run(status, func(t *testing.T) {
			m := model{mode: modePipelines, status: status, limit: 10, listRequest: 1}
			key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}
			updated, cmd := m.Update(key)
			m = updated.(model)
			if cmd == nil || m.status != "all" || !m.loadingList || m.listRequest != 2 {
				t.Fatalf("toggle to all: status=%q loading=%v request=%d cmd=%v", m.status, m.loadingList, m.listRequest, cmd)
			}
			view := ansi.Strip(m.View())
			if !strings.Contains(view, "all (including finished)") || !strings.Contains(view, "show "+status) {
				t.Fatalf("missing filter indicator or return binding: %s", view)
			}
			updated, cmd = m.Update(key)
			m = updated.(model)
			if cmd == nil || m.status != status || m.listRequest != 3 {
				t.Fatalf("toggle back: status=%q request=%d cmd=%v", m.status, m.listRequest, cmd)
			}
		})
	}

	m := model{mode: modePipelines, status: "all", limit: 10}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if got := updated.(model).status; got != "active" {
		t.Fatalf("startup all toggled to %q, want active", got)
	}
}

func TestPipelineFilterToggleIgnoresStaleResponses(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	m := model{mode: modePipelines, status: "active", limit: 10, listRequest: 1}
	key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}
	updated, _ := m.Update(key)
	m = updated.(model)
	updated, _ = m.Update(key)
	m = updated.(model)
	stale := pipelinesMsg{requestID: 2, pipelines: []pipeline{{ID: 20, Status: "success"}}}
	updated, _ = m.Update(stale)
	m = updated.(model)
	if m.status != "active" || !m.loadingList || len(m.list) != 0 {
		t.Fatalf("stale all response changed pending active view: status=%q loading=%v list=%+v", m.status, m.loadingList, m.list)
	}
	updated, _ = m.Update(pipelinesMsg{requestID: 3, pipelines: []pipeline{{ID: 10, Status: "running"}}})
	m = updated.(model)
	updated, _ = m.Update(stale)
	m = updated.(model)
	if m.loadingList || len(m.list) != 1 || m.list[0].ID != 10 {
		t.Fatalf("stale all response replaced loaded active view: %+v", m.list)
	}
}

func TestPipelineFilterToggleLoadsMatchingCacheAndResetsPipelinePanes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, provider := range []ciProvider{providerGitLab, providerGitHub} {
		t.Run(provider.name(), func(t *testing.T) {
			scope := providerScope(provider, "owner/repo")
			savePipelineCache(scope, "all", 10, []pipeline{{ID: 20, Status: "success"}})
			savePipelineCache(scope, "active", 10, []pipeline{{ID: 10, Status: "running"}})
			m := model{
				provider: provider, repo: "owner/repo", mode: modePipelines, status: "active", limit: 10,
				list: []pipeline{{ID: 99}}, listCursor: 3, scrollOffset: 8, horizontalOffset: 16, activeLogPane: 1,
				logPanes: []logPane{
					{ID: 1, Mode: modePipelines, ListCursor: 3, ScrollOffset: 8, HorizontalOffset: 16},
					{ID: 2, Mode: modePipelines, ListCursor: 2, ScrollOffset: 4, HorizontalOffset: 8},
					{ID: 3, Mode: modeDetail, DetailID: 99, JobsCursor: 2, ScrollOffset: 4, HorizontalOffset: 8},
				},
			}
			updated, _ := m.togglePipelineFilter()
			m = updated.(model)
			if len(m.list) != 1 || m.list[0].ID != 20 || m.listCursor != 0 || m.scrollOffset != 0 || m.horizontalOffset != 0 {
				t.Fatalf("all view reused wrong list or scroll position: list=%+v cursor=%d scroll=%d horizontal=%d", m.list, m.listCursor, m.scrollOffset, m.horizontalOffset)
			}
			for _, pane := range m.logPanes[:2] {
				if pane.ListCursor != 0 || pane.ScrollOffset != 0 || pane.HorizontalOffset != 0 {
					t.Fatalf("pipeline pane was not reset: %+v", pane)
				}
			}
			if pane := m.logPanes[2]; pane.DetailID != 99 || pane.JobsCursor != 2 || pane.ScrollOffset != 4 || pane.HorizontalOffset != 8 {
				t.Fatalf("detail pane changed: %+v", pane)
			}
			updated, _ = m.togglePipelineFilter()
			if list := updated.(model).list; len(list) != 1 || list[0].ID != 10 {
				t.Fatalf("returning to active used wrong cache: %+v", list)
			}
		})
	}
}

func TestAllPipelineKeyFetchesFinishedRunsForBothProviders(t *testing.T) {
	for _, backend := range []string{"gitlab-graphql", "gitlab-rest", "github"} {
		t.Run(backend, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
			provider := providerGitLab
			cli := "glab"
			var response any
			statuses := []string{"success", "failed", "canceled", "skipped", "running"}
			script := "#!/bin/sh\n"
			switch backend {
			case "gitlab-graphql":
				var nodes []gitLabGraphQLPipeline
				for i, status := range statuses {
					nodes = append(nodes, gitLabGraphQLPipeline{ID: fmt.Sprintf("gid://gitlab/Ci::Pipeline/%d", 50-i), Status: strings.ToUpper(status), Ref: "main"})
				}
				response = map[string]any{"data": map[string]any{"project": map[string]any{"pipelines0": map[string]any{"nodes": nodes}}}}
				script += `case "$*" in
  *"graphql"*'pipelines(first: $limit)'*) ;;
  *) echo "expected unfiltered GraphQL query: $*" >&2; exit 1 ;;
esac
case "$*" in *"status:"*) echo "unexpected status filter" >&2; exit 1 ;; esac
`
			case "gitlab-rest":
				var pipelines []pipeline
				duration := 1.0
				for i, status := range statuses {
					pipelines = append(pipelines, pipeline{ID: 50 - i, Status: status, Ref: "main", StartedAt: "2026-10-06T10:00:00Z", Duration: &duration, Commit: commitInfo{Title: "CI", AuthorName: "Ada"}})
				}
				response = pipelines
				script += `case "$*" in
  *"graphql"*) echo "GraphQL unavailable" >&2; exit 1 ;;
  *"projects/:id/pipelines?"*) ;;
  *) echo "unexpected REST endpoint: $*" >&2; exit 1 ;;
esac
case "$*" in *"status="*) echo "unexpected status filter" >&2; exit 1 ;; esac
`
			case "github":
				provider, cli = providerGitHub, "gh"
				var runs []githubWorkflowRun
				for i, conclusion := range []string{"success", "failure", "cancelled", "skipped", ""} {
					status := "completed"
					if conclusion == "" {
						status = "in_progress"
					}
					runs = append(runs, githubWorkflowRun{ID: 50 - i, Status: status, Conclusion: conclusion, HeadBranch: "main"})
				}
				response = githubWorkflowRunsResponse{WorkflowRuns: runs}
				script += `if [ "$GH_REPO" != "owner/repo" ]; then echo "wrong repository" >&2; exit 1; fi
case "$*" in *"repos/{owner}/{repo}/actions/runs?"*) ;; *) echo "unexpected endpoint: $*" >&2; exit 1 ;; esac
case "$*" in *"status="*) echo "unexpected status filter" >&2; exit 1 ;; esac
`
			}
			script += "printf '%s\\n' \"$PIPELINE_TEST_RESPONSE\"\n"
			if err := os.WriteFile(filepath.Join(dir, cli), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(response)
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("PIPELINE_TEST_RESPONSE", string(data))
			t.Setenv("PATH", dir)
			m := model{provider: provider, repo: "owner/repo", mode: modePipelines, status: "active", limit: 10, listRequest: 1, width: 100, height: 20}
			updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
			m = updated.(model)
			applyFetch := func(cmd tea.Cmd) {
				t.Helper()
				msg := cmd().(pipelinesMsg)
				if msg.err != nil {
					t.Fatal(msg.err)
				}
				updated, _ := m.Update(msg)
				m = updated.(model)
				if m.loadingList || len(m.list) != len(statuses) {
					t.Fatalf("finished runs missing: loading=%v list=%+v", m.loadingList, m.list)
				}
				for i, p := range m.list {
					if p.ID != 50-i || p.Status != statuses[i] {
						t.Fatalf("pipeline %d = %+v, want ID %d status %s", i, p, 50-i, statuses[i])
					}
				}
				if !strings.Contains(ansi.Strip(m.View()), "all (including finished)") {
					t.Fatal("filter indicator disappeared after fetch")
				}
			}
			applyFetch(cmd)
			updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
			m = updated.(model)
			applyFetch(cmd)
			m = m.openLimitPicker()
			m.limitCursor = limitIndex(20)
			updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			m = updated.(model)
			batch := cmd().(tea.BatchMsg)
			applyFetch(batch[1])
			if m.status != "all" || m.limit != 20 {
				t.Fatalf("changing limit lost all view: status=%q limit=%d", m.status, m.limit)
			}
		})
	}
}
