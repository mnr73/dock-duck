// Command dockduck is the DockDuck server: API + embedded web UI.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"dockduck/internal/app"
)

// defaultAddr is loopback on a port no common dev tool uses (not 3000, 5173, 8000, 8080...).
const defaultAddr = "127.0.0.1:9473"

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "passwd":
			os.Exit(runPasswd(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
		case "update":
			os.Exit(runUpdate(os.Args[2:], os.Stdout, os.Stderr))
		case "version":
			fmt.Println(version)
			return
		}
	}
	addr := flag.String("addr", defaultAddr, "listen address")
	dev := flag.Bool("dev", false, "development mode (debug logs; UI is served by the Vite dev server)")
	cfgPath := flag.String("config", "", "config file (default: <user config dir>/dockduck/config.json)")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	level := slog.LevelInfo
	if *dev {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, app.Options{Addr: *addr, ConfigPath: *cfgPath, Version: version}); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}
