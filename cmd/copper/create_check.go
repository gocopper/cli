package main

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"

	"github.com/gocopper/cli/cmd/copper/app/appbase"
	"github.com/gocopper/cli/cmd/copper/storage/storagebase"
	"github.com/gocopper/cli/cmd/copper/web/frontendnone"
	"github.com/gocopper/cli/cmd/copper/web/inertiareact"
	"github.com/gocopper/cli/cmd/copper/web/react"
	"github.com/gocopper/cli/cmd/copper/web/webbase"
	"github.com/gocopper/copper/cerrors"
)

// existingFiles returns the files in wd that create would write over with these options.
func existingFiles(wd, frontend, storage string) ([]string, error) {
	mods := []func() ([]string, error){appbase.Files}

	switch frontend {
	case "none":
		mods = append(mods, frontendnone.Files)
	case "inertia:react":
		mods = append(mods, webbase.Files, react.Files, inertiareact.Files)
	}

	if storage != "none" {
		mods = append(mods, storagebase.Files)
	}

	var existing []string

	for _, files := range mods {
		paths, err := files()
		if err != nil {
			return nil, err
		}

		for _, p := range paths {
			_, err := os.Lstat(path.Join(wd, p))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				return nil, cerrors.New(err, "failed to check for file", map[string]interface{}{
					"path": path.Join(wd, p),
				})
			}

			existing = append(existing, p)
		}
	}

	slices.Sort(existing)

	return slices.Compact(existing), nil
}
