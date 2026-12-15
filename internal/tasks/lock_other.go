//go:build !darwin && !linux

package tasks

import (
	"errors"
	"os"
)

func lock(*os.File) error { return errors.New("task queues require macOS or Linux") }
