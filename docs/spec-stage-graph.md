# Spec: The Stage Graph (a vertical, Blue-Ocean-style view of a build's stages, with parallel branches)

Status: decisions agreed with the owner on 2026-12-11 (a grilling session; every recommendation accepted). Implemented and merged into `main` (unreleased: the latest release is `v0.6.1`; the owner's real-Jenkins checks are open, see TODO.md "Stage Graph"). Terms (**Stage**, **Parallel Branch**, **Stage Graph**) are in GLOSSARY.md.

Built from the branch `stage-graph` (tickets 01 to 06), now on `main`. Deviations from the text below are listed under "As built" at the end; the owner's real-Jenkins checks are open.

## Problem Statement

The Run Monitor shows the stages of a running build as one horizontal line under its row (`✔ Build → ⟳ Test → ○ Deploy`). It has three weaknesses:

- **One line only.** Stages cannot be told apart at a glance, and a Pipeline with many stages is cut at the screen edge.
- **Parallel stages are not drawn.** Jenkins' stage data (`wfapi`) has no parent or parallel marker, so parallel branches arrive as a flat list of stages. The client reads a stage's `stageFlowNodes` as parallel children, but the run-level `describe` leaves them empty on real Jenkins (HANDOFF), so in practice nothing is ever drawn as parallel.
- **No Blue Ocean look.** Users who know Jenkins' Blue Ocean screen expect nodes joined by a line, finished parts coloured, and parallel branches fanning out.

## Solution

1. **A Stage Graph:** a vertical drawing of a build's stages, one node per stage with a connector between them and a stage's Parallel Branches listed under it. It replaces the horizontal line, and the Details view uses the same drawing.
2. **Structure from a plugin.** Jenkins' own data has no parallel information, so the client asks, in order, the **Pipeline Graph View** plugin, then **Blue Ocean**'s REST API, then plain `wfapi`. The first that answers is remembered per server. With neither plugin the stages are a flat list and jenktui never guesses at parallelism.

## The Stage Graph

### In the Run Monitor list

Only a **running** build has a Stage Graph (successful builds keep no stages; a failed build opens its Details with `Enter`, as today).

- **Cursor build:** the build under the cursor shows its graph directly under its row, indented 4 columns:

  ```
  ▸ ● RUNNING  shop/api   #412  1m36s / ~4m
      ●─ Provision        12s
      │
      ◉─ Test             1m02s
      ├─ ✔ unit           20s
      └─ ⟳ integration    42s
      │
      ○─ Deploy
  ```

- **Other running builds:** no extra line. Their Note column carries a muted summary: `<running stage> · <k> of <n>`, where `n` is the number of top-level stages and `k` the position of the first running one. With a parallel stage running, the stage's own name is used. A build with no stage information yet keeps its ordinary note.
- **Scrolling:** the list scrolls by line, so a graph taller than the screen is never cut off. The cursor still moves from build to build; there are no new keys.
- **Height:** if the graph does not fit the lines available, the connector lines between stages are dropped first (the graph is then compact), and only after that does the list scroll.

### Nodes, connectors and colours

| Stage state | Node | Colour |
|---|---|---|
| finished, success | `●` | green (`OK`) |
| running | `◉` (static, no animation) | blue (`Running`) |
| waiting (queued, not executed) | `○` | muted |
| failed | `✘` | red (`Fail`) |
| unstable | `●` | warning (`Warn`) |
| paused for input | `⏸`, with the text "waiting for input" beside it | warning |
| aborted, skipped | `⊘` | muted |
| unknown | `?` | muted |

- **Connector:** the `│` between two stages takes the colour of the stage above it, so the finished part of the pipeline reads green and the rest does not.
- **Without colour** (`NO_COLOR`), the shapes alone tell the states apart. Nothing is animated, because the screen refreshes every 3 seconds anyway.
- **Parallel Branches** sit under their stage as a stacked list, never side by side, so the graph always fits the narrowest terminal. Each branch line starts `├─ ` (the last `└─ `) and a state icon (`✔ ⟳ ○ ✘ ⏸ ⊘ ⚠`, as the horizontal line used).
- **Stages in a row inside one branch** are drawn as a nested chain under the branch, one level deeper, each with its own icon and colour:

  ```
  ◉─ Test
  ├─ ◉ integration
  │  ✔ setup
  │  ⟳ run
  └─ ✔ unit
  ```

- **Many branches:** a parallel stage with more than 6 branches shows every running, failed, unstable and paused branch, and folds the finished successful ones into one line, `✔ 8 more succeeded`. Folding applies in the list only; the Details view shows every branch (it scrolls, and each branch needs its log).
- **Durations:** each stage and branch shows its time, right-aligned: the final time for a finished one, the elapsed time for the running one, nothing for a waiting one. On a narrow terminal the durations are dropped before any name is cut; names are cut with `…`. The name and duration are two columns of one `widgets.Table`, with the node, connector and indent inside the first cell (the Columns rule in `docs/ui-contract.md`).

### In the Details view

The Details view (`Enter`) draws the same Stage Graph in place of today's plain list of stage lines. It keeps what it has today:

- the stage cursor (`↑`/`↓`) moves over stage, branch and chain rows (connector lines are not selectable);
- `l` opens the Console Log of the highlighted stage or branch, `L` the whole build, `Esc` goes back;
- a failed build opens with the cursor on its first failed stage (its first failed branch when it has branches);
- durations sit in a right-aligned column next to the graph.

Finished builds that are not successful fetch their stages for the Details view on demand, as today.

## Where the structure comes from

### Sources, in order

1. **Pipeline Graph View** (`pipeline-graph-view`, actively maintained). `GET <run>/stages/tree` returns `{status:"ok", data:{complete, stages:[…]}}`. Each stage has `id`, `name`, `state` (queued, running, paused, skipped, not_built, finished, success, unstable, failure, unknown, aborted), `type` (`STAGE` or `PARALLEL`), `startTimeMillis`, `totalDurationMillis` (null while running), `children` (the parallel branches, each `type: PARALLEL`), and `nextSibling` (the next stage in a branch's sequential chain). The order of the top-level `stages` array is the order of the flow.
2. **Blue Ocean** (deprecated, in maintenance mode, but widely installed). `GET /blue/rest/organizations/jenkins/pipelines/<job>/runs/<n>/nodes/` returns nodes with `id`, `displayName`, `state` (RUNNING, FINISHED, QUEUED, PAUSED, SKIPPED, NOT_BUILT), `result` (SUCCESS, FAILURE, UNSTABLE, ABORTED, NOT_BUILT, UNKNOWN), `type` (`STAGE` or `PARALLEL`), `firstParent` (the id of the stage that contains a branch, or null), `edges` (the ids of the next nodes), `durationInMillis` and `startTime`.
3. **`wfapi`** (`<run>/wfapi/describe`, as today). Stages come back flat. A stage's `stageFlowNodes` are steps, not branches, and are no longer drawn as parallel children.

Both plugins' GET endpoints use the same login as the rest of the client and need no crumb.

### Which one answers

- On the first stage fetch for a server, the client tries the sources in order within that same refresh. The first that returns a usable answer is remembered for the server, so later refreshes make one request per running build.
- A 404 (or a non-JSON answer such as a login page) means "this source is absent": the next one is tried. When no plugin answers, "none" is remembered for the session and `wfapi` is used from then on. Restarting jenktui probes again.
- A source that has answered stays chosen. A later 404 for one run falls back to `wfapi` for that run only and does not drop the source.
- When a plugin answers, it supplies structure, states and times together, and `wfapi` is not called for that run.
- Polling is unchanged: running builds every 3 seconds, stages only while the build runs or its Details are open.

### State mapping

All three sources map to the client's existing stage states (success, failed, running, not-executed, paused, aborted, unstable, unknown):

| Source value | Stage state |
|---|---|
| PGV `success`, `finished`; Blue Ocean `FINISHED` + `SUCCESS` | success |
| PGV `failure`; Blue Ocean `FINISHED` + `FAILURE` | failed |
| PGV `running`; Blue Ocean `RUNNING` | running |
| PGV `queued`, `not_built`; Blue Ocean `QUEUED`, `NOT_BUILT` | not-executed |
| PGV `skipped`; Blue Ocean `SKIPPED` | aborted (drawn `⊘`) |
| PGV `paused`; Blue Ocean `PAUSED` | paused |
| PGV `unstable`; Blue Ocean `UNSTABLE` | unstable |
| PGV `aborted`; Blue Ocean `ABORTED` | aborted |
| anything else | unknown |

## Data model and code

- **`jenkins.Stage`** gains `Parallel bool` (this stage is a Parallel Branch). `Children` keeps meaning "nested under this stage": a stage's `Parallel` children are its branches, and a branch's non-parallel children are its chain of stages in a row. It also gains the start time, so a running stage's elapsed time can be shown.
- **A new client method** (alongside `Client.Stages`) reads the structure, tries the sources in order and remembers the answer. The Blue Ocean URL is built from the Job's path (`pipelines/<a>/pipelines/<b>`, and for a Multibranch branch `.../branches/<name>`, the branch name double-encoded); this is the riskiest part and is on the real-Jenkins check list below.
- **The drawing** lives in `internal/ui/monitor` (new file for the graph). It replaces `stageRow` and `stageText`'s ` [a ‖ b]` text, and `detailView`'s stage lines. Step fetching for logs (`StageSteps`) is unchanged.
- **The fake Jenkins** (`internal/jenkins/jenkinstest`) serves the Pipeline Graph View JSON and the Blue Ocean `nodes` JSON, with a switch for which plugins are installed.

## Out of scope

- Side-by-side columns for parallel branches (Blue Ocean's own layout) and any horizontal layout.
- Guessing parallelism from overlapping times when no plugin is installed.
- Approving or aborting a paused (`input`) stage. It is drawn only. That is the separate idea in TODO.md.
- Animation, a per-stage estimate or progress bar, and new keys.
- Pipeline Graph View's other endpoints (steps, logs); logs keep using the `wfapi` and flow-node endpoints.

## Tests

- **Client:**
  - Each source parsed from fixture JSON into `Stage` trees (branches, a chain inside a branch, a paused stage, a failed branch).
  - The order of probing, the 404 fallback, "neither installed" giving the flat list, a source staying chosen after a later 404, and one request per refresh once a source is known.
  - The state mapping table.
- **Drawing** (a test for each layout rule, with the node, connector and duration columns checked at the same screen column on every row):
  - The cursor build shows the graph; other running builds show `Test · 2 of 5` in the Note column.
  - A chain inside a branch, a paused node with its text, and wide-character names.
  - More than 6 branches folding, in the list but not in the Details view.
  - Connector lines dropped when the graph does not fit, then scrolling by line.
  - At `core.MinWidth`: durations dropped before names are cut.
  - No colour: the shapes distinguish the states.
- **Details view:** the stage cursor skips connectors, `l` opens the right stage or branch, and a failed build opens on its first failed branch.
- **Existing tests** that assert the old horizontal line or the ` [a ‖ b]` text (for example in `monitor_test.go`) are updated, not deleted. The README screenshots are regenerated.

## Docs in the same change

- **README:** the Run Monitor bullet describes the Stage Graph, the plugins it needs for parallel branches, and the Note-column summary.
- **`docs/ui-contract.md`:** the running-stage line becomes the Stage Graph; the Details view draws it; the Stage and Parallel Branch rules.
- **`docs/HANDOFF.md`:** the data sources and how the first one that answers is remembered; the changed reading of `stageFlowNodes`.
- **GLOSSARY.md:** Stage, Parallel Branch and Stage Graph (already added).
- **Wiki:** the Run Monitor page, and a short note that parallel branches need Pipeline Graph View or Blue Ocean.

## Check on the real Jenkins (by the owner, after the build)

Only the owner's Jenkins can prove these; the documented JSON shapes are the best available until then. Mark each "checked by the owner" in the docs only after the owner has run it:

- Which of the two plugins is installed, and that the Stage Graph shows a real run with parallel branches.
- Pipeline Graph View's URL prefix on the installed version (`stages/tree` is current; older versions used another prefix, unconfirmed).
- Blue Ocean's URL for a folder job and a Multibranch branch (the double-encoded branch name).
- That `finished` and the states above map the way the table says.
- That the plugins' node ids and the `wfapi` ids agree (not needed by this design, since a plugin answers on its own, but worth knowing).
- The real shape of a branch's sequential chain (children vs nextSibling): the client reads both, a chain under the branch's `children` and one hanging off the branch node as its `nextSibling`.

If a graph looks wrong, the owner can paste the plugin's JSON for one run, with job names removed if wanted. Never a token.

## Delivery

- **Branch** `stage-graph`, from `main`.
- **Commits:** one per ticket, in this order: (1) the Stage Graph in the list from `wfapi`; (2) the Details view; (3) parallel branches from Pipeline Graph View; (4) Blue Ocean as the second source and (5) folding many branches, which can be built in parallel; (6) screenshots, wiki and the final pass. Each carries its own docs.
- **Checks before each commit:** `gofmt -l .`, `go vet ./...`, `GOOS=linux GOARCH=386 go vet ./...` and `go test -count=1 ./...`.
- **Release:** merged and released only when the owner asks, together with the aligned columns as `v0.7.0` unless the owner says otherwise.

## As built

Where the implementation differs from, or settles a question left open by, the text above:

- **Expand and collapse replaces "graph under the cursor build" (owner's later decision, 2026-12-11).** Each job has a marker in the Pipeline cell (`+` collapsed, `-` expanded; ASCII so it cannot be mistaken for the cursor `▸`). Jobs start collapsed and show the Note summary; `→` expands and `←` collapses the job under the cursor; several can be open at once. Running builds, and finished builds that are not successful, can expand (a failed build's stages are fetched the first time); successful, queued and stageless builds have no marker. The state is kept per job and build number, so a new build starts collapsed. Everything the text above says about the graph "under the cursor build" or "other running builds" now reads "an expanded job" and "a collapsed job". A finished non-successful build shows a marker until a fetch finds it has no stages.

- **Tall graphs** follow the first running line; there is no scroll key.
- **Details density (fix, 2026-12).** The Details view always drew connectors, so at the minimum terminal height only 5 stages showed. It now follows the list's rule: when the graph does not fit the lines under the header the connectors are dropped first (one line per stage), and only then does it scroll, with a muted `↑ N more` / `↓ N more` line at an edge that hides stages (from the same line budget, not selectable).
- **Nothing is dropped (fix, 2026-12).** The graph drew only `Parallel` children under a stage and only non-`Parallel` ones under a branch, so stages nested in a stage (Pipeline Graph View sends them as `STAGE` children of a `STAGE`; declarative sequential stages) never showed. A stage's non-`Parallel` children are now drawn as a chain under it, one level deeper, and every level is drawn and selectable. `Parallel` children of a stage are still its branches. The real shape of these cases is unconfirmed on a real Jenkins. The sources keep every node too (Blue Ocean orphans and chains of stages, a top-level `nextSibling` in Pipeline Graph View; HANDOFF).
- **Branches** are the `Children` marked `Stage.Parallel` (the plugins set it); `Children` of a `wfapi` stage are steps and are never drawn as branches. Other children are drawn as nested stages (see below).
- **"None" is remembered only after wfapi answered.** A freestyle job (wfapi 404 too) teaches nothing, so the plugins are probed again until a Pipeline job answers.
- **Blue Ocean edge-following** covers chains inside a branch and rows of stages nested in a stage. Top-level stages keep the order of the node list.
- **Blue Ocean branch detection:** a job is a Multibranch branch when its parent is a Multibranch Project that `ListCatalog` has seen, or when its last path segment contains `%`. A branch named `main` is recognised only after the catalog was read.
- **`startTime`** (Blue Ocean) is assumed to be an ISO-8601 timestamp such as `2026-12-11T10:00:00.000+0000`; unconfirmed on a real Jenkins.
- **Folding:** only a finished successful branch folds. Aborted and waiting branches stay visible.
- **Log header:** the log modal says `branch X (S)` for a branch of stage S and `stage X (B, S)` for a stage in a chain of branch B.
- **Note column:** the `<stage> · k of n` summary is skipped while a poll error is shown in the Note column.
- **Chain shapes:** a Pipeline Graph View branch's chain is read both ways, as `nextSibling` of the branch node and as items (each with its own `nextSibling` chain) under its `children`; which one a real Jenkins sends is an open check.
- **Source errors:** a source that answers an HTTP error status (401, 403, 500, ...) is skipped for that call (the next source, then wfapi) and nothing is remembered, so the next refresh asks again; a transport error (timeout, refused) is returned. A 404 or a non-JSON body still means "absent" and teaches the answer. When a source failed, a later source that answers is not remembered either.
