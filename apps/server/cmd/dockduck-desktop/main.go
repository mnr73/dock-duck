//go:build desktop

// Command dockduck-desktop is DockDuck in its own window. Build: `make desktop`.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"dockduck/internal/desktop"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	// `version` is what install.sh and `dockduck` use; without it the argument would be ignored and a window would open
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	cfg := flag.String("config", "", "config file (default: <user config dir>/dockduck/config.json, shared with the dockduck binary)")
	hidden := flag.Bool("hidden", false, "start in the tray without opening the window")
	quit := flag.Bool("quit-on-close", false, "closing the window quits instead of hiding to the tray")
	debug := flag.Bool("debug", false, "debug logs and the page-to-log bridge")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
	if err := desktop.Run(desktop.Options{
		Version: version, ConfigPath: *cfg, StartHidden: *hidden, QuitOnClose: *quit, Debug: *debug,
	}); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}
