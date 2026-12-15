package proxy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/host452b/yoyo/internal/agent"
	"github.com/host452b/yoyo/internal/detector"
	"github.com/host452b/yoyo/internal/tasks"
)

// The proxy owns the queue. The child never receives a queued request until
// the preceding task passes review or the user changes the order.
type taskControl struct {
	q              *tasks.Queue
	path           string
	check          string
	note           string
	duplicate      bool
	undoID         int
	checking       bool
	cancelID       int
	pending        bool
	paste          string
	context        string
	deadline       time.Time
	quiet          time.Time
	watching, busy bool
	generation     int
	checked        chan checkResult
}

type checkResult struct {
	generation int
	passed     bool
}

func (t *taskControl) start() error {
	q, err := tasks.Open(t.path)
	if err != nil {
		return err
	}
	t.q = q
	t.note = ""
	if len(q.Open) > 0 {
		t.note = "review ^Yr"
	}
	return nil
}

func (t *taskControl) active() bool { return t.q != nil && len(t.q.Open) > 0 }
func (t *taskControl) label() string {
	if t.q == nil {
		return t.note
	}
	if !t.active() {
		return strings.TrimSpace("tasks " + t.note)
	}
	s := fmt.Sprintf("#%d", t.q.Open[0].ID)
	if len(t.q.Open) > 1 {
		s += fmt.Sprintf("->#%d", t.q.Open[1].ID)
	}
	return strings.TrimSpace(fmt.Sprintf("%s %d open %s", s, len(t.q.Open), t.note))
}

func (t *taskControl) stop() {
	t.generation++
	t.checking = false
	t.undoID = 0
	t.pending, t.watching, t.busy = false, false, false
	t.paste = ""
	t.cancelID = 0
}

func (t *taskControl) save(err error) bool {
	if err == nil {
		return true
	}
	t.stop()
	t.note = "SAVE FAILED"
	return false
}

func (t *taskControl) next() {
	t.stop()
	t.note = ""
	if t.active() {
		t.pending = true
		t.note = "wait idle"
		t.quiet = time.Now()
	}
}

func (t *taskControl) command(key byte, c agent.Composer, known bool, pty io.Writer) {
	if key == 't' && t.q == nil {
		if t.start() != nil {
			t.note = "tasks locked/error"
		}
		return
	}
	if !t.active() {
		return
	}
	first := t.q.Open[0]
	if key != 'x' {
		t.cancelID = 0
	}
	switch key {
	case 'p':
		if len(t.q.Open) < 2 || t.paste != "" {
			return
		}
		if t.save(t.q.Update(func(s *tasks.State) {
			last := len(s.Open) - 1
			promoted := s.Open[last]
			copy(s.Open[1:], s.Open[:last])
			s.Open[0] = promoted
		})) {
			t.next()
			t.undoID = t.q.Open[0].ID
			t.note = "wait idle ^Yu"
		}
	case 'u':
		if t.undoID == first.ID && t.pending && t.paste == "" {
			if t.save(t.q.Update(func(s *tasks.State) { s.Open = append(s.Open[1:], s.Open[0]) })) {
				t.stop()
				t.note = "review ^Yv"
				if t.q.Open[0].Attempts == 0 {
					t.next()
				}
			}
		}
	case 'r':
		if t.paste == "" {
			t.next()
		}
	case 'v':
		if !known || c.Busy || c.Text != "" || t.pending || first.Attempts == 0 {
			t.note = "wait for idle"
			return
		}
		if t.save(t.q.CloseFirst("manual", false)) {
			t.next()
		}
	case 'x':
		if t.cancelID != first.ID {
			t.cancelID = first.ID
			t.note = "^Yx to cancel"
			return
		}
		if t.save(t.q.CloseFirst("", true)) {
			t.next()
		}
	case 's':
		if !known || !c.End || c.Text == "" || t.pending || first.Attempts == 0 {
			return
		}
		if t.save(t.q.Update(func(s *tasks.State) { s.Open[0].Request += " / " + c.Text })) {
			t.stop()
			t.sent(pty)
		}
	}
}

func (t *taskControl) sent(pty io.Writer) {
	t.duplicate = true
	t.undoID = 0
	t.pending = false
	t.paste = ""
	t.note = "sent ^Yv"
	if n, err := pty.Write([]byte("\r")); err != nil || n != 1 {
		t.note = "check send"
		return
	}
	t.watching = t.check != ""
	t.busy = false
}

// enter consumes a bare Enter only in a recognized chat composer.
// Do not interpret an approval dialog or terminal byte stream as task text.
func (t *taskControl) enter(c agent.Composer, pty io.Writer) bool {
	if t.paste != "" || t.duplicate || c.Text == "" {
		return true
	}
	t.duplicate = true
	if t.q == nil || strings.HasPrefix(c.Text, "/") || strings.HasPrefix(c.Text, "!") {
		return false
	}
	if !c.End {
		t.note = "move to end"
		t.duplicate = false
		return true
	}
	start := !t.active() && !c.Busy
	if !t.save(t.q.Add(c.Text, start)) {
		t.duplicate = false
		return true
	}
	if start {
		t.sent(pty)
	} else {
		// The draft is durable before we clear it. Never clear an unknown
		// layout or a draft with the cursor in the middle.
		if n, err := pty.Write([]byte{0x15}); err != nil || n != 1 {
			t.note = "check draft"
			return true
		}
		t.note = "queued ^Yp"
		if len(t.q.Open) == 1 {
			t.next()
		}
	}
	return true
}

func (t *taskControl) input() {
	t.quiet = time.Now()
	t.cancelID = 0
	t.duplicate = false
	if t.paste != "" || t.pending || t.checking {
		t.stop()
		t.note = "held ^Yr"
	}
}

func (t *taskControl) observe(text string) {
	t.quiet = time.Now()
	if !t.watching && !t.checking {
		return
	}
	lower := strings.ToLower(text)
	if strings.Contains(lower, "esc to interrupt") || strings.Contains(lower, "esc to stop") {
		if t.checking {
			t.stop()
			t.note = "review ^Yv"
			return
		}
		t.busy = true
	}
}

// A verifier runs once after a busy-to-idle transition. The executable
// comes only from an explicit CLI flag. Never execute text from the PTY.
func (t *taskControl) verify(ctx context.Context) {
	t.watching = false
	t.note = "checking"
	t.checking = true
	task := t.q.Open[0]
	gen, path, ch := t.generation, t.check, t.checked
	go func() {
		timeout, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(timeout, path, strconv.Itoa(task.ID), strconv.Itoa(task.Attempts))
		cmd.Stdin = strings.NewReader(task.Request)
		cmd.WaitDelay = time.Second
		ok := cmd.Run() == nil
		select {
		case ch <- checkResult{gen, ok}:
		case <-ctx.Done():
		}
	}()
}

func (t *taskControl) result(r checkResult) {
	if !t.active() || r.generation != t.generation {
		return
	}
	t.checking = false
	if !r.passed {
		t.note = "check failed"
		return
	}
	if t.save(t.q.CloseFirst(t.check, false)) {
		t.next()
	}
}

func (t *taskControl) tick(ctx context.Context, cfg Config, kind agent.Kind, chain detector.RuleChain) {
	if !t.active() || cfg.DryRun {
		return
	}
	if t.paste != "" && time.Now().After(t.deadline) {
		t.stop()
		t.note = "check draft"
		return
	}
	if (!t.pending && !(t.watching && t.busy)) || time.Since(t.quiet) < afkSubmitQuiet {
		return
	}
	v := cfg.Screen.Snapshot()
	c, known := kind.Composer(v)
	if !known || !c.End || c.Busy || chain.Detect(v.Text) != nil {
		return
	}
	if !t.pending {
		if c.Text == "" {
			t.verify(ctx)
		}
		return
	}
	if cfg.SafetyEnabled {
		if hit, _ := detector.ContainsDangerousCommand(v.Text + "\n" + t.q.Open[0].Request); hit {
			t.stop()
			t.note = "safety hold"
			return
		}
	}
	if t.paste != "" {
		if c.Context != t.context || c.Text != "" && c.Text != t.paste {
			t.stop()
			t.note = "check draft"
			return
		}
		if c.Text == t.paste {
			if t.save(t.q.Update(func(s *tasks.State) { s.Open[0].Attempts++ })) {
				t.sent(cfg.PTY)
			}
		}
		return
	}
	if c.Text != "" {
		t.note = "draft held"
		return
	}
	t.paste = t.q.Open[0].Message()
	t.context = c.Context
	payload := []byte("\x1b[200~" + t.paste + "\x1b[201~")
	if n, err := cfg.PTY.Write(payload); err != nil || n != len(payload) {
		t.stop()
		t.note = "check draft"
		return
	}
	t.deadline = time.Now().Add(afkSubmitTimeout)
	t.quiet = time.Now()
	t.note = "verify echo"
}

// Restrict automatic approvals during a task to a known built-in prompt.
// An arbitrary custom response could include a second Enter.
func (t *taskControl) allows(kind agent.Kind, text string, r *detector.MatchResult) bool {
	if t.q == nil {
		return true
	}
	if t.paste != "" || kind == agent.KindUnknown || r == nil {
		return false
	}
	if kind == agent.KindClaude && (r.Response != "\r" || !strings.Contains(text, "❯ 1. Yes") || !strings.HasSuffix(strings.TrimSpace(text), "Esc to cancel")) {
		return false
	}
	match := kind.Detect(text)
	return match != nil && match.Hash == r.Hash && match.Response == r.Response && match.RuleName == r.RuleName
}

// Protect text inside bracketed paste, including markers split across reads.
type pasteState struct {
	active bool
	tail   []byte
}

func (p *pasteState) contains(data []byte) bool {
	const start = "\x1b[200~"
	const end = "\x1b[201~"
	inside := p.active
	data = append(p.tail, data...)
	p.tail = nil
	for len(data) > 0 {
		marker := start
		if p.active {
			marker = end
		}
		i := bytes.Index(data, []byte(marker))
		if i < 0 {
			for n := min(len(marker)-1, len(data)); n > 0; n-- {
				if string(data[len(data)-n:]) == marker[:n] {
					p.tail = append([]byte(nil), data[len(data)-n:]...)
					break
				}
			}
			break
		}
		inside = true
		p.active = !p.active
		data = data[i+len(marker):]
	}
	return inside
}

func bareEnter(b []byte) bool {
	if len(b) > 0 && len(bytes.Trim(b, "\r")) == 0 {
		return true
	}
	cp, mods, event, rest, ok := parseKittyKey(b)
	return ok && cp == 13 && mods == 1 && event != kittyEventRelease && len(rest) == 0
}
