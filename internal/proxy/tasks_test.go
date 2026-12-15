//go:build darwin || linux || windows

package proxy_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/host452b/yoyo/internal/agent"
	"github.com/host452b/yoyo/internal/proxy"
	"github.com/host452b/yoyo/internal/tasks"
)

type taskFixture struct {
	t    *testing.T
	p    *fakePTY
	in   *fakeStdin
	path string
}

func taskProxy(t *testing.T, path, check string, enabled bool) *taskFixture {
	t.Helper()
	if path == "" {
		path = filepath.Join(t.TempDir(), "q")
	}
	pr, p, in := makeProxyWithAfkConfig(t, 70*time.Millisecond, false, agent.KindCodex, func(cfg *proxy.Config) {
		cfg.Tasks = enabled
		cfg.TaskPath = path
		cfg.TaskCheck = check
		cfg.SafetyEnabled = true
		cfg.FuzzyEnabled = true
		cfg.FuzzyStable = 40 * time.Millisecond
	})
	done := runProxy(pr)
	t.Cleanup(func() {
		p.close()
		in.close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return &taskFixture{t, p, in, path}
}
func (f *taskFixture) frame(question, draft string) {
	f.p.send(afkTestScreen(agent.KindCodex, question, draft))
	time.Sleep(50 * time.Millisecond)
}
func (f *taskFixture) state(n int) tasks.State {
	f.t.Helper()
	end := time.Now().Add(2 * time.Second)
	for {
		s, err := tasks.Read(f.path)
		if err != nil {
			f.t.Fatal(err)
		}
		if len(s.Open) == n {
			return s
		}
		if time.Now().After(end) {
			f.t.Fatalf("want %d open, got %+v", n, s)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func (f *taskFixture) submit(text string) {
	f.in.send(text)
	waitWritten(f.t, f.p, text, time.Second)
	f.frame("Ready", text)
	f.in.send("\r")
}

func TestTaskPriorityAndReturn(t *testing.T) {
	f := taskProxy(t, "", "", true)
	f.submit("A")
	waitWritten(t, f.p, "A\r", time.Second)
	f.in.send("\r\r")
	f.submit("B")
	waitWritten(t, f.p, "B\x15", time.Second)
	f.in.send("\r")
	f.frame("Working esc to interrupt", "")
	f.in.send("\x19p")
	time.Sleep(450 * time.Millisecond)
	if got := f.p.written(); got != "A\rB\x15" {
		t.Fatalf("unsafe switch: %q", got)
	}
	f.frame("Ready", "")
	b := "\x1b[200~B\x1b[201~"
	waitWritten(t, f.p, b, time.Second)
	f.frame("Ready", "B")
	waitWritten(t, f.p, b+"\r", time.Second)
	f.frame("All done", "")
	s := f.state(2)
	if s.Open[0].ID != 2 || s.Open[1].ID != 1 {
		t.Fatal(s)
	}
	f.in.send("\x19v")
	s = f.state(1)
	a := s.Open[0].Message()
	paste := "\x1b[200~" + a + "\x1b[201~"
	waitWritten(t, f.p, paste, time.Second)
	f.frame("All done", a)
	waitWritten(t, f.p, paste+"\r", time.Second)
	f.frame("Ready", "")
	f.in.send("\x19v")
	s = f.state(0)
	if len(s.History) != 2 || s.History[1].Attempts != 2 {
		t.Fatal(s)
	}
}

func TestTaskDefaultAndOptIn(t *testing.T) {
	f := taskProxy(t, "", "", false)
	f.submit("ordinary")
	f.in.send("\r")
	f.in.send("\x1b[13u")
	time.Sleep(100 * time.Millisecond)
	if got := f.p.written(); got != "ordinary\r" {
		t.Fatal(got)
	}
	if _, err := os.Stat(f.path); !os.IsNotExist(err) {
		t.Fatal("saved native input")
	}
	f.in.send("\x19")
	f.in.send("t")
	f.submit("managed")
	f.state(1)
	f.frame("Should I continue?", "")
	time.Sleep(180 * time.Millisecond)
	f.frame("Run? [y/n]", "")
	time.Sleep(180 * time.Millisecond)
	if got := f.p.written(); got != "ordinary\rmanaged\r" {
		t.Fatalf("unsafe fallback %q", got)
	}
	f.in.send("more")
	f.frame("Ready", "more")
	f.in.send("\x19s")
	waitWritten(t, f.p, "more\r", time.Second)
	if f.state(1).Open[0].Request != "managed / more" {
		t.Fatal("missing supplement")
	}
	f.in.send("\x19x")
	time.Sleep(80 * time.Millisecond)
	f.state(1)
	f.in.send("\x19x")
	if !f.state(0).History[0].Cancelled {
		t.Fatal("missing cancellation")
	}
}

func TestTaskRestartAndEchoGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "q")
	q, err := tasks.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.Add("original", true); err != nil {
		t.Fatal(err)
	}
	q.Close()
	f := taskProxy(t, path, "", true)
	f.frame("Ready", "")
	time.Sleep(450 * time.Millisecond)
	if f.p.written() != "" {
		t.Fatal("unexpected replay")
	}
	f.in.send("\x19r")
	waitWritten(t, f.p, "original", time.Second)
	f.frame("Changed", "wrong")
	ensureNotWritten(t, f.p, "\r", 500*time.Millisecond)
	if f.state(1).Open[0].Attempts != 1 {
		t.Fatal("unverified attempt")
	}
}

func TestTaskVerifier(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell")
	}
	for _, pass := range []bool{true, false} {
		check := filepath.Join(t.TempDir(), "verify")
		request := "A"
		if !pass {
			request = "B"
		}
		if err := os.WriteFile(check, []byte("#!/bin/sh\ntest \"$1:$2:$(cat)\" = 1:1:A\n"), 0700); err != nil {
			t.Fatal(err)
		}
		f := taskProxy(t, "", check, true)
		f.submit(request)
		f.state(1)
		f.frame("Working esc to interrupt", "")
		f.frame("Done", "")
		if pass {
			s := f.state(0)
			if len(s.History) != 1 || s.History[0].Evidence != check {
				t.Fatal(s)
			}
		} else {
			time.Sleep(700 * time.Millisecond)
			f.state(1)
		}
	}
}

func TestTaskPasteAndUndo(t *testing.T) {
	f := taskProxy(t, "", "", true)
	f.submit("A")
	f.state(1)
	f.in.send("\x1b[20")
	f.in.send("0~paste")
	f.in.send("\r")
	f.in.send("\x19x")
	f.in.send("\x1b[201~")
	waitWritten(t, f.p, "\x1b[200~paste\r\x19x\x1b[201~", time.Second)
	f.submit("B")
	f.state(2)
	f.frame("Working esc to interrupt", "")
	f.in.send("\x19p")
	time.Sleep(60 * time.Millisecond)
	if f.state(2).Open[0].ID != 2 {
		t.Fatal("priority lost")
	}
	f.in.send("\x19u")
	time.Sleep(60 * time.Millisecond)
	if f.state(2).Open[0].ID != 1 {
		t.Fatal("undo lost")
	}
	f.frame("Ready", "")
	ensureNotWritten(t, f.p, "Resume #1", 500*time.Millisecond)
}

func TestTaskVerifierReturnsToInterruptedRequest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX shell")
	}
	check := filepath.Join(t.TempDir(), "verify")
	if err := os.WriteFile(check, []byte("#!/bin/sh\ntest \"$1:$2:$(cat)\" = 2:1:B\n"), 0700); err != nil {
		t.Fatal(err)
	}
	f := taskProxy(t, "", check, true)
	f.submit("A")
	f.state(1)
	f.submit("B")
	f.state(2)
	f.frame("Ready", "")
	f.in.send("\x19p")
	paste := "\x1b[200~B\x1b[201~"
	waitWritten(t, f.p, paste, time.Second)
	f.frame("Ready", "B")
	waitWritten(t, f.p, paste+"\r", time.Second)
	f.frame("esc to interrupt", "")
	f.frame("Done", "")
	s := f.state(1)
	if s.Open[0].ID != 1 || s.History[0].ID != 2 {
		t.Fatal(s)
	}
	resume := s.Open[0].Message()
	waitWritten(t, f.p, resume, time.Second)
	f.frame("Done", resume)
	waitWritten(t, f.p, resume+"\x1b[201~\r", time.Second)
}

func TestTaskGuardDoesNotApproveComposer(t *testing.T) {
	f := taskProxy(t, "", "", true)
	f.frame("Ready", "")
	f.in.send("typed\r\r")
	waitWritten(t, f.p, "typed", time.Second)
	ensureNotWritten(t, f.p, "\r", 160*time.Millisecond)
	f.frame("Ready", "typed")
	f.in.send("\r")
	f.state(1)
	f.frame("Ready", "")
	f.p.send("\x1b[2J\x1b[H" + codexPrompt)
	waitWritten(t, f.p, "typed\r\r", time.Second)
}
