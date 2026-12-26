## What and why

## Checks

- [ ] `gofmt -l .` prints nothing
- [ ] `go vet ./...` and `go mod tidy -diff` are clean
- [ ] `POLYMORPH_REQUIRE_TOOLCHAINS=1 go test ./...` passes
- [ ] Golden files and examples are regenerated if generated code changed
- [ ] A behavior change has a test
