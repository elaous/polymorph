# Contributing

Thanks for helping with polymorph. Bug reports, fixes and documentation
improvements are welcome. For a larger change, open an issue first so the
approach can be agreed before you write it. [docs/functions.md](docs/functions.md)
is the specification and holds the to-do list.

## Setup

You need Go 1.26 or newer.

```sh
git clone https://github.com/elaous/polymorph.git
cd polymorph
go test ./...
```

The tests that compile and run generated code need these tools and are skipped
for a language whose tools are missing:

| Language | Tools |
| --- | --- |
| Go | `go` |
| Python | `python3`, `ruff` 0.16.9, `mypy` 2.3.1 |
| TypeScript | `node`, `tsc` |
| Rust | `rustc`, `rustfmt`, `clippy-driver` |
| C++ | `g++`, `clang++` |
| C# | the .NET 8 SDK (`dotnet`) |

## Checks

A pull request MUST pass these:

```sh
gofmt -l .                        # prints nothing
go vet ./...
go mod tidy -diff
POLYMORPH_REQUIRE_TOOLCHAINS=1 go test ./...
```

With `POLYMORPH_REQUIRE_TOOLCHAINS=1` a missing tool fails the conformance and Python lint tests instead of skipping them.

## Generated files

After a change that alters generated code, you MUST regenerate the golden files
and the examples, review the difference, and commit it:

```sh
UPDATE_GOLDEN=1 go test ./fn/emit/...
examples/functions/regenerate.sh
```

Every change in behavior needs a test. A new operation or type needs a case in
`testdata/functions/`, which conformance compares with `cel-go` in every language.

## Code style

- Code explains itself through names and structure. Comments are for behavior
  a careful reader would not expect, or a constraint a refactor MUST keep, in
  about ten words or fewer.
- Do not narrate the change in source comments; put that context in the pull
  request description.
- Commit subjects are imperative ("Add X", not "Added X").
- In documentation and pull request descriptions, state obligations with
  RFC 2119 keywords (MUST, SHOULD, MAY).

## Pull requests

Keep a pull request to one change, and describe what and why. Do not commit
secrets or `.env` files.

By contributing you agree that your contribution is licensed under the
[MIT License](LICENSE), and you agree to follow the
[Code of Conduct](CODE_OF_CONDUCT.md). Report security problems as described in
[SECURITY.md](SECURITY.md), not in public issues.

Code that polymorph generates from your files belongs to you. polymorph's
license puts no condition on it.
