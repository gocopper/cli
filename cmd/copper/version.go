package main

import (
	"context"
	"flag"
	"runtime/debug"

	"github.com/gocopper/cli/pkg/term"
	"github.com/google/subcommands"
)

// version is set via ldflags by goreleaser (-X main.version=...). When the CLI
// is installed with `go install`, it falls back to the module version recorded
// in the binary's build info.
var version = "dev"

func cliVersion() string {
	if version != "dev" {
		return version
	}

	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}

	return version
}

func NewVersionCmd(term *term.Terminal) *VersionCmd {
	return &VersionCmd{
		term: term,
	}
}

type VersionCmd struct {
	term *term.Terminal
}

func (c *VersionCmd) Name() string {
	return "version"
}

func (c *VersionCmd) Synopsis() string {
	return "Prints the current CLI version"
}

func (c *VersionCmd) Usage() string {
	return `copper version
`
}

func (c *VersionCmd) SetFlags(set *flag.FlagSet) {}

func (c *VersionCmd) Execute(ctx context.Context, f *flag.FlagSet, args ...interface{}) subcommands.ExitStatus {
	c.term.Text(cliVersion())

	return subcommands.ExitSuccess
}
