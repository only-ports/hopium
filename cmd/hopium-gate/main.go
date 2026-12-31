// Hopium gate runs on a node next to Xray, see package gate.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/only-ports/hopium/internal/gate"
)

const usage = `Usage: hopium-gate COMMAND [options]
  run           serve the entries of the gate
  check         tell if the config is right
  start-config  write the config Xray starts with, without ended access
  sync          bring the people of the config into the running Xray
`

func main() {
	log.SetFlags(0) // the journal has the time
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	var p gate.Paths
	flags.StringVar(&p.Config, "config", "/etc/hopium-node/gate.json", "config of the gate")
	flags.StringVar(&p.XrayConfig, "xray-config", "/etc/hopium-node/xray.json", "config of Xray")
	flags.StringVar(&p.XrayRun, "out", "/run/hopium-node/xray.json", "what Xray starts with")
	flags.StringVar(&p.Xray, "xray", "/usr/local/lib/hopium-node/xray", "the program Xray")
	flags.StringVar(&p.API, "api", "/run/hopium-node/api.sock", "the socket that controls Xray")
	flags.StringVar(&p.State, "state", "/run/hopium-node/gate.state", "where to write which config is in use")
	flags.StringVar(&p.Taken, "taken", "/run/hopium-node/taken.json", "where to write who has asked for a list")
	_ = flags.Parse(os.Args[2:])

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch os.Args[1] {
	case "run":
		reload := make(chan os.Signal, 1)
		signal.Notify(reload, syscall.SIGHUP)
		err = gate.Run(ctx, p, reload)
	case "check":
		err = gate.Check(p.Config)
	case "start-config":
		err = gate.StartConfig(p, time.Now())
	case "sync":
		var n int
		if n, err = gate.Sync(ctx, p, time.Now()); err == nil {
			fmt.Println("changed", n)
		}
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
