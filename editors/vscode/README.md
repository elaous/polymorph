# Polymorph for VS Code

Support for polymorph's [`.poly` language](../../docs/syntax.md): highlighting, comment and bracket handling,
snippets and compiler errors.

The grammar also highlights syntax that the compiler on `main` MAY still reject, such as maps, sets and streams
([next features](../../docs/next-features.md)).

## Install

The extension is not published to a marketplace. With Node.js 22 or newer:

```sh
cd editors/vscode
npm ci
npm run package
code --install-extension polymorph-poly-0.1.0.vsix
```

Or run **Extensions: Install from VSIX...** from the command palette.

## Errors

When a `.poly` file is opened or saved, the extension runs the installed `polymorph` CLI:

```sh
go install github.com/elaous/polymorph/cmd/polymorph@latest
```

`.poly` files require `v0.2.0` or later. Until `v0.2.0` is released, `@latest` is `v0.1.0`, which cannot read
them, so run `go install ./cmd/polymorph` from a checkout of the repository instead.

- The CLI has no check-only mode. The extension runs `polymorph compile --lang go` into a new temporary directory and
  deletes it. Nothing is written into the workspace. No shell is used.
- The CLI MUST run only in a [trusted workspace](https://code.visualstudio.com/docs/editor/workspace-trust).
- Each file is checked alone, with its imports. Errors between files of one package, such as two structs with one
  name, are not shown.
- Unsaved changes are not checked.
- Saving an imported file checks again the open files that show errors in it. A file without errors is checked
  again only when it is opened or saved.
- The CLI reads only a lower-case `.poly` extension.

| Setting | Default | Meaning |
| --- | --- | --- |
| `polymorph.path` | `polymorph` | A name looked up on `PATH`, or an absolute path. If `go install` put the CLI outside `PATH`, set its full path. Workspace settings cannot change it |
| `polymorph.validateOnSave` | `true` | Show compiler errors |

## Development

```sh
npm ci
npm test
```

The tests need Go, because they build the CLI from this repository. One test reads the words of `fn/syntax` and
`fn/load`: a new keyword MUST be added to `syntaxes/poly.tmLanguage.json`.
