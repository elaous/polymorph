package conformance

import (
	_ "embed"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/emit/python"
	"github.com/elaous/polymorph/fn/ir"
)

func init() { Register(pythonRunner{}) }

//go:embed driver.py.txt
var pythonDriver string

type pythonRunner struct{}

// NumPy 1 widens where NumPy 2 wraps.
const numpy2 = `import sys, numpy; sys.exit(int(numpy.__version__.split(".")[0]) < 2)`

func (pythonRunner) Language() string { return "python" }

func (pythonRunner) Tools() []string { return []string{"python3"} }

func (pythonRunner) Program(f *ir.File, generated map[string]string) (Program, error) {
	files := map[string]string{"polymorph_driver.py": pythonDriver}
	compile := []string{"python3", "-W", "error", "-m", "py_compile", "polymorph_driver.py", "polymorph_functions.py"}
	for name, content := range generated {
		files[name] = content
		compile = append(compile, name)
	}

	classes := python.ClassNames(f)
	var describe func(t ir.Type) string
	describe = func(t ir.Type) string {
		switch t.Kind {
		case ir.List:
			return fmt.Sprintf("[%s]", describe(*t.Elem))
		case ir.Set:
			return fmt.Sprintf(`{"set": %s}`, describe(*t.Elem))
		case ir.Map:
			return fmt.Sprintf(`{"map": (%s, %s)}`, describe(*t.Key), describe(*t.Elem))
		case ir.Record:
			var fields strings.Builder
			for _, field := range t.Message.Fields {
				shape := describe(field.Type)
				if field.Optional {
					shape = fmt.Sprintf(`{"optional": %s}`, shape)
				}
				fields.WriteString(shape + ", ")
			}
			return fmt.Sprintf("(generated.%s, (%s))", classes[t.Message], fields.String())
		}
		return fmt.Sprintf("%q", t.Kind.String())
	}

	var list strings.Builder
	fmt.Fprintf(&list, "import %s as generated\n\nfunctions = [\n",
		strings.ReplaceAll(python.ModulePath(f), "/", "."))
	for i, name := range python.FunctionNames(f) {
		fn := f.Functions[i]
		if !Tested(fn) {
			continue
		}
		var params strings.Builder
		for _, p := range fn.Params {
			params.WriteString(describe(p.Type) + ", ")
		}
		result, stream := fn.Result, "False"
		if fn.Stream {
			result, stream = *fn.Result.Elem, "True"
		}
		fmt.Fprintf(&list, "    (generated.%s, (%s), %s, %s),\n", name, params.String(), describe(result), stream)
	}
	list.WriteString("]\n")
	files["polymorph_functions.py"] = list.String()
	program := Program{Files: files, Build: [][]string{compile}, Run: []string{"python3", "polymorph_driver.py"}}
	// A block gets list items and fields as the caller passed them.
	if slices.ContainsFunc(f.Functions, func(fn *ir.Function) bool { _, ok := fn.Natives["python"]; return ok }) {
		if exec.Command("python3", "-c", numpy2).Run() == nil {
			program.Also = map[string][]string{"with NumPy inputs": {"python3", "polymorph_driver.py", "numpy"}}
		} else {
			program.Note = "NumPy 2 is not installed, so no block was given NumPy inputs"
		}
	}
	return program, nil
}
