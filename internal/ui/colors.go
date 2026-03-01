package ui

import (
	"fmt"
	"sync"
	"time"
)

// ANSI color codes
const (
	Reset   = "\033[0m"
	Red     = "\033[31m"
	Green   = "\033[32m"
	Yellow  = "\033[33m"
	Blue    = "\033[34m"
	Magenta = "\033[35m"
	Cyan    = "\033[36m"
	Bold    = "\033[1m"
	Dim     = "\033[2m"
)

// Success prints a green success message.
func Success(msg string) {
	fmt.Printf("%s✓%s %s\n", Green, Reset, msg)
}

// Warning prints a yellow warning message.
func Warning(msg string) {
	fmt.Printf("%s⚠%s %s\n", Yellow, Reset, msg)
}

// Info prints a blue info message.
func Info(msg string) {
	fmt.Printf("%s🤖%s %s\n", Blue, Reset, msg)
}

// ErrorMsg prints a red error message.
func ErrorMsg(msg string) {
	fmt.Printf("%s✗%s %s\n", Red, Reset, msg)
}

// Stage prints a stage header.
func Stage(current, total int, title string) {
	fmt.Println()
	fmt.Printf("%s━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━%s\n", Dim, Reset)
	fmt.Printf("%s📋 Etapa %d/%d — %s%s\n", Bold, current, total, title, Reset)
	fmt.Printf("%s━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━%s\n", Dim, Reset)
	fmt.Println()
}

// DocSaved prints a document saved message.
func DocSaved(path string) {
	fmt.Printf("   %s📄%s Salvo: %s\n", Cyan, Reset, path)
}

// Spinner provides a simple terminal spinner.
type Spinner struct {
	msg     string
	done    chan struct{}
	stopped bool
	mu      sync.Mutex
}

// NewSpinner creates a new spinner with the given message.
func NewSpinner(msg string) *Spinner {
	return &Spinner{
		msg:  msg,
		done: make(chan struct{}),
	}
}

// Start begins the spinner animation.
func (s *Spinner) Start() {
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	go func() {
		i := 0
		for {
			select {
			case <-s.done:
				return
			default:
				fmt.Printf("\r%s%s%s %s", Yellow, frames[i%len(frames)], Reset, s.msg)
				i++
				time.Sleep(100 * time.Millisecond)
			}
		}
	}()
}

// Stop stops the spinner and shows the result.
func (s *Spinner) Stop(success bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stopped {
		return
	}
	s.stopped = true
	close(s.done)

	if success {
		fmt.Printf("\r%s✓%s %s\n", Green, Reset, s.msg)
	} else {
		fmt.Printf("\r%s✗%s %s\n", Red, Reset, s.msg)
	}
}
