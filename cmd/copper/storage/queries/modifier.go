package queries

import (
	"embed"
	"fmt"
	"path"
	"regexp"

	"github.com/gocopper/cli/pkg/codemod"
	"github.com/gocopper/copper/cerrors"
)

//go:embed tmpl/*
var templatesFS embed.FS

var queriesDecl = regexp.MustCompile(`(?m)^(func NewQueries|type Queries)\b`)

func Apply(wd, pkg string) error {
	if err := codemod.ValidatePkgName(pkg); err != nil {
		return err
	}

	if err := codemod.RequirePkg(wd, pkg); err != nil {
		return err
	}

	exists, err := codemod.PkgDeclares(wd, pkg, "queries.go", queriesDecl)
	if err != nil {
		return err
	}

	if exists {
		return cerrors.New(nil, fmt.Sprintf("Queries already exist in pkg/%s. No files were changed.", pkg), nil)
	}

	return codemod.
		OpenDir(wd).
		Apply(codemod.CreateTemplateFiles(templatesFS, map[string]string{
			"pkg": pkg,
		}, false)).
		OpenFile(path.Join("./pkg", pkg, "wire.go")).
		Apply(codemod.AddProviderToWireSet("NewQueries")).
		CloseAndDone()
}
