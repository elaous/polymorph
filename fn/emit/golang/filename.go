package golang

import (
	"slices"
	"strings"
)

// The lists of go/build, which does not export them.
var goos = strings.Fields(`aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd
	openbsd plan9 solaris wasip1 windows zos`)

var goarch = strings.Fields(`386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64
	mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm`)

// excludedByGo follows the file name rules of go/build.
func excludedByGo(base string) bool {
	if strings.HasPrefix(base, "_") || strings.HasPrefix(base, ".") || strings.HasSuffix(base, "_test") {
		return true
	}
	name, _, _ := strings.Cut(base, ".")
	parts := strings.Split(name, "_")
	if len(parts) < 2 {
		return false
	}
	// go/build drops "test" before it reads the platform.
	if parts[len(parts)-1] == "test" {
		parts = parts[:len(parts)-1]
	}
	last := parts[len(parts)-1]
	return len(parts) > 1 && (slices.Contains(goos, last) || slices.Contains(goarch, last))
}
