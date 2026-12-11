<h1 align="center">jenktui</h1>

<p align="center">
  A terminal UI for Jenkins: curate <b>Collections</b> of jobs, trigger builds in one keystroke,<br>
  and watch the latest build of each job live, down to the stage and step log.
</p>

<p align="center">
  <a href="https://github.com/dursunkoc/jenktui/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/dursunkoc/jenktui/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/dursunkoc/jenktui/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/dursunkoc/jenktui"></a>
  <a href="https://github.com/dursunkoc/jenktui/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/dursunkoc/jenktui/total"></a>
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/dursunkoc/jenktui"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-lightgrey">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/github/license/dursunkoc/jenktui"></a>
</p>

<p align="center">
  <img alt="jenktui Run Monitor" src="docs/images/monitor.png" width="900">
</p>

## Features

- **Job Catalog**: every buildable job under a parent folder, flattened, with Multibranch Projects shown one row per branch. Filter by text (with wildcards) and by status.
- **Jump** (`Ctrl+P`): from any screen after login, a list of your Collections (`◆`), your Parameter Presets (`<job> ▸ <preset>`, with the job's branch in the Branch column) and every catalog job. Type to filter (a preset row matches on the job and the preset), `Enter` opens the Collection's Run Monitor, the Trigger for the job with that preset already chosen (its summary shows; `y` starts the build, which appears in the Selection Run Monitor), or the Job Catalog filtered to the job. Presets of a job that is not in the catalog are hidden; `Esc` clears the filter, then closes it. The screen you came from pauses underneath and picks up again when you close the palette.
- **Overview**: every Collection with how many of its jobs last failed (or were unstable), are running and are queued, and how many are missing from Jenkins, one aligned column per status (a status that is zero everywhere gets no column). It reads Jenkins' job colours (one request per folder), so it is cheap, and refreshes every 30 seconds while it is on show. `Enter` opens that Collection's Run Monitor, `R` refreshes now, `Esc` goes back.
- **Presets** (from the Menu): a tree of preset names, each opening onto the jobs that have it, with a preview of the highlighted job's values, to trigger (one job, or all of a preset's jobs together), edit a job's values, rename, or remove a job from a preset or delete it, including presets of jobs that no longer exist.
- **Collections**: named, ordered groups of jobs you pick from the catalog and keep between sessions. They are one tree: folders hold jobs, sub-folders or both, to any depth, and a job may be in several folders. Folders open and close in place (`→`/`←`), or you go into one with `Enter` so the screen shows only what is in it (the title becomes a breadcrumb, `Esc` steps back out); jobs show their last status, in columns under `Name`, `Branch` and `Status` titles that stay put as folders open and close. `n` makes a new empty folder inside the one you are on, `e` adds jobs to it, `Space` on a folder selects everything under it, and `M`/`C` move or copy folders and jobs through a folder picker. A folder's Run Monitor and Trigger cover its whole subtree. `jenktui <collection>` opens that Collection's Run Monitor right after login; name a nested folder by its path, `jenktui backend/develop`.
- **Trigger**: a single job gets a confirmation or a parameter form; several jobs share their Common Parameters, with per-job overrides (also from the summary, with `e`) and a summary to confirm. **Presets** save a set of values per job under a name and fill the form in one step.
- **Run Monitor**: the latest build of every job in a Collection, refreshed live (3 s while something runs, 30 s otherwise; the first load shows a modal and the header spinner only a manual `R`), with a Stage Graph you open under a running or failed job with `→` (`←` closes it). Successful jobs are hidden by default so only what needs attention is left. Running rows show progress against Jenkins' estimate, finished rows when they started, and rows with history the last five results as dots.
  The rows are aligned columns under muted titles (Status, Pipeline, Build, Duration, Age, History, Note). On a narrow terminal the note is cut, then the history hidden, then the pipeline name shortened.
- **Build details and console log**: move through a build's Stage Graph (stages, nested stages, parallel branches and steps; when it is taller than the screen the connector lines go first, then it scrolls with `↑ N more` / `↓ N more` hints), and read the log of the highlighted stage or step, or of the whole build, in a modal with line numbers, wildcard search and go to line. It follows new output while the build runs. Details also show why the build started and its commits.
- **Why did it fail?** `f` jumps to the next failed job; details open on the first failed stage, and its log opens at the end. Error lines are highlighted in the log, `e`/`E` jump between them, and the test report lists the failed tests with their stack traces.
- **Log tools**: `w` wraps long lines, `S` saves the log to a file, `y` copies the current line.
- **Abort and rerun**: `X` aborts a running build or cancels a queued one after a confirmation; `r` reruns a build with its parameters filled in.
- **Notifications**: the Run Monitor rings the bell and sends a desktop notification when a build it was watching finishes (configurable, see below).
- **Open and copy**: `o` opens the highlighted job or build in the browser, `y` copies its URL.
- **Light and dark terminals, and `NO_COLOR`**: colours adapt to the terminal background. With `NO_COLOR=1` no colours are used; bold and reverse video are kept, and statuses always carry a label or a glyph (`✕ ◐ ● ○ ◌`).
- **Branch Filter**: one global list of globs that limits which Multibranch branches are shown.
- **Safe by default**: jenktui never stores credentials (it can read the token from a command you choose, into memory only), and TLS is verified strictly.

## Screenshots

The data in these screenshots is invented (a fake "shop" Jenkins); nothing comes from a real server.

| | |
|---|---|
| **Job Catalog**: every job under the parent folder, with a branch column for Multibranch Projects.<br><br><img alt="Job Catalog" src="docs/images/catalog.png"> | **Collections**: one tree of folders and jobs, folders opened and closed in place, ready to trigger or watch.<br><br><img alt="Collection" src="docs/images/collection.png"> |
| **Build details**: who started it, commits, test counts, stages and steps. `↑`/`↓` move the marker and `l` opens the log of the highlighted stage or step.<br><br><img alt="Build details" src="docs/images/details.png"> | **Console log**: line numbers, error lines highlighted, find with wildcards, go to line, follow while the build runs.<br><br><img alt="Console log" src="docs/images/log.png"> |
| **Overview**: every Collection with its failed, running, queued and missing jobs.<br><br><img alt="Overview" src="docs/images/overview.png"> | |

## Install

None of these need Go, except the last.

**Homebrew (macOS and Linux)**

```sh
brew install dursunkoc/tap/jenktui
```

**Install script (macOS and Linux)**

```sh
curl -fsSL https://raw.githubusercontent.com/dursunkoc/jenktui/main/install.sh | sh
```

It picks the right build for your system, checks it against the release checksums, and installs `jenktui` to `/usr/local/bin` (or `~/.local/bin` if that is not writable). Set `INSTALL_DIR` to choose another folder and `JENKTUI_VERSION` for a specific version. Read the [script](install.sh) first if you prefer.

**Windows (PowerShell)**

```powershell
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12   # needed on Windows PowerShell 5.1
$v = $env:JENKTUI_VERSION   # optional: set it first (e.g. $env:JENKTUI_VERSION = "0.1.4") to pin a version
if (-not $v) { $v = (Invoke-RestMethod "https://api.github.com/repos/dursunkoc/jenktui/releases/latest").tag_name }
$v = $v.TrimStart("v")
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$zip = "jenktui_${v}_windows_$arch.zip"
Invoke-WebRequest "https://github.com/dursunkoc/jenktui/releases/download/v$v/$zip" -OutFile $zip
$dir = "$env:LOCALAPPDATA\Programs\jenktui"
Expand-Archive $zip -DestinationPath $dir -Force
[Environment]::SetEnvironmentVariable("Path", [Environment]::GetEnvironmentVariable("Path", "User") + ";$dir", "User")
```

This installs the latest release; to pin a version, set `$env:JENKTUI_VERSION = "0.1.4"` before running it. If the lookup fails (offline, or GitHub's API rate limit), set `$env:JENKTUI_VERSION` and run it again. Open a new terminal and run `jenktui --version`. Use Windows Terminal; the config is in `%USERPROFILE%\.config\jenktui\`. The [wiki](https://github.com/dursunkoc/jenktui/wiki/Getting-Started) has the checksum check and upgrade steps.

**Download by hand (macOS, Linux)**

Get the archive for your system from the [Releases](https://github.com/dursunkoc/jenktui/releases) page, unpack it, and put `jenktui` on your `PATH` (Windows: use the steps above). On macOS, a file downloaded in a browser is quarantined; clear it once with `xattr -d com.apple.quarantine jenktui`.

**With Go**

```sh
go install github.com/dursunkoc/jenktui@latest
```

or build from a checkout with `go build -o jenktui .`. `jenktui --version` prints the version; while the app runs it is shown at the right end of the line above the key bar.

**Staying up to date.** On the first start of each day, a release build of jenktui asks GitHub (`api.github.com`, no login, nothing about you or your Jenkins is sent) for the latest release. When a newer one exists, the line above the key bar says so (`v0.5.0 → v0.6.0 available`) on every screen for the rest of that run, and the menu shows how to upgrade: `brew update && brew upgrade jenktui` for Homebrew, the `go install` line for Go, the install script for an install-script install, or the releases page otherwise (Windows included). The check runs in the background and never delays the start; if GitHub cannot be reached it is tried again on the next start. Builds that are not releases (`dev`) never check. To turn it off, set `update_check = false` in `config.toml`. The day of the last check is kept in `update-check` in the config directory.

## Quick start

1. Run `jenktui`. On first run, if there is no config file, it asks for your Jenkins URL and an optional parent job and writes `config.toml` for you.
2. Log in with your Jenkins username and a password or an API token (an API token is recommended). Credentials are asked on every start and kept in memory only, unless you set `token_command` (see [Logging in without typing the token](#logging-in-without-typing-the-token)).
3. Choose **Collections**, press `N`, name the folder, then press `e` to tick its jobs in the picker with `Space` (`/` filters) and `Enter` to save.
4. `→` opens a folder in place and `Enter` goes into it. With the cursor on a job or folder, press `t` to trigger and `m` to open its Run Monitor.

To skip the menu, name a Collection on the command line: `jenktui nightly` logs in and opens that Collection's Run Monitor (the name's letter case does not matter; a folder inside another is named by its path, `jenktui backend/develop`). An unknown name shows the menu with a notice. `Esc` in the monitor goes back to the menu.

The [wiki](https://github.com/dursunkoc/jenktui/wiki) walks through each step in more detail.

## Configuration

`~/.config/jenktui/config.toml` (set `JENKTUI_CONFIG_DIR` to use another directory):

```toml
jenkins_url = "https://jenkins.example.com"
parent_job = ""            # optional; empty = Jenkins root
username = "me"            # optional; prefills the login screen; "Remember me" writes it
# ca_cert = "/path/to/ca.pem"
insecure_skip_verify = false
branch_filter = ["main", "release/*"]   # optional; globs for Multibranch branch names
notify = "failures"      # "failures" (default), "all" or "off": bell and desktop notification when a build you watched finishes
# update_check = false   # optional; turns off the daily check for a newer release
# token_command = ["secret-tool", "lookup", "service", "jenkins"]   # optional; a command that prints the API token
```

`token_command` is optional. It names a command that prints your password or API token, so jenktui can log in without asking for it. It is a string (run through the shell: `/bin/sh -c` on macOS and Linux, `cmd.exe /d /s /c` on Windows) or an array (the program and its arguments, run directly, no shell). The array form is the portable one and the one to use: the quoting is the same everywhere. A blank string, an array whose first item is blank, or any other type is a configuration error. See below for how it works.

Presets are stored in `~/.config/jenktui/presets.toml`, beside `collections.toml`, and written by the app; a password is never written to it.

Collections are stored in `~/.config/jenktui/collections.toml` and managed by the app. A folder inside another is a `[[collection.folder]]` table under its parent (`[[collection.folder.folder]]` below that, and so on); a file with only flat `[[collection]]` entries keeps working. Folder names are unique among siblings (case-insensitive) and cannot contain `/`.

**Notifications.** While a Run Monitor is on screen and a build it saw queued or running finishes, it rings the terminal bell and sends a desktop notification (`FAILED api/deploy #57`): for failed and unstable builds with `notify = "failures"`, for every finished build with `"all"`, never with `"off"`. Builds that were already finished when the monitor first loaded do not notify. In iTerm2, Ghostty, WezTerm and kitty (outside tmux) the terminal posts the notification itself, so clicking it brings the terminal forward; elsewhere it comes from `osascript` on macOS (whose click opens Script Editor; macOS gives such notifications Script Editor's icon) and from `notify-send` with jenktui's icon on Linux. Nothing is installed and no admin rights are needed. **Back to the failure:** when a failed or unstable build notifies while the terminal window is in the background, switching back to it (or clicking a terminal notification) opens that build's failed stage log at its end in the Run Monitor (the whole log when it has no stages). `!` does the same by hand for the last failure that notified, also one you watched happen. The jump happens once, not while you have a log, a question or the test report open, and is forgotten when you leave the monitor. It needs a terminal that reports focus; without that, use `!`. **Limit:** only the monitor on show polls, so nothing fires while you are in another screen (the Collections list, the catalog); jenktui is meant to stay open on the monitor in a tmux pane or a background window.

**Security.** jenktui never stores your password or API token: it lives in memory only, as a note at the bottom of the login screen says, and is asked on every start or read from `token_command` (a command you configure; see below). Output of that command is never shown or logged. Only the username can be saved: tick **Remember me** on the login screen and, after a successful login, it is written to `username` in `config.toml`. Once a username is in the config the box is ticked and locked; delete the `username` line to forget it. TLS is verified strictly. For an internal CA, set `ca_cert`; `insecure_skip_verify` is a last resort.

### Logging in without typing the token

With `token_command` set, jenktui runs the command at start-up, keeps its output in memory only (as it does a pasted token) and logs in without showing the login screen. The secret stays in the tool you chose (macOS Keychain, the Linux Secret Service, Windows SecretManagement, 1Password, Bitwarden, `pass`, ...): `config.toml` holds only the command, and jenktui never writes the token anywhere.

- **With `username` and `token_command` both set**, the splash screen says `reading the token...`, runs the command and logs in. If it works, the menu opens (or the Run Monitor, with `jenktui <collection>`).
- **With only `token_command`**, the login screen opens with the username field to fill in. Its token field shows `leave empty to use token_command`; press `Enter` on the empty field to run the command. A token you type is used as typed and the command is not run.
- **If the command fails or Jenkins rejects its token**, the login screen opens with your username filled in and the reason shown. Press `Enter` on the empty token field to run the command again.

The command runs with the terminal handed over to it, so a tool that asks for a passphrase, a PIN or an unlock (`op`, `bw`, `gpg` behind `pass`, a locked keyring) can prompt you as it does in a shell. Its standard output is the token; its standard error is your terminal. The screen leaves jenktui while it runs and comes back when it ends (a brief flicker for a command that prompts nothing). It may run for 2 minutes; then it is killed and counts as failed. `Ctrl+C` goes to the command, as in a shell; when that ends it, jenktui quits as it does everywhere else. The command inherits jenktui's environment unchanged.

The output must be one line, at most 64 KiB, not counting the line break after it (jenktui stops collecting just past that size). A leading byte-order mark, all trailing line breaks (blank lines at the end are ignored) and surrounding spaces and tabs are removed. These are the failures, as the login screen shows them:

| Message | Cause |
|---|---|
| `token_command failed: exit status 1` | The command exited with a non-zero status (or did not start; the message says why). |
| `token_command timed out after 2m0s` | It ran longer than 2 minutes. |
| `token_command printed nothing` | The output was empty. |
| `token_command printed more than one line` | The output had a line break inside it. |
| `token_command printed too much` | More than 64 KiB. |
| `token_command output is not plain text; is it UTF-16?` | The output had NUL bytes. Windows PowerShell 5.1 can write UTF-16; set the output encoding or use `pwsh`. |
| `The token from token_command was rejected.` | The command worked but Jenkins answered 401: the saved token is wrong or expired. |

The command's output is never shown, logged or put in an error message, not even in part. jenktui runs the command only to log in, once per login attempt, and does not run it again when the token expires during a session.

There is no `JENKTUI_TOKEN` environment variable, on purpose: a variable leaks into shell history, dotfiles and every child process. If you want one, write it into `token_command` yourself (`"printenv JENKINS_TOKEN"`), which makes it your explicit choice.

**Examples**

| Store | Platform | `token_command` |
|---|---|---|
| Keychain | macOS | `["security", "find-generic-password", "-s", "jenkins", "-a", "me", "-w"]` |
| Secret Service (GNOME Keyring, KWallet) | Linux | `["secret-tool", "lookup", "service", "jenkins"]` |
| Credential Manager via SecretManagement | Windows | `["pwsh", "-NoProfile", "-Command", "Get-Secret jenkins -AsPlainText"]` |
| 1Password CLI | all | `["op", "read", "op://Work/Jenkins/token"]` |
| Bitwarden CLI | all | `["bw", "get", "password", "jenkins"]` |
| pass, gopass | macOS, Linux | `["pass", "show", "jenkins/token"]` |
| An environment variable you set | macOS, Linux | `"printenv JENKINS_TOKEN"` |
| An environment variable you set | Windows | `["pwsh", "-NoProfile", "-Command", "$env:JENKINS_TOKEN"]` |

PowerShell is named in the array form (`powershell` instead of `pwsh` for Windows PowerShell 5.1).

**Saving the token (once, by you).** jenktui never writes to any store: save the token once with the store's own tool, then `token_command` reads it back. Each step below asks for the token at a prompt, so it never lands in your shell history. Never put the token on the command line.

- **macOS, Keychain** (built in). `-w` last, with no value, makes `security` prompt for the token; add `-U` to replace one:

  ```sh
  security add-generic-password -s jenkins -a <username> -w
  ```

  Read it back with `["security", "find-generic-password", "-s", "jenkins", "-a", "<username>", "-w"]`. The first read may show a Keychain dialog; "Always Allow" stops it. Remove it with `security delete-generic-password -s jenkins -a <username>`.
- **Linux desktop, Secret Service** (GNOME Keyring, KWallet). `secret-tool` is in `libsecret-tools` on Debian and Ubuntu, `libsecret` on Fedora and Arch:

  ```sh
  secret-tool store --label="Jenkins token" service jenkins
  ```

  Read it back with `["secret-tool", "lookup", "service", "jenkins"]`. Remove it with `secret-tool clear service jenkins`.
- **Linux without a desktop** (a server, WSL, a container) has no Secret Service. Use `pass` (`pass insert jenkins/token`, read back with `["pass", "show", "jenkins/token"]`) or a password-manager CLI.
- **Windows, SecretManagement** (Microsoft's PowerShell modules). Windows has no built-in command that prints a saved secret: `cmdkey` saves one but cannot read it back. Once, in PowerShell:

  ```powershell
  Install-Module Microsoft.PowerShell.SecretManagement, Microsoft.PowerShell.SecretStore -Scope CurrentUser
  Register-SecretVault -Name local -ModuleName Microsoft.PowerShell.SecretStore -DefaultVault
  Set-Secret -Name jenkins
  ```

  `Set-Secret` prompts for the token. Read it back with `["pwsh", "-NoProfile", "-Command", "Get-Secret jenkins -AsPlainText"]`. The SecretStore vault asks for its own password by default; while it is locked, `Get-Secret` prompts for it in the terminal, which works because the command has the terminal. If you do not want that, run `Set-SecretStoreConfiguration -Authentication None`; the vault is then protected only by your Windows account. Remove the token with `Remove-Secret jenkins`.
- **Any platform, a password manager**: 1Password (`op item create`, read with `op read`) or Bitwarden (`bw create item`, read with `bw get password`). Follow their own instructions to save the token.

## Usage

Flow: Splash → Login → Menu (Collections, Job Catalog, Overview, Presets, Quit).

- **Job Catalog**: every buildable job under the parent job, flattened and filterable.
- **Collections**: named, ordered groups of jobs you pick from the catalog, nested as folders to any depth and shown as one tree. Open a folder to see its sub-folders and jobs, trigger them or watch them; a folder's monitor and trigger cover everything under it. A member that no longer exists in Jenkins stays in its folder, marked missing, and is skipped when triggering.
- **Trigger**: one job gets a confirmation or a parameter form. Several jobs get Common Parameters first (same name and type, entered once), then one step for each job that has parameters of its own (with the Common Parameters it can override), then a summary to confirm. On the summary, `↑`/`↓` pick a job and `e` edits it, so any job, including one with only Common Parameters, can override a Common Parameter. Passwords are shown as `••••`.
  - **Presets**: when a job you trigger has saved presets, a `Preset` step comes first. Choose one and the summary opens with its values filled in, or choose `No preset (start from the defaults)`. Under the list, a preview shows the highlighted preset's values that differ from the job's defaults (grouped by job when you trigger several): a password is `(asked when triggering)`, a value for a parameter the job no longer has is flagged `(no longer a parameter)`, one that is no longer an option of a choice `(no longer a choice)`, a preset that matches the defaults reads `(same as defaults)`, and long values are cut with `…`. Names, `=` and values line up in columns (the name column is at most a third of the width; the trigger summary lines up the same way and cuts long values at the screen edge), and the preset list is a table of number, name and `N of M jobs` measured in screen columns, so wide characters keep it straight. The cursor starts on the preset you last used among the jobs shown (a preset counts as used when a trigger with it actually starts, even if you edited values first; backing out changes nothing), and the list stays sorted by name. Rows are numbered, `0` for `No preset` and `1`-`9` for the first nine presets, and a number key chooses at once. A preset belongs to a job, not to a folder; one name can cover several jobs (`2 of 3 jobs`), and a job that lacks it keeps its defaults. On the summary, `s` asks for a name (up to 40 characters, letter case ignored) and saves the values of every job with parameters; saving under an existing name replaces it for those jobs. The name prompt starts with the name of the preset you applied (empty when you applied none), and shows `replaces "<name>" for <job>` (`for N jobs` when several match) while the typed name matches an existing preset of a job being saved. `r` on the step renames the highlighted preset for the jobs shown (the prompt starts with the current name; a name one of those jobs already uses is refused with `"<name>" already exists for <job>`; a change of letter case alone is allowed). `d` on the step deletes the highlighted preset for the jobs shown. Passwords are never saved, so a preset leaves them empty and the summary reminds you to enter them. A value a job no longer accepts (a removed parameter or choice) is ignored, with a note for a removed choice. A rerun from the Run Monitor skips the step. Presets are used wherever the trigger form opens (the Collections tree); the Job Catalog has no trigger.
- **Presets screen**: Menu, `Presets`. A tree like the Collections tree: the top rows are preset names (the same name on several jobs is one row, letter case ignored, sorted by name) with `N jobs`, right-aligned in one column with the `MISSING` marks (the columns never move as you open, close or filter); every preset starts closed, and `→`/`l` (or `Enter`) opens it onto its jobs (catalog order, then jobs the catalog lacks, marked `MISSING`), `←`/`h` closes it (on a job it goes to its preset). The open ones are remembered until you quit. Under the list, a job row shows the preset's values as the preset step does (its parameters are read the first time you highlight the job); a preset row shows only the job count. `/` filters on preset name, job name and path, keeps the matching jobs with the presets that lead to them, shown open, and clearing it restores the tree. `t` triggers: on a job, that job's Trigger summary with the preset's values filled in; on a preset, all its jobs that exist together with the preset applied to each (the usual several-jobs summary first); the run goes to the Selection Run Monitor, and `Esc` goes back through the forms to the tree, which shows what you saved meanwhile. `Enter` only opens or closes. `e` edits one job's values (on a job row): the job's parameter form, filled with the preset's values, in the same widgets as the Trigger; passwords are not shown and never saved; `Enter` on the last field saves into that job's preset (when it was last used is kept), `Esc` cancels. `r` renames: on a preset, for every job under it (refused when one of them already has the new name; a change of letter case is fine); on a job, only that job's preset. `d` removes the job from the preset on a job row (removing its last job removes the preset) and deletes the preset for all its jobs on a preset row, after `y`/`n`. `Space` selects a job, or a preset (all its jobs the filter shows), and `d` then removes the selected jobs after one question with the count (selected jobs the filter hides are left alone); `c` clears. There is no way to add a job to a preset here. Presets of a job that is no longer in the catalog are marked `MISSING`; only `d` (and `Space`, `/`) work on those. If the catalog cannot be read, every preset is still listed (jobs not marked `MISSING`) with a warning `catalog unavailable: ...`, and `t`, `e` and `r` on job rows do nothing while `d`, `Space` and `/` work.
- **Run Monitor**: one per Collection, opened with `m`. It shows the latest build of every job, hides successful ones by default, and draws a Stage Graph under the jobs you expand. A running build, or a finished one that did not succeed (failed, unstable, aborted), has a `+` in front of its job name; `→` opens its graph under the row (the marker turns to `-`) and `←` closes it. Every job starts collapsed and several can be open at once; a new build of the same job starts collapsed again. A build that finishes successfully loses its marker and graph, a failed one keeps them (its stages are fetched the first time you open it). The graph is a vertical list of its stages, a node for each (`●` done, `◉` running, `○` waiting, `✘` failed, `⏸` paused with "waiting for input", `⊘` aborted), a `│` connector coloured by the stage above, and durations on the right. Parallel branches (and stages in a row inside a branch) are drawn under their stage when the Jenkins server has the Pipeline Graph View or the Blue Ocean plugin; without either the stages are a flat list. A stage with more than 6 branches folds its finished successful ones into one `✔ N more succeeded` line in the list (the Details view shows every branch). A collapsed running build shows `<running stage> · <k> of <n>` in the Note column instead. If the graph of the job under the cursor does not fit it loses its connector lines first, then the list scrolls by line. A running row shows its progress (`1m36s / ~4m` from Jenkins' estimate, `4m12s (over)` once it overruns) and a finished row shows when it started (`2m ago`, `3h ago`, `yesterday`). Rows are titled columns (Status, Pipeline, Build, Duration, Age, History, Note) that line up on every row; Build, Duration and Age are right-aligned, and on a narrow terminal the note is cut first, then the history hidden, then the Pipeline shrunk. The History column holds the last five results as dots (`●✕●◐◌`: success `●`, failure `✕`, unstable `◐`, aborted `○`, running `◌`; newest on the right) and the note (why queued, errors) comes last, and the details view shows why the build started ("Started by alice") and up to five commits (SHA, author, message in columns), with stage durations right-aligned. Leaving it keeps its state (including the `s` show/hide choice) for the session, until its Collection is deleted.
  - `Enter` opens a build's details; `↑`/`↓` move between its stages and steps.
  - `r` reruns the highlighted build: the trigger form opens with the build's parameters filled in (a password parameter is asked for again, a parameter the job no longer has is dropped); confirming adds the new build to the same monitor.
  - `l` shows the log of the highlighted stage or step (a stage is its steps' output together); `L` shows the whole build.
  - The log is a modal with line numbers that follows new output while the build runs. `↑`/`↓`/`PgUp`/`PgDn` scroll, `g` goes to the top, `G` follows again, `S` saves the whole log to `./<job>-<n>.log` in the current directory (fetched again in full, not just the last 10,000 lines, and streamed to the file with owner-only permissions; a running build is saved up to the point where the save started; the job name is decoded and `/` becomes `_`, so `app/feature%2Fx` #12 is `app_feature_x-12.log`; an existing file is never overwritten, a `-1`, `-2` is added; a stage or step log saves what is shown; the footer shows the path), `y` copies the current line (the current match if there is one) and `o` opens the build in the browser (hidden when the system integration is unavailable), `w` wraps long lines onto further rows (line numbers stay on the first row; scrolling, find and go to line still work on log lines; a single line that wraps to more rows than fit on screen shows only its first screenful of rows), `:` goes to a line number, and `/` finds text (case-insensitive; `*` any text, `_` one character, `\*` `\_` literal), with `n`/`N` for the next and previous match. Matches are highlighted. Error lines (`ERROR`, `FAILED`, `FAILURE`, `...Exception`, `Caused by:`, `npm ERR!`, `error:`, `Error:`, `--- FAIL:`) are drawn in red, and `e`/`E` jump to the next and previous one (the footer shows `error 3/7`; the count covers the lines kept in the view, up to 10,000). `Esc` goes back.

Job names are shown relative to the parent job: under `parent_job = "team"`, `team/app/build` is shown as `app/build` (in the catalog, Collections and the Run Monitor). A job outside the parent keeps its full name. If `parent_job` is itself a Multibranch Project (say `team/digital-ui`), its branches are shown as `digital-ui › feature/login` and the Branch Filter applies to them. Job lists have three aligned columns, titled Pipeline, Branch and Status: the job (for a Multibranch Project, the project) with its folders separated by a grey `›` (`team › api › build`), the branch, decoded (`feature/login` rather than `feature%2Flogin`), and the status. The Run Monitor and the trigger screen show a branch as `digital-ui › feature/login`.

### Filtering

Press `/` in any list and type. Matching is case-insensitive, anywhere in the job's full path (including the parent job's part, even though it is not shown):

| Type | Matches |
|---|---|
| `*` | any run of characters (including none) |
| `_` | exactly one character |
| `\*` `\_` `\\` | a literal `*`, `_` or `\` |

Press `↓` to move from the filter box into the list (the filter stays applied) and `↑` on the first row to edit the filter again. `s` cycles a status filter (failed, unstable, running, queued, success, aborted, unknown, missing, off) and combines with the text filter.

### Branch Filter

Limits which branches of Multibranch Projects are shown when browsing or picking. Patterns are case-sensitive globs matched against the decoded branch name (`feature/x`, not `feature%2Fx`); `*` matches any text including `/`, `?` one character, `[a-z]` a set. No patterns means all branches. Folders and ordinary jobs are never filtered, and branches already in a Collection stay there. `b` switches the filter on and off, `B` edits the patterns (saved to `config.toml`).

### Keys

| Where | Keys |
|---|---|
| Everywhere | `↑`/`↓` (or `k`/`j`), `Enter`, `Esc` back, `q` quit, `Ctrl+C` quit, `Ctrl+P` jump to a Collection (opens its Run Monitor), a `job ▸ preset` (opens the Trigger with that preset) or a job (opens the Job Catalog filtered to it) from any screen after login, except over a screen still waiting for a reply |
| Help | The bar at the bottom shows the main keys of the screen. Where it ends in `? all keys`, `?` opens a panel with every key, grouped; `Esc` or `?` closes it |
| Lists | `/` filter, `s` status filter, `Space` select, `a` select all visible, `n` clear selection |
| Filter box | type to filter, `Enter`/`↓` go to the list, `Esc` clear the filter |
| Catalog and picker | `b` Branch Filter on/off, `B` edit patterns, `o` open the highlighted job in the browser (Catalog only) |
| Overview | `↑`/`↓` pick a Collection, `Enter` open its Run Monitor, `R` refresh now, `Esc` back, `q` quit |
| Presets screen | `↑`/`↓` pick, `→`/`l` open, `←`/`h` close, `Enter` open/close, `/` filter, `Space` select, `t` trigger (a job, or all jobs of a preset; summary first), `e` edit a job's values, `r` rename, `d` remove the job from the preset or delete the preset, or the selected jobs (then `y`/`n`), `c` clear selection, `Esc` back (clears a filter first), `q` quit |
| Collections (tree) | `→`/`←` open or close a folder, `Enter` go into a folder (`Esc` out), `Space` select (a folder selects its whole subtree), `n` new folder inside it, `N` new top-level folder, `e` edit its jobs, `r` rename, `d` delete or remove a job, `M`/`C` move or copy, `Shift+↑/↓` reorder, `t` trigger, `m` monitor, `o` open in browser, `/` filter, `R` refresh |
| Parameter forms | `Tab`/`Shift+Tab` move, `Enter` next/submit, `Esc` back a step |
| Trigger preset step | `↑`/`↓` (or `k`/`j`) pick, `Enter` choose, `0`-`9` choose the numbered row at once (`0` is no preset), `r` rename the highlighted preset, `d` delete it (then `y`/`n`), `Esc` back |
| Trigger summary (one or several jobs) | `s` save the values as a preset (the name starts as the applied preset's; `Enter` saves, `Esc` cancels) |
| Trigger summary (several jobs) | `↑`/`↓` pick a job, `PgUp`/`PgDn` scroll, `e` edit it (`Enter` on the last field applies, `Esc` cancels), `y`/`Enter` trigger, `n`/`Esc` back |
| Run Monitor | `→`/`←` expand/collapse the Stage Graph of the job under the cursor (running, failed, unstable or aborted builds, marked `+`/`-`), `Enter` details (on a failed build the marker starts on the failed stage; `↑`/`↓` move between stages, `l` stage log (a failed build's log opens at its end), `L` full log (in the log: `/` find, `e`/`E` next/previous error, `w` wrap, `S` save, `y` copy line, `o` open build, `:` go to line), `t` test report (failed tests; `Enter` shows a test's stack trace)), `s` show/hide successful, `R` refresh now, `f` jump to the next failed job, `!` open the log of the last failure that notified, `X` abort the running build (or cancel the queued one) after a `y`/`n` question, `r` rerun the highlighted build with its parameters (list and details; a password is asked for again), `o` open the build in the browser (the job if it has no build yet), `y` copy its URL (list and details), `Esc` back (from details: back to the list) |

## Status: 1.0

jenktui 1.0 keeps what you depend on stable: the documented `config.toml` keys, the `collections.toml` and `presets.toml` formats, `token_command`, the command line and its exit codes, and the documented key bindings. Minor releases only add, and a file written by any 1.x release is read by every later one. Layout, wording, colours and glyphs may still change. The full promise is in [docs/STABILITY.md](docs/STABILITY.md); what changed in each release is in [CHANGELOG.md](CHANGELOG.md).

**Platforms:** macOS, Linux and Windows, on amd64 and arm64 (release archives, Homebrew on macOS and Linux). CI runs the tests on all three systems; the Windows test run is new in 1.0.

**Not yet verified:** the Stage Graph (stages drawn with parallel branches, expanded with `→`) has been tested only against a fake Jenkins, not a real one. The plugins' URLs and JSON shapes are open checks (see "Stage Graph" in [TODO.md](TODO.md)). Parallel branches need the Pipeline Graph View or the Blue Ocean plugin on the server; without either the graph is a flat list of stages.

## Known limitations

- The Run Monitor's state lives for the session only: nothing survives a restart, including which jobs have their Stage Graph expanded.
- Notifications fire only while that Collection's Run Monitor is on screen. A monitor you left does not poll.
- The console log keeps the last 10,000 lines (line numbers keep counting), has no horizontal scroll (`w` wraps), and has no `?` help panel because `?` can be typed into its find prompt.
- `y` copies over OSC 52 when no clipboard tool is available; some terminals silently drop large OSC 52 payloads, so copying a huge line may report success and copy nothing.
- A running build's stage or step log is refetched whole every 3 seconds.
- A hand-edited `collections.toml` must use Jenkins' URL-encoded branch names in job keys (`app/feature%2Fx`).
- The screenshots in this README are generated from invented data and do not update on their own.

[TODO.md](TODO.md) has the full list and ideas for later.

## Scope

**In:** job catalog, Collections as a tree of nested folders (create, edit, rename, move, copy, delete, reorder), triggering with parameters (common and per-job), a per-Collection Run Monitor with stages, logs, abort and rerun, Branch Filter.

**Out for now:** multiple servers, credential storage (jenktui itself writes none; `token_command` reads the token from the store you already use). See [TODO.md](TODO.md) for remaining work and known gaps.

## Documentation

- [Wiki](https://github.com/dursunkoc/jenktui/wiki): getting started, configuration, filtering, keyboard reference, troubleshooting.
- [GLOSSARY.md](GLOSSARY.md): the terms used in the app and the docs.
- [docs/ui-contract.md](docs/ui-contract.md): UI conventions for contributors.
- [docs/STABILITY.md](docs/STABILITY.md): what is stable from 1.0 and what is not.
- [CHANGELOG.md](CHANGELOG.md): what changed in each release.
- [docs/HANDOFF.md](docs/HANDOFF.md): architecture, settled decisions and Jenkins gotchas.

## Development

```sh
go vet ./... && go test ./...
```

CI runs the same plus `gofmt` and `-race` (`.github/workflows/ci.yml`). Tests run against a fake Jenkins in `internal/jenkins/jenkinstest`; it honours the `tree=` query as real Jenkins does (unnamed fields are omitted, `{M,N}` ranges work, the Pipeline REST API ignores it), so a query that names too few fields fails in tests. Still check new queries and endpoints against a real server. Read [docs/HANDOFF.md](docs/HANDOFF.md) first if you are new to the code. The screenshots above are generated from invented data; see HANDOFF for how to regenerate them.

## License

[MIT](LICENSE)
