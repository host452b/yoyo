package term

import (
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func sizeFile(*os.File) *os.File { return os.Stdout }

func enableOutput() (func(), error) {
	h := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return nil, err
	}
	if err := windows.SetConsoleMode(h, mode|windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		return nil, err
	}
	return func() { _ = windows.SetConsoleMode(h, mode) }, nil
}

// Windows has no SIGWINCH. Poll the visible output window instead.
func (t *Term) WatchResize(onResize func(cols, rows int)) func() {
	stop, done := make(chan struct{}), make(chan struct{})
	w, h := t.Size()
	go func() {
		defer close(done)
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				cols, rows := t.Size()
				if cols > 0 && rows > 0 && (cols != w || rows != h) {
					w, h = cols, rows
					onResize(w, h)
				}
			}
		}
	}()
	return func() { close(stop); <-done }
}
