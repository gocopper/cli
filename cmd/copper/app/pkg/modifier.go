package pkg

import (
	"embed"
	"fmt"
	"os"
	"path"

	"github.com/gocopper/cli/pkg/codemod"
	"github.com/gocopper/copper/cerrors"
)

//go:embed tmpl/*
var templatesFS embed.FS

func Apply(wd, pkg string) error {
	if err := codemod.ValidatePkgName(pkg); err != nil {
		return err
	}

	exists, err := codemod.PkgExists(wd, pkg)
	if err != nil {
		return err
	}

	if exists {
		return cerrors.New(nil, fmt.Sprintf("Package %s already exists in pkg/%s. No files were changed.", pkg, pkg), nil)
	}

	// Fail before writing the package if it can't be added to the app
	if _, err := os.Stat(path.Join(wd, "pkg", "app", "wire.go")); err != nil {
		return cerrors.New(err, "failed to find pkg/app/wire.go; run this in your app's folder", nil)
	}

	var (
		pkgImportPath = path.Join("{{ .GoModule }}/pkg", pkg)
		pkgWireModule = pkg + ".WireModule"
	)

	return codemod.OpenDir(wd).
		ExtractData(codemod.ExtractGoModulePath()).
		Apply(codemod.CreateTemplateFiles(templatesFS, map[string]string{
			"pkg": pkg,
		}, false)).
		OpenFile("./pkg/app/wire.go").
		Apply(
			codemod.AddGoImports([]string{pkgImportPath}),
			codemod.AddProviderToWireSet(pkgWireModule),
		).
		CloseAndDone()
}
