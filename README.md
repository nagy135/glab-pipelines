# glab-pipelines

<p align="center">
  <img src="docs/heading.jpeg" alt="glab-pipelines terminal interface" width="100%">
</p>

Interactive terminal UI for viewing and managing GitLab CI pipelines through `glab` and GitHub Actions workflow runs through `gh`.

The provider is detected from the current repository's `origin` remote. You can also select it explicitly with `--gitlab`, `--github`, or `--provider`.

## Prerequisites

- Go 1.22 or newer
- `glab` installed and authenticated for GitLab repositories, or `gh` installed and authenticated for GitHub repositories
- Access to the project or repository you want to inspect

Authenticate the CLI for your provider before running this tool:

```sh
glab auth login  # GitLab
gh auth login    # GitHub
```

## Build

Build the binary from the repository root:

```sh
mkdir -p bin && go build -o bin/glab-pipelines ./cmd/glab-pipelines
```

Or use the Makefile:

```sh
make build
```

## Run

Run directly with Go:

```sh
go run ./cmd/glab-pipelines
```

Run the built binary:

```sh
./bin/glab-pipelines
```

The repository also includes a convenience launcher that rebuilds into your user cache when source files change:

```sh
./glab-pipelines
```

## Usage

```sh
glab-pipelines                 # active pipelines, default
glab-pipelines running         # only running pipelines
glab-pipelines manual          # only manual pipelines
glab-pipelines pending         # any single status
glab-pipelines all             # newest pipelines regardless of status
glab-pipelines -R group/proj active
glab-pipelines --github -R owner/repo all
glab-pipelines --gitlab -R group/project active
```

If you run with `go run`, pass arguments after the package path:

```sh
go run ./cmd/glab-pipelines --github -R owner/repo active
```

For GitHub, `running`, `pending`, `success`, `failed`, `cancelled`, and the native GitHub Actions status/conclusion names are accepted. The default `active` view combines all queued and in-progress states.

Press `a` in the pipeline list to show the newest pipelines regardless of status, including finished pipelines and GitHub Actions runs. The header displays `all (including finished)` while this view is enabled. Press `a` again to restore your previous status filter (or `active` if you started with `all`). Both views use the configured pipeline limit; press `L` to change it.

## Configuration

Environment variables:

```sh
CI_TUI_PROVIDER=auto       # auto, github, or gitlab
CI_TUI_LIMIT=10            # newest pipelines/runs to show
CI_TUI_REFRESH=20          # pipeline/run detail refresh interval in seconds
CI_TUI_LOG_REFRESH=3       # job log refresh interval in seconds
CI_TUI_THEME=default       # startup color theme override

# Legacy names remain supported for compatibility:
GLAB_TUI_LIMIT=10          # newest pipelines to show
GLAB_TUI_REFRESH=20        # pipeline detail refresh interval in seconds
GLAB_TUI_LOG_REFRESH=3     # job log refresh interval in seconds
GLAB_TUI_THEME=default     # startup color theme override
```

Theme picker selections are saved to `~/.local/share/glab-pipelines/theme`. Active border selections are saved to `~/.local/share/glab-pipelines/border`.

Shortcut labels, breadcrumbs, and metadata use light backgrounds when the terminal reports a light appearance. Your selected theme and pipeline colors stay the same. Terminals that support color scheme notifications (mode 2031) update these labels while the app is running. Otherwise, the app checks the terminal background at startup.

While pipeline/run details or running job logs are being watched, a short ascending cue plays when a job succeeds and a descending cue plays when a job fails. Split panes continue watching independently.

On the pipeline list, `c` cancels the selected pipeline and all of its jobs. In pipeline details, GitLab uses `S` to play or retry a job and `c` to cancel that job. On GitHub, `S` reruns the selected completed job (and its dependent jobs), while `c` cancels the selected job's entire workflow run, matching the operations exposed by GitHub Actions. The code viewer shows resolved job scripts on GitLab and the workflow YAML from the run's commit on GitHub.

You can start another job as soon as you confirm the first. Each job shows `sending` while its request is pending. For manual GitLab jobs with `prod` in the name, type the exact job name and press Enter for each deployment. Canceling a pipeline or workflow run must wait for pending actions in that run to finish.

Themes: `default`, `gruvbox-material`, `tokyo-night`, `catppuccin`, `gruvbox`, `nord`, `dracula`, `kanagawa`, `everforest`, `rose-pine`, `onedark`, `solarized-dark`, `ayu`, `material`, `nightfox`, `sonokai`, `moonfly`, `oceanic-next`, `palenight`, `monokai`, `papercolor`, `edge`.

## Key Bindings

Press `W` to toggle wrapping the top keybinding bar across multiple rows.

Pipeline list:

- `a`: toggle all pipelines / previous status filter
- `j`/`k` or arrow keys: move selection
- `enter`: open pipeline details
- `c`: cancel the selected pipeline and all of its jobs when available
- `s`: split horizontally
- `v`: split vertically
- `ctrl+h`/`ctrl+j`/`ctrl+k`/`ctrl+l`: focus split left/down/up/right
- `cmd+shift+h`/`cmd+shift+j`/`cmd+shift+k`/`cmd+shift+l`: move the focused pane’s divider left/down/up/right
- `ctrl+n`/`ctrl+p`/`ctrl+f`/`ctrl+b`: scroll down/up/right/left
- `left`/`right`: scroll overflowing pane content horizontally
- `w`: toggle wrapping in the focused pane
- `x`: close focused split
- `o`: close all other splits
- `t`: open theme picker
- `b`: cycle active border style
- `r`: refresh
- `R`: choose the pipeline detail refetch interval
- `L`: choose how many pipelines to load
- `q`: quit
- `Q`: quit app from any screen

Pipeline detail:

- `j`/`k` or `up`/`down`: move jobs
- `p`: open jobs list
- `s`: split horizontally
- `v`: split vertically
- `ctrl+h`/`ctrl+j`/`ctrl+k`/`ctrl+l`: focus split left/down/up/right
- `cmd+shift+h`/`cmd+shift+j`/`cmd+shift+k`/`cmd+shift+l`: move the focused pane’s divider left/down/up/right
- `ctrl+n`/`ctrl+p`/`ctrl+f`/`ctrl+b`: scroll down/up/right/left
- `left`/`right`: switch between runs of a retried job (newest first, `right` goes to older runs); on jobs with a single run, scroll horizontally
- `w`: toggle wrapping in the focused pane
- `x`: close focused split
- `o`: close all other splits
- `t`: open theme picker
- `b`: cycle active border style
- `S`: start or retry selected job when available
- `c`: cancel selected job when available
- `l`: open logs for the selected job (or the run picked with `left`/`right`) in the focused split
- `C`: open the resolved code for the selected job in the focused split
- `u`: open the selected job on GitLab or GitHub
- `L`: toggle the latest five log lines below running and failed jobs in the focused pane (shown by default)
- `r`: refresh
- `R`: choose the pipeline detail refetch interval
- `q`: close the focused split, or quit with one pane
- `esc`: go back

Jobs list:

- `j`/`k` or arrow keys: move selection
- `s`: start or retry selected job when available
- `c`: cancel selected job when available
- `l`: open logs
- `C`: open the resolved job code
- `u`: open the selected job on GitLab or GitHub
- `w`: toggle wrapping in the focused pane
- `t`: open theme picker
- `b`: cycle active border style
- `r`: refresh
- `R`: choose the pipeline detail refetch interval
- `q`: go back

Logs:

- `j`/`k` or arrow keys: scroll
- `pgup`/`pgdn`: page
- `g`: top
- `G`: bottom
- `s`: split horizontally
- `v`: split vertically
- `ctrl+h`/`ctrl+j`/`ctrl+k`/`ctrl+l`: focus split left/down/up/right
- `cmd+shift+h`/`cmd+shift+j`/`cmd+shift+k`/`cmd+shift+l`: move the focused pane’s divider left/down/up/right
- `ctrl+n`/`ctrl+p`/`ctrl+f`/`ctrl+b`: scroll down/up/right/left
- `left`/`right`: scroll overflowing pane content horizontally
- `w`: toggle wrapping in the focused pane
- `#`: toggle line numbers
- `x`: close focused split
- `o`: close all other splits
- `/`: search logs incrementally
- `t`: open theme picker
- `b`: cycle active border style
- `n`: next job, or next search match after confirming search
- `N`: previous search match after confirming search
- `r`: reload
- `q`: close the focused split, or quit with one pane
- `esc`: go back

The code viewer uses the same scrolling, wrapping, line-number, split-pane, and search controls as logs. It shows the resolved `before_script`, `script`, and `after_script` from the selected pipeline's commit.

Pane resizing moves the nearest divider on that axis by two columns or one row. For example, `cmd+shift+l` grows the left pane, while `cmd+shift+h` grows the right pane. The opposite direction shrinks that pane. Panes keep a minimum size, and split proportions are preserved when the terminal is resized.

Cmd+Shift+letter bindings require a terminal that distinguishes these keys using extended keyboard reporting. The app enables the [kitty keyboard protocol](https://sw.kovidgoyal.net/kitty/keyboard-protocol/) on supporting terminals, where Command is reported as Super. `ctrl+shift+arrow` keys provide the same resizing controls when the terminal does not forward Cmd+Shift+letters.

## Development

Common commands:

```sh
make fmt
make tidy
make test
make build
```

Equivalent Go commands:

```sh
go fmt ./...
go mod tidy
go test ./...
mkdir -p bin && go build -o bin/glab-pipelines ./cmd/glab-pipelines
```

## Repository Layout

```text
cmd/glab-pipelines/   executable application package
go.mod                Go module definition
go.sum                locked module checksums
Makefile              common development commands
glab-pipelines        convenience launcher script
```
