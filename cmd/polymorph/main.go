package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/syntax"
)

const usage = `usage: polymorph eval <file>

Evaluates a polymorph file and prints the resources as JSON.
Environment variables are read from the process environment.`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "polymorph:", err)
		os.Exit(1)
	}
}

// located prefixes the file; syntax errors already begin with line:col.
func located(path string, err error) error {
	var syntaxErr *syntax.Error
	if errors.As(err, &syntaxErr) {
		return fmt.Errorf("%s:%w", path, err)
	}
	return fmt.Errorf("%s: %w", path, err)
}

func run(args []string) error {
	if len(args) != 2 || args[0] != "eval" {
		return fmt.Errorf("%s", usage)
	}
	path := args[1]
	if !syntax.HasExtension(path) {
		return fmt.Errorf("%s: expected a file ending in %s", path, strings.Join(syntax.Extensions, " or "))
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	file, err := syntax.Parse(string(src))
	if err != nil {
		return located(path, err)
	}
	result, err := eval.Evaluate(file, eval.Options{Env: os.LookupEnv})
	if err != nil {
		return located(path, err)
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(result)
}
