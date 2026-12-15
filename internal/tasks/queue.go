// Package tasks keeps a private queue for one agent in one working directory.
// Only the proxy event loop changes a queue.
package tasks

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Task struct {
	ID        int
	Request   string
	Attempts  int
	Evidence  string `json:",omitempty"`
	Cancelled bool   `json:",omitempty"`
}

type State struct {
	Next    int
	Open    []Task
	History []Task
}

type Queue struct {
	State
	file string
	lock *os.File
}

func Path(kind string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".yoyo", "tasks", fmt.Sprintf("%s-%x.json", kind, sha256.Sum256([]byte(dir)))), nil
}

func Read(file string) (State, error) {
	var s State
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err = json.Unmarshal(b, &s); err != nil {
		return State{}, err
	}
	seen := make(map[int]bool)
	for _, group := range [][]Task{s.Open, s.History} {
		for _, t := range group {
			if !valid(t.Request) || t.ID <= 0 || t.ID > s.Next || seen[t.ID] || t.Attempts < 0 {
				return State{}, errors.New("invalid task record")
			}
			seen[t.ID] = true
		}
	}
	if len(seen) != s.Next {
		return State{}, errors.New("missing task records")
	}
	return s, nil
}

func Open(file string) (*Queue, error) {
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(file+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = lock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot lock task queue: %w", err)
	}
	s, err := Read(file)
	if err != nil {
		f.Close()
		return nil, err
	}
	return &Queue{State: s, file: file, lock: f}, nil
}

func (q *Queue) Close() { q.lock.Close() }

func valid(s string) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) != "" && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Update commits the new order and dispatch intent before any PTY write.
// A failed save leaves the previous state intact.
func (q *Queue) Update(change func(*State)) error {
	s := q.State
	s.Open = append([]Task(nil), s.Open...)
	s.History = append([]Task(nil), s.History...)
	change(&s)
	f, err := os.CreateTemp(filepath.Dir(q.file), ".queue-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), q.file)
	}
	if err != nil {
		return err
	}
	q.State = s
	return nil
}

func (q *Queue) Add(text string, submitted bool) error {
	if !valid(text) {
		return errors.New("invalid task text")
	}
	return q.Update(func(s *State) {
		s.Next++
		t := Task{ID: s.Next, Request: text}
		if submitted {
			t.Attempts++
		}
		s.Open = append(s.Open, t)
	})
}

func (q *Queue) CloseFirst(evidence string, cancel bool) error {
	if len(q.Open) == 0 || (!cancel && (q.Open[0].Attempts == 0 || strings.TrimSpace(evidence) == "")) {
		return errors.New("no evidence for this task")
	}
	return q.Update(func(s *State) {
		t := s.Open[0]
		t.Evidence, t.Cancelled = evidence, cancel
		s.History = append(s.History, t)
		s.Open = s.Open[1:]
	})
}

func (t Task) Message() string {
	if t.Attempts == 0 {
		return t.Request
	}
	return fmt.Sprintf("Resume #%d within scope. Check results first. Finish gaps. %s", t.ID, t.Request)
}
