package ui

import (
	"fmt"
	"os"
	"time"
)

// StreamTokens reads tokens from a channel and prints them to stdout with a typing effect.
func StreamTokens(tokens <-chan string) {
	for token := range tokens {
		fmt.Fprint(os.Stdout, token)
		time.Sleep(10 * time.Millisecond)
	}
	fmt.Println()
}
