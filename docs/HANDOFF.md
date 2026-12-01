# Handoff

For whoever continues jenktui (a person or an agent). Read this first, then [TODO.md](../TODO.md) for what is left, [GLOSSARY.md](../GLOSSARY.md) for terms, and [ui-contract.md](ui-contract.md) before touching a screen.

## What it is

A Go 1.27 terminal UI for Jenkins built on Bubble Tea. The user supplies a Jenkins URL and an optional parent folder in a config file, logs in with a username and a password or API token, browses every job under that folder, curates named **Collections**, triggers builds from them, and watches each Collection's latest builds in a **Run Monitor**. The v1 feature set and the v0.2 developer features (open and copy, why-it-failed, test reports, notifications, abort and rerun, build context and history, `Ctrl+P`, Overview, log tools, `NO_COLOR`) are complete and released.

## Current state

- **Released:** `v0.4.0` added Parameter Presets (released at the owner's request, before a real-Jenkins check of them). `v0.3.0` added the nested Collections tree, the login "Remember me" box and terminal notifications (released at the owner's request, before a real-Jenkins check of a deep tree, which the owner has since done; its brew upgrade from `0.2.0` was checked on the owner's Mac). `v0.2.0` (six archives, macOS/Linux/Windows on amd64 and arm64, plus `checksums.txt`), the v0.2 feature set (see [plan-v0.2.md](plan-v0.2.md) and the v0.2 section of TODO.md); it was released before the real-Jenkins check of the new features. `v0.1.4` was the first with stage navigation and the console log (PR #2). `v0.1.3` is the first release with a Homebrew formula (`v0.1.1` and `v0.1.2` published a cask). `v0.1.2` added the UI improvements (aligned list columns with titles, relative job names, help panel, password login).
- **Parameter presets:** implemented (spec [spec-presets.md](spec-presets.md), plan [plan-presets.md](plan-presets.md)), covered by unit and end-to-end tests against the fake Jenkins; released in `v0.4.0`, not yet checked on a real Jenkins.
- **Install channels:** Homebrew formula in `dursunkoc/homebrew-tap` (`brew install dursunkoc/tap/jenktui`), `install.sh` (checked against the real release), release archives, `go install`. The formula upgraded the owner's Mac from `0.1.4` to `0.2.0` and then `0.3.0`; the owner has since tried it on Linux and run the Windows PowerShell steps (README and wiki Getting Started).
- **Verified:** CI is green (vet, gofmt, `go test -race`); there are unit tests per package and an end-to-end suite (`e2e_test.go`) against the fake Jenkins. The owner ran the app against their real Jenkins and reported it works. They did not itemise the checklist in TODO.md, so a server that behaves differently (parallel pipeline stages, Multibranch layouts, crumb settings) may still surprise. Stage and step logs (`l`) and the full log (`L`) were also checked there and work. That check predates v0.2: nothing added in v0.2 has run against a real Jenkins yet (see "Open work").
- **Not covered by tests:** the monitor's automatic 3s/30s polling schedule, the log view's own tick chain (the tests drive `logTickMsg` by hand), spinner animation, and a job deleted from Jenkins between loading and triggering.
- **Open work:** [TODO.md](../TODO.md): tech debt, known gaps in v1, and ideas for later. The real-Jenkins checks (v0.2, the nested tree and the general checklist), `brew install` on Linux and the Windows install steps are done. In priority order: (1) owner decisions: `token_command` and the stack-choice ADR; (2) the small tech-debt items. [plan-v0.2.md](plan-v0.2.md) is finished and kept as a record of how the work was split across agents. Timestamps in the console log are not shown: the log view strips Jenkins' hidden console notes, which is where the Timestamper plugin keeps them. The owner asked to drop that idea for now; if it returns, check a raw `consoleText` sample first to see whether the timestamps are hidden notes or the plugin's `timestamps/` endpoint.
- **Elsewhere:** the user wiki is a separate repo, `github.com/dursunkoc/jenktui.wiki`, kept locally beside this one at `../jenktui.wiki` (pages: Home, Getting Started, Configuration, Collections and the Run Monitor, Filtering, Keyboard Reference, Troubleshooting, Development). Update it when user-facing behaviour changes, and push it separately.

## Layout

| Path | Role |
|---|---|
| `main.go` | Composition root. Wires screens together: Menu → Catalog or Collections → Trigger → Run Monitor. Holds one monitor per Collection for the session. |
| `internal/config` | `config.toml` (hand-edited settings), `collections.toml` and `presets.toml` (both app-written; `PresetFile` is the trigger screen's preset store). Atomic writes, `0600`. No secrets. |
| `internal/jenkins` | Jenkins JSON API client: login check, job listing (recursive, Multibranch aware), parameter definitions, trigger with CSRF crumb, queue resolution, build status, pipeline stages, console and stage logs, build context (causes, changes, parameters) and history, test reports, stop and cancel, folder colours and the queue list, job and build URLs from the configured base. |
| `internal/jenkins/jenkinstest` | Fake Jenkins for tests (`httptest`). Models folders, Multibranch, parameters, queue, wfapi stages, crumbs, build history, causes and changes, test reports, stop and cancel; honours `tree=`. |
| `internal/branchfilter` | Pure glob matcher and filter for Multibranch branch names. |
| `internal/paramsmerge` | Pure logic that finds Common Parameters across jobs and resolves final values per job. |
| `internal/ui/core` | `Screen` interface, `Router` (with `Ctrl+P` and the optional `Pauser`, `Resumer` and `Busy` interfaces), theme (`ApplyColorEnv` for `NO_COLOR`), keymap, `Loading` spinner. Documented in `docs/ui-contract.md`. |
| `internal/ui/presets` | Presets screen from the menu: every preset grouped by job with the shared preview, trigger (through `core.PresetOpener`), rename, delete and bulk delete; MISSING jobs delete-only. Own `Store` interface, wired in `main.go`. |
| `internal/ui/overview` | Overview from the menu: each Collection's failed, running, queued and missing jobs, counted from folder `color` listings. |
| `internal/ui/palette` | `Ctrl+P` jump: Collections and jobs, `Enter` opens a Collection's Run Monitor or the catalog filtered to a job. |
| `internal/sysint` | Opening the browser, copying, desktop notifications and the bell, with injectable runners. Notifications go through the terminal (OSC 9/777/99) when it supports them, else `osascript` or `notify-send` with the embedded icon (`docs/icon/make_icon.py`). Tests swap `newSys` in `main.go` so they never start a real process. |
| `internal/ui/widgets` | Filterable multi-select list (text filter with wildcards, status filter, reorder) with name, branch and status columns. A blank line, the filter row, a blank line and the column titles (Pipeline, Branch, Status) sit above the rows. |
| `internal/ui/entry` | Splash, first-run setup, login, menu. |
| `internal/ui/catalog` | Job Catalog screen and the shared Branch Filter panel. |
| `internal/ui/collections` | Collections tree (`tree.go`: folders and jobs, expand/collapse, select, trigger, move/copy), folder picker (`dest.go`), job picker. |
| `internal/ui/params`, `internal/ui/trigger` | Parameter form widgets and the single/multi-job trigger flow, including the preset step (preview, last-used cursor, number keys, rename with `r`, delete with `d`, save with `s`) and starting from a given preset (`Deps.Preset`, `core.PresetOpener`). |
| `internal/presetview` | The shared preset preview (`Lines`): plain data in, plain lines out, used by every screen that previews a preset. |
| `internal/ui/monitor` | Per-Collection Run Monitor and its polling. `seams.go` lists the hooks features use; each feature lives in its own file (`actions.go`, `abort.go`, `rerun.go`, `testreport.go`, `notify.go`, `history.go`, `display.go`, `logview.go`, `logsave.go`). |

Screens receive their dependencies through constructors (listers, factories, file paths) and never import each other. `main.go` is the only place that knows the whole graph. Keep it that way: it is what makes each screen testable with a fake.

## Decisions that are settled

These were agreed with the user. Change them only if the user asks.

- **Credentials are never stored.** Username and password or API token are asked on every start and live in memory inside the client. Parameter presets skip `password` parameters too.
- **Go with Bubble Tea** (the user chose it over Python with Textual).
- **Config:** TOML, `~/.config/jenktui/`, overridable with `JENKTUI_CONFIG_DIR`. Settings and Collections are separate files so the app never rewrites the hand-edited one except for Branch Filter patterns.
- **Branch Filter** is one global list of case-sensitive globs on the decoded branch name. It only affects browsing and picking, never branches already in a Collection.
- **Run Monitor belongs to a Collection.** It tracks the latest build of every job in it, hides successful jobs by default (`s` toggles), polls every job at 30s and running or queued ones at 3s. It is not a global feature.
- **Missing jobs** stay in a Collection, marked missing, skipped when triggering, and are never removed silently.
- **Abort and rerun are in (v0.2).** Still out: multiple servers, credential storage.
- **Notifications fire only from the Run Monitor on show** (bell and desktop, `notify` in `config.toml`): the Router delivers replies only to the top screen, so a monitor that is covered or left does not poll and does not notify. Changing that needs a Router change.
- **No app bundle for notifications.** A notifier app built at run time (for a custom icon and click action on macOS) is blocked by the owner's corporate endpoint-privilege tool, which asks for admin rights. Notifications use the terminal's own mechanism or `osascript`, and the click-to-failure flow is a focus event plus `!` inside the TUI.
- **URLs to open or copy** are built from the configured `jenkins_url` (`Client.JobURL`, `Client.BuildURL`), never from the `url` Jenkins reports: its own root URL is often internal or a default.

## Conventions

- **Bubble Tea:** all async work is a `tea.Cmd`; no goroutines of our own. Screens that poll or fetch use a generation counter (monitor) or sequence number (collections) and drop stale messages. Spinner ticks stop when nothing is loading, so idle screens do not redraw.
- **Loading feedback:** blocking `Modal` when a screen has nothing to show yet, header spinner when old data stays visible (`core.Loading`, 500ms minimum visible time). The Run Monitor shows the header spinner only for its first load and for `R`, never for automatic polls.
- **Covered screens:** the Router delivers replies only to the top screen. A screen covered by a push gets `Pause()` (if a `Pauser`), and `Resume()` when uncovered; a screen in the middle of a one-shot request reports `Busy()` so `Ctrl+P` waits. A covered Run Monitor does not notify.
- **Run Monitor seams:** `internal/ui/monitor/seams.go` lists the hooks (appliers, flash, detail sections, confirm prompt, overlay, per-feature state) that let features live in their own files; read it before adding one. Feature data keyed by job and build lives in `md`/`ma` state, never on `runState`, and fetches remember the epoch they started in so a reply lost while the monitor was not on top is fetched again.
- **Keys:** reuse `core.KeyUp/Down/Enter/Back/Filter/Quit`. Screens with many keys implement `core.FullHelper`: `Keys()` returns only the few main ones for the help bar and `FullHelp()` groups all of them for the `?` panel (see `docs/ui-contract.md`). In a list, text typed into the filter box includes spaces; `↓` moves focus to the list and `↑` on the first row returns to the box.
- **Job names** are shown relative to the Parent Job, and a Multibranch branch as `project › branch` with the decoded branch name: build them with `catalog.JobName(job, parent)` (a `core.JobName`) or `catalog.Row`. List items keep the full name as `Key` (filtering, selection, saved Collections) and put the project in `Label`, the branch in `Branch`; the list draws name, branch and badge as aligned columns sized to all its items, with the folders in the name column separated by a muted " › ". In e2e tests a job path such as `team/api/build` also matches that list form (helper `has`), so one expectation works on lists and on the Run Monitor and trigger screens, which print the path. The Run Monitor gets the names through `monitor.SetNames` and the trigger screen through `trigger.Deps.Names`; a job they have no name for is shown with `core.RelName`.
- **Styling:** use the theme, never literal colours. Selected rows are bold accent, the cursor row is reverse video.
- **Tests:** plain `go test`, driving `Update` with messages against `jenkinstest`; no real terminal and no sleeping. `e2e_test.go` in the root package drives the whole app through `newDeps` (the production wiring) using helpers in `e2e_helpers_test.go` (`newApp`, `key`, `typeText`, `screenText`, ...). Timers are dropped, so advance the monitor with `R`. Add a scenario there when a change spans screens. Anything time-based takes an injectable clock. Run `gofmt -l .`, `go vet ./...`, `go test -count=1 ./...` before committing; CI also runs `-race`.
- **Docs:** when behaviour changes, update README (keys, config), GLOSSARY (terms only, no implementation detail) and `docs/ui-contract.md` (if `core` changes) in the same change.

## Jenkins facts that bit us or will

- **CSRF crumb:** on Jenkins 2.176+ the crumb is tied to the web session. The client keeps a cookie jar so the session cookie from `/crumbIssuer` returns with the POST. If the crumb endpoint refuses (403), the trigger proceeds without one and lets the POST decide. A 403 on the POST is reported as `ErrForbidden` with Jenkins' own text; only 401 means bad credentials. The owner's Jenkins accepts triggers with this approach; servers with other crumb or proxy settings may behave differently, and the error text now says why.
- **Queue items** return 404 shortly after a build starts. `ResolveQueue` reports `ErrQueueItemGone`, and the monitor then falls back to the job's last build if it started after the trigger.
- **Console log** comes from `/logText/progressiveText?start=N` (`Client.ConsoleText`): the body is the new bytes, `X-Text-Size` is the next offset and `X-More-Data: true` means the build is still writing. The monitor's log view (`logview.go`) is a bordered modal that fills the body, with line numbers (they keep counting after old lines are dropped), `/` find using `widgets.Glob` (the list filter's wildcards), `n`/`N` and `:` go to line; while its input is open it takes every key, and `FullHelp` is nil so `?` is typed text. It polls at the fast interval while more data is expected, keeps at most 10,000 lines, and strips terminal escapes and Jenkins' hidden console notes (`ESC[8mha:////…ESC[0m`). Messages carry `logGen` so a closed log drops late chunks.
- **Stage and step logs** come from `/execution/node/<id>/wfapi/log` (`Client.StageLog`, a JSON body whose `text` is HTML that is reduced to plain text; 404 is `ErrNoStages`). Node ids are `Stage.ID` from `wfapi/describe`. The run-level `wfapi/describe` lists stages WITHOUT their steps and a stage node's own log holds none of their output (a first version used the stage id directly and showed nothing on a real Jenkins). So a stage's log is its steps: `Client.StageSteps` reads `/execution/node/<stageId>/wfapi/describe` (`stageFlowNodes`), then each step's log is fetched under a heading; the stage's own node is only the fallback when it has no steps; there is no offset, so a running build's stage log is refetched whole every fast interval. The step lookup was confirmed on the owner's real Jenkins (stage and step logs work); no delimiter-based log slicing was needed.
- **Pipeline stages** come from `/wfapi/describe`. Freestyle jobs and servers without the plugin return 404 (`ErrNoStages`), which the UI treats as "badge only". Parallel stages are read as children of one stage; real Jenkins may report them differently.
- **Multibranch:** detected by `_class` containing `WorkflowMultiBranchProject`. Branch job names are URL-encoded (`feature%2Fx`) and stay encoded in job keys and in `collections.toml`; the decoded name is only for matching and display.
- **`tree=` queries:** real Jenkins honours them, and so does the fake (`jenkinstest` filters responses the same way). Every field the client decodes must be named in its query, including the sub-fields of objects: a field named without `[...]` comes back as a `{_class}` stub.
- **Build context:** the Run Monitor polls `BuildStatus` constantly, so it stays lean; causes, changes and parameters come from `BuildContext`, fetched once per build. Pipelines report commits in `changeSets`, freestyle jobs in `changeSet` (modern cores send both: prefer `changeSets`). `actions` is a mixed list with nulls and `{}` entries, so every field in it is optional when decoding. A password parameter is detected by its `_class` (`PasswordParameterValue`), never by a missing value.
- **Test report:** `/testReport/api/json` (`Client.TestCounts` for the cheap counts, `Client.TestReport` for the failed cases). 404 means no report (`ErrNoTestReport`): the details show no counts and `t` flashes `no test report for this build`. Reports of matrix and Maven-module builds have no top-level suites; their suites sit under `childReports[].result`, which `TestReport` walks.
- **Stop and cancel:** `POST .../stop` and `/queue/cancelItem?id=N` answer 302 (or 204); the client does not follow the redirect and treats a redirect to anything other than the build or queue page as a login or proxy problem. A cancelled queue item stays readable with `cancelled: true`.
- **Status badges** come from the job's `color` field (`StatusFromColor`); the Run Monitor uses each job's last build result instead.

## Working with this repo

- **README screenshots** (`docs/images/*.png`) are generated, not captured: `SHOT_DIR=$PWD/docs/screenshots/frames go test -tags screenshots -run TestScreenshots .` drives the real app against an invented "shop" fake Jenkins (`screenshots_test.go`) and writes ANSI frames; `uv run docs/screenshots/render.py` turns them into PNGs (macOS fonts, Pillow). Never feed it real Jenkins data; change the fixture in `screenshots_test.go` and regenerate when a screen changes.

- Go lives at `/opt/homebrew/bin/go` on the author's machine (installed with Homebrew); add it to `PATH` in non-interactive shells.
- The binary is built with `go build -o jenktui .` and is git-ignored.
- Parallel work went well when each task owned a disjoint package and the `core` contract stayed fixed. Keep `main.go` and `docs/ui-contract.md` edits with one owner at a time.
- The repo's remote is `https://github.com/dursunkoc/jenktui.git`. Do not push or create releases without the owner asking.
- **Git identity:** this repo has a repo-local identity, `dursunkoc <dursunkoc@gmail.com>`. The owner's global git identity is a work address that should not appear on this public repo, so keep the local setting and do not commit from another checkout without it.
- **`refs/notes/ai`:** a `git-ai` tool in the owner's environment attaches notes to commits and pushes that ref. It is not part of any branch and can be ignored.
- **GitHub tokens:** pushes use the owner's own credentials. Never ask for, paste or store a token. The release job uses the repo secret `HOMEBREW_TAP_TOKEN` (fine-grained, Contents read and write on the tap only); if releases start failing at the Homebrew step, check whether it has expired.

## Releasing

Releases are built by goreleaser from a pushed tag. The version comes from the tag; nothing in the code is edited to release.

1. `main` is green in CI and the real-Jenkins checklist in TODO.md is done.
2. Tag and push, with the next version number: `git tag -a vX.Y.Z -m "jenktui vX.Y.Z" && git push origin vX.Y.Z`.
3. `.github/workflows/release.yml` runs `go vet` and `go test`, then goreleaser builds archives for macOS, Linux and Windows (amd64 and arm64), writes `checksums.txt`, and creates the GitHub release with a generated changelog. Tags with a suffix such as `-rc1` are marked as pre-releases; a plain `v0.1.0` is a normal release.
4. Check the release page: six archives, the checksums, and `jenktui --version` from one of them.

Homebrew and the install script:

- Each release also updates the formula `jenktui` (`Formula/jenktui.rb`) in the tap repo `github.com/dursunkoc/homebrew-tap` (users run `brew install dursunkoc/tap/jenktui`). This needs, once: an initialised public repo `dursunkoc/homebrew-tap`, and a fine-grained token with Contents read and write on that repo, saved as the secret `HOMEBREW_TAP_TOKEN` in the `jenktui` repo. Without the secret the release job fails after the GitHub release has been created.
- The tap holds a formula, written by goreleaser's `brews` option (prebuilt binaries, macOS and Linux, no quarantine workaround). goreleaser marks `brews` deprecated in favour of `homebrew_casks`, so `goreleaser check` fails on that warning while `goreleaser release` still works. A cask was used for `v0.1.1` and `v0.1.2` and moved to a formula because casks do not work on Linux; the old `Casks/jenktui.rb` was deleted from the tap, since a formula and a cask of one name collide. Anyone with the cask installed runs `brew uninstall --cask jenktui` first. After a release, `brew update` then `brew upgrade jenktui` picks it up. The formula has not been through `brew audit`, so run `brew install dursunkoc/tap/jenktui` after a release.
- `install.sh` (macOS and Linux, no Go needed) downloads the latest release archive, verifies it against `checksums.txt`, and installs to `/usr/local/bin` or `~/.local/bin`. `JENKTUI_VERSION`, `INSTALL_DIR` and `JENKTUI_BASE_URL` override its defaults (the last one is for testing against a local server). It has been run against the real `v0.1.0` and `v0.1.1` releases, including the latest-release lookup and a pinned version.

To try the build without publishing anything, run `goreleaser release --snapshot --clean` (output goes to the git-ignored `dist/`). `goreleaser check` validates the config.

A pushed tag is cached by Go's module proxy and should not be moved. If a release is wrong, fix it and publish the next patch version. Versions are shown by `internal/version`: release builds get them from linker flags, `go install module@vX.Y.Z` builds from Go's build info, and other builds show `dev`.
