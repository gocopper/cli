package main

import (
	"context"
	"flag"
	"github.com/gocopper/cli/pkg/notifier"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"regexp"
	"sync"
	"syscall"
	"time"

	"github.com/gocopper/cli/pkg/mk"
	"github.com/gocopper/cli/pkg/term"
	"github.com/google/subcommands"
	"github.com/radovskyb/watcher"
)

func NewRunCmd(term *term.Terminal) *RunCmd {
	return &RunCmd{
		term:       term,
		isFirstRun: true,
	}
}

type RunCmd struct {
	term *term.Terminal

	target  string
	migrate bool
	web     bool
	webSet  bool // tracks if -web was explicitly set
	watch   bool

	isFirstRun     bool
	isFirstRunOnce sync.Once

	backgroundCmds []*exec.Cmd
	processLock    sync.Mutex
	shutdownCtx    context.Context
	shutdownCancel context.CancelFunc
	executing      bool
	executeLock    sync.Mutex
}

func (c *RunCmd) Name() string {
	return "run"
}

func (c *RunCmd) Synopsis() string {
	return "Runs the copper project"
}

func (c *RunCmd) Usage() string {
	return `copper run [target] [-migrate] [-web] [-watch]

Runs the specified target (defaults to "app").
Examples:
  copper run              # runs app with migrations and web
  copper run jobs         # runs jobs target (no web by default)
  copper run app -web=false  # runs app without web frontend
`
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

func (c *RunCmd) addBackgroundCmd(cmd *exec.Cmd) {
	c.processLock.Lock()
	defer c.processLock.Unlock()
	c.backgroundCmds = append(c.backgroundCmds, cmd)
}

func (c *RunCmd) killAllProcesses() {
	c.processLock.Lock()
	cmds := make([]*exec.Cmd, len(c.backgroundCmds))
	copy(cmds, c.backgroundCmds)
	c.backgroundCmds = nil
	c.processLock.Unlock()

	if len(cmds) == 0 {
		return
	}

	// Send SIGTERM to all processes
	for _, cmd := range cmds {
		if cmd.Process != nil {
			cmd.Process.Signal(syscall.SIGTERM)
		}
	}

	// Wait for all processes to exit with timeout
	done := make(chan bool, len(cmds))

	for _, cmd := range cmds {
		go func(c *exec.Cmd) {
			if c.Process != nil {
				c.Wait()
			}
			done <- true
		}(cmd)
	}

	// Wait for all processes or timeout after 3 seconds
	timeout := time.After(3 * time.Second)
	for i := 0; i < len(cmds); i++ {
		select {
		case <-done:
			// Process exited
		case <-timeout:
			// Force kill remaining processes
			for _, cmd := range cmds {
				if cmd.Process != nil {
					cmd.Process.Kill()
				}
			}
			return
		}
	}
}

func (c *RunCmd) setupSignalHandling(ctx context.Context) context.Context {
	c.shutdownCtx, c.shutdownCancel = context.WithCancel(ctx)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		select {
		case sig := <-sigChan:
			c.term.Text("\nReceived signal: " + sig.String())
			c.killAllProcesses()
			c.shutdownCancel()
		case <-c.shutdownCtx.Done():
		}
	}()

	return c.shutdownCtx
}

func (c *RunCmd) Execute(ctx context.Context, f *flag.FlagSet, _ ...interface{}) subcommands.ExitStatus {
	// Parse target from positional args (default: "app")
	c.target = "app"
	if f.NArg() > 0 {
		c.target = f.Arg(0)
	}

	// Set default for -web based on target (true for "app", false otherwise)
	if !c.webSet {
		c.web = c.target == "app"
	}

	ctx = c.setupSignalHandling(ctx)
	defer c.killAllProcesses()

	if !c.watch {
		return c.execute(ctx)
	}

	w := watcher.New()

	w.SetMaxEvents(1)
	w.FilterOps(watcher.Write, watcher.Create)

	err := w.AddRecursive(path.Join(".", "pkg"))
	if err != nil {
		c.term.Error("Failed to watch pkg dir", err)
		return subcommands.ExitFailure
	}

	w.AddFilterHook(watcher.RegexFilterHook(regexp.MustCompile(".*.go$"), false))

	if _, err := os.Stat(path.Join(".", "web/wire.go")); err == nil {
		err = w.Add(path.Join(".", "web/wire.go"))
		if err != nil {
			c.term.Error("Failed to watch web/wire.go", err)
			return subcommands.ExitFailure
		}
	}

	go func() {
		err := w.Start(time.Millisecond * 500)
		if err != nil {
			c.term.Error("Failed to start watching pkg dir", err)
		}
	}()

	runCtx, cancelRun := context.WithCancel(ctx)

	// Channel for restart requests with debouncing
	restartChan := make(chan bool, 1)
	var lastFileChange time.Time

	// Single restart handler goroutine
	go func() {
		for {
			select {
			case <-restartChan:
				// Wait for debounce period
				time.Sleep(500 * time.Millisecond)

				// Check if more recent file changes happened
				if time.Since(lastFileChange) < 450*time.Millisecond {
					continue
				}

				if !c.isFirstRun {
					c.term.Text("\n------------------------------------------------------------------------")
					notifier.Notify(notifier.NotifyParams{
						Title:   "File Changed",
						Message: "Restarting " + c.target + "..",
					})
				}

				// Cancel current execution and kill processes
				cancelRun()
				c.killAllProcesses()

				// Wait a moment for clean shutdown
				time.Sleep(200 * time.Millisecond)

				// Start new execution
				runCtx, cancelRun = context.WithCancel(ctx)
				go func() {
					c.execute(runCtx)
				}()
			case <-ctx.Done():
				return
			}
		}
	}()

	// Start initial execution
	go func() {
		c.execute(runCtx)
	}()

	for {
		select {
		case <-w.Event:
			lastFileChange = time.Now()
			// Non-blocking send to restart channel
			select {
			case restartChan <- true:
			default:
			}
		case err := <-w.Error:
			cancelRun()
			c.term.Error("Error while watching pkg dir", err)
			return subcommands.ExitFailure
		case <-w.Closed:
			cancelRun()
			return subcommands.ExitSuccess
		case <-ctx.Done():
			cancelRun()
			return subcommands.ExitSuccess
		}
	}
}

func (c *RunCmd) execute(ctx context.Context) subcommands.ExitStatus {
	c.executeLock.Lock()
	c.executing = true
	c.executeLock.Unlock()

	defer func() {
		c.executeLock.Lock()
		c.executing = false
		c.executeLock.Unlock()
	}()

	c.term.InProgressTask("Build Project")

	migrate := c.migrate && c.isFirstRun
	web := c.web && c.isFirstRun
	notify := !c.isFirstRun

	c.isFirstRunOnce.Do(func() {
		c.isFirstRun = false
	})

	// Build target (+ migrate on first run if enabled)
	only := []string{c.target}
	if migrate {
		only = append(only, "migrate")
	}
	_, err := mk.NewBuilder(".", only).Build(ctx)
	if err != nil {
		notifier.Notify(notifier.NotifyParams{
			Title:   "Build Failed",
			Message: err.Error(),
		})
		c.term.TaskFailed(err)
		return subcommands.ExitFailure
	}

	c.term.TaskSucceeded()

	if migrate {
		c.term.Section("Run Database Migrations")
		err := mk.NewRunner(".", "./build/migrate.out", "-set", "csql.migrations.source=\"dir\"").Run(ctx)
		if err != nil {
			c.term.Error("Failed to run database migrations", err)
			return subcommands.ExitFailure
		}
	}

	if web {
		packageManager := mk.GetPreferredPackageManager("./web")
		c.term.Section(packageManager + " run dev")
		runner := mk.NewBackgroundRunner(c.term, "./web", packageManager, "run", "dev")
		cmd, err := runner.RunBackground(ctx)
		if err != nil {
			c.term.Error("Failed to run '"+packageManager+" run dev'", err)
			return subcommands.ExitFailure
		}
		c.addBackgroundCmd(cmd)
	}

	if notify {
		notifier.Notify(notifier.NotifyParams{
			Title:       "Build Succeeded",
			Message:     c.target + " started",
			RemoveAfter: 3 * time.Second,
		})
	}

	c.term.Section(c.target)
	runner := mk.NewBackgroundRunner(c.term, ".", "./build/"+c.target+".out")
	cmd, err := runner.RunBackground(ctx)
	if err != nil {
		c.term.Error("Failed to run "+c.target, err)
		return subcommands.ExitFailure
	}
	c.addBackgroundCmd(cmd)

	err = cmd.Wait()
	if err != nil {
		// Ignore "no child processes" error which happens when process was already killed
		if err.Error() != "wait: no child processes" {
			c.term.Error("Exited with error", err)
			return subcommands.ExitFailure
		}
	}

	return subcommands.ExitSuccess
}
