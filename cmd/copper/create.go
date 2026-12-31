package main

import (
	"context"
	"flag"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/gocopper/cli/cmd/copper/app/appbase"
	"github.com/gocopper/cli/cmd/copper/storage/mysql"
	"github.com/gocopper/cli/cmd/copper/storage/postgres"
	"github.com/gocopper/cli/cmd/copper/storage/sqlite3"
	"github.com/gocopper/cli/cmd/copper/storage/storagebase"
	"github.com/gocopper/cli/cmd/copper/web/frontendnone"
	"github.com/gocopper/cli/cmd/copper/web/inertiareact"
	"github.com/gocopper/cli/cmd/copper/web/react"
	"github.com/gocopper/cli/cmd/copper/web/webbase"
	"github.com/gocopper/cli/pkg/mk"
	"github.com/gocopper/cli/pkg/pkgmgr"
	"github.com/gocopper/cli/pkg/term"
	"github.com/gocopper/copper/cerrors"
	"github.com/google/subcommands"
)

func NewCreateCmd(term *term.Terminal) *CreateCmd {
	return &CreateCmd{
		term: term,
	}
}

type CreateCmd struct {
	term *term.Terminal

	frontend string
	storage  string
}

func (c *CreateCmd) Name() string {
	return "create"
}

func (c *CreateCmd) Synopsis() string {
	return "Creates a new copper project"
}

func (c *CreateCmd) Usage() string {
	return `copper create [-frontend=] [-storage=] github.com/user/foo
`
}

func (c *CreateCmd) SetFlags(f *flag.FlagSet) {
	f.StringVar(&c.frontend, "frontend", "inertia:react", "inertia:react, none")
	f.StringVar(&c.storage, "storage", "postgres", "sqlite3, postgres, mysql, none")
}

func (c *CreateCmd) Execute(ctx context.Context, f *flag.FlagSet, _ ...interface{}) subcommands.ExitStatus {
	if f.NArg() == 0 {
		c.term.Text(c.Usage())
		return subcommands.ExitUsageError
	}

	if c.frontend == "inertia:react" && !pkgmgr.IsAvailable("bun") && !pkgmgr.IsAvailable("npm") {
		c.term.Error("Install npm or bun to create the frontend, or use copper create -frontend=none "+f.Arg(0)+" to skip it.", nil)
		return subcommands.ExitFailure
	}

	var (
		module = f.Arg(0)
		wd     = path.Join(".", path.Base(module))
	)

	// Check everything before the first write, so a refused create changes nothing
	if !slices.Contains([]string{"inertia:react", "none"}, c.frontend) {
		c.term.Error("Unknown frontend "+c.frontend+". Use -frontend=inertia:react or -frontend=none.", nil)
		return subcommands.ExitUsageError
	}

	if !slices.Contains([]string{"sqlite3", "postgres", "mysql", "none"}, c.storage) {
		c.term.Error("Unknown storage "+c.storage+". Use -storage=sqlite3, postgres, mysql or none.", nil)
		return subcommands.ExitUsageError
	}

	existing, err := existingFiles(wd, c.frontend, c.storage)
	if err != nil {
		c.term.Error("Could not check ./"+wd+", so nothing was created", err)
		return subcommands.ExitFailure
	}

	if len(existing) > 0 {
		c.term.Error(fmt.Sprintf("./%s already has files that copper create would write over, such as %s. "+
			"No files were changed. Pick another name, or remove the ./%s folder first.",
			wd, strings.Join(existing[:min(len(existing), 3)], ", "), wd), nil)
		return subcommands.ExitFailure
	}

	c.term.InProgressTask(fmt.Sprintf("Create %s with frontend=%s, storage=%s", module, c.frontend, c.storage))

	err = appbase.Apply(wd, module)
	if err != nil {
		c.term.TaskFailed(cerrors.New(err, "failed to apply server code mod", nil))
		return subcommands.ExitFailure
	}

	switch c.frontend {
	case "none":
		err = frontendnone.Apply(wd)
		if err != nil {
			c.term.TaskFailed(cerrors.New(err, "failed to apply frontend none code mod", nil))
			return subcommands.ExitFailure
		}
	case "inertia:react":
		err = webbase.Apply(wd)
		if err != nil {
			c.term.TaskFailed(cerrors.New(err, "failed to apply web code mod", nil))
			return subcommands.ExitFailure
		}

		err = react.Apply(wd)
		if err != nil {
			c.term.TaskFailed(cerrors.New(err, "failed to apply react code mod", nil))
			return subcommands.ExitFailure
		}

		err = inertiareact.Apply(wd)
		if err != nil {
			c.term.TaskFailed(cerrors.New(err, "failed to apply inertia (react) code mod", nil))
			return subcommands.ExitFailure
		}
	}

	if c.storage != "none" {
		err = storagebase.Apply(wd)
		if err != nil {
			c.term.TaskFailed(cerrors.New(err, "failed to apply storage code mod", nil))
			return subcommands.ExitFailure
		}

		switch c.storage {
		case "sqlite3":
			err = sqlite3.Apply(wd)
			if err != nil {
				c.term.TaskFailed(cerrors.New(err, "failed to apply sqlite3 code mod", nil))
				return subcommands.ExitFailure
			}
		case "postgres":
			err = postgres.Apply(wd)
			if err != nil {
				c.term.TaskFailed(cerrors.New(err, "failed to apply postgres code mod", nil))
				return subcommands.ExitFailure
			}
		case "mysql":
			err = mysql.Apply(wd)
			if err != nil {
				c.term.TaskFailed(cerrors.New(err, "failed to apply mysql code mod", nil))
				return subcommands.ExitFailure
			}
		}
	}

	_ = mk.GoFmt(ctx, ".")

	c.term.TaskSucceeded()

	c.term.Section("Run App Server")
	c.term.Box(fmt.Sprintf(`$ cd %s && copper run -watch`, wd))

	return subcommands.ExitSuccess
}
