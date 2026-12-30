package main

import (
	"fmt"
	"io"
	"os"

	"github.com/learnpoint/kit/internal/build"
	"github.com/learnpoint/kit/internal/cli"
	"github.com/learnpoint/kit/internal/dev"
	"github.com/learnpoint/kit/internal/help"
	"github.com/learnpoint/kit/internal/pin"
	"github.com/learnpoint/kit/internal/repocopy"
	"github.com/learnpoint/kit/internal/serve"
	"github.com/learnpoint/kit/internal/upgrade"

	// Aliased because the name "version" is taken by the variable below,
	// which must keep that name for -ldflags "-X main.version=...".
	versioncmd "github.com/learnpoint/kit/internal/version"
)

// version is set at release build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	var commands []cli.Command
	commands = []cli.Command{
		help.Command(func() []cli.Command { return commands }),
		build.Command(),
		dev.Command(version),
		repocopy.Command(version),
		serve.Command(version),
		upgrade.Command(version),
		versioncmd.Command(version),
	}

	original := args
	if len(args) == 0 {
		args = []string{"help"}
	}
	switch args[0] {
	case "-h", "-help", "--help":
		args = []string{"help"}
	case "-v", "--version":
		args = []string{"version"}
	case "update":
		args = append([]string{"upgrade"}, args[1:]...)
	}

	// version and upgrade are about the installed kit. Everything else,
	// commands this kit doesn't know included, follows kit.json.
	if args[0] != "version" && args[0] != "upgrade" {
		if code, done := pin.Run(version, original, stdout, stderr); done {
			return code
		}
	}

	for _, c := range commands {
		if c.Name == args[0] {
			return c.Run(args[1:], stdout, stderr)
		}
	}

	fmt.Fprintf(stderr, "kit: unknown command %q\n\n", args[0])
	help.Usage(stderr, commands)
	return 2
}
