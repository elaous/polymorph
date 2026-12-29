package conformance

import (
	_ "embed"
	"fmt"
	"path"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/emit/cpp"
	"github.com/elaous/polymorph/fn/ir"
)

func init() { Register(cppRunner{}) }

//go:embed driver.cc.txt
var cppDriver string

// Both compilers must build cleanly; CXXFLAGS adds options such as sanitizers.
const cppBuild = `flags="-std=c++20 -O2 -Wall -Wextra -Wconversion -Werror -ffp-contract=off $CXXFLAGS"
pids=
for compiler in g++ clang++; do
  $compiler $flags -I. main.cc %s -o run-$compiler &
  pids="$pids $!"
done
for pid in $pids; do
  wait $pid || exit 1
done
`

const cppRun = `cat >cases
for compiler in g++ clang++; do
  ./run-$compiler <cases >$compiler.out || exit 1
done
cmp g++.out clang++.out >&2 || exit 1
cat g++.out
`

type cppRunner struct{}

func (cppRunner) Language() string { return "cpp" }

func (cppRunner) Tools() []string { return []string{"g++", "clang++", "sh"} }

func (cppRunner) Program(f *ir.File, generated map[string]string) (Program, error) {
	files := map[string]string{"driver.h": cppDriver, "run.sh": cppRun}
	var header, source string
	for name, content := range generated {
		files[name] = content
		switch path.Ext(name) {
		case ".h":
			header = name
		case ".cc":
			source = name
		}
	}
	names := cpp.Declared(f)
	scope := ""
	if names.Namespace != "" {
		scope = names.Namespace + "::"
	}
	var main strings.Builder
	fmt.Fprintf(&main, "#include \"driver.h\"\n#include \"%s\"\n\n", header)
	if names.Namespace != "" {
		fmt.Fprintf(&main, "namespace %s {\n", names.Namespace)
	}
	for _, m := range f.Messages {
		if m.Results && emit.Alias(f.Messages, m) != m {
			continue
		}
		fmt.Fprintf(&main, "template <typename Visit>\nvoid PolymorphFields(%s& record, Visit visit) {\n", names.Types[m])
		for _, field := range m.Fields {
			fmt.Fprintf(&main, "  visit(record.%s);\n", names.Fields[field])
		}
		main.WriteString("}\n")
	}
	for i, name := range names.Functions {
		if pointer := names.Pointers[i]; pointer != "" && !f.Functions[i].Private {
			fmt.Fprintf(&main, "inline constexpr auto polymorph_%s =\n    static_cast<%s>(&%s);\n", name, pointer, name)
		}
	}
	if names.Namespace != "" {
		main.WriteString("}\n")
	}
	main.WriteString("\nstd::string driver::Message(const std::exception& error) {\n")
	if cpp.UsesRequirementError(f) {
		fmt.Fprintf(&main, "  if (auto* failed = dynamic_cast<const %sRequirementError*>(&error)) {\n", scope)
		main.WriteString("    return failed->message();\n  }\n")
	}
	main.WriteString("  return error.what();\n}\n")
	main.WriteString("\nint main() {\n  static constexpr driver::Handler functions[] = {\n")
	for i, name := range names.Functions {
		if f.Functions[i].Private {
			continue
		}
		if f.Functions[i].Stream {
			fmt.Fprintf(&main, "      [](std::istream& in) { return driver::Read(%spolymorph_%s, in); },\n", scope, name)
			continue
		}
		fmt.Fprintf(&main, "      [](std::istream& in) { return driver::Call(&%s%s, in); },\n", scope, name)
	}
	main.WriteString("  };\n  return driver::Run(functions);\n}\n")
	files["main.cc"] = main.String()
	files["build.sh"] = fmt.Sprintf(cppBuild, source)
	return Program{Files: files, Build: [][]string{{"sh", "build.sh"}}, Run: []string{"sh", "run.sh"}}, nil
}
