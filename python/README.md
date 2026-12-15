# yoyo

Python distribution of [yoyo](https://github.com/host452b/yoyo) — a PTY proxy
that auto-approves AI agent permission prompts (Claude Code, Codex CLI, Cursor
Agent, …).

## Install

```bash
pip install yoyo-cli
```

(The PyPI package name is `yoyo-cli` because the bare `yoyo` name is
already taken on PyPI by an unrelated placeholder. The installed CLI
command is still just `yoyo`.)

pip will pick the matching pre-built binary for your OS / architecture
(linux-amd64, linux-arm64, macos-amd64, macos-arm64). No Go toolchain needed.

After install:

```bash
yoyo -h       # usage
yoyo -v       # show the installed version
yoyo claude   # wrap Claude Code
yoyo -tasks codex  # enable the local task queue
```

The macOS wheels require macOS 12 or later.

Use `yoyo -tasks codex` or `yoyo -tasks claude` to save single-line requests from recognized chat inputs.
The queue stores plaintext locally. Keep secrets out of requests.
Use `yoyo -task-list codex` or `yoyo -task-list claude` to inspect the queue.

See the [main project README](https://github.com/host452b/yoyo#readme) for
flags, runtime controls, config file format, safety guard, AFK / fuzzy
fallback, and everything else.

## Why a binary wheel?

yoyo is written in Go. Packaging it as a Python wheel means you get the same
one-line install for Python-centric workflows (`pip install yoyo-cli`) as you do
with `curl | sh` or `go install`. The wheel bundles only the Go binary — no
Python code, no runtime Python dependency.

## License

MIT
