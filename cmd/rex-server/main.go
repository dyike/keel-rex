// rex-server runs the session backend without linking the desktop UI.
package main

import (
	"flag"

	"github.com/dyike/keel-rex/internal/agents"
	"github.com/dyike/keel-rex/internal/backend"
	"log"
	"os"
	"runtime/debug"
	"strings"
)

func main() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}

	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		if err := agents.ServerCLI(os.Args[1:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	dir := flag.String("state-dir", "", "Session data directory")
	end := flag.Bool("end-sessions", false, "End sessions and stop the service")
	flag.Bool("server", true, "Run session service (accepted for desktop compatibility)")
	keeper := flag.Bool("pty-keeper", false, "Host persistent terminal processes")
	flag.Parse()
	if *keeper {
		if *end {
			log.Fatal("cannot combine -pty-keeper and -end-sessions")
		}
		root := *dir
		if root == "" {
			log.Fatal("-pty-keeper requires -state-dir")
		}
		debug.SetMemoryLimit(128 << 20)
		if err := backend.RunKeeper(root); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *dir == "" {
		*dir = backend.StateDirectory()
	}
	service := backend.NewService(*dir)
	if *end {
		if err := service.Shutdown(); err != nil {
			log.Fatal(err)
		}
		return
	}
	debug.SetMemoryLimit(128 << 20)
	if err := service.Run(); err != nil {
		log.Fatal(err)
	}
}
