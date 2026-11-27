# Deploying handlers that are not TypeScript

Status: proposal. Nothing in this document is built. It replaces the `polymorph gen config` step of
`docs/go-runtime.md` with a smaller design, lists what each choice costs, and ends with the decisions that
belong to the project owner.

## The problem

`polymorph gen ts` writes a `setup.ts`, and `cloudgear generate` reads it with its analyzer, bundles each
TypeScript handler, and writes `cloudgear.prototxt`, which `plan` and `apply` act on. A route whose `handler`
is a Go or Python program has no place in that flow: the analyzer cannot read its calls (so it cannot infer
permissions), cloudgear's bundler builds TypeScript only, and the generated `setup.ts` has no way to say
"this handler is a prebuilt artifact". The access lists added to the schema (`FunctionRouter.Route.access`)
declare the permissions, and `gen go` and `gen py` check them; nothing yet turns them into a deployed function.

## What the config needs for a function

From `src/config/cloudgear.proto` and `src/generate.ts`, a `Function` entry has: a physical name (derived from
the project and the route name, and checked for clashes), a runtime, memory and timeout (provider defaults),
a `Source` (`file`, `export`), a `Bundle` (`path`, `sha256`), `Permission` entries (provider actions on a
physical resource, derived from intents by the table in `src/providers.ts`), `Env` entries (including
`CLOUDGEAR_BLOB_<NAME>`, which `apply` sets only for functions with a recorded permission), secret bindings
with provider fields, schedules and event triggers. `generate` also checks option values, name clashes and
environment variables, and fills in the certificate `usage` and the API domain.

## Three ways to produce it

**A. `polymorph gen config` in Go.** Polymorph writes the `cloudgear.Config` itself. It has to reproduce the
physical-name rules, the intent-to-action table, option serialization, environment wiring and every
validation `generate` makes, in a second language, and keep them in step with cloudgear. The decoder can
check the result, but the derivation cannot be shared. This is the largest piece of work and the one most
likely to drift.

**B. Cloudgear reads polymorph's evaluated model.** `polymorph eval` already prints the resources as JSON.
`cloudgear generate --model <file>` would build the analyzer's internal model (`AnalyzedResource`,
`CertificateModel`, `CdnModel`, function models with their declared permissions) from that JSON and run the
existing derivation and validation. There is one implementation of every rule, and polymorph stays a checker
and a code generator. The cost is a second input path in `generate` that must produce the same model the
analyzer does, with the handler artifacts (runtime, bundle path, hash) supplied alongside.

**C. A prebuilt-artifact handler in `setup.ts` (recommended).** `gen ts` accepts `access` and writes the route
with a handler kind that says "this is a built artifact, not a script":

```ts
router.url("GET", "/report", foreign({
  runtime: "provided.al2023",
  artifact: "./bin/report.zip",
  access: [{ store: uploads, intents: ["read", "list"], path: "reports/" }],
}));
```

The TypeScript analyzer, which already supports declared access (`grant(store, ...)`, `@policy`), treats the
`access` list as the function's permissions and does not read the artifact; `generate` hashes the artifact
instead of bundling a script. Everything after `setup.ts` is unchanged: one analyzer, one `generate`, one
config, one `plan` and `apply`. Polymorph needs no `gen config`, and `gen ts` stops refusing `access` for a
`foreign` route. The cost is a new handler kind in cloudgear's analyzer and deploy path, which are needed in
every design anyway (see below).

## What every design needs in cloudgear

- A function whose bundle is a prebuilt zip: `generate` records its path and SHA-256 (it already verifies
  `bundle.sha256` against the file before `apply`), and the runtime string is passed through (the Lambda
  driver does not validate it).
- The zip writer gives every entry mode `0100644`; a `provided.al2023` zip needs an executable `bootstrap`,
  so either cloudgear writes the zip from a binary (and learns an executable mode and an architecture) or the
  user supplies a finished zip and cloudgear only checks it.
- Lambda only at first. The Cloud Functions driver deploys second-generation functions from a source zip
  and does not take a binary or a container; Go there means shipping source with a functions-framework entry
  point, which is a separate piece of work.
- A Python handler is a zip of source and dependencies with a handler entry (`module.function`); cloudgear
  would take the finished zip and the entry name.
- The run-time library reads `CLOUDGEAR_BLOB_<NAME>` and `CLOUDGEAR_SECRETS_DRIVER`, and does not need to
  know how it was deployed. The functions runtime that dispatches routes, authenticates requests and loads
  secrets into the environment (`createHandler` in TypeScript) is the other half of a Go or Python handler
  and is not covered by any of the three designs; it is the next piece after this one.

## Decisions for the owner

1. **Which design.** C is recommended: it adds one handler kind to the analyzer and removes the need for a
   second generator of the config. B is the choice if polymorph MUST NOT write TypeScript for Go and Python
   setups at all. A is the choice only if cloudgear MUST NOT be needed to read a polymorph setup, and costs the
   most.
2. **Who builds the artifact.** The recommendation is the user (`go build` and a zip, or a Python packaging
   step), with cloudgear hashing and checking it. Building inside `generate` would tie cloudgear to Go and
   Python toolchains.
3. **Which provider first.** Lambda on `aws`, as above; Cloud Functions for Go and Python later.
4. **Whether Python is in the first slice.** Go (`provided.al2023`) needs the executable-mode change; Python
   (`python3.13` with a finished zip) does not, so Python may come first.

## Build order (for design C)

1. `foreign` handler kind in `@cloudgear/functions` and the analyzer (declared access becomes the
   permissions; the artifact is hashed), the config fields for runtime and prebuilt bundle, `plan` and `apply`
   for Lambda with a Python zip. Tested against the fake Lambda used by the existing deploy tests.
2. The executable-mode zip writer or a checked user zip for `provided.al2023`, and the Go path.
3. `gen ts` writes `foreign(...)` for a route whose handler is not a TypeScript file and accepts `access` for
   it; the checks in `gen/access` stay.
4. The functions runtime libraries for Go and Python (dispatch, authentication, secret hydration), which
   call `secrets.MarkHydrated` and the clients already built.
5. Cloud Functions, if wanted.
