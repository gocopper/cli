package mk

import (
	"context"
	_ "embed"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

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
		public := path.Join(b.WorkingDir, "web/public")
		static := path.Join(b.WorkingDir, "web/build/static")
		if _, err := os.Lstat(public); os.IsNotExist(err) {
			if err := os.MkdirAll(static, 0755); err != nil {
				return nil, cerrors.New(err, "failed to create web/build/static", nil)
			}
		} else if err != nil {
			return nil, cerrors.New(err, "failed to inspect web/public", nil)
		} else if err := copy.Copy(public, static); err != nil {
			return nil, cerrors.New(err, "failed to copy web static assets", nil)
		}

		// The frontend may have built assets here independently of web/public.
		hasFiles, err := hasStaticFiles(static)
		if err != nil {
			return nil, cerrors.New(err, "failed to inspect web/build/static", nil)
		}
		src := embedGo
		if !hasFiles {
			// Keep StaticDir as an empty embed.FS for existing apps.
			src = strings.Replace(src, "//go:embed static", "", 1)
		}
		err = os.WriteFile(path.Join(b.WorkingDir, "web/build/embed.go"), []byte(src), 0644)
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

// Like go:embed static, ignore files and directories starting with . or _.
func hasStaticFiles(root string) (bool, error) {
	found := false
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".") || strings.HasPrefix(entry.Name(), "_") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found, err
}
