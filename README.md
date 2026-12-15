# 🪀 yoyo

> **English** · [简体中文](README.zh-CN.md)

[![PyPI](https://img.shields.io/pypi/v/yoyo-cli.svg?label=pypi%20yoyo-cli)](https://pypi.org/project/yoyo-cli/)
[![Release](https://img.shields.io/github/v/release/host452b/yoyo?label=github%20release)](https://github.com/host452b/yoyo/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](#license)

**you only yes once** — a PTY proxy that auto-approves AI agent permission prompts.

yoyo sits between your terminal and an AI agent CLI (Claude Code, Codex, Cursor, …).
It watches the agent's output, detects permission prompts, and automatically sends the
confirmation keystroke after a configurable delay — so you don't have to babysit it.

**Why it exists.** Agentic CLIs ask you to confirm every shell command, file edit, or
network call. On a long unattended run (`yoyo -afk claude`), yoyo pipes back "yes" for
recognised prompts while a 1-second countdown lets you intercept anything that looks
wrong. A deletion-command safety guard refuses to auto-approve destructive shapes
(`rm -rf`, `DROP TABLE`, `kubectl delete`, `terraform destroy`, …). See the
[Safety guard](#safety-guard-deletion-commands) section for the full list.

---

## Installation

### One-line install (Linux & macOS)

```bash
curl -fsSL https://github.com/host452b/yoyo/releases/latest/download/install.sh | sh
```

Auto-detects your OS and architecture (linux/darwin × amd64/arm64). No Go required.

### pip (PyPI)

```bash
pip install yoyo-cli
```

pip selects a wheel for your platform. Each wheel contains a compiled Go binary.

### Windows preview

Use Windows Terminal and a 64-bit Python installation. The preview includes x64 and ARM64 wheels.
Download the wheel for your Python architecture first. Run these commands from its directory.

```powershell
py -m pip install --upgrade --no-index --find-links . --pre yoyo-cli
yoyo -v
yoyo -tasks codex
```

The wheel installs `yoyo.exe` in the Python Scripts directory. Add this directory to PATH if necessary.
Run the proxy in a console with ConPTY support. Native executables support direct argument passing.
Use a native executable for arguments with shell metacharacters. The proxy rejects those arguments for batch launchers.

---

<details>
<summary>Manual options</summary>

### Pre-built binary

```bash
# Linux (amd64)
curl -L https://github.com/host452b/yoyo/releases/latest/download/yoyo-linux-amd64 -o yoyo
chmod +x yoyo && sudo mv yoyo /usr/local/bin/

# Linux (arm64)
curl -L https://github.com/host452b/yoyo/releases/latest/download/yoyo-linux-arm64 -o yoyo
chmod +x yoyo && sudo mv yoyo /usr/local/bin/

# macOS (Apple Silicon)
curl -L https://github.com/host452b/yoyo/releases/latest/download/yoyo-darwin-arm64 -o yoyo
chmod +x yoyo && sudo mv yoyo /usr/local/bin/

# macOS (Intel)
curl -L https://github.com/host452b/yoyo/releases/latest/download/yoyo-darwin-amd64 -o yoyo
chmod +x yoyo && sudo mv yoyo /usr/local/bin/
```

### go install (requires Go 1.22+)

```bash
go install github.com/host452b/yoyo/cmd/yoyo@latest
```

> Run `go version` to check. If you have Go < 1.22, use the one-line install above.

### Build from source

```bash
git clone https://github.com/host452b/yoyo.git
cd yoyo
go build -o yoyo ./cmd/yoyo
sudo mv yoyo /usr/local/bin/
```

</details>

### Verify

```bash
yoyo -v      # prints the installed version, e.g. "yoyo v2.8.0"
yoyo -h      # full usage
```

### Upgrade / Uninstall

| Installed via | Upgrade | Uninstall |
|---|---|---|
| `curl ... install.sh` | rerun the same curl command (overwrites in place) | `sudo rm /usr/local/bin/yoyo` |
| `pip install yoyo-cli` | `pip install -U yoyo-cli` | `pip uninstall yoyo-cli` |
| `go install` | `go install github.com/host452b/yoyo/cmd/yoyo@latest` | `rm "$(go env GOPATH)/bin/yoyo"` |
| Source build | `git pull && go build -o yoyo ./cmd/yoyo && sudo mv yoyo /usr/local/bin/` | `sudo rm /usr/local/bin/yoyo` |

The config (`~/.config/yoyo/config.toml`), log (`~/.yoyo/yoyo.log`), and in-process session memory are all independent of the binary — upgrading never touches them, uninstalling doesn't auto-remove them.

---

## Quick Start

```bash
# Wrap claude with default settings (1-second delay before auto-approve)
yoyo claude

# Approve immediately (no delay)
yoyo -delay 0 claude

# Wrap codex with a 5-second review window
yoyo -delay 5 codex
```

---

## Task queue for Codex and Claude

By default, yoyo suppresses repeated Enter in recognized single-line chat inputs. Enable the queue before your first request to save tasks.

```sh
yoyo -tasks codex
yoyo -tasks claude
# Inspect the same queue from a second terminal in the same directory.
yoyo -task-list codex
```

You can also press **Ctrl+Y**, then **t**, during a session. Each shortcut below starts with Ctrl+Y.

1. Enter task A. Enter task B while A runs. Wait for each draft to appear before you press Enter.
2. The label shows `#1->#2 2 open`. The queue saves B locally, then sends Ctrl+U to clear its draft.
3. Press **p** to move the last task to the front. The label shows `#2->#1`. Press **u** before the paste to undo this change.
4. Wait for an idle input. The proxy never sends a forced interrupt. If necessary, pause the agent yourself. Press **r** to resume a held request.
5. Check B against its original request. Press **v** at an empty idle prompt to accept B. The proxy then resumes A with the original request and a reminder to check prior results.

Use **s** to submit the visible draft as an addition to the first task. Press **Ctrl+Y x** twice to cancel the first task. Cancellation changes the queue only. It cannot stop or reverse a tool operation.

### Optional automatic verification

Use `yoyo -task-check /absolute/path/to/verifier codex` to enable the queue and automatic verification. Choose a trusted executable outside the agent's writable workspace. After a busy-to-idle transition, yoyo supplies the task ID and attempt number as arguments. The verifier reads the request from standard input. Treat this text as data. Never execute it.

Return zero only when independent evidence covers the full request. For example, check the expected merge commit if the user requested a merge. A zero exit status closes the task and schedules the next one. An error, a 30-second timeout, or a missing transition leaves the task open. Without a verifier, only **v** accepts a result. Silence and assistant text cannot close a task.

### Limits and recovery

- The queue uses one local file per working directory and agent on macOS, Linux, and Windows. Only one session can write to it. Requests and history remain in plaintext under `~/.yoyo/tasks/` with mode `0600` on Unix. Windows uses inherited file permissions. Keep secrets out of requests.
- After a restart, inspect the queue and any pending operations. Press **r** to request a resume. The proxy cannot restore an agent session or determine whether a remote action succeeded.
- The queue requires a visible single-line input and a known footer. Other layouts, multiline drafts, native shortcuts, and other agents can bypass tracking. Check the open count after submission. A combined text and Enter event can leave a draft for review.
- Automatic submission requires an exact draft echo in the same idle context. Check the draft if the terminal wraps it or the echo times out. Clear any partial draft before you retry.
- Queue mode suspends AFK, fuzzy matching, and custom responses. Only recognized built-in approvals remain eligible. Claude requires a highlighted first Yes option and the cancel footer. The deletion guard still applies by default.
- Use `-dry-run` separately. The queue requires an interactive session.

---

## How It Works

```
┌──────────┐   stdin    ┌───────┐   stdin    ┌───────────┐
│ Terminal │ ─────────► │ yoyo  │ ─────────► │ AI agent  │
│          │ ◄───────── │ proxy │ ◄───────── │  (PTY)    │
└──────────┘  stdout    └───────┘  stdout    └───────────┘
                            │
                    detect prompt?
                    wait delay secs
                    send "yes" key
```

1. yoyo spawns the agent inside a PTY (pseudo-terminal) so the agent behaves exactly as if a human were typing.
2. Every frame of PTY output is fed through a VT100 screen buffer to get the visible text.
3. The text is matched against a rule chain (custom rules → built-in detectors).
4. On a match, yoyo waits `delay` seconds, then sends the approval keystroke.
5. Any real keypress during the countdown cancels the pending auto-approve.
6. A status bar in the bottom-right corner shows the current state at all times.

---

## Status Bar

```
[yoyo: on 1s]           enabled, 1-second delay, no prompt detected yet
[yoyo: on 2s | Claude]  prompt detected — countdown active (2s remaining)
[yoyo: on 0s | seen: X] already approved this session — sent immediately
[yoyo: off]             auto-approve disabled (manual mode)
[yoyo: ^Y …]           waiting for Ctrl+Y command key
[yoyo: dry 1s]          dry-run mode — detects but does not approve
```

- **Green** = auto-approve active
- **Yellow background + blink** = countdown in progress
- **Yellow text** = dry-run or waiting for Ctrl+Y command
- **Red** = auto-approve off

---

## Supported Agents

yoyo ships with **three built-in detectors** that recognise the most common AI
agent CLIs out of the box. For anything else, there are three progressively
more general fallbacks you can layer on.

### Built-in detectors (zero config)

| Agent | Command | What yoyo looks for |
|-------|---------|---------------------|
| [Claude Code](https://docs.anthropic.com/en/docs/agents-and-tools/claude-code/overview) | `claude` | `───` bordered permission box + numbered `Yes` / `No` options |
| [OpenAI Codex CLI](https://github.com/openai/codex) | `codex` | Approval title + complete numbered approval/rejection options + one selection marker + confirmation/cancellation footer; covers commands, network, terminal input, edits, permissions, and MCP approvals |
| [Cursor Agent](https://cursor.com/agents) | `cursor`, `cursor-agent`, `agent` | `┌─┐` box-drawn prompts with `(y)` / `n)` options (both old box-internal layout and new box-above / options-below layout). `agent` as a plain command name is not hard-coded into command-based detection (too generic — clashes with `ssh-agent` etc.); yoyo auto-identifies it from Cursor's banner text in the first 10 output frames. |

Codex approvals choose the recognized single-request option. yoyo sends Enter
when that option is selected and the footer advertises Enter; otherwise it uses
the option's displayed plain letter shortcut. MCP tool approval forms with
`Field 1/1` and `Allow` / `Cancel` choices use `1` to approve that call, regardless
of the highlighted option, without an extra Enter. Wrapped menu text is supported.
Incomplete menus, ordinary questions, and unsupported or ambiguous choices wait
for manual input. Custom regex rules and opt-in fuzzy/AFK fallbacks have their
own matching behavior.

Running `yoyo claude` / `yoyo codex` / `yoyo cursor` picks the right detector
automatically from the command name. If you launch via a wrapper script (or
the command name doesn't match), yoyo auto-identifies the agent from banner
text in the first 10 output frames — so e.g. `yoyo my-claude-wrapper.sh`
also works.

### Other agents — three layered fallbacks

Any agent whose prompts don't match the built-in detectors can still be
handled. Listed from most specific to most generic:

1. **Custom regex rules** in `~/.config/yoyo/config.toml` — `[[rules]]` with a
   `pattern` and `response`, evaluated before built-in detectors. Use this for
   agents with a stable prompt shape that isn't covered upstream (aider,
   goose, mentat, gemini-cli, devin, OpenHands, sweep, etc.).
   See [Config File](#config-file) below.
2. **Fuzzy fallback** (`-fuzzy`) — a narrow-vocabulary y/n detector that fires
   when the screen is stable and contains an unambiguous marker like `(y/n)`,
   `[Y/n]`, `yes/no`. Works for any agent whose prompt surfaces one of those
   shapes without needing to know anything else about it.
3. **AFK mode** (`-afk`) — after `-afk-idle` (default 180s) without input
   or output, confirm the highlighted choice in a recognized menu with Enter,
   or send one continuation message for an explicit continue question in an
   empty Codex/Claude composer. Unknown layouts, drafts, busy screens, and
   completed answers are skipped.

Custom rules and fuzzy can cover other tools. AFK currently supports only
recognized Codex and Claude menu/composer layouts; it does not blindly answer
unmatched prompts.

---

## CLI Reference

```
yoyo [flags] <command> [args...]
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-h`, `--help` | | Show features, flags, and keyboard shortcuts, then exit. No agent command is needed. |
| `-delay int` | `1` (from config) | Seconds to wait before auto-approving. `0` = approve immediately. `-1` = use config value. Explicit flag always takes priority over per-agent config. |
| `-config string` | `~/.config/yoyo/config.toml` | Path to TOML config file. Supports `~/`. |
| `-log string` | `~/.yoyo/yoyo.log` | Path to log file. Supports `~/`. |
| `-dry-run` | off | Detect prompts but do not send approval keystrokes. The status bar shows `dry` instead of `on`. Useful for testing custom rules. |
| `-v` | | Print version and exit. |

Run `yoyo -h` for the full built-in reference.

### Runtime Controls

The prefix key is **Ctrl+Y**. Press it, release both keys, then press the next key within **1.5 seconds**:

| Key | Action |
|-----|--------|
| `0` | Toggle auto-approve on/off |
| `1`–`5` | Set delay to N seconds (also re-enables if currently off) |
| `a` | Toggle AFK mode on/off (independent of auto-approve) |
| `f` | Toggle fuzzy fallback on/off |
| `q` | Force-kill the child process (escape hatch for wedged agents) |
| `d` | Write a diagnostic dump to `~/.yoyo/dumps/` (see [Diagnostic dumps](#diagnostic-dumps)) |

`Ctrl+Y 0` toggles auto-approve; it does not set a zero-second delay. For immediate approval, start with `yoyo -delay 0 <command>`. Runtime changes last for the current yoyo process and do not edit the config file.

**Cancel pending approval:** press any non-escape key while the countdown is running.

**Force-kill the child** when the agent's TUI has wedged its own Ctrl-C handling
(e.g. Claude Code's "Press Ctrl-C again to exit" stuck state): press
`Ctrl+Y  q`, or tap `Ctrl-C` three times within 1 second. Both trigger an
OS-level `kill(9)` on the child, bypassing the PTY byte stream. yoyo itself
exits cleanly afterward.

### Terminal compatibility (Kitty keyboard protocol)

The prefix key works on both legacy and modern terminals. Traditional terminals
(Termius, Terminal.app, older xterm) encode `Ctrl+Y` as the single control byte
`0x19`. Terminals that implement the
[Kitty keyboard protocol](https://sw.kovidgoyal.net/kitty/keyboard-protocol/)
(Ghostty, kitty, WezTerm, foot, …) instead encode it as an escape sequence
(`\x1b[121;5u`) once the wrapped agent enables progressive enhancement. yoyo
normalizes both encodings to the same prefix internally, so `Ctrl+Y` + command
behaves identically regardless of terminal.

> **Known limitation:** the bare *triple `Ctrl-C` within 1 s* force-kill
> shortcut keys off the raw `0x03` byte and does **not** fire under the Kitty
> protocol (the terminal re-encodes `Ctrl-C` as an escape sequence). Use
> `Ctrl+Y  q` instead — it works on every terminal.

### Diagnostic dumps

Press `Ctrl+Y  d` to freeze everything yoyo knew about its state at that
moment into a single Markdown file under `~/.yoyo/dumps/yoyo-<timestamp>.md`.
The status bar briefly shows the file path. The dump includes:

- yoyo version, Go runtime, OS/arch, TERM, tmux presence
- runtime flags (delay, afk/fuzzy/safety on/off, dry-run, approvals count)
- agent command, kind, PID, PTY geometry
- **current screen** — the full vt10x-rendered view yoyo is looking at
- detector diagnostics — every active rule's match/no-match result, fuzzy result,
  safety result, and a line-numbered repro screen for regression tests
- config file (`response = "…"` fields auto-redacted)
- last 100 log lines
- environment variables (TOKEN / PASSWORD / KEY / SECRET / API / CREDENTIAL /
  AUTH / BEARER / SESSION_ID keys redacted)

Use case: when an auto-approve doesn't fire as expected, hit `Ctrl+Y d` and
attach the file to your bug report. The detector diagnostics and line-numbered
screen are designed to turn "this case failed" into a one-shot regression test.

**The screen section is not redacted** — it's the entire point. Review the
dump before sharing with strangers; paths, command output, and chat
fragments may be in there.

### AFK mode

AFK is an opt-in idle helper for supported Codex and Claude layouts. Its default
inactivity interval is **180 seconds**; explicit CLI/config overrides still apply:

```
yoyo -afk -afk-idle 180s claude
```

The status bar shows remaining seconds (`afk 180s`, `afk 179s`, ...), refreshing
once per second even when the agent is silent. Keyboard input (including yoyo
shortcuts) and child output restart the interval; status repaints do not.

At expiry, a complete recognized menu with one highlighted item receives one
Enter. This covers built-in Codex/Claude approval menus, Codex retry/wait menus,
and Codex single-field select forms. It confirms the current item, including
Cancel or a session/persistent grant. Already auto-approved prompts are skipped.

For chat continuation, yoyo instead requires a visible cursor in an empty
composer, a recognized shortcuts footer, and the last assistant message ending
in a simple question such as `Should I continue?` or `需要我继续吗？`. Unknown or
incomplete menus, multi-field forms, busy screens, existing drafts, and completed
answers are skipped. Custom layouts or remapped keys may require manual input.

It pastes `Continue the current task within the existing instructions.` using
bracketed paste, then waits for that exact draft to appear in the same composer.
Only after at least 300 ms without output does it send Enter separately.
User input, AFK-off, a changed composer, a deletion-command safety match, a
write failure, or missing echo within 2 seconds cancels submission. A cancelled
draft is left visible for the user to inspect; yoyo does not erase it.

Each menu/question hash is attempted at most once per yoyo process, including
failed attempts. A different request/context can trigger a new attempt.
AFK stays off by default and respects `-dry-run` and the deletion-command guard.
Toggle it with `Ctrl+Y a`. Its switch is independent: turning auto-approve off
with `Ctrl+Y 0` does not turn AFK off.

Codex layout checks use local upstream source; Claude idle layouts are covered
by constructed tests. These checks do not establish compatibility with every
installed CLI version or reveal the agent's internal execution state.

### Safety guard (deletion commands)

Enabled by default. yoyo refuses to auto-approve when the visible screen
contains a **deletion-class** command. The guard covers:

- `rm -rf /`, `rm -rf ~`, `rm -rf *` (top-level or glob, not scoped paths)
- `git rm -r`, `git clean -f…`
- `find … -delete`, `find … -exec rm`
- SQL `DROP DATABASE/TABLE/SCHEMA/USER`, `TRUNCATE TABLE`, `DELETE FROM`
  (without `WHERE`, best-effort)
- `kubectl delete <anything>`
- `terraform destroy` / `terraform apply -destroy`
- `docker`/`podman volume rm`, `system prune`, `image prune -a`

When a match fires, the status bar shows `danger: <matched snippet>`
and the log records the reason. You can still approve manually by
pressing `y` / Enter yourself.

Disable with `-no-safety` if your environment is already contained
(e.g., disposable dev containers where `rm -rf` is routine). The guard
is deliberately narrow and does **not** flag `mkfs`, `dd`, `chmod`,
`chown`, `curl | sh`, `git push --force`, or fork bombs — they're
out of scope.

**Config file permissions** are also checked at startup. yoyo prints
a stderr warning if `config.toml` is group- or world-writable —
a writable config lets an attacker inject `[[rules]]` to auto-approve
anything. Tighten with `chmod 600 ~/.config/yoyo/config.toml`.

### Fuzzy fallback

A second opt-in layer that catches y/n prompts the built-in detectors
don't recognise. It requires (1) the screen to have been stable for
`-fuzzy-stable` (default 3 s) and (2) a precise y/n vocabulary marker
in the last 15 lines — things like `(y/n)`, `[Y/n]`, `y/n?`, or
`yes/no`. Bare words like `Yes` or `enter` are intentionally excluded.

```
yoyo -fuzzy claude
```

Fuzzy matches go through the normal approval flow, so `-delay` and
`memory`-based dedup still apply. Toggle at runtime with `Ctrl+Y f`.
AFK can also be enabled, but only handles recognized continuation questions
after its idle window; it does not cover every unmatched interaction.

---

## Config File

Default location: `~/.config/yoyo/config.toml`

```toml
[defaults]
delay        = 1              # approval delay in seconds (0 = immediate)
enabled      = true           # start with auto-approve on
afk          = false          # enable AFK idle-nudge mode
afk_idle     = "180s"          # idle threshold before nudging
fuzzy        = false          # enable generic fuzzy fallback
fuzzy_stable = "3s"           # screen-stable window before fuzzy attempts match
log_file     = "~/.yoyo/yoyo.log"

# Per-agent delay overrides (overridden by explicit -delay flag)
[agents.claude]
delay = 0                 # approve Claude prompts immediately

[agents.codex]
delay = 5                 # give codex prompts 5 seconds to review

# Global custom rules — checked before built-in detectors, in order
[[rules]]
name     = "my-tool-confirm"
pattern  = "Continue\\? \\[y/N\\]"   # Go regexp matched against full screen text
response = "y\r"                      # keystrokes sent to the agent on match

# Agent-specific custom rules — checked before global rules for that agent
[[agents.claude.rules]]
name     = "claude-custom"
pattern  = "Are you sure you want to"
response = "y\r"
```

### Rule Fields

| Field | Required | Description |
|-------|----------|-------------|
| `name` | no | Label shown in status bar on match (default: `"custom"`) |
| `pattern` | yes | Go regular expression matched against the full visible screen text |
| `response` | yes | Keystrokes sent to the agent. Use `\r` for Enter, `\t` for Tab, etc. |

### Rule Chain Order

For a given agent, rules are evaluated in this priority order — first match wins:

1. Agent-specific custom rules (`agents.<name>.rules`)
2. Global custom rules (`rules`)
3. Built-in detector for the agent kind
4. Fuzzy fallback (only if `-fuzzy` is enabled and the screen-stable window has elapsed)

---

## Session Memory

yoyo remembers every prompt it has approved within the current session (keyed by a SHA-256 hash of the prompt body). If the same prompt appears again, it is approved **immediately** regardless of the delay setting, and the status bar shows `seen: <rule>`. Memory is in-process only — it resets when yoyo exits.

---

## Exit Behavior

- yoyo exits when the child process exits.
- `SIGINT`, `SIGTERM`, `SIGHUP`, `SIGQUIT` restore the terminal and exit cleanly.
- The terminal is always restored even if yoyo crashes internally (panic recovery).
- On exit, yoyo prints a summary to stderr: `yoyo: 42 prompt(s) auto-approved`.

---

## Logging

yoyo writes a log file at `~/.yoyo/yoyo.log` (configurable via `-log` flag or `defaults.log_file` in config).

```
[INFO]  2026-04-02 14:32:15.123 started claude (kind=claude, delay=3s)
[INFO]  2026-04-02 14:32:20.456 prompt detected: Claude
[INFO]  2026-04-02 14:32:23.456 approval timer fired, sending response for: Claude
[ERROR] 2026-04-02 14:32:24.789 vt10x panic recovered: index out of range
```

Watch the log in real time:

```bash
tail -f ~/.yoyo/yoyo.log
```

---

## Troubleshooting

**My prompt isn't being detected**

1. Run with `-dry-run` to see if yoyo recognizes the prompt without sending approvals:
   ```bash
   yoyo -dry-run my-agent
   ```
   If the status bar shows the rule name, detection works — check the delay or enable setting.

2. Watch the log for detection events:
   ```bash
   tail -f ~/.yoyo/yoyo.log
   ```

3. For custom agents, add a `[[rules]]` entry with a regex that matches the prompt text visible on screen. Test your pattern against the visible text (not the raw ANSI output).

**My terminal looks broken after yoyo exits**

Run `reset` to restore terminal state. This can happen if yoyo is killed with `SIGKILL` (which cannot be caught).

**Status bar flickers or doesn't appear**

- Ensure your terminal supports ANSI escape sequences (most do).
- Some terminals ignore ANSI blink; the countdown still uses a yellow background.
- If the terminal is too narrow to fit the status label, the status bar is hidden automatically.
- Resize events are tracked; the status bar repositions when the terminal is resized.

**`Ctrl+Y` prefix does nothing after upgrading yoyo**

yoyo is a long-lived process: upgrading the binary does **not** affect sessions
that are already running — they keep the old binary in memory. After
`go install` / `pip install -U`, **restart the session** (exit the wrapped agent
and relaunch `yoyo …`) before concluding a fix didn't work.

```bash
# confirm the running session was started AFTER your last upgrade
ps -eo pid,lstart,command | grep '[y]oyo'
```

If `Ctrl+Y` still does nothing in a *freshly started* session on a
Kitty-protocol terminal (Ghostty, kitty, WezTerm), the escape encoding
(`\x1b[121;5u`) has been normalized internally since v2.5.0 — capture the raw
bytes and open an issue.

---

## Platform Support

| Platform | Status |
|----------|--------|
| Linux | Fully supported |
| macOS | Fully supported |
| Windows | Preview for x64 and ARM64 with ConPTY. Native checks are pending. |

Requirements: Go 1.22+ to build from source.

---

## Security

### Built-in protections (always on unless explicitly disabled)

| Layer | What it does | Opt-out |
|---|---|---|
| **Safety guard** (default ON) | Refuses to auto-approve when the screen shows a deletion-class command (`rm -rf`, `git rm -r`, `git clean -f…`, `find -delete`, SQL `DROP` / `TRUNCATE`, `kubectl delete`, `terraform destroy`, `docker/podman volume rm` / `system prune`). Status bar flips to `danger: <snippet>`. See [Safety guard](#safety-guard-deletion-commands). | `-no-safety` |
| **Config file perm check** | Warns to stderr at startup if `~/.config/yoyo/config.toml` is group- or world-writable — a writable config lets an attacker inject `[[rules]]` with `pattern=".*" response="y\r"` and auto-approve anything. | `chmod 600 ~/.config/yoyo/config.toml` to suppress the warning |
| **Approval delay** | Default 1 s countdown during which any non-escape key cancels the pending auto-approve. Lets you review before yoyo acts. | `-delay 0` |
| **Force-kill escape hatch** | `Ctrl+Y q`, or 3× `Ctrl-C` within 1 s, SIGKILL's the child — for agents that wedge their own Ctrl-C handling. | always on |
| **Session memory dedup** | Identical prompts across a session aren't re-approved with delay — ensures once-reviewed gets one-reviewed semantics. | in-process only (no persistence) |

### Prompt injection (residual risk)

A malicious program or file processed by the wrapped agent could emit output
that looks like a permission prompt, causing yoyo to approve an action you did
not intend. The safety guard above covers the common destructive shapes; other
risks remain:

- Disable yoyo (`Ctrl+Y 0`) when the agent is about to process untrusted input.
- Keep custom `pattern` rules in your config as specific as possible — overly
  broad patterns increase the injection surface.
- The safety guard's vocabulary is narrow (deletion-class only — no `mkfs` /
  `dd` / `curl | sh` / fork bombs, since those are routine in container dev).
  Pass `-no-safety` only when you've read [internal/detector/danger.go](internal/detector/danger.go)
  and understand what you're giving up.

yoyo is designed for development workflows where you trust the agent and its
environment. It is not designed to be safe in adversarial environments.

---

## Changelog

See [CHANGELOG.md](CHANGELOG.md).

---

## License

MIT
