# Deploying handlers that are not TypeScript

Status: proposal. Nothing in this document is built. It replaces the `polymorph gen config` step of
`docs/go-runtime.md` (that step is superseded by this document), compares three designs honestly, and ends
with the decisions that belong to the project owner. Source references are to cloudgear's `main`.

## The problem

`polymorph gen ts` writes a `setup.ts`; `cloudgear generate` reads it with the analyzer, bundles each
TypeScript handler (`bundleFunction` writes an `entry.ts` that compiles the route table, authentication
settings, `trustContext`, `request` and `response` modes and secret bindings into the function), and writes
`cloudgear.prototxt`, which `plan` and `apply` act on. A route whose handler is a Go or Python program fits
nowhere in that flow: the analyzer cannot read its calls, the bundler builds TypeScript only, the Lambda
driver always wraps the bundle as `index.mjs` with handler `index.handler`, and nothing carries the settings
that `entry.ts` bakes in. The access lists in the schema (`FunctionRouter.Route.access`) declare the
permissions, and `gen go` and `gen py` check them; nothing turns them into a deployed function.

## What a deployed function needs

- **A config entry.** A `Function` has a name (for TypeScript the export, member or script name, not the
  route name), a physical name, `type`, `runtime`, memory and timeout (provider defaults, overridable through
  `options`), `Source` (`file`, `export`, `member`, `input_type`; `decodeConfig` rejects an entry without
  `file` and `export`), `route`s, a `Bundle` (`path`, `sha256`), `Permission`s, `Env`, `reserved_concurrency`,
  `include`, `pass_request`, `response_arg`, secret bindings, schedules, event triggers and inline policies.
  `generate` also fills in certificate `usage` and the API domain, and checks option values, name clashes and
  environment variables.
- **Permissions and variables.** `generate` (not `apply`) turns the permissions a function has on a resource
  into the variable that names the resource, such as `CLOUDGEAR_BLOB_<NAME>`: a function with no recorded
  permission on a store gets neither the permission nor the variable.
- **The settings `entry.ts` bakes in.** The route table, `trustContext` (set only for `aws` with `iam` and no
  API domain), the JWT settings and `anonymous` flag, `request` and `response` modes, and the secret bindings
  with their loader. A prebuilt artifact cannot carry them, so they have to travel in the config.
- **A handler contract.** The Lambda driver hard-codes `Handler: "index.handler"` and never sets
  `Architectures`; the proto, `FunctionSpec` and `FunctionComparable` have no handler or architecture field.

## Three designs

**A. `polymorph gen config` in Go.** Polymorph writes the `cloudgear.Config` itself. It reproduces the
naming rules, the intent-to-action table, option serialization, environment wiring and the validations
`generate` makes, in a second language, and keeps them in step with cloudgear. The decoder can check the
result; the derivation cannot be shared. It carries no TypeScript at all. It is the most work and the most
likely to drift.

**B. Cloudgear reads polymorph's evaluated model.** `polymorph eval` prints the resources as JSON, and
`cloudgear generate --model <file>` would build the analyzer's internal model (`AnalyzedResource`,
`CertificateModel`, `CdnModel`, function models) from it. It is not as cheap as it sounds. The JSON has no
source positions (`AnalyzedResource.file` and `line` are written to the config), carries unresolved `$env`
templates that need the analyzer's `SetupEnv` resolution, and is not schema-checked by `eval`. Certificate
`usage`, CDN behaviors and the API domain are derived from the syntax tree in `analyzeEdge`, so a JSON front
end reproduces that logic: a second front end for the same model, replacing `gen ts` for these setups.
TypeScript handlers cannot be analyzed from JSON at all, so a setup mixing TypeScript and Go handlers needs
both paths. The one implementation of every rule is true of `generate` only.

**C. A prebuilt-artifact handler in `setup.ts` (recommended).** `gen ts` writes a route whose handler is a
built artifact, with its declared access:

```ts
router.url("GET", "/report", foreign({
  runtime: "provided.al2023",
  artifact: "./bin/report.zip",
  access: [{ store: uploads, intents: ["read", "list"], path: "reports/" }],
}));
```

`generate`, `plan` and `apply` stay the one pipeline, and a setup can mix TypeScript and foreign routes. C is
less than "one new handler kind": it needs the work in the next section. Its costs are that a Go or Python
project MUST have Bun, ts-morph and `@cloudgear/*` installed (the analyzer type-checks `setup.ts` and the
bundler resolves adapters from the app), and that polymorph writes TypeScript for a Go setup. If those are
unacceptable, B or A is the answer.

## What design C needs

In cloudgear:

- **Config and plan.** The `Function` message, `schema.ts` decoding, `FunctionComparable` and
  `FUNCTION_CHANGE_FIELDS` MUST gain `handler` and `architecture` (a changed handler MUST show in the plan),
  and the Lambda `create` and `update` paths MUST use them. Today `index.mjs` and `index.handler` are
  hard-coded in both, and `adopt` warns that `index.handler` will replace the current handler.
- **The zip.** The Lambda driver MUST upload a prebuilt zip unmodified; today it always rebuilds the zip
  around the bundle (`index.mjs` plus the included files), so a prebuilt zip would be nested inside another.
  A `provided.al2023` zip MUST contain an executable `bootstrap`. The user SHOULD build the zip, so cloudgear
  only hashes it and never learns an executable mode. For a zip with no `include` the bundle hash is the
  file's SHA-256, and it is checked when the function is created or updated, not before `apply` starts, so a
  modified artifact is caught after earlier resources were applied. A foreign function MUST NOT use `include`.
- **The analyzer.** A `foreign(...)` call has no function node, and `grant` and `@policy` are markers found by
  walking a handler's call graph. Declared access is a third permission source: a new branch builds
  `AnalyzedFunction.uses` from `access`, resolves `store` through the declarations, combines the access `path`
  with the store's own path, trusts the list as written (the over-grant check of `@policy` cannot apply),
  gives `Source.file` and `Source.export` placeholders, skips the environment scan (so `optionalEnv` checks do
  not cover it), and needs its own naming rule (the route name, made unique). One function per declaration:
  the grouping of routes by identical `include`, `request` and `response` does not apply.
- **The baked-in settings.** `generate` MUST deliver the route table, authentication settings, `trustContext`,
  `anonymous` and secret bindings to a foreign function through documented environment variables or a config
  field. Until a runtime that verifies tokens exists, `generate` MUST refuse a foreign function on a router
  with `jwtAuth` or `authenticated: none`: such a function has a public Function URL, and the TypeScript
  `createHandler` is the only place tokens are verified and caller-supplied context is distrusted.
- **Scope of access.** `Access` references `BlobStore` only. A foreign function gets blob permissions, the
  route's `policies` (the escape hatch for any other permission) and secret bindings. Events (`events:PutEvents`
  and `CLOUDGEAR_EVENTBUS_*`) and cache access with its network are out of scope; `generate` MUST say so
  instead of silently granting less. Routes with `include`, `request` or `response` set MUST be rejected for a
  foreign handler, because they are TypeScript bundling features.
- **Local mode.** `FunctionRouter.url` takes a third handler kind, and local mode cannot run an artifact:
  foreign routes work in remote mode only and MUST fail clearly in local mode.

In polymorph:

- `FunctionRouter.Route` has only `handler` ("the script that handles the route"). It MUST gain `runtime`,
  `artifact` and the handler entry (cloudgear's schema, then a rebuilt `cloudgear.binpb`, then `gen go` and
  `gen py`), and `gen ts` MUST decide per route: it writes `foreign(...)` for a route with an artifact and
  accepts its `access`, and still refuses `access` on a route with a script handler. This reverses the line
  in `docs/go-runtime.md` that `gen ts` MUST reject `access`.

## The functions runtime

Not covered by any design, and the other half of a Go or Python handler. It MUST reproduce what
`createHandler` does: path-parameter matching, `HEAD`, the invoke protocol with caller-supplied context
(trusted only when `trustContext` is set, and implemented so that TypeScript callers can use
`router.fetch(routeName)`), the 401 and 503 behavior, authentication, secret hydration (`secrets.MarkHydrated`
in Go, `secrets.mark_hydrated` in Python), query-schedule input with its bearer token, event unwrapping
(`detail-type` and `detail`), the `prepare` retry, and the rule that a scheduled or event run throws so that
Lambda retries. API Gateway and CloudFront route by function and URL, not by language, so routing needs no
new work.

## Cloud Functions

The driver deploys second-generation functions from a source zip, writes `index.mjs` and `package.json` and
hard-codes the entry point `handler`. A Python source zip fits the model but needs another file layout and a
configurable entry point; Go needs source with a functions-framework entry point. Both are later work.

## Decisions for the owner

1. **Which design.** C SHOULD be chosen if the project accepts Bun and the analyzer in a Go or Python project
   and wants mixed setups; B if Go and Python projects MUST NOT need TypeScript tooling, at the cost of a second
   front end; A only if cloudgear MUST NOT be involved in reading a polymorph setup, at the highest cost.
2. **Who builds the artifact.** The user SHOULD, with cloudgear hashing and checking it. Building inside
   `generate` would tie cloudgear to Go and Python toolchains.
3. **Which provider first.** Lambda on `aws`; Cloud Functions later.
4. **Python or Go first.** If the user builds the zip, the cloudgear work is the same for both (handler,
   architecture, unmodified zip upload); the difference is only the runtime and handler strings. Python MAY go
   first because its artifact is the simpler thing to build by hand.
5. **The authentication gap.** Foreign functions MUST NOT ship before the runtime verifies tokens, or MUST be
   limited to routers with `authenticated: iam` until it does.

## Build order (for design C)

1. Cloudgear: `handler` and `architecture` through the proto, `FunctionComparable` and both Lambda paths, and
   unmodified prebuilt-zip upload, tested against the fake Lambda of the existing deploy tests. Shippable
   alone as a deployable-by-hand artifact, but useless to a polymorph setup yet.
2. Cloudgear: the `foreign(...)` handler kind, the declared-access analyzer branch, the delivery of the baked-in
   settings, and the refusals above.
3. Schema: the new `Route` fields in cloudgear, a rebuilt `cloudgear.binpb`, `gen go` and `gen py` support, and
   `gen ts` writing `foreign(...)`.
4. The Go and Python functions runtime libraries.
5. Cloud Functions, if wanted.
