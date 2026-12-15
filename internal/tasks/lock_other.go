//go:build !darwin && !linux && !windows

package tasks

import (
	"errors"
	"os"
)

func lock(*os.File) error { return errors.New("task queues require macOS, Linux, or Windows") }
