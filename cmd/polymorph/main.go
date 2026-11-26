package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/schema"
	"github.com/elaous/polymorph/syntax"
)

const usage = `usage:
  polymorph eval [-p name=value]... <file>
      print the resources as JSON
  polymorph check --schema <set> [--package <name>] [-p name=value]... <file>
      check the resources against a schema

-p sets a param declared in the file with: param name = default
<set> is a descriptor set, for example from: buf build -o schema.binpb
--package limits resource kinds to a protobuf package and the ones below it
(default: cloudgear).
Environment variables declared with env are not read here; the generated code reads them.`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "polymorph:", err)
		os.Exit(1)
	}
}

type options struct {
	schemaPath string
	pkg        string
	params     map[string]string
	path       string
}

// parseArgs reads the flags of a command; allowed lists the flags it accepts.
func parseArgs(args []string, allowed ...string) (options, bool) {
	opts := options{pkg: "cloudgear", params: map[string]string{}}
	var rest []string
	for i := 0; i < len(args); i++ {
		flag := args[i]
		if !strings.HasPrefix(flag, "-") {
			rest = append(rest, flag)
			continue
		}
		if !slices.Contains(allowed, flag) || i+1 >= len(args) {
			return opts, false
		}
		value := args[i+1]
		i++
		switch flag {
		case "--schema":
			opts.schemaPath = value
		case "--package":
			opts.pkg = value
		case "-p":
			name, val, found := strings.Cut(value, "=")
			if !found || name == "" {
				return opts, false
			}
			opts.params[name] = val
		}
	}
	if len(rest) != 1 {
		return opts, false
	}
	opts.path = rest[0]
	return opts, true
}

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "eval":
		opts, ok := parseArgs(args[1:], "-p")
		if !ok {
			return errors.New(usage)
		}
		result, err := evaluate(opts.path, opts.params)
		if err != nil {
			return err
		}
		return printJSON(stdout, result)
	case "check":
		opts, ok := parseArgs(args[1:], "--schema", "--package", "-p")
		if !ok || opts.schemaPath == "" {
			return errors.New(usage)
		}
		return check(opts, stdout)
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

func evaluate(path string, params map[string]string) (*eval.Result, error) {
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
	result, err := eval.Evaluate(file, eval.Options{Params: params})
	if err != nil {
		return nil, located(path, err)
	}
	return result, nil
}

func check(opts options, stdout io.Writer) error {
	schemaPath, path := opts.schemaPath, opts.path
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		return err
	}
	sch, err := schema.Load(data, opts.pkg)
	if err != nil {
		return fmt.Errorf("%s: %w", schemaPath, err)
	}
	result, err := evaluate(path, opts.params)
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
