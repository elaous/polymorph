# polymorph

A small language for declaring cloud infrastructure in a way that does not depend on
the language your application is written in. A `.polymorph` file is evaluated to a flat
list of typed resources; generators turn that into code for each language.

The language core is a lexer, parser and evaluator. `polymorph check` then checks the
resources against a protobuf schema, `polymorph gen ts` writes a `setup.ts` for cloudgear, and `polymorph gen go` writes a Go package
of typed values.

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
		options  = { id: uuid("uploads-${region}"), host: "${region}.example.com" }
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

### CEL expressions

`cel("expression")` evaluates a [Common Expression Language](https://cel.dev) expression and returns its
value, so a condition can be written the way a policy is.

```
param stage = "prod"
let regions = ["eu-west-1", "us-east-1", "eu-central-1"]

if cel("stage == 'prod' && regions.filter(r, r.startsWith('eu')).size() >= 2") {
	cache sessions {
		provider = "aws"
		size     = "medium"
	}
}
```

- The argument is a string known when polymorph runs, at most 4,096 characters. It may be built with
  `+` and `${...}` from params and other values, but not from an `env` value.
- Each name the expression uses is bound to the value polymorph has under that name: params,
  `let` and `const` values, loop variables, `iota`, and resources. Only the names the expression
  refers to are handed over, and at most 1,000,000 items of them. A resource reads as a map with its
  `name`, `kind` and fields, and a reference inside it is the referenced resource's name. A name that
  is a CEL keyword (`in`, `as`, `if`, ...) cannot be used inside an expression.
- An `env` variable, or a value that contains one, is only known where the generated code runs, so
  `cel` refuses it with an error that names it. A field of a resource that holds an `env` value is
  there, so `has(res.field)` works, but reading its value is that same error.
- The result is a bool, int, string, list or map. A map's keys must be strings and are sorted, so the
  output does not change between runs. A double, null, bytes, timestamp or duration has no
  polymorph value and is an error.
- The standard CEL library and its string extensions (`lowerAscii`, `split`, `format`, ...) are
  available, except `timestamp`: a timestamp's fields depend on the host's time zone, and polymorph
  output must not. Durations work. Nothing reads the clock, the environment or a file, and nothing is
  random, so the same source gives the same resources.
- An expression may cost at most 1,000,000 (the error says so) and nest 32 levels. Each call counts 10
  steps against the evaluator's limit of 2,000,000, a compile counts 200 more, and every ten items
  handed over count one, so a loop that calls `cel` on a large value many times ends with the usual
  "needs more than ... steps" error. A compiled expression is reused when the same text is
  evaluated again with the same names. The result follows the same size limits as other values.
- Errors point at the `cel` call, with the position inside the expression for a syntax or type error
  (`2:9: cel: expression 1:4: ...`); a runtime error (division by zero, a missing key) carries CEL's
  message.
- `cel` is a built-in name, so a param, variable or resource cannot be called `cel`.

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
- A field of type `google.protobuf.Struct` takes a map of any depth made of strings, ints, bools, lists
  and maps. A resource inside it is a problem (`policy p: document.X cannot hold resource`). The Go
  generator writes it as `map[string]any` with ints as `int64`. A field of type `google.protobuf.Value`
  or `ListValue` is reported, since only `Struct` is supported, and the Go generator does not support a
  map whose values are messages.

`testdata/cloudgear.binpb` is the descriptor set of cloudgear's `proto/` directory, built
with `buf build --exclude-source-info -o cloudgear.binpb` in that repository. Rebuild it
when the schema changes.

## The TypeScript generator

`polymorph gen ts --schema <set> [--package <name>] [-p name=value] [--out <file>] <file>` checks the
file against the schema and writes a `setup.ts` that declares the resources with the cloudgear
classes. Nothing is written when `check` finds a problem. Without `--out` it prints the code.

```sh
go run ./cmd/polymorph gen ts --schema testdata/cloudgear.binpb --out setup.ts examples/tranquilo.polymorph
```

- Each resource becomes an `export const` named after it (a character that is not valid in an
  identifier becomes `_`, and a name that is taken, reserved or the name of an imported class gets a
  trailing `_`), in the order
  the file declares them. A reference to a resource is its constant.
- `env NAME = default` becomes `process.env.NAME ?? "default"`, and `env NAME` becomes
  `process.env.NAME!`. Inside a string it is a template literal, so `"api.${DOMAIN}"` becomes
  `` `api.${process.env.DOMAIN ?? "example.com"}` ``. Params are already values by then.
- Field names become camelCase (`max_age_seconds` is `maxAgeSeconds`). The keys of a map field,
  such as `options` or `query`, stay as written.
- Cloudgear reads some places as literals, so the generator rejects an `env` value there: every map
  (`options`, `function_options`, `query`, `renamed`), a route's `path`, `handler`, `name` and
  `include`, and `optional_env`. Strings, `region`, `domain`, bucket names, CORS origins and
  `files.dir` may use `env`. An empty list is left out.
- The generator rejects what the schema cannot: a `cdn` without exactly one of `bucket` and
  `router`, a `cdn` that sets both `web_acl` and `web_acl_arn`, and a secret binding that gives
  none of `names`, `renamed` and `all` or combines `all` with the others.
- A `network` block of a `cache` or a `function_router` becomes a `Network` declared just before it,
  named `<resource>_network`; `vpc = "default"` leaves the VPC out. A `dns` token is
  `store.path("/path")("SECRET")`. A route's `secrets` become its `env` option, and a router's
  `secrets` become the router's. A route's `schedule` entries are written with the `cron` tag.
- A route becomes `router.url(method, path, handler, options)` after the router's declaration.
  `response = "helper"` is `response` and `"vercel"` is `VercelResponse`. The handler path is
  written as it is, so it stays relative to the generated file.
- `blob_store` and `blob_store_web_site` get the provider's URI scheme (`s3://`, `gs://`, `az://`).
- `event_bus name` is `new EventBus("aws", { name })`, or `new EventBus("aws")` for the bus called
  `default`. `policy name { document = {...} }` is `new Policy("aws", { name, document })`, with the
  document written as an object literal. A route's `on` entries are `bus.event("type")`, or
  `bus.event({ type, source })` with a source, and `policies` (on a route or the router) is a list
  of the policy constants. Cloudgear reads documents and triggers as literals, so `env` is refused
  in them.
  The generator also applies cloudgear's own rules so that a mistake shows up here and not in
  `cloudgear generate`: a policy name of 1 to 128 letters, digits and `+ = , . @ _ -` that does not
  start with `cloudgear`, a document with `Version` `2012-10-17` and a statement, a bus name of
  letters, digits, `.`, `_` and `-`, and event types and sources of letters, digits, spaces and
  `. _ : / -` (a source MUST NOT start with `aws.`). `check` does not know these rules, and the key
  `__proto__` cannot be written in a document or map.
- The project name is not part of the setup. The second line of the output repeats it, and
  cloudgear needs `--project <name>` (or a directory of that name) to prefix the physical names.
- `--out` is written in one step, creates its directory, and must not be the source file.

`testdata/tranquilo.setup.ts` and `testdata/platform.setup.ts` are the generated files for
`examples/tranquilo.polymorph` and `testdata/platform.polymorph`; a test compares them with the
generator's output (`UPDATE_GOLDEN=1 go test ./gen/...` rewrites them). cloudgear keeps copies in
`tests/fixtures/polymorph/` and checks that its analyzer reads them and that they type-check.
Copy them over when they change.

## The Go generator

`polymorph gen go --schema <set> [--package <name>] [--go-package <name>] [-p name=value] [--out <file>] <file>`
checks the file and writes one Go source file (package `setup` unless `--go-package` says otherwise).
cloudgear has no Go runtime, so this is a typed view of the setup, not a deployer: the structs and
references your Go code reads, with the environment variables read when the program asks.

```sh
go run ./cmd/polymorph gen go --schema testdata/cloudgear.binpb --out setup/setup.go examples/tranquilo.polymorph
```

```go
s, err := setup.Load()          // reads the env variables the file declares
s.WebBucket.Bucket              // "web.tranquilo.art", or whatever ENV_DOMAIN says
s.WebCdn.Cert == s.WebCert      // a reference is a pointer to the resource
```

- Each kind a resource uses, and what it reaches, becomes a struct (a nested message is named after its
  parents, such as `FunctionRouterRoute`; a name that clashes with another gets a trailing `_`), and each enum becomes a string type with a constant for every value
  (`RouteMethodAny` is `"*"`, `PriceClass100` is `"PriceClass_100"`). Fields are the schema's field
  names in PascalCase. A field the file does not set keeps Go's zero value, so `public = false` and
  an unset `public` look the same.
- `Setup` has a field for each resource, named after it in PascalCase (`web_cdn` is `WebCdn`; a clash
  or a name that is not an identifier gets a trailing `_` or a leading `R`). Resource structs also
  carry their declared name in `Name`.
- A subtype embeds its parent: `BlobStoreWebSite` holds a `BlobStore`, and a field that refers to a
  `BlobStore` is given `&s.WebBucket.BlobStore`.
- `env NAME = default` is `os.Getenv` with the default, and `env NAME` without one makes `Load` return
  an error that lists every required variable that is not set. An empty variable counts as unset.
- Unlike the TypeScript generator, a string value may use `env` anywhere the schema allows a string:
  Go has no literal-only places, so `optional_env`, route paths and map values accept it. An empty
  variable counts as unset here, while the TypeScript `??` keeps an empty string. The generator
  rejects the same things the TypeScript one does (a `cdn` without exactly one origin, `web_acl`
  with `web_acl_arn`, a secret binding that binds nothing). The generated file needs Go 1.21 or
  newer, is gofmt-formatted and carries the `Code generated ... DO NOT EDIT.` line. `--out` creates
  the directory, and the package name cannot be `_` or `main`.

The golden files `testdata/*.setup.go` are the output for the examples; a test compares them with
the generator's output (`UPDATE_GOLDEN=1 go test ./gen/...` rewrites them), writes each into a
temporary module, and runs `go vet` and a `Load()` test on it.

## The Python generator

`polymorph gen py --schema <set> [--package <name>] [-p name=value] [--out <file>] <file>` checks the file against the
schema and writes a Python module of typed values, the counterpart of the Go generator. It imports nothing from
cloudgear and has no behavior beyond reading the `env` variables.

```sh
go run ./cmd/polymorph gen py --schema testdata/cloudgear.binpb --out setup.py examples/tranquilo.polymorph
```

```python
import setup

s = setup.load()                 # reads the env variables the file declares; RuntimeError if one is missing
s.web_bucket.bucket              # "web.tranquilo.art", or whatever ENV_DOMAIN says
s.web_cdn.cert is s.web_cert     # a reference is the same object
```

- Each kind a resource uses, and what it reaches, becomes a `@dataclass` (a nested message is named after its
  parents, such as `FunctionRouterRoute`), and each enum becomes a `str` `Enum` with a member for every value
  (`RouteMethod.ANY` is `"*"`, `PriceClass.PRICE_CLASS_100` is `"PriceClass_100"`). Fields are the schema's
  field names, which are already snake case; a Python keyword gets a trailing `_`.
- Every field has a default (`""`, `False`, `0`, `None`, an empty list or dict), so an unset field and a zero
  value look the same. Message-valued fields are `Optional`.
- `Setup` has an attribute for each resource, named after it in snake case (`web_cdn`; a clash, a keyword or a
  name that is not an identifier gets a trailing `_` or a leading `r_`). Resource objects carry their declared
  name in `name`.
- A subtype is a subclass: `BlobStoreWebSite` extends `BlobStore`, so it can be passed wherever a store is
  wanted. `BlobStore` has `location()`, returning `(provider, bucket, path, region)`, and `SecretStore` has
  `location()` returning `(provider, service, region, kms_key)`; the Python runtime library opens stores from them.
- The checks the Go generator makes apply here too: a `cdn` serves exactly one of `bucket` and `router`, `web_acl`
  and `web_acl_arn` are not both set, and a secret binding gives `names`, `renamed` or `all`. A map whose values
  are messages is refused.
- The classes compare by identity (`eq=False`), so resources can go in sets and dict keys.
- The module needs Python 3.9 or later.

## Access declarations

A route lists what its function may do with a store, for handlers in languages that have no analyzer (the
TypeScript analyzer reads the calls instead):

```
function_router api {
  provider = "aws"
  routes = [{
    method: "GET", path: "/report", handler: "./report.go",
    access: [{ store: uploads, intents: ["read", "list"], path: "reports/" }],
  }]
}
```

- `store` is a `blob_store` or a `blob_store_web_site`; `intents` are `read`, `write`, `delete` and `list`; `path`
  narrows the grant to keys under it.
- `gen go` and `gen py` MUST check what the schema cannot say, and do: an entry has at least one intent and no
  intent twice; a `path` follows the rules of a store path (no empty, `.` or `..` segment, none of `*?$`) and
  lies inside the store's own `path` (access narrows a store's path and MUST NOT widen it); an access `path`
  and the `path` of the store it is checked against are literal, so a value from an `env` variable is refused
  (use a `param`). `gen ts` refuses a route with `access`, because the TypeScript analyzer grants from the calls it
  reads. An empty `access` list is no access.
- `polymorph check` and `polymorph eval` accept what these checks reject: an empty `intents` list passes
  `check` and fails at `gen go` or `gen py`. The errors name the router, the route and the entry
  (`function_router api routes[0] access[0]: ...`) and stop at the first one.
- Go and Python get the fields as they get every other field (`Access`, `Intents`, `Path`). Writing permissions into
  a cloudgear config from them is not built; `docs/foreign-handlers.md` proposes how.

## The Go runtime library

`runtime/` is a separate Go module (`github.com/elaous/polymorph/runtime`) so that the compiler does not depend on
cloud SDKs, and generated code imports nothing from it. A generated `BlobStore` has a
`Location()` method (a `BlobStoreWebSite` inherits it), and `blob.Open` turns it into a client:

```go
import (
    "github.com/aws/aws-sdk-go-v2/config"
    "github.com/elaous/polymorph/runtime/blob"
    blobaws "github.com/elaous/polymorph/runtime/blob/aws"
)

cfg, _ := config.LoadDefaultConfig(ctx)
uploads, err := blob.Open(ctx, blobaws.New(cfg), s.Uploads)
err = uploads.PutText(ctx, "hello.txt", "hi")
text, err := uploads.GetText(ctx, "hello.txt")   // blob.ErrNotFound when the key is missing
keys, err := uploads.List(ctx, "")               // pages through every key, relative to the store's path
```

- The methods are `Get`, `GetText`, `GetJSON`, `Put`, `PutText`, `PutJSON`, `Delete` (a missing key is not
  an error), `List`, `Exists` and `URL`. A store's `path` is normalized the way cloudgear's TypeScript
  `BlobStore` does it (no empty, `.` or `..` segments, none of `*?$`).
- The bucket is the value of `CLOUDGEAR_BLOB_<NAME>` when set (`<NAME>` is the declared bucket,
  upper-cased, every character outside `A-Z0-9` replaced by `_`), the declared bucket otherwise.
  `CLOUDGEAR_BLOB_DRIVER=memory` swaps in the in-memory driver, and `blob.MemoryOpener` opens
  memory buckets in tests.
- `blob/aws` is the S3 driver (AWS SDK for Go v2). An S3 `AccessDenied` on a read is reported with a hint
  that S3 answers it for a missing key when the caller cannot list the bucket.
- `blob/gcp` is the Cloud Storage driver (`blobgcp.New(client)`, or `blobgcp.NewDefault(ctx)` for Application
  Default Credentials); a store's region is ignored because a bucket has one location.
- `secrets` reads the secrets of a `secret_store`; a generated `SecretStore` has `Location()` too (provider,
  service, region, KMS key). `secrets/aws` has the SSM and Secrets Manager drivers:

  ```go
  store, err := secrets.Open(ctx, secretsaws.New(cfg), s.AppSecrets)
  prod, err := store.Path("/cloudgear/app")           // "/cloudgear/app/*" says every secret under it is meant
  url, err := prod.Get(ctx, "DATABASE_URL")           // secrets.ErrNotFound when missing
  env, err := prod.Env(ctx, map[string]string{"DB": "DATABASE_URL"})  // by variable name; every missing one is listed
  ```

  `Get` reads the environment variable of the same name first (a runtime that loads secrets into the environment would
  call `secrets.MarkHydrated` so that a variable another secret filled is not mistaken for this one; the Go
  functions runtime will, and nothing calls it yet), then the
  store. `Put`, `List` (direct children, relative names) and `Names` follow the TypeScript `SecretStore`.
  Paths and names are checked the same way. An empty service is `ssm`. `CLOUDGEAR_SECRETS_DRIVER=memory`
  swaps in the in-memory driver, and `secrets.MemoryOpener` opens it in tests.
- Built so far: blob (memory, S3, GCS) and secrets (memory, SSM, Secrets Manager). Events, cache, access
  declarations and the Go functions runtime follow `docs/go-runtime.md`. `go test` for the library runs in
  `runtime/`.

## The Python runtime library

`python/` is the package `polymorph_runtime` (`pip install ./python`, with the extras `aws` for boto3 and `gcp` for
google-cloud-storage). It needs Python 3.9 or later and imports nothing from the generated module: `blob.open` takes
any object with the `location()` method a generated `BlobStore` has.

```python
from polymorph_runtime import blob
from polymorph_runtime.blob.s3 import s3

import setup

s = setup.load()
uploads = blob.open(s.uploads, s3())                  # s3(client) takes your own boto3 client
uploads.put_text("hello.txt", "hi")
text = uploads.get_text("hello.txt")                 # blob.NotFoundError (a KeyError) when the key is missing
keys = uploads.list()                                # every key, relative to the store's path
```

- The methods are `get`, `get_text`, `get_json`, `put`, `put_text`, `put_json`, `delete` (a missing key is not an
  error), `list`, `exists` and `url`. `put` of a `str` is `text/plain` and `put_json` is `application/json` unless you
  pass a content type. Paths, the `CLOUDGEAR_BLOB_<NAME>` variable, `CLOUDGEAR_BLOB_DRIVER=memory` and the URL
  escaping behave as in the Go library and cloudgear's TypeScript `BlobStore`.
- `put` takes `str` or bytes and raises `TypeError` for anything else; `put_json` writes compact UTF-8 JSON like the
  other runtimes and refuses `NaN`. On GCS, a `put` without a content type is stored as `application/octet-stream`
  (the SDK's default; the Go library lets Cloud Storage sniff it), so pass one for objects that are served.
  A missing bucket on GCS is reported like a missing key. An S3 access-denied error keeps its botocore type and
  `response`, with the hint added to its message.
- `blob.s3` (boto3) and `blob.gcs` (google-cloud-storage) import their SDKs when the first bucket is opened;
  `blob.memory_opener("aws")` opens in-memory buckets for tests.
- `polymorph_runtime.secrets` reads the secrets of a `secret_store`, with the same rules as the Go library and the
  TypeScript `SecretStore` (paths and names, the environment first, direct-child `list` and `names`, the TypeScript
  error texts, `CLOUDGEAR_SECRETS_DRIVER=memory`, an empty service is `ssm`):

  ```python
  from polymorph_runtime import secrets
  from polymorph_runtime.secrets.aws import aws

  prod = secrets.open(s.app_secrets, aws()).path("/cloudgear/app")   # "/cloudgear/app/*" says every secret is meant
  url = prod.get("DATABASE_URL")                                       # secrets.NotFoundError (a KeyError) when missing
  env = prod.env({"DB": "DATABASE_URL"})                               # by variable name; every missing one is listed
  ```

  `get` reads the environment variable of the same name first; a runtime that loads secrets into the environment
  would call `secrets.mark_hydrated` so a variable another secret filled is not mistaken for this one (nothing
  calls it yet). `secrets.aws` has the SSM and Secrets Manager drivers over boto3 clients, made on first use unless
  you pass your own; `secrets.memory_opener("aws")` opens the in-memory store in tests.
- Built so far: blob (memory, S3, GCS) and secrets (memory, SSM, Secrets Manager). Run the tests with
  `python -m pytest` in `python/`.

## Code graph (optional)

[graphify](https://github.com/Graphify-Labs/graphify) turns the repository into a queryable graph of files, types and
calls. It needs Python 3.11 or newer and makes no LLM calls for code.

```sh
pip install graphifyy        # the PyPI name has two y's; the command is graphify
graphify update .            # writes graphify-out/ (GRAPH_REPORT.md, graph.json, graph.html)
graphify explain "fn/ir/expr.go::Binary"
```

`graphify-out/` is not committed because it goes stale with every change; rerun `graphify update .` after editing.
`.graphifyignore` leaves out `testdata/`, which is mostly generated code.
