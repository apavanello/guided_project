package ui

import "fmt"

const banner = `
╔══════════════════════════════════════════════════╗
║                                                  ║
║     ____       _     _          _                ║
║    / ___|_   _(_) __| | ___  __| |               ║
║   | |  _| | | | |/ _` + "`" + ` |/ _ \/ _` + "`" + ` |               ║
║   | |_| | |_| | | (_| |  __/ (_| |               ║
║    \____|\__,_|_|\__,_|\___|\__,_|               ║
║              Project  %s                     ║
║                                                  ║
╚══════════════════════════════════════════════════╝
`

// ShowBanner displays the ASCII art banner with version.
func ShowBanner(version string) {
	// Pad version to maintain alignment
	v := version
	for len(v) < 6 {
		v += " "
	}
	fmt.Printf("%s%s%s\n", Cyan, fmt.Sprintf(banner, v), Reset)
}
