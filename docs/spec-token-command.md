# Spec: Read the API token from a command (`token_command`)

Status: agreed with the owner on 2026-12-08: `token_command` only, working on macOS, Linux and Windows alike. jenktui itself never writes the token anywhere, not even to the OS credential store (that option was discussed and left out; see Out of scope). Status: implemented, released in `v0.6.0`, and checked by hand on macOS, Linux and Windows by the owner on 2026-12-09 (see Manual check on each platform).

## Problem Statement

jenktui asks for the password or API token on every start. Most users keep the token in a password manager or the OS credential store already, so every start means opening that tool, copying the token and pasting it. The settled decision "credentials are never stored" rules out saving the token in jenktui's own files.

## Solution

A new optional setting, `token_command`, names a command that prints the token. jenktui runs the command at start-up, keeps its output in memory only (exactly as it keeps a pasted token today), and logs in without showing the login screen when the username is known.

jenktui still stores no secret. `config.toml` holds only the command; the secret stays in the tool the user chose (macOS Keychain, Windows Credential Manager, the Linux Secret Service, 1Password, Bitwarden, `pass`, …). This also lets users keep the token in the OS keychain, with no keychain code in jenktui: the user saves it there with the OS's own tool (see Saving the token).

The settled decision in HANDOFF is reworded from "credentials are never stored" to: **jenktui never stores credentials. It can read the token from a command you configure, at every start, into memory only.**

## Configuration

`token_command` takes one of two forms, so every platform has a form that needs no shell quoting rules:

```toml
# A string: run through the platform's shell.
token_command = "security find-generic-password -s jenkins -a me -w"

# An array: the program and its arguments, run directly, no shell.
token_command = ["secret-tool", "lookup", "service", "jenkins"]
```

| Form | macOS, Linux | Windows |
|---|---|---|
| string | `/bin/sh -c "<string>"` | `cmd.exe /d /s /c "<string>"` |
| array | `argv[0]` found on `PATH`, run with the rest as arguments | the same; `PATH` and `PATHEXT` find `.exe`, `.cmd` and `.bat` |

- The **array form is the portable one** and the one the docs recommend: the same quoting holds everywhere, and nothing is parsed by a shell.
- Windows string form: Go's `exec.Command` quotes arguments in a way `cmd.exe` does not understand, so the command line is passed whole through `SysProcAttr.CmdLine` (`cmd.exe /d /s /c "<string>"`). `/d` skips AutoRun scripts; `/s` keeps the inner quotes.
- PowerShell is not a special case. Users name it in the array form: `["powershell", "-NoProfile", "-NonInteractive", "-Command", "Get-Secret jenkins -AsPlainText"]` (or `pwsh`).
- `token_command` is validated when the config loads: a string must not be blank, an array must have a non-blank first item, and any other TOML type is an error (`token_command must be a string or an array of strings`).
- `token_command` without a `username` is allowed: the login screen asks for the username and uses the command for the token (see Behaviour).
- `config.Save` (used by Remember me) keeps `token_command` in the same form it was read in.

## Examples for the docs

| Store | Platform | `token_command` |
|---|---|---|
| Keychain | macOS | `["security", "find-generic-password", "-s", "jenkins", "-a", "me", "-w"]` |
| Secret Service (GNOME Keyring, KWallet) | Linux | `["secret-tool", "lookup", "service", "jenkins"]` |
| Credential Manager via SecretManagement | Windows | `["pwsh", "-NoProfile", "-Command", "Get-Secret jenkins -AsPlainText"]` |
| 1Password CLI | all | `["op", "read", "op://Work/Jenkins/token"]` |
| Bitwarden CLI | all | `["bw", "get", "password", "jenkins"]` |
| pass, gopass | macOS, Linux | `["pass", "show", "jenkins/token"]` |
| An environment variable the user sets | macOS, Linux | `"printenv JENKINS_TOKEN"` |
| An environment variable the user sets | Windows | `["pwsh", "-NoProfile", "-Command", "$env:JENKINS_TOKEN"]` |

## Saving the token (done by the user, once)

jenktui never writes to any store. The user saves the token once with the store's own tool, and `token_command` reads it back. These steps go in the README and the wiki Getting-Started page, one per platform. Every step asks for the token at a prompt, so it never lands in shell history; the docs say so and warn against putting the token on the command line.

**macOS, Keychain** (built in):

```sh
security add-generic-password -s jenkins -a <username> -w
```

`-w` last, with no value, makes `security` prompt for the token. To replace it, add `-U`. Read back with `["security", "find-generic-password", "-s", "jenkins", "-a", "<username>", "-w"]`. The first read may show a Keychain dialog; "Always Allow" stops it.

**Linux desktop, Secret Service** (GNOME Keyring, KWallet; `secret-tool` is in `libsecret-tools` on Debian and Ubuntu, `libsecret` on Fedora and Arch):

```sh
secret-tool store --label="Jenkins token" service jenkins
```

Read back with `["secret-tool", "lookup", "service", "jenkins"]`.

**Linux without a desktop** (a server, WSL, a container): there is no Secret Service, so the docs point to `pass` (`pass insert jenkins/token`, read back with `["pass", "show", "jenkins/token"]`) or a password-manager CLI.

**Windows, SecretManagement** (Microsoft's PowerShell modules; Windows has no built-in command that prints a saved secret: `cmdkey` saves one but cannot read it back). Once, in PowerShell:

```powershell
Install-Module Microsoft.PowerShell.SecretManagement, Microsoft.PowerShell.SecretStore -Scope CurrentUser
Register-SecretVault -Name local -ModuleName Microsoft.PowerShell.SecretStore -DefaultVault
Set-Secret -Name jenkins
```

`Set-Secret` prompts for the token. Read back with `["pwsh", "-NoProfile", "-Command", "Get-Secret jenkins -AsPlainText"]` (`powershell` instead of `pwsh` on Windows PowerShell 5.1). The SecretStore vault asks for its own password by default; while it is locked, `Get-Secret` prompts for it in the terminal, which works because the command has the terminal (see Running the command). Users who do not want that run `Set-SecretStoreConfiguration -Authentication None`, and the docs explain that the vault is then protected only by their Windows account.

**Any platform, a password manager**: 1Password (`op item create`, read with `op read`) or Bitwarden (`bw create item`, read with `bw get password`), for users who already have one. The docs link to their own instructions instead of repeating them.

**Changing or removing the token** is done with the same tool (`security delete-generic-password`, `secret-tool clear`, `Remove-Secret`), and the docs list each.

## Behaviour

### Running the command

- The command runs with **the terminal handed over to it** (Bubble Tea's `tea.ExecProcess`): its standard input and standard error are the terminal, and only its standard output is captured. A tool that asks for a passphrase, a PIN or an unlock (`op`, `bw`, `gpg` behind `pass`, a locked keyring) can prompt the user as it would in a shell. GUI prompts (Touch ID, the Keychain dialog, Windows Hello) work as they do anyway.
- The screen leaves jenktui's view while the command runs and comes back when it ends. For a command that prompts nothing this is a brief flicker once at start-up.
- The child inherits jenktui's environment unchanged. jenktui adds no variables and never puts the token in any environment.
- **Time limit: 2 minutes**, generous enough for a user typing a passphrase. When it runs out the command is killed (on Windows, its process tree) and treated as failed.
- `Ctrl+C` while the command runs quits jenktui, as `Ctrl+C` does everywhere else. The terminal is handed to the command, so the interrupt reaches it first; when the command ends on an interrupt (Unix: killed by `SIGINT` or exit status 130; Windows: exit status `0xC000013A`), jenktui quits (`tokencmd.Interrupted`, `entry.TokenInterrupted`).
- The process-tree kill on timeout is Windows only. On Unix only the started process is killed; a grandchild that outlives it is not, and jenktui stops waiting for its output after 2 seconds.

### Reading the output

- The token may be up to 64 KiB, not counting the line terminators after it; more is a failure (`token_command printed too much`). The capture stops growing at 64 KiB + 3 bytes (room for a final `\r\n` and one byte to notice an overlong token) while the command runs.
- A leading UTF-8 byte-order mark (some PowerShell set-ups write one) is removed.
- All trailing `\r` and `\n` characters, and surrounding spaces and tabs, are removed. This is lenient on purpose: blank lines at the end (`tok\n\n`) are ignored, not a "more than one line" failure.
- The result must be one line: a remaining `\n` or `\r` is a failure (`token_command printed more than one line`).
- Output with NUL bytes is a failure (`token_command output is not plain text; is it UTF-16?`): Windows PowerShell 5.1 can write UTF-16 when redirected, and the hint tells the user to set the encoding or use `pwsh`.
- Empty output is a failure (`token_command printed nothing`).
- The output is **never shown, logged or put in an error message**, not even in part. Error messages name the problem and the exit status only. The command's own standard error already went to the terminal.

### At start-up

After the splash screen's config and reachability checks:

1. **`username` and `token_command` both set:** the splash screen says `reading the token...`, runs the command, and logs in with the result using the same `Ping` the login screen uses.
   - Success: the Menu opens directly (or the Run Monitor, with `jenktui <collection>`). The login screen is never shown.
   - The command fails: the login screen opens, with the username filled in, the token field empty, and the reason in the error line, for example `token_command failed: exit status 1`.
   - Jenkins rejects the token (401): the login screen opens with the usual authentication hint, prefixed `The token from token_command was rejected.`
   - Jenkins cannot be reached or another error: the login screen opens with that error, as today.
2. **Only `token_command` set:** the login screen opens. Its token field shows the placeholder `leave empty to use token_command`.
3. **No `token_command`:** nothing changes.

### On the login screen

- When `token_command` is set and the token field is **empty**, `Enter` runs the command and logs in with its output. A typed token is used as typed, and the command is not run.
- This is also how the user retries after a failed command or a rejected token.
- Remember me is unchanged and still saves only the username.
- The note under the form gains a line when `token_command` is set: `The token comes from token_command and is kept in memory only.`

### What is never done

- jenktui never writes the token to a file, a log, the clipboard, an environment variable or a store.
- jenktui never runs `token_command` for anything but logging in, and never more often than once per login attempt.
- No `JENKTUI_TOKEN` environment variable: a variable leaks into shell history, dotfiles and every child process. Users who want one write `printenv` into `token_command` themselves, which makes it their explicit choice.

## Implementation notes

- New package `internal/tokencmd`: `Parse(any) (Cmd, error)` for the two TOML forms; `(Cmd) Exec(ctx) (*exec.Cmd, *bytes.Buffer)` builds the platform command (`tokencmd_unix.go`, `tokencmd_windows.go` with `CmdLine`, process-tree kill on timeout); `Clean([]byte) (string, error)` applies the output rules above. No UI code.
- `internal/config`: `TokenCommand` field holding the raw TOML value, validated through `tokencmd.Parse` in `Validate`, and written back unchanged by `Save`.
- `internal/ui/entry`: the splash screen gains a token phase; the login screen's `submit` runs the command when the field is empty. Both reach the command through a new `Deps.ReadToken func(cfg config.Config) tea.Cmd` that yields a `tokenResult{token string, err error}`, so tests never start a process. `main.go` wires it to `tea.ExecProcess` with a 2-minute context.
- The token goes straight into `jenkins.Options.Token`; `tokenResult` is never stored on a screen after the login finishes.

## Docs in the same change

README (Logging in, Settings, Security), GLOSSARY (`token_command`), `docs/ui-contract.md` (Splash and Login), `docs/HANDOFF.md` (the reworded settled decision; `token_command` leaves "Needs a decision"; "Credential storage in the OS keychain" stays under Later in TODO.md, with a pointer to this spec), TODO.md, and the wiki Getting-Started page with the per-platform examples.

## Out of scope

- Writing tokens into any store, or a jenktui command that does it (`jenktui token set`). The owner chose to keep "jenktui never writes credentials" whole. If Windows set-up proves too heavy in practice, this is the next step: a `jenktui token set` that writes to the OS credential store through `zalando/go-keyring`, read before `token_command`. It stays under Later in TODO.md as "Credential storage in the OS keychain".
- Running the command again when the token expires during a session (see "Session timeout handling" under Later in TODO.md).
- A command for the username.
- Several servers or profiles, each with its own command.

## Tests

- `internal/tokencmd`, on every platform: the test binary runs itself as the helper command (the `TestHelperProcess` pattern), so no shell tools are needed:
  - the array form runs with its arguments intact, including spaces and quotes
  - the string form runs through the shell (`sh -c` / `cmd /c`), including a quoted argument with spaces
  - output cleaning: trailing `\n` and `\r\n`, BOM, surrounding spaces, an empty result, two lines, NUL bytes, more than 64 KiB
  - a non-zero exit gives `exit status N` and no output text in the error
  - the time limit kills the command (with a short limit in the test)
  - `Parse`: string, array, blank string, empty array, a number or a table
- `internal/config`: `token_command` in both forms loads, validates and survives `Save` unchanged.
- `internal/ui/entry`, with a fake `ReadToken`:
  - username and command set: success goes to the Menu without the login screen
  - command fails: the login screen with the username filled in and the reason shown
  - 401: the login screen with the rejected-token hint
  - login screen, empty field: the command runs; a typed token: it does not
  - the token never appears in any `View()` output or error text
- e2e: the fake Jenkins with a `token_command` that runs the test helper; log in without the login screen; and with a failing command, see the login screen.
- **CI runs the tests on macOS and Windows too**: the `ci` workflow gains `macos-latest` and `windows-latest` runners. If the rest of the suite is not yet clean on Windows, those runners run `go test ./internal/tokencmd/... ./internal/config/...` first and widen as the suite is fixed.

## Manual check on each platform

Before release, the owner (or someone with the machine) checks:

- macOS: the Keychain example, with the Keychain locked so its dialog appears.
- Linux: the `secret-tool` example on GNOME, and `pass` with a gpg passphrase prompt in the terminal.
- Windows: the set-up steps under Saving the token from a fresh account, a string form through `cmd.exe` with a quoted argument, the `pwsh` `Get-Secret` example with the vault locked (its password prompt) and unlocked, and Windows PowerShell 5.1 (`powershell`) to see the UTF-16 hint or confirm it is not needed.
- All: `op read` with the 1Password app locked; a failing command; a wrong token (401); `Ctrl+C` during a passphrase prompt.
