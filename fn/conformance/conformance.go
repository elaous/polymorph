// Package conformance compares generated code with cel-go.
// The driver protocol is in docs/functions.md.
package conformance

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

// Program is a driver ready to be written to an empty directory.
type Program struct {
	// Files includes the generated sources, keyed by slash-separated path.
	Files map[string]string
	// Build commands run once, in the directory, before Run.
	Build [][]string
	Run   []string
	// Also holds further builds of the driver, which must answer alike.
	Also map[string][]string
	// Env is added to the environment of every command.
	Env []string
}

// Runner builds the driver of one language. Register it from an init function.
type Runner interface {
	// Language is the name of the emitter.
	Language() string
	// Tools are the commands that must be on the path.
	Tools() []string
	// Program lists the public functions of f, in order.
	Program(f *ir.File, generated map[string]string) (Program, error)
}

var runners []Runner

func Register(r Runner) { runners = append(runners, r) }

func Runners() []Runner { return runners }

// Result of checking one file in one language.
type Result struct {
	Cases int
	// Succeeded counts each function's non-failing reference cases.
	Succeeded  map[string]int
	Mismatches []string
}

// Tested reports whether fn is run: private ones are tested through their
// callers, and nothing stands in for a host.
func Tested(fn *ir.Function) bool { return !fn.Private && fn.Host == nil }

// Check builds once and runs every case of the files in one process.
func Check(path string, runner Runner, seed uint64, dir string) (*Result, error) {
	return CheckFiles(context.Background(), []string{path}, runner, seed, dir)
}

// Unreached returns the private functions that no tested function calls.
func Unreached(f *ir.File) []*ir.Function {
	seen := map[*ir.Function]bool{}
	var visit func(*ir.Function)
	visit = func(fn *ir.Function) {
		if seen[fn] {
			return
		}
		seen[fn] = true
		ir.Walk(fn.All(), func(ir.Stmt) {}, func(e ir.Expr) {
			if c, ok := e.(*ir.FuncCall); ok {
				visit(c.Func)
			}
		})
	}
	for _, fn := range f.Functions {
		if Tested(fn) {
			visit(fn)
		}
	}
	var out []*ir.Function
	for _, fn := range f.Functions {
		if fn.Private && !seen[fn] {
			out = append(out, fn)
		}
	}
	return out
}

// CheckFiles checks files that compile together.
func CheckFiles(ctx context.Context, paths []string, runner Runner, seed uint64, dir string) (*Result, error) {
	loaded, err := load.Load(paths...)
	if err != nil {
		return nil, err
	}
	file, err := lower.File(loaded)
	if err != nil {
		return nil, err
	}
	generated, err := emit.Translate(runner.Language(), file)
	if err != nil {
		return nil, err
	}
	public := *file
	public.Functions = nil
	var index []int
	for i, fn := range file.Functions {
		if Tested(fn) {
			public.Functions = append(public.Functions, fn)
			index = append(index, i)
		}
	}
	program, err := runner.Program(file, generated)
	if err != nil {
		return nil, err
	}
	for name, content := range generated {
		if program.Files[name] != content {
			return nil, fmt.Errorf("the output %s has the name of a driver file; rename the .poly file", name)
		}
	}

	labels := labels(public.Functions)
	result := &Result{Succeeded: map[string]int{}}
	var input strings.Builder
	var cases []Case
	var expected []outcome
	var takes []int
	evaluating, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	references, err := references(evaluating, loaded)
	if err != nil {
		return nil, err
	}
	for _, label := range labels {
		result.Succeeded[label] = 0
	}
	drained := map[int]bool{}
	for _, c := range Cases(&public, seed) {
		fn := public.Functions[c.Function]
		tokens := []string{fmt.Sprint(c.Function)}
		for j, p := range fn.Params {
			tokens = encode(tokens, p.Type, c.Args[j])
		}
		want := references[index[c.Function]].eval(fn, c.Args)
		if err := halted(evaluating, "cel-go, in "+labels[c.Function]); err != nil {
			return nil, err
		}
		if !want.failed && want.broken == nil {
			result.Succeeded[labels[c.Function]]++
		}
		line := strings.Join(tokens, " ")
		most := []int{-1}
		if fn.Stream && !want.failed {
			// Taking only what precedes a failure shows laziness.
			if n := len(want.stream); want.broken != nil || n > 1 {
				most = append(most, n)
				if n > 1 {
					most = append(most, n/2)
				}
			}
			if !drained[c.Function] {
				most, drained[c.Function] = append(most, 0), true
			}
		}
		for _, m := range most {
			cases, expected, takes = append(cases, c), append(expected, want), append(takes, m)
			input.WriteString(line)
			if fn.Stream {
				fmt.Fprintf(&input, " %d", m)
			}
			input.WriteString("\n")
		}
	}
	result.Cases = len(cases)

	runs, err := execute(ctx, program, dir, input.String())
	if err != nil {
		var died *driverError
		if errors.As(err, &died) && died.answered < len(cases) {
			return nil, fmt.Errorf("%w\nafter %d of %d answers, in %s", err, died.answered, len(cases),
				labels[cases[died.answered].Function])
		}
		return nil, err
	}
	seen := map[string]bool{}
	for _, run := range runs {
		lines := strings.Split(strings.TrimSuffix(run.output, "\n"), "\n")
		if len(lines) != len(cases) {
			return nil, fmt.Errorf("the driver answered %d of %d cases", len(lines), len(cases))
		}
		for i, line := range lines {
			c := cases[i]
			fn := public.Functions[c.Function]
			problem := expected[i].compare(fn, takes[i], line)
			if problem == "" {
				continue
			}
			if run.name != "" {
				problem = run.name + " " + problem
			}
			mismatch := fmt.Sprintf("%s: %s\n  input: %.300s", labels[c.Function], problem, arguments(fn, c.Args))
			if !seen[mismatch] {
				seen[mismatch] = true
				result.Mismatches = append(result.Mismatches, mismatch)
			}
		}
	}
	return result, nil
}

// labels names each function, with its service when the name repeats.
func labels(functions []*ir.Function) []string {
	count := map[string]int{}
	for _, fn := range functions {
		count[fn.Name]++
	}
	out := make([]string, len(functions))
	for i, fn := range functions {
		out[i] = fn.Name
		if count[fn.Name] > 1 {
			out[i] = fn.Service + "." + fn.Name
		}
	}
	return out
}

// arguments shows the inputs of one case.
func arguments(fn *ir.Function, args []any) string {
	parts := make([]string, len(args))
	for i, v := range args {
		format := "%s=%v"
		if _, ok := v.(string); ok {
			format = "%s=%q"
		}
		parts[i] = fmt.Sprintf(format, fn.Params[i].Name, v)
	}
	return strings.Join(parts, ", ")
}

// copies reports a result whose maps and sets must be new ones.
func copies(fn *ir.Function) bool {
	container := func(t ir.Type) bool { return t.Kind == ir.Map || t.Kind == ir.Set }
	if m := fn.Result.Message; m != nil && m.Results {
		return slices.ContainsFunc(m.Fields, func(f *ir.Field) bool { return container(f.Type) })
	}
	return !fn.Stream && container(fn.Result)
}

// limit bounds cel-go and the toolchain of one language.
const limit = 5 * time.Minute

type driverRun struct{ name, output string }

// driverError is a driver that ran and then failed.
type driverError struct {
	answered int
	err      error
}

func (e *driverError) Error() string { return e.err.Error() }

// halted says why ctx ended, or returns nil.
func halted(ctx context.Context, what string) error {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("%s: timed out after %s", what, limit)
	case ctx.Err() != nil:
		return fmt.Errorf("%s: interrupted", what)
	}
	return nil
}

func execute(ctx context.Context, program Program, dir, input string) ([]driverRun, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	for name, content := range program.Files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return nil, err
		}
	}
	// Compilers leave their scratch files where the directory goes.
	scratch := filepath.Join(dir, "polymorph_tmp")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	run := func(args []string, stdin string, building bool) (string, error) {
		name := args[0]
		if strings.HasPrefix(name, "./") {
			name = filepath.Join(dir, name)
		}
		cmd := exec.CommandContext(ctx, name, args[1:]...)
		killTree(cmd)
		cmd.WaitDelay = 10 * time.Second
		cmd.Dir = dir
		cmd.Env = append(append(os.Environ(), "TMPDIR="+scratch), program.Env...)
		cmd.Stdin = strings.NewReader(stdin)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		command := strings.Join(args, " ")
		if err == nil {
			return stdout.String(), nil
		}
		if stop := halted(ctx, command); stop != nil {
			return "", stop
		}
		// Some compilers report on stdout; a driver answers there.
		if building {
			return "", fmt.Errorf("%s: %w\n%s%s", command, err, stdout.String(), stderr.String())
		}
		answered := strings.Count(stdout.String(), "\n")
		return "", &driverError{answered, fmt.Errorf("%s: %w\n%s", command, err, stderr.String())}
	}
	for _, step := range program.Build {
		if _, err := run(step, "", true); err != nil {
			return nil, err
		}
	}
	output, err := run(program.Run, input, false)
	if err != nil {
		return nil, err
	}
	name := ""
	if len(program.Also) > 0 {
		name = filepath.Base(program.Run[0]) + ":"
	}
	out := []driverRun{{name, output}}
	for _, other := range slices.Sorted(maps.Keys(program.Also)) {
		output, err := run(program.Also[other], input, false)
		if err != nil {
			return nil, err
		}
		out = append(out, driverRun{other + ":", output})
	}
	return out, nil
}
