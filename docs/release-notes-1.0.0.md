# jenktui 1.0.0

**jenktui 1.0 is the first stable release: your config, your Collections and your presets are now promised to keep working through every 1.x release.** It also brings aligned columns everywhere and a Stage Graph with parallel branches.

## What is new since 0.6.1

### A stability promise
From 1.0.0, minor releases only add. The documented `config.toml` keys, the `collections.toml` and `presets.toml` formats (including URL-encoded branch names in job keys), `token_command`, the command line with its exit codes and the documented key bindings do not change or go away until 2.0, which would come with a migration note. Files written by 0.6.1 load unchanged, and tests with 0.6.1 fixtures guard that. Layout, wording, colours and glyphs stay free to improve. See [docs/STABILITY.md](https://github.com/dursunkoc/jenktui/blob/main/docs/STABILITY.md).

### Stage Graph
The Run Monitor draws a build's stages as a vertical graph, with parallel branches and the stages nested in a stage. Press `→` on a job to expand its graph in the list and `←` to collapse it. Parallel branches come from the Pipeline Graph View or Blue Ocean plugin; without either, you get the flat list of stages as before. The Details view shows nested stages and compacts a tall graph with `↑ N more` / `↓ N more` hints.

### Aligned columns
Every table-like view has titled, aligned columns that adapt to the terminal width: the job list, the Collections tree, the Presets screen, the Overview, the Run Monitor rows and details, and the trigger's preset lists.

Also: CI now runs the whole test suite on Windows, macOS and Linux.

## Upgrading

- **Homebrew:** `brew update && brew upgrade jenktui`
- **Install script (macOS, Linux):** run it again: `curl -fsSL https://raw.githubusercontent.com/dursunkoc/jenktui/main/install.sh | sh` (set `JENKTUI_VERSION=1.0.0` to pin).
- **Windows (PowerShell):** repeat the install steps in the [README](https://github.com/dursunkoc/jenktui#install); they fetch the latest release.
- **Go:** `go install github.com/dursunkoc/jenktui@latest`
- **By hand:** download the archive for your system from this page.

Release builds also tell you, once a day, when a newer version exists. Check with `jenktui --version`. No config change is needed.

## Known limitations and open checks

- **The Stage Graph has not been checked against a real Jenkins.** It is tested against a fake server only. The plugins' URLs and JSON shapes (Pipeline Graph View, Blue Ocean, nested stages, branch chains) are open checks that the owner will run; 1.0.0 ships with them open. If a graph looks wrong on your server, please open an issue with the plugin's JSON for one run (job names removed, never a token). Parallel branches need one of the two plugins.
- **The Windows test run is new**: the suite ran on Windows only in part before 1.0.
- Run Monitor state (including which graphs are expanded) is not kept across restarts.
- Notifications fire only while the Run Monitor is on screen.
- The console log keeps the last 10,000 lines.
- `y` copies over OSC 52 when no clipboard tool is available; some terminals drop large payloads.
- README screenshots are generated from invented data.

The full list is in the README under "Known limitations".

## Thanks

To everyone who tried the early releases and reported what did not work on their Jenkins, and to the Bubble Tea, Bubbles and Lip Gloss authors whose libraries this is built on.
