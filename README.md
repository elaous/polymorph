# polymorph

A small language for declaring cloud infrastructure in a way that does not depend on
the language your application is written in. A `.polymorph` file is evaluated to a flat
list of typed resources; generators turn that into code for each language.

This is the language core: lexer, parser and evaluator. Schema checking against the
cloudgear protobuf schema and the Go and TypeScript generators come next.

```
project "shop"

const (
	Micro = iota
	Small
)

let regions = ["eu-west-1", "us-east-1"]

cache sessions {
	if env("STAGE", "dev") == "prod" {
		size = "medium"
	} else {
		size = "small"
	}
}

for i, region in regions {
	blob "uploads-${i}" {
		region = region
		id     = uuid("uploads-${region}")
	}
}
```

```sh
go run ./cmd/polymorph eval examples/shop.polymorph
```

## Language

- Statements end at a newline or `;`. Comments start with `//`.
- `project "name"` is required. It MUST be declared at the top level, before the first resource.
- `let name = expr` binds a value in the current scope. `const` works the same, and a
  `const ( ... )` group supports `iota` and implicit repetition as in Go.
- `kind name { field = expr  block { ... } }` declares a resource. The name is a bare
  word or a string expression, so a loop names its resources with `"x-${i}"`.
  A resource name MUST be unique across all kinds, and later declarations can refer to
  an earlier one: `sessions.size`.
- `for item in list`, `for i, item in list`, `for key, value in map` and `if` / `else if` /
  `else` work at the top level and inside resource bodies.
- Values are `bool`, `int`, `string`, lists and maps. Operators are `+ - * / %`,
  comparisons, `&&`, `||`, `!`. Strings support `${expr}`.
- Built-ins: `env`, `uuid`, `random_int`, `random_string`, `range`, `len`, `join`,
  `upper`, `lower`, `str`, `int`, `contains`. `len` counts characters, not bytes.
- Integer arithmetic that overflows is an error. Evaluation is limited to 2,000,000 steps,
  strings of 1 MiB, lists of 100,000 items and 10,000 resources; nesting is limited to 100
  levels.

Loops and conditions run when the file is evaluated, never later, so the output is a
fixed list of resources.

### Random values and uuids

`uuid(key)`, `random_int(key, lo, hi)` and `random_string(key, n)` are functions of the
project name and the key, so the same source always gives the same values and a plan
does not change between runs. Use a different key for each value you want to differ.

### Extensions

Sources use the `.polymorph` extension. The accepted list is `syntax.Extensions`.
