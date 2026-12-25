package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	_ "github.com/elaous/polymorph/fn/emit/cpp"
	_ "github.com/elaous/polymorph/fn/emit/csharp"
	_ "github.com/elaous/polymorph/fn/emit/golang"
	_ "github.com/elaous/polymorph/fn/emit/python"
	_ "github.com/elaous/polymorph/fn/emit/rust"
	_ "github.com/elaous/polymorph/fn/emit/typescript"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

func compile(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("compile", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	languages := flags.String("lang", "", "")
	out := flags.String("out", "", "")
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return printUsage(stdout)
	}
	if err != nil || flags.NArg() != 1 || *languages == "" || *out == "" {
		return errors.New(usage)
	}
	loaded, err := load.Load(flags.Arg(0))
	if err != nil {
		return err
	}
	file, err := lower.File(loaded)
	if err != nil {
		return err
	}
	// Every language is emitted before the first file is written.
	sources := map[string]string{}
	for _, language := range strings.Split(*languages, ",") {
		emitter, ok := emit.Lookup(language)
		if !ok {
			return fmt.Errorf("unknown language %q; choose from %s", language, strings.Join(emit.Languages(), ", "))
		}
		files, err := emitter.Emit(file)
		if err != nil {
			return fmt.Errorf("%s: %w", language, err)
		}
		for name, source := range files {
			path := filepath.Join(*out, language, filepath.FromSlash(name))
			if _, taken := sources[path]; taken {
				return fmt.Errorf("two outputs would write %s", path)
			}
			if sameFile(path, flags.Arg(0)) {
				return fmt.Errorf("--out would overwrite the source file %s", path)
			}
			sources[path] = source
		}
	}
	for _, path := range slices.Sorted(maps.Keys(sources)) {
		if err := writeFile(path, sources[path]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, path)
	}
	return nil
}
