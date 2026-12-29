package conformance

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/elaous/polymorph/fn/emit/typescript"
	"github.com/elaous/polymorph/fn/ir"
)

func init() { Register(typescriptRunner{}) }

//go:embed driver.ts.txt
var typescriptDriver string

type typescriptRunner struct{}

func (typescriptRunner) Language() string { return "typescript" }

func (typescriptRunner) Tools() []string { return []string{"tsc", "node"} }

// tsShape tells the driver how to decode and encode a type.
type tsShape struct {
	Kind   string     `json:"kind"`
	Key    *tsShape   `json:"key,omitempty"`
	Elem   *tsShape   `json:"elem,omitempty"`
	Fields []tsMember `json:"fields,omitempty"`
}

type tsMember struct {
	Name     string  `json:"name"`
	Type     tsShape `json:"type"`
	Optional bool    `json:"optional,omitempty"`
}

func typescriptShape(t ir.Type, names map[*ir.Field]string) tsShape {
	shape := tsShape{Kind: t.Kind.String()}
	switch t.Kind {
	case ir.List, ir.Set:
		elem := typescriptShape(*t.Elem, names)
		shape.Elem = &elem
	case ir.Map:
		key, elem := typescriptShape(*t.Key, names), typescriptShape(*t.Elem, names)
		shape.Key, shape.Elem = &key, &elem
	case ir.Record:
		for _, f := range t.Message.Fields {
			shape.Fields = append(shape.Fields, tsMember{names[f], typescriptShape(f.Type, names), f.Optional})
		}
	}
	return shape
}

func (typescriptRunner) Program(f *ir.File, generated map[string]string) (Program, error) {
	files := map[string]string{"package.json": `{"type": "module"}`, "polymorph_driver.ts": typescriptDriver}
	var module string
	for name, content := range generated {
		files[name] = content
		module = strings.TrimSuffix(path.Base(name), ".ts")
	}
	names, fields := typescript.Names(f)
	var table strings.Builder
	fmt.Fprintf(&table, "import * as generated from \"./%s.js\";\n\nexport const functions = [\n", module)
	for i, fn := range f.Functions {
		if !Tested(fn) {
			continue
		}
		var params []tsShape
		for _, p := range fn.Params {
			params = append(params, typescriptShape(p.Type, fields))
		}
		in, err := json.Marshal(params)
		if err != nil {
			return Program{}, err
		}
		result := fn.Result
		if fn.Stream {
			result = *fn.Result.Elem
		}
		out, err := json.Marshal(typescriptShape(result, fields))
		if err != nil {
			return Program{}, err
		}
		fmt.Fprintf(&table, "  { call: generated.%s as Function, params: %s, result: %s, stream: %t, copies: %t },\n",
			names[i], in, out, fn.Stream, copies(fn))
	}
	table.WriteString("];\n")
	files["polymorph_functions.ts"] = table.String()
	return Program{
		Files: files,
		Build: [][]string{{"tsc", "--strict", "--noUncheckedIndexedAccess", "--target", "ES2022", "--noUnusedLocals", "--module", "nodenext", "polymorph_driver.ts"}},
		Run:   []string{"node", "polymorph_driver.js"},
	}, nil
}
