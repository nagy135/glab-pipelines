package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitHubLogCommandsRetryEscapeSequencesAndSanitize(t *testing.T) {
	for _, inline := range []bool{false, true} {
		name := "full"
		if inline {
			name = "inline"
		}
		t.Run(name, func(t *testing.T) {
			callsPath := mockGitHubLogsCLI(t, `
case "$*" in
  */logs*)
    case "$*" in
      *--allow-escape-sequences*) printf '\033[31mfailed\033[0m\033]0;untrusted title\007\n' ;;
      *)
        printf 'partial response'
        printf '%s\n' 'the response contains terminal escape sequences; pass --allow-escape-sequences to output it anyway' >&2
        exit 1 ;;
    esac ;;
  *) printf '%s\n' '{"id":42,"status":"completed","conclusion":"failure"}' ;;
esac
`)
			j := job{ID: 42, Status: "failed"}
			if inline {
				msg := fetchInlineLogCmd(providerGitHub, "owner/repo", j, 1, 1)().(inlineLogMsg)
				if msg.err != nil {
					t.Fatal(msg.err)
				}
				if got := strings.Join(msg.lines, "\n"); got != "failed" {
					t.Fatalf("inline logs = %q, want sanitized log", got)
				}
			} else {
				msg := fetchLogsCmd(providerGitHub, "owner/repo", j, 1, 1)().(logsMsg)
				if msg.err != nil || msg.statusErr != nil {
					t.Fatalf("logs error = %v, status error = %v", msg.err, msg.statusErr)
				}
				if msg.logs != "\x1b[31mfailed\x1b[0m\n" {
					t.Fatalf("logs = %q, want colors kept and the title sequence removed", msg.logs)
				}
			}
			calls, err := os.ReadFile(callsPath)
			if err != nil {
				t.Fatal(err)
			}
			want := "owner/repo|api repos/{owner}/{repo}/actions/jobs/42/logs\n" +
				"owner/repo|api repos/{owner}/{repo}/actions/jobs/42/logs --allow-escape-sequences\n"
			if !inline {
				want += "owner/repo|api repos/{owner}/{repo}/actions/jobs/42\n"
			}
			if string(calls) != want {
				t.Fatalf("gh calls = %q, want %q", calls, want)
			}
		})
	}
}

func TestGitHubLogFetchCompatibilityAndErrors(t *testing.T) {
	for _, tt := range []struct {
		name      string
		response  string
		wantError string
		wantCalls int
	}{
		{
			name: "older CLI without escape flag",
			response: `case "$*" in
  *--allow-escape-sequences*) printf '%s\n' 'unknown flag: --allow-escape-sequences' >&2; exit 1 ;;
  *) printf 'plain log\n' ;;
esac`,
			wantCalls: 1,
		},
		{
			name:      "unavailable logs remain an error",
			response:  "printf 'gh: HTTP 404\\n' >&2; exit 1",
			wantError: "gh: HTTP 404",
			wantCalls: 1,
		},
		{
			name:      "retry is bounded",
			response:  "printf '%s\\n' 'the response contains terminal escape sequences; pass --allow-escape-sequences to output it anyway' >&2; exit 1",
			wantError: "the response contains terminal escape sequences",
			wantCalls: 2,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			callsPath := mockGitHubLogsCLI(t, tt.response)
			out, err := fetchProviderLogs(providerGitHub, "owner/repo", 42, false)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("error = %v, want %q", err, tt.wantError)
				}
			} else if err != nil || string(out) != "plain log\n" {
				t.Fatalf("logs = %q, error = %v", out, err)
			}
			calls, err := os.ReadFile(callsPath)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Count(string(calls), "\n"); got != tt.wantCalls {
				t.Fatalf("gh calls = %d, want %d", got, tt.wantCalls)
			}
		})
	}
}

func mockGitHubLogsCLI(t *testing.T, response string) string {
	t.Helper()
	dir := t.TempDir()
	callsPath := filepath.Join(dir, "calls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$GH_REPO|$*\" >> \"$GH_LOG_TEST_CALLS\"\n" + response + "\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GH_LOG_TEST_CALLS", callsPath)
	t.Setenv("PATH", dir)
	return callsPath
}
