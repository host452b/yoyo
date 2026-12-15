//go:build darwin || linux || windows

package tasks

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRecoveryAndLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tasks", "queue.json")
	q, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Open(path); err == nil {
		t.Fatal("two writers")
	}
	if err = q.Add("完成测试", true); err != nil {
		t.Fatal(err)
	}
	if err = q.Add("完成测试", false); err != nil {
		t.Fatal(err)
	}
	if err = q.Add("\x1b[201~\r", false); err == nil {
		t.Fatal("unsafe input")
	}
	if err = q.CloseFirst("", false); err == nil {
		t.Fatal("accepted without evidence")
	}
	q.Close()
	f, err := os.Stat(path)
	if err != nil || (runtime.GOOS != "windows" && f.Mode().Perm() != 0600) {
		t.Fatalf("permissions: %v %v", f, err)
	}
	q, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if len(q.Open) != 2 || q.Open[1].ID != 2 || q.Open[0].Request != "完成测试" {
		t.Fatal(q.State)
	}
	if err = q.CloseFirst("manual", false); err != nil {
		t.Fatal(err)
	}
	if err = q.CloseFirst("manual", false); err == nil {
		t.Fatal("accepted an unsent task")
	}
	if err = q.CloseFirst("", true); err != nil {
		t.Fatal(err)
	}
	if len(q.Open) != 0 || len(q.History) != 2 || !q.History[1].Cancelled {
		t.Fatal(q.State)
	}
}

func TestFailClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("corrupt queue overwritten")
	}
	q := Queue{file: filepath.Join(path, "bad")}
	if err := q.Add("keep draft", true); err == nil || q.Next != 0 {
		t.Fatal("uncommitted task")
	}
}
