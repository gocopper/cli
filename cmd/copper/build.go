package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/gocopper/cli/pkg/mk"
	"github.com/gocopper/cli/pkg/term"
	"github.com/google/subcommands"
)

func NewBuildCmd(term *term.Terminal) *BuildCmd {
	return &BuildCmd{
		term: term,
	}
}

type BuildCmd struct {
	term *term.Terminal

	only string
}

func (c *BuildCmd) Name() string {
	return "build"
}

func (c *BuildCmd) Synopsis() string {
	return "Builds the copper project"
}

func (c *BuildCmd) Usage() string {
	return `copper build [--only=<targets>]

Builds all binaries under cmd/ by default.
Use --only to build specific targets: copper build --only=app,migrate
`
}

func (c *BuildCmd) SetFlags(f *flag.FlagSet) {
	f.StringVar(&c.only, "only", "", "Comma-separated list of targets to build (e.g., app,migrate)")
}

func (c *BuildCmd) Execute(ctx context.Context, f *flag.FlagSet, _ ...interface{}) subcommands.ExitStatus {
	// Child programs have their own process groups, so cancel them on a signal.
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()

	c.term.InProgressTask("Build Project")

	var only []string
	if c.only != "" {
		only = strings.Split(c.only, ",")
	}

	built, err := mk.NewBuilder(".", only).Build(ctx)
	if err != nil {
		c.term.TaskFailed(err)
		return subcommands.ExitFailure
	}

	c.term.TaskSucceeded()

	for _, target := range built {
		c.term.Section("Run " + target)
		c.term.Box("./build/" + target + ".out")
	}

	return subcommands.ExitSuccess
}
