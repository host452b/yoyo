package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	ptylib "github.com/aymanbagabas/go-pty"
)

func TestWindowsLauncher(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test agent.cmd")
	if err := os.WriteFile(path, []byte("@exit /b 0\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := &ptylib.Cmd{Path: path, Args: []string{path, "--model", "some name"}}
	if err := prepareCommand(cmd); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(cmd.Path) != "cmd.exe" || cmd.SysProcAttr.CmdLine != `cmd.exe /d /v:off /s /c ""`+path+`" "--model" "some name""` {
		t.Fatal(cmd)
	}
	for _, arg := range []string{"a&b", "%name%", "a\"b", "a\nb"} {
		cmd = &ptylib.Cmd{Path: path, Args: []string{path, arg}}
		if prepareCommand(cmd) == nil {
			t.Errorf("accepted %q", arg)
		}
	}
	native, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd = &ptylib.Cmd{Path: native, Args: []string{native, "a&b"}}
	if err := prepareCommand(cmd); err != nil || cmd.SysProcAttr != nil || !strings.EqualFold(cmd.Path, native) {
		t.Fatal(cmd, err)
	}
}
