package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/schema"
	"github.com/elaous/polymorph/syntax"
)

const usage = `usage:
  polymorph eval <file>                      print the resources as JSON
  polymorph check --schema <set> <file>      check the resources against a schema

<set> is a descriptor set, for example from: buf build -o schema.binpb
Environment variables are read from the process environment.`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "polymorph:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "eval":
		if len(args) != 2 {
			return errors.New(usage)
		}
		result, err := evaluate(args[1])
		if err != nil {
			return err
		}
		return printJSON(stdout, result)
	case "check":
		if len(args) != 4 || args[1] != "--schema" {
			return errors.New(usage)
		}
		return check(args[2], args[3], stdout)
	}
	return errors.New(usage)
}

func printJSON(w io.Writer, v any) error {
	out := json.NewEncoder(w)
	out.SetIndent("", "  ")
	return out.Encode(v)
}

// located prefixes the file; syntax errors already begin with line:col.
func located(path string, err error) error {
	var syntaxErr *syntax.Error
	if errors.As(err, &syntaxErr) {
		return fmt.Errorf("%s:%w", path, err)
	}
	return fmt.Errorf("%s: %w", path, err)
}

func evaluate(path string) (*eval.Result, error) {
	if !syntax.HasExtension(path) {
		return nil, fmt.Errorf("%s: expected a file ending in %s", path, strings.Join(syntax.Extensions, " or "))
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	file, err := syntax.Parse(string(src))
	if err != nil {
		return nil, located(path, err)
	}
	result, err := eval.Evaluate(file, eval.Options{Env: os.LookupEnv})
	if err != nil {
		return nil, located(path, err)
	}
	return result, nil
}

func check(schemaPath, path string, stdout io.Writer) error {
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		return err
	}
	sch, err := schema.Load(data)
	if err != nil {
		return fmt.Errorf("%s: %w", schemaPath, err)
	}
	result, err := evaluate(path)
	if err != nil {
		return err
	}
	problems := sch.Check(result)
	for _, p := range problems {
		fmt.Fprintf(stdout, "%s:%s: %s\n", path, p.Pos, p.Msg)
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d problem(s) in %s", len(problems), path)
	}
	fmt.Fprintf(stdout, "%s: %d resource(s) match the schema\n", path, len(result.Resources))
	return nil
}
