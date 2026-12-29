package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/elaous/polymorph/fn/conformance"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

// shown limits the mismatches printed for one language.
const shown = 10

func verify(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	languages := flags.String("lang", "", "")
	seed := flags.Uint64("seed", 1, "")
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return printUsage(stdout)
	}
	if err != nil || flags.NArg() == 0 || *languages == "" {
		return errors.New(usage)
	}
	runners, err := runnersFor(strings.Split(*languages, ","))
	if err != nil {
		return err
	}
	loaded, err := load.Load(flags.Args()...)
	if err != nil {
		return err
	}
	file, err := lower.File(loaded)
	if err != nil {
		return err
	}
	tested := 0
	for _, fn := range file.Functions {
		if conformance.Tested(fn) {
			tested++
		} else if !fn.Private {
			fmt.Fprintf(stdout, "skipped %s: it needs a host\n", fn.Name)
		}
	}
	if tested == 0 {
		return errors.New("no function to verify")
	}
	// An interrupt stops the compilers and removes their directory.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var failed []string
	for _, runner := range runners {
		ok, err := verifyIn(ctx, runner, flags.Args(), *seed, stdout)
		if err != nil {
			return fmt.Errorf("%s: %w", runner.Language(), err)
		}
		if !ok {
			failed = append(failed, runner.Language())
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("differs from cel-go in %s", strings.Join(failed, ", "))
	}
	return nil
}

// runnersFor finds the runner and the tools of each language.
func runnersFor(languages []string) ([]conformance.Runner, error) {
	var out []conformance.Runner
	seen := map[string]bool{}
	for _, language := range languages {
		if seen[language] {
			return nil, fmt.Errorf("language %q is named twice", language)
		}
		seen[language] = true
		all := conformance.Runners()
		i := slices.IndexFunc(all, func(r conformance.Runner) bool { return r.Language() == language })
		if i < 0 {
			return nil, fmt.Errorf("unknown language %q", language)
		}
		for _, tool := range all[i].Tools() {
			if _, err := exec.LookPath(tool); err != nil {
				return nil, fmt.Errorf("%s: %s is not on the path", language, tool)
			}
		}
		out = append(out, all[i])
	}
	return out, nil
}

func verifyIn(ctx context.Context, runner conformance.Runner, paths []string, seed uint64, stdout io.Writer) (bool, error) {
	dir, err := os.MkdirTemp("", "polymorph-verify-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	result, err := conformance.CheckFiles(ctx, paths, runner, seed, dir)
	if err != nil {
		return false, err
	}
	language := runner.Language()
	if result.Note != "" {
		fmt.Fprintf(stdout, "%s: %s\n", language, result.Note)
	}
	for _, name := range result.Skipped {
		fmt.Fprintf(stdout, "%s: skipped %s: no checked function calls it\n", language, name)
	}
	for _, name := range slices.Sorted(maps.Keys(result.Succeeded)) {
		if result.Succeeded[name] == 0 {
			fmt.Fprintf(stdout, "%s: no input of %s succeeded, so only its failures were checked\n", language, name)
		}
	}
	if len(result.Mismatches) == 0 {
		fmt.Fprintf(stdout, "%s: %d cases match\n", language, result.Cases)
		return true, nil
	}
	for _, m := range result.Mismatches[:min(len(result.Mismatches), shown)] {
		fmt.Fprintf(stdout, "%s: %s\n", language, m)
	}
	fmt.Fprintf(stdout, "%s: %d of %d cases differ\n", language, len(result.Mismatches), result.Cases)
	return false, nil
}
