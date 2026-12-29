package main

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gocopper/cli/pkg/mk"
	"github.com/gocopper/cli/pkg/notifier"
	"github.com/gocopper/cli/pkg/term"
	"github.com/google/subcommands"
	"github.com/radovskyb/watcher"
)

func NewRunCmd(term *term.Terminal) *RunCmd {
	return &RunCmd{
		term: term,
	}
}

type RunCmd struct {
	term *term.Terminal

	target  string
	migrate bool
	web     bool
	webSet  bool // tracks if -web was explicitly set
	watch   bool
}

func (c *RunCmd) Name() string {
	return "run"
}

func (c *RunCmd) Synopsis() string {
	return "Runs the copper project"
}

func (c *RunCmd) Usage() string {
	// Only mention what the app in the current directory has, like SetFlags.
	var (
		hasMigrate = mk.ProjectHasMigrate(".")
		hasWeb     = mk.ProjectHasWeb(".")

		flags, runs, jobs, noWeb string
		defaults                 []string
	)
	if hasMigrate {
		flags += " [-migrate]"
		defaults = append(defaults, "migrations")
	}
	if hasWeb {
		flags += " [-web]"
		defaults = append(defaults, "web")
		jobs = " (no web by default)"
		noWeb = "  copper run app -web=false  # runs app without web frontend\n"
	}
	if len(defaults) > 0 {
		runs = " with " + strings.Join(defaults, " and ")
	}

	return `copper run [target]` + flags + ` [-watch]

Runs the specified target (defaults to "app").
Examples:
  copper run              # runs app` + runs + `
  copper run jobs         # runs jobs target` + jobs + `
` + noWeb
}

func (c *RunCmd) SetFlags(f *flag.FlagSet) {
	if mk.ProjectHasMigrate(".") {
		f.BoolVar(&c.migrate, "migrate", true, "Run database migrations")
	}

	if mk.ProjectHasWeb(".") {
		f.BoolFunc("web", "Run web frontend (default: true for 'app' target, false otherwise)", func(s string) error {
			c.webSet = true
			c.web = s == "true" || s == ""
			return nil
		})
	}

	f.BoolVar(&c.watch, "watch", false, "Automatically restart project on source changes")
}

func (c *RunCmd) Execute(ctx context.Context, f *flag.FlagSet, _ ...interface{}) subcommands.ExitStatus {
	c.target = "app"
	if f.NArg() > 0 {
		c.target = f.Arg(0)
		if err := f.Parse(f.Args()[1:]); err != nil {
			return subcommands.ExitUsageError
		}
	}
	if !c.webSet {
		c.web = c.target == "app" && mk.ProjectHasWeb(".")
	}

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()

	w := watcher.New()
	if c.watch {
		if err := c.watchSources(w); err != nil {
			c.term.Error("Failed to watch Go files", err)
			return subcommands.ExitFailure
		}
		go func() {
			if err := w.Start(500 * time.Millisecond); err != nil {
				w.Error <- err
			}
		}()
		// Close may wait for a pending file event while the command exits.
		defer func() { go w.Close() }()
	}

	var app, web child
	defer web.stop()
	defer app.stop()

	first := true
	for ctx.Err() == nil {
		c.term.InProgressTask("Build Project")
		only := []string{c.target}
		if first && c.migrate {
			only = append(only, "migrate")
		}
		_, err := mk.NewBuilder(".", only).Build(ctx)
		if err != nil {
			c.term.TaskFailed(err)
			if ctx.Err() != nil {
				break
			}
			notifier.Notify(notifier.NotifyParams{Title: "Build Failed", Message: err.Error()})
			if !c.watch {
				return subcommands.ExitFailure
			}
		} else {
			c.term.TaskSucceeded()
			if !c.start(ctx, first, &app, &web) {
				if ctx.Err() != nil {
					return subcommands.ExitSuccess
				}
				return subcommands.ExitFailure
			}
			first = false
		}

		// Keep watching after a build error or an app exit. Only a successful
		// first build consumes the one-time migration and page server startup.
		var restart <-chan time.Time
	waiting:
		for {
			select {
			case <-ctx.Done():
				return subcommands.ExitSuccess
			case <-w.Closed:
				return subcommands.ExitSuccess
			case err := <-w.Error:
				c.term.Error("Error while watching Go files", err)
				return subcommands.ExitFailure
			case <-w.Event:
				restart = time.After(500 * time.Millisecond)
			case <-restart:
				notifier.Notify(notifier.NotifyParams{Title: "File Changed", Message: "Restarting " + c.target + ".."})
				app.stop()
				break waiting
			case err := <-web.done:
				c.term.Error("Page server stopped", err)
				return subcommands.ExitFailure
			case err := <-app.done:
				app.stop()
				if err != nil {
					c.term.Error("Exited with error", err)
				}
				if !c.watch {
					if err != nil {
						return subcommands.ExitFailure
					}
					return subcommands.ExitSuccess
				}
			}
		}
	}
	return subcommands.ExitSuccess
}

func (c *RunCmd) watchSources(w *watcher.Watcher) error {
	w.SetMaxEvents(1)
	w.FilterOps(watcher.Write, watcher.Create)
	w.AddFilterHook(func(info os.FileInfo, _ string) error {
		// The builder regenerates wire_gen.go on every build.
		if filepath.Ext(info.Name()) != ".go" || info.Name() == "wire_gen.go" {
			return watcher.ErrSkip
		}
		return nil
	})
	for _, dir := range []string{"pkg", filepath.Join("cmd", c.target)} {
		if err := w.AddRecursive(dir); err != nil {
			return err
		}
	}
	if c.migrate && c.target != "migrate" {
		if err := w.AddRecursive("cmd/migrate"); err != nil {
			return err
		}
	}
	if _, err := os.Stat("web/wire.go"); err == nil {
		return w.Add("web/wire.go")
	}
	return nil
}

func (c *RunCmd) start(ctx context.Context, first bool, app, web *child) bool {
	if first && c.migrate {
		if runMigrations(ctx, c.term, `csql.migrations.source="dir"`) != nil {
			return false
		}
	}
	webPort, err := c.checkPorts(first && c.web)
	if err != nil {
		c.term.Error(err.Error(), nil)
		return false
	}
	if ctx.Err() != nil {
		return false
	}
	if first && c.web {
		manager := mk.GetPreferredPackageManager("./web")
		c.term.Section(manager + " run dev")
		if err := web.start(ctx, mk.NewBackgroundRunner(c.term, "./web", manager, "run", "dev")); err != nil {
			c.term.Error("Failed to start page server", err)
			return false
		}
		if err := waitForWeb(ctx, webPort, web.done); err != nil {
			if ctx.Err() == nil {
				c.term.Error("Failed to start page server", err)
			}
			return false
		}
	}
	c.term.Section(c.target)
	if err := app.start(ctx, mk.NewBackgroundRunner(c.term, ".", "./build/"+c.target+".out")); err != nil {
		c.term.Error("Failed to run "+c.target, err)
		return false
	}
	if !first {
		notifier.Notify(notifier.NotifyParams{Title: "Build Succeeded", Message: c.target + " started", RemoveAfter: 3 * time.Second})
	}

	return true
}

// Only the event loop starts and stops children. Each has one Wait.
type child struct {
	cmd  *exec.Cmd
	done <-chan error
}

func (p *child) start(ctx context.Context, runner *mk.Runner) error {
	cmd, err := runner.RunBackground(context.WithoutCancel(ctx))
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	p.cmd, p.done = cmd, done
	go func() {
		done <- cmd.Wait()
		close(done)
	}()
	return nil
}

func (p *child) stop() {
	if p.cmd == nil {
		return
	}
	mk.Stop(p.cmd)
	<-p.done
	*p = child{}
}
