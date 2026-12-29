package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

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
	// Child programs have their own process groups, so cancel them on a signal.
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()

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

	c.term.StopSpinner()

	if err := runMigrations(ctx, c.term, "csql.migrations.direction=\""+c.direction+"\""); err != nil {
		return subcommands.ExitFailure
	}
	c.term.TaskSucceeded()
	c.term.LineBreak()
	return subcommands.ExitSuccess
}

func runMigrations(ctx context.Context, t *term.Terminal, setting string) error {
	t.Section("Run Database Migrations")
	var output bytes.Buffer
	runner := mk.NewRunner(".", "./build/migrate.out", "-set", setting)
	runner.Output = io.MultiWriter(os.Stdout, &output)
	err := runner.Run(ctx)
	if err != nil && ctx.Err() == nil {
		t.Error("Failed to run database migrations", err)
		// Generated apps use pgx. Only its network failures need setup advice.
		msg := output.String()
		networkFailure := strings.Contains(msg, "dial error") ||
			strings.Contains(msg, "hostname resolving error") ||
			strings.Contains(msg, "timeout: context deadline exceeded")
		if networkFailure && strings.Contains(msg, "failed to connect to `user=") {
			t.Text(`Copper couldn't reach the Postgres database.
Start Postgres with Docker:
  docker run -d --name copper-db -p 5432:5432 -e POSTGRES_PASSWORD=dev postgres:16
If you already created it, run:
  docker start copper-db
Or create a new app with SQLite:
  copper create -storage sqlite3 <module path>`)
		}
	}
	return err
}
