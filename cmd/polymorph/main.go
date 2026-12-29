// Command polymorph compiles portable functions to source code.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const usage = `usage:
  polymorph compile --lang <language,...> --out <dir> <file.poly|file.proto>...
      compile the portable functions of one package to <dir>/<language>/
      (go, python, typescript, rust, cpp, csharp)
  polymorph verify --lang <language,...> [--seed <n>] <file.poly|file.proto>...
      run the generated functions against cel-go on the same inputs; needs
      the toolchain of each language`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "polymorph:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	if len(args) > 0 {
		switch args[0] {
		case "compile":
			return compile(args[1:], stdout)
		case "verify":
			return verify(args[1:], stdout)
		case "-h", "-help", "--help", "help":
			return printUsage(stdout)
		}
	}
	return errors.New(usage)
}

func printUsage(w io.Writer) error {
	_, err := fmt.Fprintln(w, usage)
	return err
}

func sameFile(a, b string) bool {
	if absA, err := filepath.Abs(a); err == nil {
		if absB, err := filepath.Abs(b); err == nil && absA == absB {
			return true
		}
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// writeFile replaces the file atomically.
func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".polymorph-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
