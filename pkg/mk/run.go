package mk

import (
	"context"
	"io"
	"os"
	"os/exec"

	"github.com/gocopper/cli/pkg/term"
	"github.com/gocopper/copper/cerrors"
)

func NewRunner(wd, binary string, args ...string) *Runner {
	return &Runner{
		WorkingDir: wd,
		Binary:     binary,
		Args:       args,
	}
}

func NewBackgroundRunner(term *term.Terminal, wd, binary string, args ...string) *Runner {
	return &Runner{
		WorkingDir: wd,
		Binary:     binary,
		Args:       args,
		Background: true,
		Term:       term,
	}
}

type Runner struct {
	WorkingDir string
	Binary     string
	Args       []string
	Background bool
	Output     io.Writer
	Term       *term.Terminal
}

func (r *Runner) RunBackground(ctx context.Context) (*exec.Cmd, error) {
	if !r.Background {
		return nil, cerrors.New(nil, "runner is not configured for background execution", nil)
	}

	cmd := exec.CommandContext(ctx, r.Binary, r.Args...)
	configureProcess(cmd)
	cmd.Dir = r.WorkingDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return nil, cerrors.New(err, "failed to start background command", nil)
	}

	return cmd, nil
}

// Stop terminates the whole command tree. The caller still owns Wait.
func Stop(cmd *exec.Cmd) {
	stopProcess(cmd)
}

func (r *Runner) Run(ctx context.Context) error {
	if r.Background {
		return cerrors.New(nil, "use RunBackground() for background processes", nil)
	}

	cmd := exec.CommandContext(ctx, r.Binary, r.Args...)
	configureProcess(cmd)
	cmd.Dir = r.WorkingDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if r.Output != nil {
		cmd.Stdout = r.Output
		cmd.Stderr = r.Output
	}
	if err := cmd.Run(); err != nil {
		return cerrors.New(err, "failed to run "+r.Binary, nil)
	}
	return nil
}
