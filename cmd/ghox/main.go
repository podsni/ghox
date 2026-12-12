package main

import (
	"github.com/podsni/ghox/cmd/ghox/commands"
	"github.com/podsni/ghox/internal/ui"
	"github.com/podsni/ghox/internal/update"
)

// Version is set during build via ldflags
var Version = "0.1.0"

func main() {
	ui.EnableANSI()
	// Windows self-update leaves the previous executable as ghox.exe.old
	// because a running .exe cannot be deleted; remove it on the next start.
	update.CleanupOldBinary()
	commands.Version = Version
	commands.Execute()
}
