# polymorph

A small language for declaring cloud infrastructure in a way that does not depend on
the language your application is written in. A `.polymorph` file is evaluated to a flat
list of typed resources; generators turn that into code for each language.

The language core is a lexer, parser and evaluator. `polymorph check` then checks the
resources against a protobuf schema, and the Go and TypeScript generators come next.

```
project "shop"

const (
	Micro = iota
	Small
)

let regions = ["eu-west-1", "us-east-1"]

cache sessions {
	provider = "aws"
	if env("STAGE", "dev") == "prod" {
		size = "medium"
	} else {
		size = "small"
	}
}

for i, region in regions {
	blob_store "uploads-${i}" {
		provider = "aws"
		region   = region
		options  = { id: uuid("uploads-${region}") }
	}
}
```

```sh
go run ./cmd/polymorph eval examples/shop.polymorph
go run ./cmd/polymorph check --schema testdata/cloudgear.binpb examples/shop.polymorph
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
- `env.NAME` reads an environment variable and is an error when it is not set, so a
  missing value fails at evaluation; `env("NAME", default)` gives it a default. Both work
  inside `${...}`: `"api.${env.ENV_DOMAIN}"`.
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

## Checking against a schema

`polymorph check --schema <set> [--package <name>] <file>` evaluates the file and compares every resource
with a protobuf descriptor set, for example the output of `buf build -o schema.binpb`.
It reports every problem with its line and column, not only the first.

- A top-level message with a string field called `name` is a resource kind. Only messages
  in the `--package` package (default `cloudgear`) and below it count, so a descriptor set
  built with its imports does not add dependency messages. Two messages with the same kind
  name make loading fail. The kind is the message name in snake case, where a run of capitals
  stays together: `BlobStore` is `blob_store` and `HTTPServer` is `httpserver`. A kind that is not in
  the schema is an error. The declaration name fills `name`, so a file MUST NOT set it.
- A field that is not in the message is an error and the message lists the valid ones.
- Types are checked: `string`, `bool`, integers (with their ranges), enums, repeated
  fields as lists, `map<string, ...>` as maps and nested messages as blocks or maps.
  Other types (floats, bytes, maps with other key types) are errors when set.
- An enum field is written as a string. Its spellings come from the `(cloudgear.v1.name)`
  option on each enum value, or the lowercase value name when there is none.
- An enum field that is not `optional`, not in a `oneof` and has no `default_value` option is required.

`testdata/cloudgear.binpb` is the descriptor set of cloudgear's `proto/` directory, built
with `buf build --exclude-source-info -o cloudgear.binpb` in that repository. Rebuild it
when the schema changes.
