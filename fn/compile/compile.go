// Package compile turns the portable functions of .poly or .proto into source.
package compile

import (
	"fmt"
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

// File returns sources keyed by slash path, "<language>/...".
func File(path string, languages ...string) (map[string]string, error) {
	return Files([]string{path}, languages...)
}

// Files compiles files of one package into one output per language.
func Files(paths []string, languages ...string) (map[string]string, error) {
	loaded, err := load.Load(paths...)
	if err != nil {
		return nil, err
	}
	file, err := lower.File(loaded)
	if err != nil {
		return nil, err
	}
	sources := map[string]string{}
	for _, language := range languages {
		emitter, ok := emit.Lookup(language)
		if !ok {
			return nil, fmt.Errorf("unknown language %q; choose from %s", language, strings.Join(emit.Languages(), ", "))
		}
		files, err := emitter.Emit(file)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", language, err)
		}
		for name, source := range files {
			key := language + "/" + name
			if _, taken := sources[key]; taken {
				return nil, fmt.Errorf("two outputs would write %s", key)
			}
			sources[key] = source
		}
	}
	return sources, nil
}
