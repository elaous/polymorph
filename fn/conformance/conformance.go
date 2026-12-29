// Package conformance compares generated code with cel-go.
// The driver protocol is in docs/functions.md.
package conformance

import (
	"bytes"
	"context"
	"fmt"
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
	return CheckFiles([]string{path}, runner, seed, dir)
}

// CheckFiles checks files that compile together.
func CheckFiles(paths []string, runner Runner, seed uint64, dir string) (*Result, error) {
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

	result := &Result{Succeeded: map[string]int{}}
	var input strings.Builder
	var cases []Case
	var expected []outcome
	var takes []int
	references, err := references(loaded)
	if err != nil {
		return nil, err
	}
	for _, fn := range public.Functions {
		result.Succeeded[fn.Name] = 0
	}
	stopped := map[int]bool{}
	for _, c := range Cases(&public, seed) {
		fn := public.Functions[c.Function]
		tokens := []string{fmt.Sprint(c.Function)}
		for j, p := range fn.Params {
			tokens = encode(tokens, p.Type, c.Args[j])
		}
		want := references[index[c.Function]].eval(fn, c.Args)
		if !want.failed && want.broken == nil {
			result.Succeeded[fn.Name]++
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
			if !stopped[c.Function] {
				most, stopped[c.Function] = append(most, 0), true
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

	output, err := execute(program, dir, input.String())
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	if len(lines) != len(cases) {
		return nil, fmt.Errorf("the driver answered %d of %d cases", len(lines), len(cases))
	}
	for i, line := range lines {
		c := cases[i]
		fn := public.Functions[c.Function]
		if problem := expected[i].compare(fn, takes[i], line); problem != "" {
			sent := strings.SplitN(input.String(), "\n", i+2)[i]
			result.Mismatches = append(result.Mismatches, fmt.Sprintf("%s: %s\n  input: %.300s", fn.Name, problem, sent))
		}
	}
	return result, nil
}

// copies reports a result whose maps and sets must be new ones.
func copies(fn *ir.Function) bool {
	container := func(t ir.Type) bool { return t.Kind == ir.Map || t.Kind == ir.Set }
	if m := fn.Result.Message; m != nil && m.Results {
		return slices.ContainsFunc(m.Fields, func(f *ir.Field) bool { return container(f.Type) })
	}
	return !fn.Stream && container(fn.Result)
}

func execute(program Program, dir, input string) (string, error) {
	for name, content := range program.Files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return "", err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	run := func(args []string, stdin string) (string, error) {
		name := args[0]
		if strings.HasPrefix(name, "./") {
			name = filepath.Join(dir, name)
		}
		cmd := exec.CommandContext(ctx, name, args[1:]...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), program.Env...)
		cmd.Stdin = strings.NewReader(stdin)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			return "", fmt.Errorf("%s: %w\n%s%s", strings.Join(args, " "), err, stdout.String(), stderr.String())
		}
		return stdout.String(), nil
	}
	for _, step := range program.Build {
		if _, err := run(step, ""); err != nil {
			return "", err
		}
	}
	return run(program.Run, input)
}
