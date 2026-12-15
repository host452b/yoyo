package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	ptylib "github.com/aymanbagabas/go-pty"
	"golang.org/x/sys/windows"
)

// npm can install a .cmd launcher. CreateProcess needs a native executable.
// Keep native launches free of shell parsing. Reject shell syntax in batch arguments.
func prepareCommand(cmd *ptylib.Cmd) error {
	path, err := exec.LookPath(cmd.Path)
	if err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".cmd" && ext != ".bat" {
		return nil
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	parts := append([]string{path}, cmd.Args[1:]...)
	for i, arg := range parts {
		if strings.ContainsAny(arg, "\r\n\x00\"%!&|<>()^") {
			return errors.New("use a native executable for arguments with shell metacharacters")
		}
		parts[i] = "\"" + arg + "\""
	}
	cmd.Path = filepath.Join(dir, "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /v:off /s /c "` + strings.Join(parts, " ") + `"`}
	return nil
}
