package mk

import (
	"context"
	_ "embed"
	"os"
	"path"

	"github.com/gocopper/cli/pkg/codemod"
	"github.com/gocopper/copper/cerrors"
	"github.com/otiai10/copy"
)

//go:embed embed.go.tmpl
var embedGo string

func NewBuilder(wd string, only []string) *Builder {
	return &Builder{
		WorkingDir: wd,
		Only:       only,
	}
}

type Builder struct {
	WorkingDir string
	Only       []string // if empty, build all targets; otherwise build only these
}

func (b *Builder) Build(ctx context.Context) ([]string, error) {
	if projectHasWeb(b.WorkingDir) {
		err := copy.Copy(path.Join(b.WorkingDir, "web", "public"), path.Join(b.WorkingDir, "web", "build", "static"))
		if err != nil {
			return nil, cerrors.New(err, "failed to copy web static assets", nil)
		}

		err = os.WriteFile(path.Join(b.WorkingDir, "web/build/embed.go"), []byte(embedGo), 0644)
		if err != nil {
			return nil, cerrors.New(err, "failed to write web/build/embed.go", nil)
		}
	}

	err := goModTidy(ctx, b.WorkingDir)
	if err != nil {
		return nil, cerrors.New(err, "failed to run go mod tidy", nil)
	}

	moduleData, err := codemod.ExtractGoModulePath()(b.WorkingDir)
	if err != nil {
		return nil, cerrors.New(err, "failed to get go module path", nil)
	}
	module := moduleData["GoModule"]

	targets, err := DiscoverCmdTargets(b.WorkingDir)
	if err != nil {
		return nil, cerrors.New(err, "failed to discover cmd targets", nil)
	}

	// Filter targets if --only is specified
	if len(b.Only) > 0 {
		targets = filterTargets(targets, b.Only)
	}

	var built []string
	for _, target := range targets {
		cmdPath := path.Join(module, "cmd", target)

		err = wireGen(ctx, b.WorkingDir, cmdPath)
		if err != nil {
			return nil, cerrors.New(err, "failed to wire dependencies", map[string]interface{}{
				"target": target,
			})
		}

		err = goBuild(ctx, b.WorkingDir, cmdPath)
		if err != nil {
			return nil, cerrors.New(err, "failed to build binary", map[string]interface{}{
				"target": target,
			})
		}

		built = append(built, target)
	}

	return built, nil
}

func filterTargets(all, only []string) []string {
	onlySet := make(map[string]bool)
	for _, t := range only {
		onlySet[t] = true
	}

	var filtered []string
	for _, t := range all {
		if onlySet[t] {
			filtered = append(filtered, t)
		}
	}
	return filtered
}
