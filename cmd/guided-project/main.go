package main

import "github.com/apavanello/guided-project/internal/cli"

// These variables are set at build time via ldflags.
var (
	version = "dev"
)

func main() {
	cli.Version = version
	cli.Execute()
}
