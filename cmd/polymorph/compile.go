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

	fncompile "github.com/elaous/polymorph/fn/compile"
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
	if err != nil || flags.NArg() == 0 || *languages == "" || *out == "" {
		return errors.New(usage)
	}
	// Every language is emitted before the first file is written.
	files, err := fncompile.Files(flags.Args(), strings.Split(*languages, ",")...)
	if err != nil {
		return err
	}
	sources := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		path := filepath.Join(*out, filepath.FromSlash(name))
		for _, source := range flags.Args() {
			if sameFile(path, source) {
				return fmt.Errorf("--out would overwrite the source file %s", path)
			}
		}
		sources[path] = files[name]
	}
	for _, path := range slices.Sorted(maps.Keys(sources)) {
		if err := writeFile(path, sources[path]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, path)
	}
	return nil
}
