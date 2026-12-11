# Stability

From 1.0.0 jenktui follows [semantic versioning](https://semver.org) for what you can depend on: your files, your command line and your habits. This page says what that covers. Changing a stable surface needs an ADR ([adr/0002-stability-promise-for-1-0.md](adr/0002-stability-promise-for-1-0.md)); the files are checked by `internal/config/compat_test.go` against fixtures written as v0.6.1 wrote them.

## The rules

- **Minor and patch releases (1.x.y) only add.** A new key, file field, flag or key binding may appear; a documented one is not renamed, removed or given another meaning.
- **A file written by any 1.x release is readable by every later 1.x release.** Upgrading never needs an edit. Downgrading is not promised: a file written by a newer release may hold something an older one does not know.
- **A breaking change waits for 2.0.** It ships with a migration note in the release notes and, where a file changes, the old format is still read for the whole 2.x line or converted on first start.
- **Bug fixes are not breaking changes.** A behaviour that contradicts its documentation can be corrected in a patch.

## Stable from 1.0

**`config.toml`** (`~/.config/jenktui/`, or `$JENKTUI_CONFIG_DIR`). The keys `jenkins_url`, `parent_job`, `username`, `ca_cert`, `insecure_skip_verify`, `branch_filter`, `notify`, `update_check` and `token_command`, with the meaning and values documented in the README: `notify` is `"failures"` (default), `"all"` or `"off"`; `update_check = false` turns the daily check off; `branch_filter` is a list of case-sensitive globs on the decoded branch name. Keys not listed are ignored on load (the loader does not reject unknown keys), so a file with extra keys still works. Keys and comments jenktui does not know are not kept when jenktui rewrites the file itself (Remember me and the Branch Filter panel do), which writes the known keys back in its own order.

**`token_command`.** A string (run through `/bin/sh -c` on macOS and Linux, `cmd.exe /d /s /c` on Windows) or an array (program and arguments, run directly). The output is one line of at most 64 KiB; a BOM, trailing line breaks and surrounding spaces and tabs are removed; the command has the terminal, runs for at most 2 minutes, runs once per login attempt, and its output is never shown, logged or stored. There is no environment variable for the token. The error messages are not promised; the rules are.

**`collections.toml`.** `[[collection]]` entries with `name` and `jobs`, folders as `[[collection.folder]]` under their parent (and `[[collection.folder.folder]]` below that, to any depth); a file of flat `[[collection]]` entries keeps working. A job is its full path from the Jenkins root, and a Multibranch branch keeps Jenkins' URL-encoded name in the key (`team/app/feature%2Fx`). Folder names are unique among siblings (case-insensitive) and cannot contain `/`.

**`presets.toml`.** `[[preset]]` entries with `job`, `name`, a `[preset.values]` table of parameter name to string value, and an optional `last_used` in RFC 3339 (empty or unparseable means never used). A password parameter is never written.

**The command line.** `jenktui [--version] [collection]`; a Collection (or folder path such as `backend/develop`) opens its Run Monitor after login, matched without regard to letter case. `--version` prints one line starting with `jenktui v` and exits 0. Exit codes: `0` normal exit, `1` a failure to start or to run (for example no usable config directory), `2` bad usage (an unknown flag or more than one argument). Environment: `JENKTUI_CONFIG_DIR`, and `NO_COLOR` (colour off). For `install.sh`: `JENKTUI_VERSION`, `INSTALL_DIR`.

**Key bindings.** A key in the README's key table keeps its action on its screen. New keys may be added; a key that is free today may take an action.

**Credentials.** jenktui does not store a password or token (only the username, with Remember me), and will not in 1.x.

**`update-check`** (state file in the config directory) is **not** stable: it may change or go in any release. Deleting it is always safe.

## Not promised

Free to change in any release, including a patch: the exact screen layout, column order and widths, wording of labels, messages and errors, colours and glyphs, the order of items in help panels, and the text of notifications; which Jenkins plugins give the Stage Graph and how it is drawn; the internal Go packages and their API (jenktui is an application, not a library, and `go get` of its packages is unsupported); the fake Jenkins (`internal/jenkins/jenkinstest`); the generated screenshots; and the release tooling (`install.sh` internals, the release workflow, archive contents).
