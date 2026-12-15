//go:build !windows

package main

import ptylib "github.com/aymanbagabas/go-pty"

func prepareCommand(*ptylib.Cmd) error { return nil }
