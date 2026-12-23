# Repository instructions

- At the end of every turn that changes code, build the project with `make build` so `bin/glab-pipelines` contains the latest changes before handing the work back to the user.
- Run relevant tests before the final build.

## Deploy on the Sensory Mac

The CLI runs locally as `Viktor` from `/Users/Viktor/Code/glab-pipelines`. The shell uses the checkout's `bin/glab-pipelines` directly. No SSH, Git relay, installation step, or service restart is needed. Open TUI sessions pick up the new binary on relaunch.

After publishing `master` to `origin` (`git@github.com:nagy135/glab-pipelines.git`), run these commands from a clean checkout. Stop if the branch or revision differs from the intended release.

```sh
cd /Users/Viktor/Code/glab-pipelines
git status -sb
git pull --ff-only origin master
git rev-parse HEAD
make test
make build
test "$(command -v glab-pipelines)" = "$PWD/bin/glab-pipelines"
go version -m "$(command -v glab-pipelines)" | grep -F "vcs.revision=$(git rev-parse HEAD)"
glab-pipelines --help
```
