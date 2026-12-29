# CLAUDE.md

The `copper` command: it creates new Copper apps from templates, then builds, runs, migrates and
extends them. Go module `github.com/gocopper/cli`. The toolkit those apps import is the sibling
repo `copper`; the Inertia and Vite packages they use are in `pkg`.

```lifecycle
vcs: jj
main: main
check: ./scripts/check.sh
merge: ./scripts/merge.sh
github: gocopper/cli
merge_method: squash
```

## Layout

- `cmd/copper/*.go`: one file per subcommand, registered in `main.go`.
- `cmd/copper/app`, `storage`, `web`: the code mods. Each has a `modifier.go` with an `Apply`, and
  most have a `tmpl/` folder of templates embedded in the binary.
- `pkg/codemod`: opens a folder, writes templates, edits files, runs commands.
- `pkg/mk`: builds an app (`go mod tidy`, wire, `go build`) and runs its programs.
- `pkg/pkgmgr`: picks bun or npm. `pkg/term`: terminal output. `pkg/notifier`: Mac notifications.
- `scripts/genscreenshots`: creates and runs an app per frontend and screenshots it.
- `scripts/seen-build.sh`: reads which commit GitHub's `main` or the published version holds, for
  the factory's Releases. It publishes nothing.

## Build and run

- `./scripts/check.sh` builds and vets. There are no tests, and it can't see inside templates.
- `go build -o "$TMPDIR/copper" ./cmd/copper` makes the command.
- After changing a template or a code mod, create an app with it in `$TMPDIR`, never in a repo,
  then run `copper build` in the app and request a page. Try each `-frontend` and `-storage` the
  change touches: `inertia:react` or `none`; `postgres`, `sqlite3`, `mysql` or `none`.
- `make release` tags, pushes and publishes. Never run it as a check.

## Rules a change must keep

- A template's file name is its path in the app: `$` is `/`, a leading `^` is `.`, and `.tmpl` is
  dropped. The name is itself a template (`pkg${{.pkg}}$router.go.tmpl`).
- Code mods find their place by matching text in the generated files, such as
  `Routers: []chttp.Router{` in `pkg/app/handler.go`. Changing a template can break a later code
  mod, and `scaffold:*` runs on apps people have edited. Search `cmd/copper` for the text first.
- `scaffold:*` never overwrites a file (`CreateTemplateFiles(..., false)`); `create` does.
- The command must work on apps made by older versions of it, on an older toolkit.
- New apps pin copper in `cmd/copper/app/appbase/tmpl/go.mod.tmpl`. A toolkit change reaches them
  only when that pin moves. The command's own `go.mod` pins copper separately, for `cerrors`.
- `create` works with bun or npm; bun wins when both are installed.
- Write to the terminal through `term.Terminal`, and return a failing exit status on failure.
- Wrap errors with `cerrors.New(err, "failed to ...", tags)`.
- Releases build with cgo off for Linux, macOS and Windows; don't add a dependency that needs cgo.
