# A Go runtime library for polymorph setups

Status: proposal. Nothing in this document is built. It lists what exists, what a Go runtime
could be, the decisions that belong to the project owner, and a build order.

## What exists

- `polymorph gen go` writes a Go package of typed values and references for a setup: a struct per
  schema kind, a `Setup` with a pointer per resource, and `Load()` which reads the `env` variables.
  It has no behavior: a `BlobStore` value holds `Provider`, `Bucket`, `Region` and so on, and nothing
  more.
- cloudgear's TypeScript packages are a runtime as well as a description: `BlobStore` has `get`,
  `put`, `list`, `exists` and `delete` over an S3 or GCS driver (with an in-memory driver for tests),
  `SecretStore` reads secrets, `EventBus` publishes events, and a deployed function finds the physical
  resource through an environment variable that `apply` sets (`CLOUDGEAR_BLOB_<NAME>` for a bucket).
- Deployment is cloudgear's: `cloudgear generate` reads a TypeScript `setup.ts` and the handler code,
  writes `cloudgear.prototxt`, and `plan` and `apply` act on that file. Permissions come from the
  analyzer, which reads the TypeScript calls on each store and turns them into provider actions.

So a Go program today can know what the setup is, but it cannot use a bucket, and nothing can deploy
a setup that has Go handlers.

## What "a Go runtime" could mean

Three separate things, in the order they depend on each other.

1. **Clients.** Go types with the behavior of the TypeScript classes: `Blob` (get, put, delete, list,
   exists), `Secrets` (get), `Events` (publish). Each is an interface with drivers: `aws`, `gcp` and
   `memory`. They are built from the generated handles.
2. **Access declarations.** A way to say what a function may do, because Go has no analyzer that reads
   calls the way the TypeScript one does. Without it the deployed role has no permissions.
3. **Deployment of Go handlers.** A path from a `.polymorph` file to a deployed setup that does not go
   through TypeScript: emit `cloudgear.prototxt` directly and build Go functions.

Only 1 is a library. 2 is a language and schema change. 3 is a change to cloudgear's deploy side.

## Proposal

### 1. Clients

- The library MUST be a separate Go module (`github.com/elaous/cloudgear-go`, or a directory with its
  own `go.mod`), so that the polymorph compiler does not depend on cloud SDKs. Generated setup
  packages MUST NOT import it; they stay plain data.
- A client is opened from a handle and a driver, never from a global:

  ```go
  s, _ := setup.Load()
  store, err := blob.Open(ctx, blob.AWS(cfg), &s.Uploads.BlobStore) // or blob.Memory()
  data, err := store.Get(ctx, "img/logo.png")
  ```

  `blob.Open` takes the handle's `Provider`, `Bucket`, `Path` and `Region`. Like the TypeScript
  `BlobStore.location`, it SHOULD prefer the value of `CLOUDGEAR_BLOB_<NAME>` when it is set, because
  `apply` sets it to the physical name.
- The interface follows the TypeScript driver: `Get(ctx, key) ([]byte, error)` returning a typed
  not-found error, `Put(ctx, key, data, contentType)`, `Delete`, `List(ctx, prefix)`, `Exists`.
  Keys are relative to the handle's `Path`.
- `Secrets` and `Events` follow the same shape. `Cache` and `Network` have nothing to call: a client
  would only return connection details.
- Drivers: `aws` on the AWS SDK for Go v2, `gcp` on `cloud.google.com/go/storage`, `memory` for tests.
  Each driver is its own package, so a program that uses only S3 does not link the GCS client.
- The in-memory driver MUST behave like the others for the cases tests rely on: not-found errors,
  prefix listing in key order, overwrite on put.

### 2. Access declarations

The TypeScript analyzer infers permissions from `store.get(...)`. In Go that would mean analyzing
arbitrary code, which is brittle (interfaces, wrappers, reflection). The options are:

- **Declare in polymorph (recommended).** A route or function lists what it may do:

  ```
  access = [{ store: uploads, intents: ["read", "list"], path: "img/" }]
  ```

  The schema already has the intents (`read`, `write`, `delete`, `list`) and the provider mappings,
  and `plan --permissions` already shows them. The cost is that the declaration can drift from the
  code, so the client SHOULD check at run time that the intent it is about to use was declared, and
  return a clear error in tests with the memory driver.
- Analyze Go with `go/analysis`. It would work for direct calls on the typed client and miss
  everything else. I do not recommend it as the only mechanism.
- Grant broadly. This MUST NOT be the default.

### 3. Deployment

- `polymorph gen config` would write `cloudgear.prototxt` from the checked resources. Everything but
  functions is already described by the schema, so this part is mechanical: kinds map to the
  config's `resource`, `certificate`, `cdn` and `api` blocks.
- Functions need a bundle. For Go that is a compiled binary, packaged for Lambda's `provided.al2023`
  runtime (a zip with a `bootstrap` file) and for Cloud Functions as a container or buildpack.
  cloudgear's config pins a bundle by path and hash and its drivers assume an `index.mjs` today, so
  this needs new function runtimes in the drivers, not only a generator.
- Env resolution moves with it: the TypeScript path resolves `process.env.X` in `cloudgear generate`.
  A direct path SHOULD resolve `env` in `polymorph gen config` (values known at that point, from the
  shell or an env file), and keep the rule that a missing required variable is an error there.

## Decisions for the owner

1. **Where the library lives.** A separate repository, a module inside polymorph, or inside the
   cloudgear repository next to the TypeScript packages. I recommend a separate module in its own
   repository, so versions and dependencies are independent.
2. **How a Go function gets permissions.** Declared access in polymorph (recommended) or analysis.
3. **Which providers first.** `aws` and `memory` are enough to prove the shape; `gcp` follows.
4. **Whether Go handlers are in scope.** Clients (1) are useful alone, for a Go service that runs
   anywhere and talks to buckets the TypeScript setup deploys. Deployment of Go handlers (3) is a
   much larger project.

## Build order

1. `blob` interface, memory driver, S3 driver, handle binding, tests against the memory driver and a
   local S3-compatible server.
2. GCS driver, `secrets` and `events` clients.
3. `access` in the schema and `polymorph`, with the run-time check in the clients.
4. `polymorph gen config` for resources, without functions.
5. Go function runtimes in cloudgear's drivers and bundling in `gen config`.

Steps 1 and 2 need no schema or compiler change. Steps 3 to 5 each change cloudgear and polymorph
together.
