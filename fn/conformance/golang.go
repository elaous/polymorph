package conformance

import (
	_ "embed"
	"fmt"
	"path"
	"strings"

	"github.com/elaous/polymorph/fn/emit/golang"
	"github.com/elaous/polymorph/fn/ir"
)

func init() { Register(goRunner{}) }

//go:embed driver.go.txt
var goDriver string

type goRunner struct{}

func (goRunner) Language() string { return "go" }

func (goRunner) Tools() []string { return []string{"go"} }

func (goRunner) Program(f *ir.File, generated map[string]string) (Program, error) {
	files := map[string]string{"go.mod": "module driver\n\ngo 1.21\n", "main.go": goDriver}
	var pkg string
	for name, content := range generated {
		files[name] = content
		pkg = path.Dir(name)
	}
	names := golang.FunctionNames(f)
	var list strings.Builder
	fmt.Fprintf(&list, "package main\n\nimport generated \"driver/%s\"\n\nvar functions = []any{\n", pkg)
	for i, name := range names {
		if f.Functions[i].Private {
			continue
		}
		fmt.Fprintf(&list, "generated.%s,\n", name)
	}
	list.WriteString("}\n")
	files["functions.go"] = list.String()
	return Program{
		Files: files,
		Build: [][]string{{"go", "vet", "./..."}, {"go", "build", "-o", "run", "."}},
		Run:   []string{"./run"},
		Env:   []string{"GOFLAGS=-mod=mod", "GOWORK=off"},
	}, nil
}
