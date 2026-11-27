# A Go runtime library for polymorph setups

Status: the owner approved building it. The `Intent` names, the `Access` message and
`FunctionRouter.Route.access` are in cloudgear's schema, and `gen go`, `gen py` and `gen ts` check access lists
(the rules under "Access declarations" below are implemented; the run-time check is not, and
`docs/foreign-handlers.md` supersedes the `gen config` step with a design that needs the owner's decision). Build order step 1 is built: `gen go` emits `Location()`, and
`runtime/` (a separate Go module inside this repository, which can be moved to its own repository
later) holds the `blob` package with the memory, S3 and GCS drivers (step 1 and the blob part of
step 2). The decisions below that were not answered use this document's recommendations: access is
declared in polymorph, `aws` and `memory` come first, and Go handlers are in scope. The rest of this document is the original proposal.

## What exists

- `polymorph gen go` writes a Go package of typed values and references for a setup: a struct for each
  schema kind that a resource uses (and what those reach), a `Setup` with a pointer per resource, and
  `Load()` which reads the `env` variables. It imports nothing from cloudgear and has no behavior. A
  `*BlobStore` holds `Provider`, `Name` (the declared label), `Bucket`, `Path` and `Region`. A subtype
  such as `BlobStoreWebSite` embeds its parent.
- cloudgear's TypeScript packages are a runtime as well as a description. `BlobStore` has `get`, `getText`,
  `getJson`, `put`, `list`, `exists`, `delete` and `url` over an S3 or GCS driver. `SecretStore` is read as
  `store.path(p)(name).get()`, with the driver offering `getMany`, `list`, `names` and `put`, and a
  secret hydrated by a binding is read from the environment first. `EventBus` publishes events.
  A deployed function finds a resource through an environment variable that `apply` sets
  (`CLOUDGEAR_BLOB_<NAME>`, `CLOUDGEAR_EVENTBUS_<NAME>`, `CLOUDGEAR_CACHE_<NAME>`); `<NAME>` is the
  bucket or bus name, upper-cased with every character outside `A-Z0-9` replaced by `_`, not the
  declared label.
- The TypeScript analyzer infers permissions from calls on each store and writes provider actions into
  the config. Where it cannot see the calls (the store is passed on, or `client()` is used) it grants
  every operation and warns. `grant(store, ...)`, `@policy(store, { permissions })` and `Policy` let
  code declare access, and the analyzer checks the calls against them.
- The intents (`read`, `write`, `delete`, `list`) and the operations of each method are in the schema
  (`Intent`, the `operations` option). The mapping from an intent to a provider's actions is TypeScript
  in `src/providers.ts`, not schema. `plan --permissions` prints it for any config.
- Deployment is cloudgear's: `cloudgear generate` reads a TypeScript `setup.ts`, writes
  `cloudgear.prototxt`, and `plan` and `apply` act on that file. A TypeScript handler is wrapped by
  the functions runtime (`createHandler`: route dispatch, authentication, the `request` and `response`
  helpers, secret hydration, query schedules) and bundled as `index.mjs`.

A Go program today can know what the setup is, but cannot use a bucket, and nothing can deploy a setup
that has Go handlers.

## Four pieces

They are listed with their dependencies. Only the first stands alone.

1. **Clients.** Go types with the behavior of the TypeScript classes. Independent of the rest.
2. **The deploy path.** `polymorph gen config`, which writes the cloudgear config from the checked
   resources, and the access declarations it needs for permissions and env wiring. These two are one
   piece: access has no consumer without `gen config`.
3. **A Go functions runtime.** The counterpart of `createHandler`, and packaging for Lambda and Cloud
   Functions. The deploy path for Go functions depends on it. The deploy path for everything else does
   not.
4. **Client support for deployed resources.** Reading the variables `apply` sets, for each client.

## 1. Clients

- The library MUST be a separate Go module, so that the polymorph compiler does not depend on cloud
  SDKs. Generated setup packages MUST NOT import it.
- The library cannot name a generated type, so the handle is an interface the generated types satisfy:

  ```go
  // package blob
  type Handle interface {
      Location() (provider, bucket, path, region string)
  }
  func Open(ctx context.Context, driver Driver, h Handle) (Store, error)
  ```

  This needs one small generator change: `gen go` emits a `Location()` method on `BlobStore`, which a
  `BlobStoreWebSite` inherits by embedding. It returns plain strings, so no generated enum type has to
  be converted. Without that change the user would copy fields into a `blob.Config` by hand, which this
  proposal does not recommend.
  Usage is `blob.Open(ctx, blob.AWS(cfg), s.Uploads)` for a `blob_store` and `s.Site` for a site.
- `Open` MUST find the physical bucket the way the TypeScript `BlobStore.location` does: the value of
  `CLOUDGEAR_BLOB_<NAME>` when it is set, derived from `Bucket` with the same sanitising, and `Bucket`
  otherwise.
- The interface follows the TypeScript driver where it can: `Get`, `Put` (with a content type),
  `Delete`, `List`, `Exists`, and `GetText` and `GetJSON` as helpers. Go has no `null`, so a missing key
  is `(nil, ErrNotFound)`. `Delete` MUST be idempotent. `List` MUST page through every result. Keys are
  relative to the handle's `Path`, and the client MUST apply the same rules as `normalizeBlobPath`
  (reject `..`, `.`, empty segments and `*?$`, and add the trailing slash).
- An S3 `Get` of a missing key answers access denied when the caller cannot list the bucket. The S3
  driver SHOULD translate it to a not-found error with the same hint the TypeScript driver gives.
- A memory driver MUST sort keys on `List` and overwrite on `Put`. It is process-global by location in
  TypeScript and swapped in with `CLOUDGEAR_BLOB_DRIVER=memory`; the Go one SHOULD offer the same switch
  so that tests do not change code.
- Each driver is its own package, so a program that uses only S3 does not link the GCS client: `aws`
  on the AWS SDK for Go v2, `gcp` on `cloud.google.com/go/storage`.
- **Secrets, events and cache.** `Secrets` MUST read the environment first when a binding hydrated the
  value, then the store, and offer the same operations as the TypeScript driver. `Events.Publish`
  needs the bus provisioned and `events:PutEvents` granted, and `EventBus` is a schema kind only since
  the schema gained `event_bus`; so events belong after piece 2, not with the first clients.
  `Cache` and `Network` have nothing to call, but a program needs the library to read
  `CLOUDGEAR_CACHE_<NAME>` (`host:port`), because the generated `Cache` has no endpoint.
- **Providers.** `SecretStore` and `EventBus` exist only for `aws` in TypeScript and in the schema.
  `gcp` has meaning for blob alone, so "gcp next" applies to blob only.

## 2. The deploy path

### Access declarations

Go has no analyzer that reads calls the way the TypeScript one does, and the TypeScript fallback (grant
everything and warn) is not safe as a default for a language where the calls cannot be seen at all. The
options:

- **Declare in polymorph (recommended).** A route lists what it may do. The schema has no function
  kind, so the declaration belongs on `FunctionRouter.Route`:

  ```
  access = [{ store: uploads, intents: ["read", "list"], path: "img/" }]
  ```

  What it needs, all of it new work:
  - An `Access` message with `store` referencing `BlobStore` (a `BlobStoreWebSite` is accepted through
    `extends`). `references` names one kind, so secrets (already `SecretBinding`) and events need
    their own messages, or a `oneof`, which `check` does not enforce and each generator would have to
    check by hand.
  - The intent mapping is not schema. Either `gen config` carries a Go copy of the table in
    `providers.ts` and writes provider actions into `permission.action`, or the config gains intents.
    The `Intent` enum values have no `(cloudgear.v1.name)` option, so polymorph would read them as
    `intent_read`; the proto needs the names, then a rebuilt `cloudgear.binpb`.
  - `intents: []` passes `check` (an empty list counts as set), so the generator MUST reject it.
  - `exists` needs read and list, and on AWS `read` includes `s3:ListBucket`; the client's run-time
    check MUST use the same mapping.
  - An access `path` MUST be inside the store's own `path`, because cloudgear scopes a grant to the
    store's path; it narrows, never widens.
  - `gen ts` has no per-route way to express access (`@policy` is per class method), so `gen ts` MUST
    reject `access` until the TypeScript side has an equivalent. The generators diverge on this field.
  - The declarations also drive env wiring: `apply` writes `CLOUDGEAR_BLOB_<NAME>` only for functions
    with a recorded access, so a function with no declaration gets neither permission nor variable.
  - The client SHOULD check at run time that the intent it is about to use was declared, with the
    memory driver in tests.
- **Analyze Go with `go/analysis`.** It would work for direct calls on the typed client and miss
  everything else. This proposal does not recommend it as the only mechanism.
- **Grant broadly.** The TypeScript analyzer does this with a warning when it cannot see calls. For Go
  it SHOULD NOT be available unless a route says so explicitly.

### `polymorph gen config`

It writes the cloudgear config from the checked resources. Resources, certificates, CDNs and the API
domain are mechanical. What is not derivable from the resources, or must not be resolved at generation:

- `project` is known. The region MUST NOT be resolved: cloudgear resolves `config.region`, `--region`
  and `AWS_REGION` at deploy time, so `gen config` leaves it unset unless the router sets it. `invoker`
  and `reserved_concurrency` are command-line options of `generate`, `dry` is a comment directive in
  TypeScript with no polymorph spelling, and `attached` origins are carried over from the previous
  config, so `gen config` MUST read the existing file or it drops them.
- The certificate `usage`, and omitting `certificate` when it equals the domain, are computed by the
  analyzer today. The config has one provider, one region, one `authenticated` and one router, so
  `gen config` MUST reject a setup with several `function_router` resources.
- `generate` carries validations (option validation, env and name clashes, bucket-name rules checked in
  `decodeConfig`). A Go emitter MUST NOT reimplement the text encoder and the checks; it SHOULD build a
  `cloudgear.Config` message from cloudgear's own `cloudgear.proto` and let the shared decoder check it.
- Functions need `source.file` and `source.export`, which `decodeConfig` requires, and a bundle with a
  path and hash. Go has to supply them (placeholders for the source) and the bundle comes from piece 3.
- Env: polymorph's `env` is a run-time value of the generated code. `gen config` resolves what the
  config needs at generation (domains, bucket names), as `cloudgear generate` does for TypeScript. A
  missing required variable MUST be an error there. A deployed Go function's own environment is
  provisioned through `function_options` (`env.NAME`) and secret bindings, and checked at generation
  as the TypeScript path now does with `local.env`.

## 3. A Go functions runtime

- `createHandler` does route dispatch, JWT authentication, the `request` and `response` helpers,
  secret hydration into the environment and query-schedule handling. A Go handler needs all of it, as a
  library with the same contract. `FunctionRouter.Route.handler` is documented as "the script that
  handles the route"; for Go it names a package or main file, which is a schema change to that
  field's meaning.
- **Lambda.** A `provided.al2023` zip with an executable `bootstrap`. cloudgear's zip writer gives every
  entry mode `0100644`, so it MUST learn an executable mode, and the entry name `index.mjs` and the
  default architecture (x86_64) are hard-coded. The runtime string is not validated, so it would pass
  through.
- **Cloud Functions.** The driver deploys second-generation functions from a source zip
  (`generateUploadUrl` and a storage source). It does not take a binary or a container; Go means
  shipping source and a functions-framework entry point. GCP functions already reject `include`,
  `request`, `response` and `EventBus`.

## Decisions for the owner

1. **Where the library lives.** A separate repository, a module inside polymorph, or inside the
   cloudgear repository next to the TypeScript packages. This proposal recommends a separate module in
   its own repository, so versions and dependencies are independent.
2. **How a Go function gets permissions.** Declared access in polymorph (recommended) or analysis.
3. **Which providers first.** `aws` and `memory` are enough to prove the shape, and only blob has a
   `gcp` driver to write.
4. **Whether Go handlers are in scope.** Clients (piece 1) are useful alone, for a Go service that runs
   anywhere and talks to resources the TypeScript setup deploys. Pieces 2 and 3 for functions are a
   much larger project, and 3 is a new functions runtime.

## Build order

1. `gen go` emits `Location()`, and the `blob` interface, memory driver, S3 driver and handle binding
   exist, tested against the memory driver and a local S3-compatible server. This step changes the Go
   generator and nothing in the schema.
2. GCS driver and `secrets` client.
3. `Intent` names in the proto and `access` in the schema, the intent mapping, and `polymorph gen config`
   for resources without functions, with the client's run-time check. Events and cache clients arrive
   here, with their env wiring.
4. The Go functions runtime and packaging for Lambda, then `gen config` for functions.
5. Cloud Functions for Go, if wanted.

Step 1 needs a generator change but no schema or cloudgear change. Steps 3 to 5 each change cloudgear and
polymorph together.
