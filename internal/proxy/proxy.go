// internal/proxy/proxy.go
package proxy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/host452b/yoyo/internal/agent"
	"github.com/host452b/yoyo/internal/detector"
	"github.com/host452b/yoyo/internal/logger"
	"github.com/host452b/yoyo/internal/memory"
	"github.com/host452b/yoyo/internal/screen"
	"github.com/host452b/yoyo/internal/statusbar"
	"github.com/host452b/yoyo/internal/tasks"
	"github.com/host452b/yoyo/internal/term"
)

const (
	prefixByte       = byte(0x19) // Ctrl+Y
	prefixTimeout    = 1500 * time.Millisecond
	afkMessage       = "Continue the current task within the existing instructions."
	afkSubmitQuiet   = 300 * time.Millisecond
	afkSubmitTimeout = 2 * time.Second
)

// Config holds all dependencies for the Proxy.
type Config struct {
	PTY       io.ReadWriter // child PTY (go-pty Pty)
	Stdin     io.Reader     // defaults to os.Stdin if nil
	Stdout    io.Writer     // defaults to os.Stdout if nil
	RuleChain detector.RuleChain
	Memory    *memory.Memory
	StatusBar *statusbar.StatusBar
	Log       *logger.Logger
	Term      *term.Term
	Screen    *screen.Screen
	AgentKind agent.Kind
	TaskPath  string
	Tasks     bool
	TaskCheck string
	Delay     int // seconds
	Enabled   bool
	DryRun    bool

	AfkEnabled bool
	AfkIdle    time.Duration

	FuzzyEnabled bool
	FuzzyStable  time.Duration

	// SafetyEnabled makes sendApproval and the AFK fire case refuse to
	// auto-approve when the visible screen contains a deletion-class
	// command (rm -rf, git clean, kubectl delete, DROP TABLE, terraform
	// destroy, …). The user can still approve manually by pressing the
	// appropriate key; yoyo just won't pull the trigger for them. See
	// internal/detector/danger.go for the full pattern list.
	SafetyEnabled bool

	// Kill is the escape-hatch callback for killing the child process
	// when the agent's TUI has wedged its input handling (e.g. Claude
	// Code's "Press Ctrl-C again to exit" stuck state). Invoked by two
	// paths: the Ctrl+Y q prefix command, and 3× Ctrl-C within 500ms.
	// Typically set to func() { cmd.Process.Kill() }.
	Kill func()

	// Dump is the Ctrl+Y d callback. It receives the proxy's current
	// runtime state, collects a diagnostic snapshot, and writes it to a
	// timestamped file under ~/.yoyo/dumps/. Returns the absolute path
	// of the written file, or an error. The status bar briefly shows
	// "dumped: <path>" so the user knows where to find it.
	Dump func(RuntimeState) (path string, err error)
}

// RuntimeState is the mutable proxy state captured at the exact moment a
// diagnostic dump is requested.
type RuntimeState struct {
	AgentKind     agent.Kind
	Enabled       bool
	Delay         int
	DryRun        bool
	AfkEnabled    bool
	AfkIdle       time.Duration
	FuzzyEnabled  bool
	FuzzyStable   time.Duration
	SafetyEnabled bool
	ApprovalCount int64
}

// Proxy is the coordinator that routes bytes between stdin, child PTY, and stdout.
type Proxy struct {
	cfg           Config
	approvalCount int64 // atomic; total prompts approved
}

func New(cfg Config) *Proxy {
	return &Proxy{cfg: cfg}
}

// ApprovalCount returns the number of prompts approved during this session.
func (p *Proxy) ApprovalCount() int64 {
	return atomic.LoadInt64(&p.approvalCount)
}

// safeGo launches fn in a goroutine with panic recovery.
// On panic, restores terminal and exits.
func safeGo(t *term.Term, log *logger.Logger, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				t.Restore()
				if log != nil {
					log.Errorf("goroutine panic: %v\n%s", r, debug.Stack())
					log.Close()
				}
				os.Exit(1)
			}
		}()
		fn()
	}()
}

// Run starts the proxy event loop. Blocks until the child exits.
func (p *Proxy) Run() error {
	cfg := p.cfg
	stdin := cfg.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	stdout := cfg.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}

	var userPaste pasteState
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tracker := taskControl{path: cfg.TaskPath, check: cfg.TaskCheck, checked: make(chan checkResult, 1)}
	if cfg.TaskPath != "" && !cfg.Tasks {
		if state, err := tasks.Read(cfg.TaskPath); err == nil && len(state.Open) > 0 {
			tracker.note = fmt.Sprintf("%d saved ^Yt", len(state.Open))
		}
	}
	if cfg.Tasks {
		if err := tracker.start(); err != nil {
			return err
		}
	}
	defer func() {
		if tracker.q != nil {
			if tracker.active() {
				fmt.Fprintf(stdout, "\r\nyoyo: %d open tasks. Use yoyo -task-list %s.\r\n", len(tracker.q.Open), cfg.AgentKind)
			}
			tracker.q.Close()
		}
	}()
	taskTicker := time.NewTicker(100 * time.Millisecond)
	defer taskTicker.Stop()
	inputCh := make(chan []byte, 32)
	outputCh := make(chan []byte, 32)
	done := make(chan struct{})
	var closeOnce sync.Once
	closeDone := func() { closeOnce.Do(func() { close(done) }) }

	// stdin → inputCh
	safeGo(cfg.Term, cfg.Log, func() {
		defer close(inputCh)
		buf := make([]byte, 128*1024)
		for {
			n, err := stdin.Read(buf)
			if n > 0 {
				data := make([]byte, n)
				copy(data, buf[:n])
				select {
				case inputCh <- data:
				case <-done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	})

	// PTY → outputCh
	safeGo(cfg.Term, cfg.Log, func() {
		defer close(outputCh)
		buf := make([]byte, 4096)
		for {
			n, err := cfg.PTY.Read(buf)
			if n > 0 {
				data := make([]byte, n)
				copy(data, buf[:n])
				select {
				case outputCh <- data:
				case <-done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	})

	enabled := cfg.Enabled
	delaySecs := cfg.Delay
	dryRun := cfg.DryRun
	agentKind := cfg.AgentKind
	frames := 0

	var approvalTimer *time.Timer
	var timerCh <-chan time.Time
	var lastResult *detector.MatchResult
	var approvedHash string        // suppress re-approvals while prompt is still on screen
	var approvedText string        // optional body evidence survives a partial footer redraw
	var approvalDeadline time.Time // for countdown display
	rememberApproved := func(result *detector.MatchResult) {
		approvedHash, approvedText = result.Hash, result.PromptText
	}
	cancelApproval := func() {
		if approvalTimer != nil {
			approvalTimer.Stop()
		}
		approvalTimer, timerCh, lastResult = nil, nil, nil
		cfg.StatusBar.SetCountdown(-1)
	}

	var prefixTimer *time.Timer
	var prefixTimerCh <-chan time.Time
	prefixActive := false

	// Sliding-window Ctrl-C detector: 3 hits within 500 ms → force-kill.
	// Holds at most 3 timestamps; trimmed on each new 0x03 byte.
	ctrlCHits := make([]time.Time, 0, 3)

	afkEnabled := cfg.AfkEnabled
	var afkIdleTimer *time.Timer
	var afkIdleTimerCh <-chan time.Time
	var afkDeadline time.Time    // zero = idle timer inactive
	var afkNudgedUntil time.Time // status-bar flash window after a fire
	afkAttempted := make(map[string]bool)
	var afkPending string
	var afkSubmitTimer *time.Timer
	var afkSubmitTimerCh <-chan time.Time
	var afkSubmitUntil, afkLastOutput time.Time
	stopAfkSubmit := func() {
		if afkSubmitTimer != nil {
			afkSubmitTimer.Stop()
		}
		afkSubmitTimer, afkSubmitTimerCh, afkPending = nil, nil, ""
	}
	armAfkSubmit := func(after time.Duration) {
		if afkSubmitTimer != nil {
			afkSubmitTimer.Stop()
		}
		afkSubmitTimer = time.NewTimer(after)
		afkSubmitTimerCh = afkSubmitTimer.C
	}

	armAfk := func() {
		if !afkEnabled || cfg.AfkIdle <= 0 || afkPending != "" {
			afkDeadline = time.Time{}
			return
		}
		if afkIdleTimer != nil {
			afkIdleTimer.Stop()
		}
		afkIdleTimer = time.NewTimer(cfg.AfkIdle)
		afkIdleTimerCh = afkIdleTimer.C
		afkDeadline = time.Now().Add(cfg.AfkIdle)
	}
	stopAfk := func() {
		stopAfkSubmit()
		if afkIdleTimer != nil {
			afkIdleTimer.Stop()
		}
		afkIdleTimer = nil
		afkIdleTimerCh = nil
		afkDeadline = time.Time{}
	}
	armAfk()

	fuzzyEnabled := cfg.FuzzyEnabled
	var fuzzyStableTimer *time.Timer
	var fuzzyStableTimerCh <-chan time.Time
	var fuzzyLastHash string

	armFuzzyStable := func() {
		if !fuzzyEnabled || cfg.FuzzyStable <= 0 {
			return
		}
		if fuzzyStableTimer != nil {
			fuzzyStableTimer.Stop()
		}
		fuzzyStableTimer = time.NewTimer(cfg.FuzzyStable)
		fuzzyStableTimerCh = fuzzyStableTimer.C
	}
	stopFuzzy := func() {
		if fuzzyStableTimer != nil {
			fuzzyStableTimer.Stop()
		}
		fuzzyStableTimer = nil
		fuzzyStableTimerCh = nil
		fuzzyLastHash = ""
	}

	// Rebuild rule chain when agent kind is resolved
	chain := cfg.RuleChain

	currentState := func() RuntimeState {
		return RuntimeState{
			AgentKind:     agentKind,
			Enabled:       enabled,
			Delay:         delaySecs,
			DryRun:        dryRun,
			AfkEnabled:    afkEnabled,
			AfkIdle:       cfg.AfkIdle,
			FuzzyEnabled:  fuzzyEnabled,
			FuzzyStable:   cfg.FuzzyStable,
			SafetyEnabled: cfg.SafetyEnabled,
			ApprovalCount: p.ApprovalCount(),
		}
	}

	// Helper to send approval (respects dry-run mode).
	//
	// Safety guard: if SafetyEnabled and the current screen contains a
	// deletion-class command (rm -rf, git clean, kubectl delete, DROP
	// TABLE, terraform destroy, etc.), auto-approval is refused. The
	// user can still press y manually; yoyo just won't pull the trigger
	// for them. Status bar flips to show "danger: <snippet>" so the user
	// knows why approval was skipped.
	sendApproval := func(result *detector.MatchResult, label string) {
		if userPaste.active {
			return
		}
		if tracker.q != nil && (!tracker.allows(agentKind, cfg.Screen.Text(), result) || len(inputCh) > 0 || len(outputCh) > 0) {
			return
		}
		if _, chat := agentKind.Composer(cfg.Screen.Snapshot()); chat {
			return
		}
		if cfg.SafetyEnabled {
			if hit, snippet := detector.ContainsDangerousCommand(cfg.Screen.Text()); hit {
				cfg.StatusBar.SetRule("danger: " + snippet)
				if cfg.Log != nil {
					cfg.Log.Errorf("safety: blocked %s — dangerous command on screen: %q", label, snippet)
				}
				return
			}
		}
		if dryRun {
			if cfg.Log != nil {
				cfg.Log.Infof("dry-run: would send %q for %s", result.Response, label)
			}
		} else {
			if _, err := cfg.PTY.Write([]byte(result.Response)); err != nil && cfg.Log != nil {
				cfg.Log.Errorf("failed to send %s response: %v", label, err)
			}
		}
		atomic.AddInt64(&p.approvalCount, 1)
	}

	refreshCountdowns := func() {
		cfg.StatusBar.SetTasks(tracker.label())
		remaining := func(deadline time.Time) int {
			secs := int(time.Until(deadline).Seconds() + 0.5)
			if secs < 0 {
				return 0
			}
			return secs
		}
		if approvalTimer != nil {
			cfg.StatusBar.SetCountdown(remaining(approvalDeadline))
		}
		cfg.StatusBar.SetAfk(afkEnabled, remaining(afkDeadline), time.Now().Before(afkNudgedUntil))
	}
	// Refresh independently of PTY output. Painting the overlay is not agent
	// activity and must never postpone the AFK inactivity deadline.
	statusTicker := time.NewTicker(time.Second)
	defer statusTicker.Stop()
	refreshCountdowns()
	if afkEnabled || tracker.label() != "" {
		stdout.Write(cfg.StatusBar.WrapFrame(nil))
	}

	for {
		select {
		case result := <-tracker.checked:
			tracker.result(result)
			refreshCountdowns()
			stdout.Write(cfg.StatusBar.WrapFrame(nil))
		case <-taskTicker.C:
			if tracker.active() && !userPaste.active && !prefixActive && len(inputCh) == 0 && len(outputCh) == 0 && approvalTimer == nil {
				old := tracker.label()
				tracker.tick(ctx, cfg, agentKind, chain)
				if old != tracker.label() {
					refreshCountdowns()
					stdout.Write(cfg.StatusBar.WrapFrame(nil))
				}
			}
		case <-statusTicker.C:
			if afkEnabled || approvalTimer != nil {
				refreshCountdowns()
				stdout.Write(cfg.StatusBar.WrapFrame(nil))
			}
		case data, ok := <-inputCh:
			if !ok {
				if approvalTimer != nil {
					approvalTimer.Stop()
				}
				if prefixTimer != nil {
					prefixTimer.Stop()
				}
				stopAfk()
				stopFuzzy()
				closeDone()
				return nil
			}
			if len(data) > 0 && afkPending != "" {
				stopAfkSubmit() // even escape/navigation keys belong to the user
				armAfk()
				if cfg.Log != nil {
					cfg.Log.Infof("afk: submission cancelled by user input")
				}
			}
			if afkIdleTimer != nil {
				afkIdleTimer.Reset(cfg.AfkIdle)
				afkDeadline = time.Now().Add(cfg.AfkIdle)
			}
			if userPaste.contains(data) {
				cancelApproval()
				tracker.input()
				cfg.PTY.Write(data)
				continue
			}
			// Kitty keyboard protocol: terminals such as Ghostty encode
			// Ctrl+Y as "\x1b[121;5u" (not the legacy 0x19 byte) once the
			// child enables progressive enhancement. Normalize the prefix
			// back to 0x19 up front so the prefix state machine below works
			// the same on legacy and Kitty-capable terminals.
			data = normalizeKittyPrefix(data)
			if len(data) == 0 {
				continue
			}

			// Force-kill escape hatch: three Ctrl-C (0x03) presses within
			// 1 s trigger cfg.Kill(). Covers the case where the agent's
			// TUI has wedged its input handling and normal Ctrl-C isn't
			// taking effect anymore. The 1-second window is deliberately
			// generous — 500ms proved too tight in practice for users
			// whose frustrated-Ctrl-C cadence is ~600ms. Also honoured:
			// Ctrl+Y q (below).
			for _, b := range data {
				if b != 0x03 {
					ctrlCHits = ctrlCHits[:0]
					continue
				}
				now := time.Now()
				cut := now.Add(-1 * time.Second)
				trimmed := ctrlCHits[:0]
				for _, t := range ctrlCHits {
					if t.After(cut) {
						trimmed = append(trimmed, t)
					}
				}
				ctrlCHits = append(trimmed, now)
				if len(ctrlCHits) >= 3 && cfg.Kill != nil {
					if cfg.Log != nil {
						cfg.Log.Errorf("force-kill: 3x Ctrl-C within 1s — killing child")
					}
					cfg.Kill()
					ctrlCHits = ctrlCHits[:0]
				}
			}

			// Handle Ctrl+Y a / f / q / d inline (rather than inside handlePrefix)
			// because their state is local to Run. Covers two scenarios per letter:
			//   (A) "\x19<letter>" arrives as one chunk from stdin
			//   (B) "\x19" then "<letter>" arrive as separate chunks (prefixActive=true)
			inline := func(b byte) bool {
				return strings.IndexByte("afqd", b) >= 0 || cfg.TaskPath != "" && (b == 't' || tracker.q != nil && strings.IndexByte("prvxsu", b) >= 0)
			}
			var toggleCmd byte
			switch {
			case len(data) >= 2 && data[0] == prefixByte && inline(data[1]):
				toggleCmd = data[1]
				data = data[2:]
			case prefixActive && len(data) > 0 && inline(data[0]):
				toggleCmd = data[0]
				data = data[1:]
			}
			if toggleCmd != 0 {
				prefixActive = false
				cfg.StatusBar.SetPrefix(false)
				if prefixTimer != nil {
					prefixTimer.Stop()
					prefixTimer = nil
					prefixTimerCh = nil
				}
				switch toggleCmd {
				case 't', 'p', 'r', 'v', 'x', 's', 'u':
					cancelApproval()
					view := cfg.Screen.Snapshot()
					c, known := agentKind.Composer(view)
					tracker.command(toggleCmd, c, known && chain.Detect(view.Text) == nil, cfg.PTY)
				case 'a':
					afkEnabled = !afkEnabled
					if afkEnabled {
						armAfk()
					} else {
						stopAfk()
					}
				case 'f':
					fuzzyEnabled = !fuzzyEnabled
					if !fuzzyEnabled {
						stopFuzzy()
					} else {
						// Re-enable: prime hash from current screen and arm the
						// stability timer immediately, so a screen that was
						// already stable at toggle time still gets evaluated.
						fuzzyLastHash = detector.HashBody(cfg.Screen.Text())
						armFuzzyStable()
					}
				case 'q':
					// Force-kill the child. Deliberate escape hatch for wedged
					// agents (Claude Code's "Press Ctrl-C again to exit" stuck
					// state, etc.). Same action as 3× Ctrl-C within 500ms.
					if cfg.Log != nil {
						cfg.Log.Errorf("force-kill: Ctrl+Y q pressed — killing child")
					}
					if cfg.Kill != nil {
						cfg.Kill()
					}
				case 'd':
					// Write a diagnostic dump to ~/.yoyo/dumps/ and show the
					// path in the status bar. Useful for capturing "why did
					// yoyo do/not do X here?" situations for follow-up.
					if cfg.Dump != nil {
						if path, err := cfg.Dump(currentState()); err != nil {
							cfg.StatusBar.SetRule("dump failed: " + err.Error())
							if cfg.Log != nil {
								cfg.Log.Errorf("dump: write failed: %v", err)
							}
						} else {
							cfg.StatusBar.SetRule("dumped: " + path)
							if cfg.Log != nil {
								cfg.Log.Infof("dump: wrote %s", path)
							}
						}
					} else if cfg.Log != nil {
						cfg.Log.Errorf("dump: no callback configured")
					}
				}
				refreshCountdowns()
				stdout.Write(cfg.StatusBar.WrapFrame([]byte{}))
				if len(data) == 0 {
					continue
				}
			}

			data = p.handlePrefix(data, &prefixActive, &prefixTimer, &prefixTimerCh,
				&enabled, &delaySecs, &approvalTimer, &timerCh, cfg, stdout)

			if len(data) == 0 {
				continue
			}

			// Any non-escape user keypress cancels pending approval
			if !isEscapeSequence(data) && approvalTimer != nil {
				if cfg.Log != nil {
					cfg.Log.Infof("user input during delay, cancelling approval")
				}
				cancelApproval()
			}

			// A terminal can deliver the draft and its Enter keys together.
			// The child has not echoed that text yet. In managed mode, leave it
			// for review instead of saving the previous frame as the new task.
			if len(data) > 1 && data[len(data)-1] == '\r' && data[0] != '\r' && !bytes.ContainsAny(data, "\x1b\n") {
				if _, known := agentKind.Composer(cfg.Screen.Snapshot()); known {
					data = bytes.TrimRight(data, "\r")
					if tracker.q == nil {
						data = append(data, '\r')
					} else {
						tracker.note = "check draft"
					}
				}
			}
			if bareEnter(data) {
				view := cfg.Screen.Snapshot()
				c, known := agentKind.Composer(view)
				if known && agentKind.Detect(view.Text) == nil {
					if tracker.q != nil && len(outputCh) > 0 {
						tracker.note = "check draft"
						refreshCountdowns()
						stdout.Write(cfg.StatusBar.WrapFrame(nil))
						continue
					}
					if tracker.enter(c, cfg.PTY) {
						refreshCountdowns()
						stdout.Write(cfg.StatusBar.WrapFrame(nil))
						continue
					}
					data = []byte{13}
				} else {
					tracker.input()
					if tracker.q != nil && agentKind.Detect(view.Text) == nil {
						tracker.note = "untracked input"
					}
				}
			} else {
				tracker.input()
			}
			if tracker.q != nil {
				refreshCountdowns()
			}
			cfg.PTY.Write(data)

		case data, ok := <-outputCh:
			if !ok {
				if approvalTimer != nil {
					approvalTimer.Stop()
				}
				if prefixTimer != nil {
					prefixTimer.Stop()
				}
				stopAfk()
				stopFuzzy()
				closeDone()
				return nil
			}

			cfg.Screen.Feed(data)
			afkLastOutput = time.Now()
			if afkIdleTimer != nil {
				afkIdleTimer.Reset(cfg.AfkIdle)
				afkDeadline = time.Now().Add(cfg.AfkIdle)
			}
			text := cfg.Screen.Text()
			tracker.observe(text)

			if fuzzyEnabled {
				h := detector.HashBody(text)
				if h != fuzzyLastHash {
					fuzzyLastHash = h
					armFuzzyStable()
				}
			}

			// Try to resolve unknown agent from screen during first 10 frames
			if agentKind == agent.KindUnknown && frames < 10 {
				if k := agent.KindFromScreen(text); k != agent.KindUnknown {
					agentKind = k
					if cfg.Log != nil {
						cfg.Log.Infof("detected agent from screen: %s", k)
					}
					// Rebuild chain with resolved kind
					chain = append(cfg.RuleChain[:len(cfg.RuleChain):len(cfg.RuleChain)],
						agentKind.Detector())
				}
			}
			frames++

			if enabled {
				result := chain.Detect(text)
				if result != nil {
					_, chat := agentKind.Composer(cfg.Screen.Snapshot())
					if userPaste.active || chat || !tracker.allows(agentKind, text, result) {
						result = nil
					}
				}
				if result == nil {
					// A split or redrawn footer can temporarily stop matching while
					// the approved body is still visible. Retain its send suppression.
					if approvedText == "" || !strings.Contains(text, approvedText) {
						approvedHash, approvedText = "", ""
					}
					cancelApproval()
				} else if result.Hash == approvedHash {
					// Already approved this prompt instance; skip until it disappears
					rememberApproved(result) // keep visibility evidence aligned with selection/redraws
					cancelApproval()
				} else if cfg.Memory.Seen(result.Hash) {
					cancelApproval()
					cfg.StatusBar.SetRule("seen: " + result.RuleName)
					rememberApproved(result)
					sendApproval(result, "seen-approval")
				} else {
					if cfg.Log != nil {
						cfg.Log.Infof("prompt detected: %s", result.RuleName)
					}
					cfg.StatusBar.SetRule(result.RuleName)
					if delaySecs == 0 {
						cancelApproval()
						cfg.Memory.Record(result.Hash)
						rememberApproved(result)
						sendApproval(result, "immediate-approval")
					} else if lastResult == nil {
						// Fresh prompt appearance: start the approval countdown.
						lastResult = result
						approvalTimer = time.NewTimer(time.Duration(delaySecs) * time.Second)
						timerCh = approvalTimer.C
						approvalDeadline = time.Now().Add(time.Duration(delaySecs) * time.Second)
					} else {
						// Selection can change the response without changing the
						// prompt hash. Always refresh it. Keep the original deadline
						// so noisy body re-renders cannot postpone approval forever.
						lastResult = result
					}
				}
			}

			refreshCountdowns()

			out := cfg.StatusBar.WrapFrame(data)
			stdout.Write(out)

		case <-timerCh:
			timerCh = nil
			approvalTimer = nil
			cfg.StatusBar.SetCountdown(-1)
			if enabled && lastResult != nil {
				// A resize or another screen update may invalidate a cached
				// match. Recompute the action at the point of sending it.
				currentText := cfg.Screen.Text()
				current := chain.Detect(currentText)
				if current == nil && lastResult.RuleName == "fuzzy" && fuzzyEnabled && detector.FuzzyMatch(currentText) {
					current = &detector.MatchResult{RuleName: "fuzzy", Response: "\r", Hash: detector.HashBody(currentText)}
				}
				if current == nil || current.Hash != lastResult.Hash || current.RuleName != lastResult.RuleName {
					lastResult = nil
					break
				}
				lastResult = current
				if cfg.Log != nil {
					cfg.Log.Infof("approval timer fired, sending response for: %s", lastResult.RuleName)
				}
				cfg.Memory.Record(lastResult.Hash)
				rememberApproved(lastResult)
				sendApproval(lastResult, "delayed-approval")
				lastResult = nil
			}

		case <-prefixTimerCh:
			// Prefix key timed out without command byte — forward 0x19 to child
			prefixTimerCh = nil
			prefixTimer = nil
			prefixActive = false
			cfg.StatusBar.SetPrefix(false)
			cfg.PTY.Write([]byte{prefixByte})

		case <-afkIdleTimerCh:
			afkIdleTimerCh = nil
			afkIdleTimer = nil
			view := cfg.Screen.Snapshot()
			question := agentKind.AFKContinuation(view, "")
			menu := agentKind.AFKDefaultEnter(view)
			if menu != nil {
				question = "menu:" + menu.Hash
			}
			if userPaste.active || tracker.q != nil || !afkEnabled || prefixActive || approvalTimer != nil || len(inputCh) > 0 || len(outputCh) > 0 ||
				question == "" || afkAttempted[question] || (menu == nil && chain.Detect(view.Text) != nil) ||
				(menu != nil && menu.Hash == approvedHash) {
				if cfg.Log != nil {
					cfg.Log.Infof("afk: skipped; no new eligible continuation question")
				}
				armAfk()
				break
			}
			if cfg.SafetyEnabled {
				if hit, snippet := detector.ContainsDangerousCommand(view.Text); hit {
					cfg.StatusBar.SetRule("danger: " + snippet)
					if cfg.Log != nil {
						cfg.Log.Errorf("safety: blocked afk nudge — dangerous command on screen: %q", snippet)
					}
					armAfk() // rearm — user might manually handle, then afk resumes
					break
				}
			}
			// Record attempts, including failed writes, so missing acknowledgments
			// never produce repeated text in an unchanged input box.
			afkAttempted[question] = true
			if menu != nil {
				if dryRun {
					if cfg.Log != nil {
						cfg.Log.Infof("afk: would press Enter for the highlighted %s menu choice", agentKind)
					}
				} else if n, err := cfg.PTY.Write([]byte("\r")); err == nil && n == 1 {
					rememberApproved(menu)
					afkNudgedUntil = time.Now().Add(2 * time.Second)
					if cfg.Log != nil {
						cfg.Log.Infof("afk: pressed Enter for the highlighted %s menu choice", agentKind)
					}
				} else if cfg.Log != nil {
					cfg.Log.Errorf("afk: default Enter failed (%d bytes): %v", n, err)
				}
				armAfk()
				refreshCountdowns()
				stdout.Write(cfg.StatusBar.WrapFrame(nil))
				break
			}
			if dryRun {
				if cfg.Log != nil {
					cfg.Log.Infof("afk: would paste and submit continuation for %s", agentKind)
				}
				armAfk()
				break
			}
			payload := "\x1b[200~" + afkMessage + "\x1b[201~"
			if n, err := cfg.PTY.Write([]byte(payload)); err != nil || n != len(payload) {
				if cfg.Log != nil {
					cfg.Log.Errorf("afk: paste failed (%d/%d bytes): %v", n, len(payload), err)
				}
				armAfk()
				break
			}
			afkPending = question
			afkDeadline = time.Time{}
			afkLastOutput = time.Now()
			afkSubmitUntil = time.Now().Add(afkSubmitTimeout)
			armAfkSubmit(afkSubmitQuiet)

		case <-afkSubmitTimerCh:
			afkSubmitTimer, afkSubmitTimerCh = nil, nil
			if time.Now().Before(afkSubmitUntil) {
				// Let queued activity and paste rendering settle, without blocking
				// stdin, PTY forwarding, toggles, or other event-loop timers.
				if len(inputCh) > 0 || len(outputCh) > 0 || time.Since(afkLastOutput) < afkSubmitQuiet {
					armAfkSubmit(100 * time.Millisecond)
					break
				}
				view := cfg.Screen.Snapshot()
				if agentKind.AFKContinuation(view, "") == afkPending {
					armAfkSubmit(100 * time.Millisecond) // no echo yet
					break
				}
				eligible := afkEnabled && agentKind.AFKContinuation(view, afkMessage) == afkPending && chain.Detect(view.Text) == nil
				if cfg.SafetyEnabled {
					if hit, _ := detector.ContainsDangerousCommand(view.Text); hit {
						eligible = false
					}
				}
				if eligible {
					if n, err := cfg.PTY.Write([]byte("\r")); err == nil && n == 1 {
						afkNudgedUntil = time.Now().Add(2 * time.Second)
						if cfg.Log != nil {
							cfg.Log.Infof("afk: submitted continuation after verified draft echo")
						}
					} else if cfg.Log != nil {
						cfg.Log.Errorf("afk: submit failed (%d bytes): %v", n, err)
					}
				} else if cfg.Log != nil {
					cfg.Log.Infof("afk: submission cancelled; composer changed")
				}
			} else if cfg.Log != nil {
				cfg.Log.Infof("afk: submission cancelled; draft echo timed out")
			}
			stopAfkSubmit()
			armAfk()

		case <-fuzzyStableTimerCh:
			fuzzyStableTimerCh = nil
			fuzzyStableTimer = nil
			if userPaste.active || tracker.q != nil || afkPending != "" {
				break // AFK owns this draft until it is verified or cancelled
			}
			// Re-read the current text and run vocab match.
			currentText := cfg.Screen.Text()
			// Fuzzy is a fallback: if a specific detector currently matches
			// this screen, let the outputCh approval path own it. Prevents a
			// double-fire when a specific prompt also contains a y/n marker.
			if r := chain.Detect(currentText); r != nil {
				break
			}
			if !detector.FuzzyMatch(currentText) {
				break
			}
			synth := &detector.MatchResult{
				RuleName: "fuzzy",
				Response: "\r",
				Hash:     detector.HashBody(currentText),
			}
			if synth.Hash == approvedHash {
				break // already handled
			}
			if cfg.Log != nil {
				cfg.Log.Infof("fuzzy: match at stable-window expiry")
			}
			cfg.StatusBar.SetRule(synth.RuleName)
			if cfg.Memory.Seen(synth.Hash) {
				rememberApproved(synth)
				sendApproval(synth, "fuzzy-seen-approval")
			} else if delaySecs == 0 {
				cfg.Memory.Record(synth.Hash)
				rememberApproved(synth)
				sendApproval(synth, "fuzzy-immediate-approval")
			} else if lastResult == nil || lastResult.Hash != synth.Hash {
				if approvalTimer != nil {
					approvalTimer.Stop()
				}
				lastResult = synth
				approvalTimer = time.NewTimer(time.Duration(delaySecs) * time.Second)
				timerCh = approvalTimer.C
				approvalDeadline = time.Now().Add(time.Duration(delaySecs) * time.Second)
			}
		}
	}
}

// handlePrefix processes the Ctrl+Y prefix key state machine.
// Returns the remaining data to forward to the child (may be empty).
func (p *Proxy) handlePrefix(
	data []byte,
	prefixActive *bool,
	prefixTimer **time.Timer,
	prefixTimerCh *<-chan time.Time,
	enabled *bool,
	delaySecs *int,
	approvalTimer **time.Timer,
	timerCh *<-chan time.Time,
	cfg Config,
	stdout io.Writer,
) []byte {
	sb := cfg.StatusBar

	if *prefixActive {
		*prefixActive = false
		sb.SetPrefix(false)
		if *prefixTimer != nil {
			(*prefixTimer).Stop()
			*prefixTimer = nil
			*prefixTimerCh = nil
		}
		cmd := data[0]
		rest := data[1:]
		switch cmd {
		case '0':
			*enabled = !*enabled
			if !*enabled && *approvalTimer != nil {
				(*approvalTimer).Stop()
				*approvalTimer = nil
				*timerCh = nil
				sb.SetCountdown(-1)
			}
			sb.Toggle()
		case '1', '2', '3', '4', '5':
			secs := int(cmd - '0')
			*delaySecs = secs
			if !*enabled {
				*enabled = true
				sb.Toggle() // re-enable
			}
			sb.SetDelay(secs)
		default:
			// Unrecognized: forward prefix + cmd byte
			cfg.PTY.Write([]byte{prefixByte})
			return append([]byte{cmd}, rest...)
		}
		// Repaint status bar immediately
		out := sb.WrapFrame([]byte{})
		stdout.Write(out)
		return rest
	}

	if len(data) > 0 && data[0] == prefixByte {
		if len(data) == 1 {
			// Saw Ctrl+Y alone — enter prefix mode with timeout
			*prefixActive = true
			sb.SetPrefix(true)
			t := time.NewTimer(prefixTimeout)
			*prefixTimer = t
			*prefixTimerCh = t.C
			// Repaint to show prefix indicator
			out := sb.WrapFrame([]byte{})
			stdout.Write(out)
			return nil
		}
		// Ctrl+Y followed immediately by another byte
		*prefixActive = true
		return p.handlePrefix(data[1:], prefixActive, prefixTimer, prefixTimerCh,
			enabled, delaySecs, approvalTimer, timerCh, cfg, stdout)
	}

	return data
}

// isEscapeSequence returns true if data is a complete CSI escape sequence
// (terminal-generated: arrow keys, function keys, focus events, cursor reports,
// mouse events, bracketed paste markers, etc.) rather than intentional user input.
// Any complete CSI sequence starts with ESC [ and ends with a byte in 0x40–0x7E.
func isEscapeSequence(data []byte) bool {
	if len(data) < 3 || data[0] != 0x1b || data[1] != '[' {
		return false
	}
	last := data[len(data)-1]
	return last >= 0x40 && last <= 0x7E
}
