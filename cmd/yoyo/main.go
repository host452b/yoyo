// cmd/yoyo/main.go
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	ptylib "github.com/aymanbagabas/go-pty"
	xterm "golang.org/x/term"

	"github.com/host452b/yoyo/internal/agent"
	"github.com/host452b/yoyo/internal/config"
	"github.com/host452b/yoyo/internal/detector"
	"github.com/host452b/yoyo/internal/dump"
	"github.com/host452b/yoyo/internal/logger"
	"github.com/host452b/yoyo/internal/memory"
	"github.com/host452b/yoyo/internal/proxy"
	"github.com/host452b/yoyo/internal/screen"
	"github.com/host452b/yoyo/internal/statusbar"
	"github.com/host452b/yoyo/internal/tasks"
	"github.com/host452b/yoyo/internal/term"
)

const usageText = `yoyo — you only yes once. A PTY proxy that auto-approves AI agent permission prompts.

USAGE
  yoyo [flags] <command> [args...]
  yoyo -h | yoyo --help     Show features, flags, and keyboard shortcuts.
  yoyo -v                  Show version.

RUNTIME CONTROLS  (while an agent is running inside yoyo)
  Press Ctrl+Y, release both keys, then press the next key within 1.5 seconds.
  Example: Ctrl+Y, then 0 toggles auto-approve; do not hold all three keys.

  Ctrl+Y  0     Toggle auto-approve on/off (0 is NOT a zero-second delay).
  Ctrl+Y  1-5   Set approval delay to 1-5 seconds and enable auto-approve.
                For immediate approval, start with: yoyo -delay 0 <command>
  Ctrl+Y  a     Toggle AFK (off by default; 180 seconds of inactivity).
                Confirm recognized menus with Enter on the highlighted item,
                or answer simple continue prompts in Codex/Claude.
                Independent of auto-approve; existing drafts are left alone.
  Ctrl+Y  f     Toggle fuzzy fallback (off by default): detect generic y/n
                prompts after the screen has stayed stable.
  Ctrl+Y  t     Enable the local task queue for Codex or Claude.
  Ctrl+Y  p     Give the last task priority at the next idle prompt.
  Ctrl+Y  u     Undo priority before yoyo pastes the task.
  Ctrl+Y  s     Add the current draft to the first task.
  Ctrl+Y  v     Accept the result. Start the next task when idle.
  Ctrl+Y  r     Resume the first task after you check its status.
  Ctrl+Y  x     Press this shortcut twice to cancel the first task.
  Ctrl+Y  d     Save a diagnostic dump (screen, state, config, log tail,
                environment) to ~/.yoyo/dumps/ for troubleshooting.
  Ctrl+Y  q     Force-kill a stuck child agent and exit yoyo.
  Ctrl-C x3    Same force-kill action when pressed three times within 1 second.

  During an approval countdown, any non-escape key cancels that pending
  approval and is forwarded to the agent. Use Ctrl+Y 0 to pause auto-approve.
  Runtime changes last for this yoyo process; they do not edit the config file.

DESCRIPTION
  yoyo wraps any AI agent CLI (claude, codex, cursor, …) in a PTY proxy.
  It watches the agent's output, detects permission/approval prompts, and
  automatically sends the confirmation keystroke after a configurable delay.

  A status bar is rendered in the bottom-right corner of the terminal:
    [yoyo: on 1s]           — enabled, 1-second delay before auto-approve
    [yoyo: on 1s | Claude]  — a prompt was detected (rule name shown)
    [yoyo: on 0s | seen: X] — prompt already approved this session, sent immediately
    [yoyo: off]             — auto-approve disabled (manual mode)

SUPPORTED AGENTS
  claude        Claude Code CLI  (detects ─── bordered permission prompts)
  codex         OpenAI Codex CLI (approval and retry/wait menus;
                AFK also supports single-field select forms)
  cursor        Cursor agent     (detects box-drawn ┌─┐ prompts with y/n options)
  <any command> Unknown agents are auto-detected from screen content within the
                first 10 output frames; built-in detectors are tried in order.

FLAGS
  -h, --help
        Show this reference and exit. No agent command is needed.

  -delay int
        Seconds to wait before auto-approving a detected prompt.
        0 = approve immediately (no countdown).
        -1 = use value from config file (default: 1).
        Explicit -delay always takes priority over per-agent config.

  -config string
        Path to TOML config file. Supports ~/. (default: ~/.config/yoyo/config.toml)

  -log string
        Path to log file. Supports ~/. (default: ~/.yoyo/yoyo.log)

  -dry-run
        Detect prompts but do not send approval keystrokes.
        The status bar shows "dry" instead of "on". Useful for testing rules.

  -afk
        After afk-idle without output or input, press Enter on the highlighted
        choice in a recognized Codex/Claude menu, including Codex single-field
        select forms. This confirms the current item, even Cancel/Always allow.
        For a simple continue question in an empty chat composer, paste a
        continuation message and submit only after verified draft echo.
        Skip unknown/busy screens and existing drafts. Each menu/question is
        attempted once per process; dry-run and deletion safety still apply.
        The status bar refreshes remaining seconds even without agent output.
        Toggle with Ctrl+Y a; Ctrl+Y 0 controls auto-approve separately.

  -afk-idle duration
        Idle threshold before AFK fires (default 180s). Accepts Go duration
        strings like "30m", "1h", "90s".

  -fuzzy
        Enable the generic fuzzy fallback detector. Runs after all
        specific detectors. Matches narrow y/n prompt markers
        ((y/n), [Y/n], yes/no, …) when the screen has been stable
        for -fuzzy-stable.

  -fuzzy-stable duration
        Screen-stability window before fuzzy attempts a vocabulary
        match (default 3s).

  -tasks
        Save single-line requests from recognized Codex or Claude inputs.
        Enter queues a request. Repeated Enter does not change priority.
        The queue stores plaintext in ~/.yoyo/tasks/ for this directory and agent.
        Inspect open tasks after a restart. Use Ctrl+Y r to resume.

  -task-list
        Show the saved tasks for this directory and agent. Then exit.

  -task-check path
        Enable -tasks. Run a trusted verifier after a busy task becomes idle.
        Supply an absolute executable path. The arguments are task ID and attempt.
        The verifier reads the request from stdin. Exit zero accepts the result.

  -no-safety
        Disable the deletion-command safety guard. By default yoyo
        refuses to auto-approve when the visible screen contains
        deletion-class commands (rm -rf, git rm -r, git clean,
        find -delete, DROP/TRUNCATE TABLE, kubectl delete,
        terraform destroy, docker system prune …). Pass this flag
        only if you know your environment is safe (container dev
        loops, scripted cleanup, etc.).

  -v    Print version and exit.

CONFIG FILE  (~/.config/yoyo/config.toml)
  [defaults]
  delay    = 1       # default approval delay in seconds
  enabled  = true    # start with auto-approve on
  afk      = false   # enable AFK idle-nudge mode
  afk_idle = "180s"  # idle threshold before nudging
  fuzzy        = false   # enable generic fuzzy fallback
  fuzzy_stable = "3s"    # screen-stable window before fuzzy attempts match
  log_file = "~/.yoyo/yoyo.log"

  # Per-agent overrides (keys: "claude", "codex", "cursor")
  [agents.claude]
  delay = 0          # approve Claude prompts immediately

  # Global custom rules (checked before built-in detectors)
  [[rules]]
  name     = "my-tool"
  pattern  = "Continue\\? \\[y/N\\]"   # Go regexp matched against screen text
  response = "y\r"                      # keystrokes to send on match

  # Agent-specific custom rules (checked first, before global rules)
  [[agents.claude.rules]]
  name     = "custom-confirm"
  pattern  = "Are you sure"
  response = "y\r"

EXAMPLES
  # Wrap claude with default settings (1-second delay)
  yoyo claude

  # Wrap claude, approve immediately
  yoyo -delay 0 claude

  # Wrap codex with a 5-second review window
  yoyo -delay 5 codex

  # Wrap an unknown tool (auto-detected from screen)
  yoyo -delay 2 my-ai-agent --some-flag

  # Use a custom config file
  yoyo -config ~/work/yoyo.toml claude

EXIT BEHAVIOR
  yoyo exits when the child process exits.
  Signals (SIGINT, SIGTERM, SIGHUP, SIGQUIT) restore the terminal and exit cleanly.
  The terminal is always restored even if yoyo crashes internally.
`

// version is set at build time via -ldflags "-X main.version=..."
var version = "dev"

func main() {
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, helpText(xterm.IsTerminal(int(os.Stderr.Fd()))))
	}

	var (
		delay       = flag.Int("delay", -1, "approval delay in seconds (0=immediate, -1=from config)")
		logPath     = flag.String("log", "", "log file path (default from config)")
		cfgPath     = flag.String("config", config.DefaultPath(), "config file path")
		showVer     = flag.Bool("v", false, "print version and exit")
		dryRun      = flag.Bool("dry-run", false, "detect prompts but do not send approvals")
		afk         = flag.Bool("afk", false, "enable AFK mode (idle-timer nudges)")
		afkIdle     = flag.Duration("afk-idle", config.DefaultAfkIdle, "AFK idle threshold")
		fuzzy       = flag.Bool("fuzzy", false, "enable generic fuzzy fallback detector")
		fuzzyStable = flag.Duration("fuzzy-stable", 3*time.Second, "screen-stable window before fuzzy attempts vocabulary match")
		manageTasks = flag.Bool("tasks", false, "enable the task queue")
		listTasks   = flag.Bool("task-list", false, "show saved tasks")
		taskCheck   = flag.String("task-check", "", "absolute path to a trusted verifier")
		noSafety    = flag.Bool("no-safety", false, "disable the deletion-command safety guard (default: guard enabled)")
	)
	flag.Parse()

	if *showVer {
		fmt.Fprintf(os.Stderr, "yoyo %s\n", version)
		os.Exit(0)
	}

	args := flag.Args()
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(1)
	}

	// Validate -delay: only -1 (use config) or >= 0 are valid
	if *delay < -1 {
		fmt.Fprintf(os.Stderr, "invalid -delay value %d: must be 0 or greater (use -1 to read from config)\n", *delay)
		os.Exit(2)
	}

	// Load config — error if the user explicitly provided a path that doesn't exist
	var cfgExplicit bool
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			cfgExplicit = true
		}
	})
	var (
		cfg *config.Config
		err error
	)
	if cfgExplicit {
		cfg, err = config.LoadRequired(config.ExpandTilde(*cfgPath))
	} else {
		cfg, err = config.Load(config.ExpandTilde(*cfgPath))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "config error:", err)
		os.Exit(1)
	}

	// Identify agent kind
	kind := agent.KindFromCommand(args[0])

	var taskPath string
	if kind == agent.KindCodex || kind == agent.KindClaude {
		taskPath, err = tasks.Path(kind.String())
	}
	if *taskCheck != "" {
		*manageTasks = true
		if !filepath.IsAbs(*taskCheck) {
			fmt.Fprintln(os.Stderr, "Use an absolute path for -task-check.")
			os.Exit(2)
		}
	}
	if *manageTasks || *listTasks {
		if taskPath == "" || err != nil {
			fmt.Fprintln(os.Stderr, "The queue needs Codex or Claude and a home directory.")
			os.Exit(2)
		}
		if *listTasks {
			state, err := tasks.Read(taskPath)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Printf("%d open tasks\n", len(state.Open))
			for _, t := range state.Open {
				fmt.Printf("#%d (%d attempts) %q\n", t.ID, t.Attempts, t.Request)
			}
			for _, t := range state.History {
				status := t.Evidence
				if t.Cancelled {
					status = "cancelled"
				}
				fmt.Printf("#%d [%q] %q\n", t.ID, status, t.Request)
			}
			return
		}
		if *dryRun {
			fmt.Fprintln(os.Stderr, "Use -tasks without -dry-run.")
			os.Exit(2)
		}
	}
	if *dryRun {
		taskPath = ""
	}
	// Build cliFlags from parsed flags (nil fields = flag not explicitly passed).
	cliF := cliFlags{LogPath: *logPath, NoSafety: *noSafety}
	if *delay >= 0 {
		cliF.Delay = delay
	}
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "afk":
			cliF.Afk = afk
		case "afk-idle":
			cliF.AfkIdle = afkIdle
		case "fuzzy":
			cliF.Fuzzy = fuzzy
		case "fuzzy-stable":
			cliF.FuzzyStable = fuzzyStable
		}
	})
	eff := resolveEffective(cfg, kind, cliF)

	// Start logger
	if err := os.MkdirAll(filepath.Dir(eff.LogFile), 0o755); err == nil {
		// ignore mkdir error — logger.New will fail with a clear message
	}
	log, err := logger.New(eff.LogFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "logger error:", err)
		os.Exit(1)
	}
	defer log.Close()

	// Build rule chain: agent rules → global rules → built-in detector
	var chain detector.RuleChain
	var dumpProbes []dump.DetectorProbe
	appendDetector := func(label string, d detector.Detector) {
		chain = append(chain, d)
		dumpProbes = append(dumpProbes, dump.DetectorProbe{Label: label, Detector: d})
	}
	if agentCfg, ok := cfg.Agents[kind.String()]; ok {
		for _, r := range agentCfg.Rules {
			name := r.Name
			if name == "" {
				name = "custom"
			}
			d, err := detector.NewRegexpDetector(name, r.Pattern, r.Response)
			if err != nil {
				fmt.Fprintf(os.Stderr, "invalid rule %q: %v\n", name, err)
				os.Exit(1)
			}
			appendDetector("agent rule: "+name, d)
		}
	}
	for _, r := range cfg.Rules {
		name := r.Name
		if name == "" {
			name = "custom"
		}
		d, err := detector.NewRegexpDetector(name, r.Pattern, r.Response)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid rule %q: %v\n", name, err)
			os.Exit(1)
		}
		appendDetector("global rule: "+name, d)
	}
	appendDetector("built-in: "+kind.String(), kind.Detector())

	// Setup terminal raw mode
	t := term.New(os.Stdin)
	if err := t.EnableRaw(); err != nil {
		fmt.Fprintln(os.Stderr, "failed to enable raw mode:", err)
		os.Exit(1)
	}
	defer t.Restore()

	// Signal handler for clean exit
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	go func() {
		<-sigs
		t.Restore()
		log.Close()
		os.Exit(0)
	}()

	// Get initial terminal size
	cols, rows := t.Size()

	// Track the visible terminal dimensions.
	scr := screen.New(cols, rows)
	scr.SetLogger(log)
	sb := statusbar.New(uint16(rows), uint16(cols), cfg.Defaults.Enabled, eff.Delay)
	if *dryRun {
		sb.SetDryRun(true)
	}

	stopResize := t.WatchResize(func(c, r int) {
		scr.Resize(c, r)
		sb.Resize(uint16(r), uint16(c))
	})
	defer stopResize()

	// Create PTY and start child process
	p, err := ptylib.New()
	if err != nil {
		t.Restore()
		fmt.Fprintln(os.Stderr, "failed to create PTY:", err)
		os.Exit(1)
	}
	closePTY := sync.OnceFunc(func() { _ = p.Close() })
	defer closePTY()

	// Set PTY size BEFORE starting the child so the child never sees 0×0.
	if err := p.Resize(cols, rows); err != nil {
		log.Errorf("failed to set initial PTY size: %v", err)
	}

	cmd := p.Command(args[0], args[1:]...)
	if err := prepareCommand(cmd); err != nil {
		t.Restore()
		fmt.Fprintln(os.Stderr, "yoyo:", err)
		os.Exit(1)
	}
	// Give the child a clean environment: correct TERM for the PTY,
	// and strip tmux variables so the child doesn't think it's in tmux.
	cmd.Env = buildChildEnv(os.Environ())
	if err := cmd.Start(); err != nil {
		t.Restore()
		fmt.Fprintln(os.Stderr, "failed to start process:", err)
		os.Exit(1)
	}

	// Close the parent's copy of the PTY slave after the child has inherited
	// it. Without this the master read never sees EOF when the child exits
	// (e.g. `yoyo cat nonexistent-file` — cat errors and exits, but yoyo's
	// proxy.Run() hangs because the master is still "connected" to a slave
	// fd held by yoyo itself). No effect on the running child: it has its
	// own dup'd slave fd.
	if up, ok := p.(ptylib.UnixPty); ok {
		if slave := up.Slave(); slave != nil {
			_ = slave.Close()
		}
	}

	// ConPTY retains its pipe until the host closes the console.
	if _, ok := p.(ptylib.ConPty); ok {
		go func() { _ = cmd.Wait(); closePTY() }()
	}
	log.Infof("started %s (kind=%s, delay=%ds)", args[0], kind, eff.Delay)

	// Also hook resize to update PTY
	stopResize2 := t.WatchResize(func(c, r int) {
		_ = p.Resize(c, r)
	})
	defer stopResize2()

	// Run proxy.
	dumpsDir := filepath.Join(filepath.Dir(eff.LogFile), "dumps")
	configPathExpanded := config.ExpandTilde(*cfgPath)
	if _, err := os.Stat(configPathExpanded); err != nil {
		// If no config file loaded, don't reference a non-existent path.
		configPathExpanded = ""
	}
	dumpFn := func(state proxy.RuntimeState) (string, error) {
		screenText := scr.Text()
		diagnostics := dump.NewDiagnostics(screenText, dumpProbes)
		snap := dump.Snapshot{
			Version:       version,
			AgentCommand:  strings.Join(args, " "),
			AgentKind:     state.AgentKind,
			PTYCols:       cols,
			PTYRows:       rows,
			ScreenText:    screenText,
			Diagnostics:   &diagnostics,
			ConfigPath:    configPathExpanded,
			LogPath:       eff.LogFile,
			Delay:         state.Delay,
			Enabled:       state.Enabled,
			DryRun:        state.DryRun,
			AfkEnabled:    state.AfkEnabled,
			AfkIdle:       state.AfkIdle,
			FuzzyEnabled:  state.FuzzyEnabled,
			FuzzyStable:   state.FuzzyStable,
			SafetyEnabled: state.SafetyEnabled,
			ApprovalCount: state.ApprovalCount,
		}
		if cmd.Process != nil {
			snap.AgentPID = cmd.Process.Pid
		}
		return dump.Write(snap, dumpsDir)
	}

	pr := proxy.New(proxy.Config{
		PTY:          p,
		TaskPath:     taskPath,
		Tasks:        *manageTasks,
		TaskCheck:    *taskCheck,
		RuleChain:    chain,
		Memory:       memory.New(),
		StatusBar:    sb,
		Log:          log,
		Term:         t,
		Screen:       scr,
		AgentKind:    kind,
		Delay:        eff.Delay,
		Enabled:      cfg.Defaults.Enabled,
		DryRun:       *dryRun,
		AfkEnabled:   eff.Afk,
		AfkIdle:      eff.AfkIdle,
		FuzzyEnabled: eff.Fuzzy,
		FuzzyStable:  eff.FuzzyStable,

		SafetyEnabled: eff.Safety,

		Kill: func() {
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
		},
		Dump: dumpFn,
	})

	if err := pr.Run(); err != nil {
		log.Errorf("proxy error: %v", err)
		t.Restore()
		fmt.Fprintln(os.Stderr, "yoyo:", err)
		_ = cmd.Process.Kill()
		os.Exit(1)
	}

	// Exit summary
	if n := pr.ApprovalCount(); n > 0 {
		fmt.Fprintf(os.Stderr, "\nyoyo: %d prompt(s) auto-approved\n", n)
	}
}
