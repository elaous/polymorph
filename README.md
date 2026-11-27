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

param stage = "dev"
env ENV_DOMAIN = "example.com"

cache sessions {
	provider = "aws"
	if stage == "prod" {
		size = "medium"
	} else {
		size = "small"
	}
}

for i, region in regions {
	blob_store "uploads-${i}" {
		provider = "aws"
		bucket   = "uploads-${i}.${ENV_DOMAIN}"
		region   = region
		options  = { id: uuid("uploads-${region}"), host: "${region}.${ENV_DOMAIN}" }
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
  A resource name MUST be unique across all kinds. A resource is a value: a later
  declaration refers to an earlier one by its name, `dns = api_dns`, or reads a field of it,
  `sessions.size`. A resource cannot be used before it is declared. To refer to a resource
  that a loop declares with a computed name, bind it where it is declared:
  `let d = dns "${site.name}_dns" { ... }`, then `dns = d`. After the loop, a resource it declared is
  also usable by its computed name, written as a bare name: `cert = web_cert`. A resource cannot be declared
  inside another resource. A variable (`let`, `const`, `param`, loop variable) cannot share a
  name with a resource, because a bare name would then be ambiguous.
- `for item in list`, `for i, item in list`, `for key, value in map` and `if` / `else if` /
  `else` work at the top level and inside resource bodies.
- Values are `bool`, `int`, `string`, lists, maps and resources. `res.name` and `res.kind` read a
  resource's declaration name and kind, and any other `res.field` reads a field it sets. Operators are `+ - * / %`,
  comparisons, `&&`, `||`, `!`. Strings support `${expr}`.
- `param name = default` declares a value polymorph needs while it runs. Give it a type
  (`param replicas int`, `string`, `int` or `bool`) when there is no default; a param
  without one MUST be set with `-p replicas=3`. A param is used by its name, and it works
  in conditions, loops and names. Params are declared at the top level.
- `env NAME = default` declares an environment variable that the *generated code* reads when
  it runs, and `env NAME` declares a required one. After the declaration `NAME` is used like
  any variable, alone or inside `${...}`: `"api.${ENV_DOMAIN}"`. Polymorph never reads the
  environment. The result keeps the reference (see below), and a generator turns it into
  `process.env.ENV_DOMAIN` in TypeScript or `os.Getenv("ENV_DOMAIN")` in Go. The default MUST
  be a string known now, such as a literal or a param. An env name cannot also be a `let`,
  `const`, `param`, loop variable or resource name, and `iota` is not allowed as one.

  Because the value does not exist yet, an env value can be joined into strings (`+`,
  `${...}`) and put in fields, lists and maps, but it cannot be used in a condition, a loop,
  a name, a map key, an index, arithmetic, a comparison or a function call, even when it
  sits inside a list or map that is compared or passed. Use a param for those. Map keys
  cannot start with `$`, which marks env values in the output.
- `param` and `env` followed by a name at the top level are declarations, so a resource kind
  cannot be called `param` or `env`. They are ordinary words everywhere else.
- Built-ins: `uuid`, `random_int`, `random_string`, `range`, `len`, `join`,
  `upper`, `lower`, `str`, `int`, `contains`. `len` counts characters, not bytes.
- Integer arithmetic that overflows is an error. Evaluation is limited to 2,000,000 steps,
  strings of 1 MiB, lists of 100,000 items and 10,000 resources; nesting is limited to 100
  levels.

Loops and conditions run when the file is evaluated, never later, so the output is a
fixed list of resources.

### Output

`polymorph eval` prints `project`, `env` (every declared variable and its default) and
`resources`. A field that holds an env value is written as `{"$env": "NAME", "default": "x"}`,
or as `{"$template": ["api.", {"$env": "ENV_DOMAIN"}]}` when it is joined with other text.
A resource used as a value is written as `{"$ref": "name"}`; `resources` lists each one in full.
`-p name=value` sets a param, and a name that no `param` declares is an error.

### Random values and uuids

`uuid(key)`, `random_int(key, lo, hi)` and `random_string(key, n)` are functions of the
project name and the key, so the same source always gives the same values and a plan
does not change between runs. Use a different key for each value you want to differ.

### Examples

`examples/shop.polymorph` and `examples/tranquilo.polymorph` pass `check`.
`examples/tranquilo.polymorph` is the setup of a real application (domains, certificates, CDNs,
a function router with scheduled routes). It uses `blob_store_web_site`, a bucket that uploads
a directory and sets CORS rules, for the application's site.

### Extensions

Sources use the `.polymorph` extension. The accepted list is `syntax.Extensions`.

## Checking against a schema

`polymorph check --schema <set> [--package <name>] [-p name=value] <file>` evaluates the file and compares every resource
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
- A string field with the `(cloudgear.v1.references) = "Dns"` option refers to a resource of
  that kind. The value MUST be the resource itself (`dns = api_dns`), not a string. A
  resource of another kind, a string, an env value or any other value is an error. The
  option also works on a `map<string, string>` field, where it applies to every value, and
  loading the schema fails when it names a message that is not a resource kind, including
  inside a shared message that fields of a kind use, such as a secret reference. Messages that
  fields reach are checked whatever package they are in.
- A field set from an env value MUST be a string field; other types are an error, because
  the value cannot be checked until the generated code runs.
- A message with the `(cloudgear.v1.extends) = "BlobStore"` option is a subtype of that kind: a
  reference field that accepts a `blob_store` also accepts it, through any chain of extends.
  The value is the message name as written in the schema (`BlobStore`), not the kind name.
  Loading fails when that message is not a resource kind among the loaded packages, when the
  chain loops, or when a message that has the option has no `name` field. Only top-level
  messages are kinds, so the option on a nested message has no effect. The subtype lists its
  own fields; the option does not copy the parent's.
- A field with the `(cloudgear.v1.required) = true` option MUST be set, whatever its type;
  `check` reports a missing one as `kind name: path is required`, for example
  `cert api_cert: dns is required` or `dns d: token.path is required`. Inside a nested message
  it applies only when that message is present. An env value, an empty string, an empty list or
  an empty map counts as set, a field with a `default_value` is never reported, a field in a
  `oneof` is ignored, and `name` is never reported because the declaration supplies it.
  A `oneof` is not enforced either: `check` accepts none of its fields and several of them, so
  `cdn` accepts no origin or both `bucket` and `router`; the generators MUST reject those.
- An enum field that is not `optional`, not in a `oneof` and has no `default_value` option is required.

`testdata/cloudgear.binpb` is the descriptor set of cloudgear's `proto/` directory, built
with `buf build --exclude-source-info -o cloudgear.binpb` in that repository. Rebuild it
when the schema changes.
