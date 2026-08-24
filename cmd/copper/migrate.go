package main

import (
	"context"
	"errors"
	"flag"

	"github.com/gocopper/cli/pkg/mk"
	"github.com/gocopper/cli/pkg/term"
	"github.com/google/subcommands"
)

func NewMigrateCmd(term *term.Terminal) *MigrateCmd {
	return &MigrateCmd{
		term: term,
	}
}

type MigrateCmd struct {
	term      *term.Terminal
	direction string
}

func (c *MigrateCmd) Name() string {
	return "migrate"
}

func (c *MigrateCmd) Synopsis() string {
	return "Runs database migrations"
}

func (c *MigrateCmd) Usage() string {
	return `copper migrate [-direction=up|down]
`
}

func (c *MigrateCmd) SetFlags(f *flag.FlagSet) {
	f.StringVar(&c.direction, "direction", "up", "Migration direction: up or down")
}

func (c *MigrateCmd) Execute(ctx context.Context, f *flag.FlagSet, _ ...interface{}) subcommands.ExitStatus {
	c.term.InProgressTask("Migrate Project")

	if c.direction != "up" && c.direction != "down" {
		c.term.TaskFailed(errors.New("direction must be 'up' or 'down'"))
		return subcommands.ExitFailure
	}

	if !mk.ProjectHasMigrate(".") {
		c.term.TaskFailed(errors.New("project has no migrations"))
		return subcommands.ExitFailure
	}

	_, err := mk.NewBuilder(".", []string{"migrate"}).Build(ctx)
	if err != nil {
		c.term.TaskFailed(err)
		return subcommands.ExitFailure
	}

	c.term.TaskSucceeded()

	c.term.Section("Run Database Migrations")
	err = mk.NewRunner(".", "./build/migrate.out", "-set", "csql.migrations.direction=\""+c.direction+"\"").Run(ctx)
	if err != nil {
		c.term.Error("Failed to run database migrations", err)
		return subcommands.ExitFailure
	}

	return subcommands.ExitSuccess
}
