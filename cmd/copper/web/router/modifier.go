package router

import (
	"embed"
	"fmt"
	"os"
	"path"
	"regexp"

	"github.com/gocopper/cli/pkg/codemod"
	"github.com/gocopper/copper/cerrors"
	"github.com/iancoleman/strcase"
)

//go:embed tmpl/*
var templatesFS embed.FS

var routerDecl = regexp.MustCompile(`(?m)^(func NewRouter|type Router|type NewRouterParams)\b`)

func Apply(wd, pkg string) error {
	if err := codemod.ValidatePkgName(pkg); err != nil {
		return err
	}

	if err := codemod.RequirePkg(wd, pkg); err != nil {
		return err
	}

	exists, err := codemod.PkgDeclares(wd, pkg, "router.go", routerDecl)
	if err != nil {
		return err
	}

	if exists {
		return cerrors.New(nil, fmt.Sprintf("A router already exists in pkg/%s. No files were changed.", pkg), nil)
	}

	// The router file may have been removed while the app still refers to it
	handler, err := os.ReadFile(path.Join(wd, "pkg", "app", "handler.go"))
	if err != nil {
		return cerrors.New(err, "failed to read pkg/app/handler.go", nil)
	}

	wired := regexp.MustCompile(`\*` + pkg + `\.Router\b`).Match(handler)

	var (
		routerField = fmt.Sprintf(`%s

Logger clogger.Logger`, strcase.ToCamel(pkg)+" *"+pkg+".Router")
	)

	dir := codemod.
		OpenDir(wd).
		ExtractData(codemod.ExtractGoModulePath()).
		Apply(codemod.CreateTemplateFiles(templatesFS, map[string]string{
			"pkg": pkg,
		}, false))

	if !wired {
		dir = dir.OpenFile("./pkg/app/handler.go").
			Apply(
				codemod.AddGoImports([]string{path.Join("{{.GoModule}}/pkg", pkg)}),
				codemod.ReplaceRegex("Logger +clogger\\.Logger", routerField),
				codemod.InsertLineAfter("Routers: []chttp.Router{", "p."+strcase.ToCamel(pkg)+","),
			).
			Close()
	}

	return dir.
		OpenFile(path.Join("./pkg", pkg, "wire.go")).
		Apply(codemod.AddProviderToWireSet(`wire.Struct(new(NewRouterParams), "*")`)).
		Apply(codemod.AddProviderToWireSet("NewRouter")).
		CloseAndDone()
}
