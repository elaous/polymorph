package conformance

import (
	_ "embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/emit/rust"
	"github.com/elaous/polymorph/fn/ir"
)

func init() { Register(rustRunner{}) }

//go:embed driver.rs.txt
var rustDriver string

type rustRunner struct{}

func (rustRunner) Language() string { return "rust" }

func (rustRunner) Tools() []string { return []string{"rustc"} }

func (rustRunner) Program(f *ir.File, generated map[string]string) (Program, error) {
	names := rust.NamesOf(f)
	files := map[string]string{}
	for name, content := range generated {
		files[name] = content
	}
	var main strings.Builder
	fmt.Fprintf(&main, "#[path = \"%s.rs\"]\n#[allow(dead_code)]\nmod generated;\n\n", names.Module)
	main.WriteString(rustDriver)
	arities := map[int]bool{}
	for _, m := range f.Messages {
		if m.Results {
			arities[len(m.Fields)] = true
			continue
		}
		kind := "generated::" + names.Types[m]
		fmt.Fprintf(&main, "\nimpl Token for %s {\n    fn decode(_tokens: &mut Tokens) -> Self {\n        %s {\n", kind, kind)
		for _, field := range m.Fields {
			fmt.Fprintf(&main, "            %s: Token::decode(_tokens),\n", names.Fields[field])
		}
		main.WriteString("        }\n    }\n    fn encode(&self, _out: &mut String) {\n")
		for _, field := range m.Fields {
			fmt.Fprintf(&main, "        self.%s.encode(_out);\n", names.Fields[field])
		}
		main.WriteString("    }\n}\n")
	}
	main.WriteString("\ntuples!(")
	for _, n := range slices.Sorted(maps.Keys(arities)) {
		main.WriteString("(")
		for i := range n {
			if i > 0 {
				main.WriteString(", ")
			}
			fmt.Fprintf(&main, "T%d %d", i, i)
		}
		main.WriteString(")")
	}
	main.WriteString(");\n")
	main.WriteString("\nfn call(index: usize, tokens: &mut Tokens) -> String {\n    match index {\n")
	public := 0
	for i, fn := range f.Functions {
		if !Tested(fn) {
			continue
		}
		fmt.Fprintf(&main, "        %d => {\n", public)
		public++
		args := make([]string, len(fn.Params))
		for j, p := range fn.Params {
			fmt.Fprintf(&main, "            let p%d: %s = Token::decode(tokens);\n", j, rustType(names, p.Type))
			args[j] = fmt.Sprintf("p%d", j)
			switch p.Type.Kind {
			case ir.String, ir.Bytes, ir.List, ir.Map, ir.Set, ir.Record:
				args[j] = "&" + args[j]
			}
		}
		answer := "answer"
		if fn.Fails {
			answer = "fallible"
		}
		if fn.Stream {
			read := "values"
			if fn.ItemsFail {
				read = "results"
			}
			fmt.Fprintf(&main, "            let most: i64 = Token::decode(tokens);\n")
			result := fmt.Sprintf("generated::%s(%s)", names.Functions[i], strings.Join(args, ", "))
			if fn.Fails {
				fmt.Fprintf(&main, "            let answer = match %s {\n                Ok(items) => %s(items, most),\n", result, read)
				main.WriteString("                Err(error) => failure(error),\n            };\n            answer\n        }\n")
				continue
			}
			fmt.Fprintf(&main, "            %s(%s, most)\n        }\n", read, result)
			continue
		}
		fmt.Fprintf(&main, "            %s(generated::%s(%s))\n        }\n", answer, names.Functions[i], strings.Join(args, ", "))
	}
	main.WriteString("        _ => panic!(\"unknown function\"),\n    }\n}\n")
	files["polymorph_main.rs"] = main.String()
	return Program{
		Files: files,
		// Overflow checks stay on, so a wrong proof panics.
		Build: [][]string{{"rustc", "--edition", "2021", "-D", "warnings", "-C", "debuginfo=0", "-C", "debug-assertions=on", "-o", "run", "polymorph_main.rs"}},
		Run:   []string{"./run"},
	}, nil
}

func rustType(names rust.Names, t ir.Type) string {
	switch t.Kind {
	case ir.String:
		return "String"
	case ir.Bytes:
		return "Vec<u8>"
	case ir.List:
		return "Vec<" + rustType(names, *t.Elem) + ">"
	case ir.Map:
		return "std::collections::BTreeMap<" + rustType(names, *t.Key) + ", " + rustType(names, *t.Elem) + ">"
	case ir.Set:
		return "std::collections::BTreeSet<" + rustType(names, *t.Elem) + ">"
	case ir.Record:
		return "generated::" + names.Types[t.Message]
	case ir.Int8, ir.Int16, ir.Int32, ir.Int64:
		return fmt.Sprintf("i%d", t.Kind.Bits())
	case ir.Uint8, ir.Uint16, ir.Uint32, ir.Uint64:
		return fmt.Sprintf("u%d", t.Kind.Bits())
	case ir.Float32, ir.Float64:
		return fmt.Sprintf("f%d", t.Kind.Bits())
	}
	return t.Kind.String()
}
