package codemod

import (
	"fmt"
	"go/token"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/gocopper/copper/cerrors"
)

// Go import paths only take ASCII, so a package name has to as well.
var pkgNameRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ValidatePkgName returns an error if a scaffolded package can't be called name.
func ValidatePkgName(name string) error {
	if isUsablePkgName(name) {
		return nil
	}

	msg := fmt.Sprintf("%q can't be used as a package name. Use letters, digits and underscores, "+
		"not starting with a digit. It can't be a Go keyword, _, app, init or main.", name)

	if short := strings.ReplaceAll(name, "-", ""); isUsablePkgName(short) {
		msg += fmt.Sprintf(" Try %q.", short)
	}

	return cerrors.New(nil, msg, nil)
}

func isUsablePkgName(name string) bool {
	switch name {
	case "_", "app", "init", "main":
		return false
	}

	return pkgNameRegex.MatchString(name) && !token.IsKeyword(name)
}

// PkgExists reports whether pkg/<name> in the app at wd has any Go code.
func PkgExists(wd, name string) (bool, error) {
	files, err := goFiles(path.Join(wd, "pkg", name))
	if err != nil {
		return false, err
	}

	return len(files) > 0, nil
}

// RequirePkg returns an error unless pkg/<name> exists, spelled the same way, and has a wire.go.
func RequirePkg(wd, name string) error {
	exists, err := PkgExists(wd, name)
	if err != nil {
		return err
	}

	// A case-insensitive disk also finds pkg/items when asked for pkg/Items
	entries, err := os.ReadDir(path.Join(wd, "pkg"))
	if err != nil && !os.IsNotExist(err) {
		return cerrors.New(err, "failed to read pkg folder", nil)
	}

	spelledSame := false
	for _, e := range entries {
		spelledSame = spelledSame || e.Name() == name
	}

	if !exists || !spelledSame {
		return cerrors.New(nil, fmt.Sprintf("Package %s doesn't exist. Run copper scaffold:pkg %s first.", name, name), nil)
	}

	_, err = os.Stat(path.Join(wd, "pkg", name, "wire.go"))
	if err != nil {
		return cerrors.New(err, fmt.Sprintf("Package %s needs a pkg/%s/wire.go with a WireModule", name, name), nil)
	}

	return nil
}

// PkgDeclares reports whether pkg/<name> has the file, or any Go code that matches decl.
func PkgDeclares(wd, name, file string, decl *regexp.Regexp) (bool, error) {
	dir := path.Join(wd, "pkg", name)

	_, err := os.Stat(path.Join(dir, file))
	if err == nil {
		return true, nil
	} else if !os.IsNotExist(err) {
		return false, cerrors.New(err, "failed to check for file", map[string]interface{}{
			"path": path.Join(dir, file),
		})
	}

	files, err := goFiles(dir)
	if err != nil {
		return false, err
	}

	for _, f := range files {
		contents, err := os.ReadFile(f)
		if err != nil {
			return false, cerrors.New(err, "failed to read file", map[string]interface{}{
				"path": f,
			})
		}

		if decl.Match(contents) {
			return true, nil
		}
	}

	return false, nil
}

func goFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, cerrors.New(err, "failed to read package folder", map[string]interface{}{
			"path": dir,
		})
	}

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			files = append(files, path.Join(dir, e.Name()))
		}
	}

	return files, nil
}
