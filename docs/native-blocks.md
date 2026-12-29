# Native blocks

Status: the steps of [section 9](#9-order-of-work) are built: blocks in host methods and in functions compile to all
six languages, and `polymorph verify` checks function blocks. Examples are in
[fn/conformance/testdata/native](../fn/conformance/testdata/native/blob.poly): `blob.poly` for hosts, with its
output, and `text.poly` for functions. The choices made are in [section 10](#10-choices).

A native block is code in one target language, written inside a `.poly` file. polymorph copies it into that
language's output. polymorph does not read it, apart from the Go syntax check in [section 6](#6-errors).

```
package blob.v1

host BlobStore {
  native go client *s3.Client
  native typescript client S3Client
  native python client Any

  native go imports {
    import "bytes"
    import "github.com/aws/aws-sdk-go-v2/aws"
    import "github.com/aws/aws-sdk-go-v2/service/s3"
  }
  native typescript imports {
    import { PutObjectCommand, type S3Client } from "@aws-sdk/client-s3";
  }
  native python imports {
    from typing import Any
  }

  // put_object stores body and returns its ETag.
  function put_object(bucket: string, key: string, body: bytes) -> string {
    native go {
      out, err := h.client.PutObject(ctx, &s3.PutObjectInput{
        Bucket: &bucket, Key: &key, Body: bytes.NewReader(body),
      })
      if err != nil {
        return "", err
      }
      return aws.ToString(out.ETag), nil
    }
    native typescript {
      const out = await this.client.send(new PutObjectCommand({ Bucket: bucket, Key: key, Body: body }));
      return out.ETag ?? "";
    }
    native python {
      return self.client.put_object(Bucket=bucket, Key=key, Body=body)["ETag"]
    }
  }
}

// upload checks the bucket name, then stores body.
function upload(bucket: string, key: string, body: bytes) -> string {
  require size(bucket) >= 3 && size(bucket) <= 63, "a bucket name has 3 to 63 characters"
  put_object(bucket, key, body)
}
```

The Go caller:

```go
store := blobv1.NewBlobStoreNative(s3.NewFromConfig(cfg))
etag, err := blobv1.Upload(ctx, store, "reports", "a.txt", data)
```

`upload` is written once and checked the same way in every language. Only the SDK call is written per language.
[examples/aws](../examples/aws/README.md) holds this file with Rust and C# blocks too, and CI runs its SDK code
against a local stand-in for S3.

## 1. `native` and `host`

`host` exists today. It declares methods that the caller implements and passes in at run time. `native` adds a way
to write code in the `.poly` file. They answer different questions and work together.

| | Says | Written by | Where the code lives |
| --- | --- | --- | --- |
| `host` | what a function needs from outside: a signature | the `.poly` author declares it, the caller implements it | the caller's project |
| `native` in a host method | one ready implementation, per language | the `.poly` author | the `.poly` file, then the output |
| `native` in a function | a faster or idiomatic replacement for the CEL body | the `.poly` author | the `.poly` file, then the output |

With blocks on a host, polymorph writes `BlobStoreNative`, which implements `BlobStoreHost`. Functions still take
the interface, so a test can pass a fake and a project can pass its own implementation.

A native block could instead reach the SDK client through a host method. That does not work: a host method returns
only polymorph types, and there is no type for "an S3 client". The client is therefore declared with
`native <language> client <type>` and held by the generated implementation.

## 2. Where a block goes

### In a host method

- A method MAY have one block for each language. It has no CEL body.
- The method keeps the [host rules](functions.md#host-methods): Go takes `ctx`; TypeScript, Rust and C# are
  `async`; a failure reaches the caller unchanged.
- One block MAY make several SDK calls, loop over pages and retry. That is the way around "a body is one
  expression", at the price of writing that logic once per language.
- A file with only hosts that have blocks MUST compile. Today a file needs at least one function or constant.

### In a function

```
native go imports {
  import "strings"
}

// has_prefix reports whether s starts with prefix.
function has_prefix(s: string, prefix: string) -> bool {
  native go {
    return strings.HasPrefix(s, prefix)
  }
  s.startsWith(prefix)
}
```

- The CEL body is REQUIRED. It defines the result, and `cel-go` evaluates it.
- A block MUST give the same value as the CEL body. It MUST NOT do I/O, read a clock or use randomness.
- `require` runs first, in every language, outside the block.
- The block is the body of a private helper that returns the plain value. The public function runs the `require`
  checks, then calls it, so adding a `require` never breaks a block.
- The block cannot fail. A function whose CEL body can fail or reaches a host MUST NOT have blocks, because a block
  could not be held to the same failure and message.
- The public function converts scalar and `bytes` parameters as it does today (Python's `operator.index`, `float`
  and `bytes`) before the call. List and set items, map keys and values, and struct fields arrive unconverted, so
  a block MUST convert the ones it computes with or returns. NumPy scalars would otherwise wrap or round.
- A block MUST NOT change a parameter, or return one or a view of one. Results are new, as
  [functions.md](functions.md#strings-and-bytes) requires.
- `let`, named results and `stream` results MUST be rejected together with blocks, for now.
- The generated function calls the helper after the `require` checks. The helper is `<name>Native` in Go and
  TypeScript, `<Name>Native` in C++ and C#, `<name>_native` in Rust and `_<name>_native` in Python.
- `polymorph verify` builds the helper with that language's standard library only. A block that imports anything
  else cannot be verified. Host implementations are left out of that build.
- A block can name public constants. A private constant is written only where CEL reads it.
- A private function that only a replaced CEL body called is still written, and marked as used, so that a block can
  call it. `verify` names it as skipped, because nothing compares it with `cel-go`.
- A top-level `native <language> imports` needs at least one function block in that language.

## 3. A language without a block

| Where | The language gets |
| --- | --- |
| function | the CEL body, compiled as today |
| host, no method has a block for it | the interface only, as today. The caller implements it |
| host, every method has a block for it | the interface and the implementation |
| host, only some methods have a block for it | a compile error that names the missing method |

An error is raised only for a language named in `--lang`. A `.poly` file with Go and Python blocks still compiles
for Rust, where the caller implements the host.

## 4. Syntax

```ebnf
file       = package { import } { decl | imports } ;
host       = "host" UPPER "{" { hostitem NL } "}" ;
hostitem   = client | imports | signature [ "{" NL { native NL } "}" ] ;
function   = signature "{" { statement NL } { native NL } X "}" ;
native     = "native" LANG "{" NL RAW NL "}" ;
imports    = "native" LANG "imports" "{" NL RAW NL "}" ;
client     = "native" LANG "client" TYPE_TEXT ;
LANG       = "go" | "python" | "typescript" | "rust" | "cpp" | "csharp" ;
```

`RAW` and `TYPE_TEXT`, the rest of the line, are copied, not parsed. Existing files keep their meaning: `native` followed by a language
name on the same line is never valid CEL.

- A host has at most one `client` for each language, and a method at most one block. A duplicate is an error.
- Without a `client`, the constructor takes no argument and there is no client field.
- A `client` for a language with no blocks is an error.
- A host still needs at least one signature.

### How the scanner skips a block

The scanner splits the whole file by CEL's lexical rules. Foreign code breaks them: Rust writes `'a`, TypeScript
writes `/}/` and C++ writes `R"x(}")x"`. Counting braces would need a lexer for each of six languages.

The end of a block is found by indentation instead:

```
  function count() -> int64 {
    native go {              <- opening line, indented 4 spaces
      if h.ready {           <- deeper: part of the block
        return 1, nil
      }                      <- deeper: still part of the block
      return 0, nil
    }                        <- same indentation: the block ends
  }
```

- `{` MUST be the last thing on the opening line. Trailing spaces and `\r` are ignored, and the copied text has
  LF line ends.
- Every line of the block that is not blank MUST start with the opening line's indentation and add to it.
- The first line that does not MUST be the opening indentation followed by `}`. Anything else is an error at
  that line.
- The scanner finds the opening line in its normal loop, so a line inside a CEL string or comment never counts. It
  takes the block, or the rest of a `client` line, as one raw token. CEL sees spaces in its place, so error
  positions after it stay right.
- The indentation of the first line that is not blank is removed from every line, and the target's is added. A line with less MUST be
  rejected.
- The cost: a string literal that spans lines gets the new indentation too. The compiler cannot detect this, so a
  block SHOULD NOT hold one.

## 5. Imports and dependencies

- `native <language> imports` holds import lines as that language writes them. Inside a host they go to the host's
  file; at the top level they go to the file that holds the functions.
- Go imports are merged by path with `go/parser`. In the other languages, identical lines, ignoring surrounding
  space, are written once per output file, the compiler's own included. Other overlaps, such as `{A, B}` and `{B}`,
  are left to the target compiler.
- In Python they follow `from __future__ import annotations`. In C++ a host's imports go to `vector_native.h`,
  where the client is declared, and top-level imports go to the `.cc` file.
- polymorph does not install, pin or check packages. The project that builds the output lists them in its
  `go.mod`, `package.json` or similar.
- Host implementations go to a second file, so the main file stays free of dependencies:

| Language | Main file, as today | Written only for host blocks |
| --- | --- | --- |
| Go | `vector.go` | `vector_native.go`, same package |
| Python | `vector.py` | `vector_native.py` |
| TypeScript, Rust | `vector.ts`, `vector.rs` | `vector_native.ts`, `.rs`, which import from the main one |
| C++ | `vector.h`, `.cc` | `vector_native.h`, `.cc` |
| C# | `Vector.cs` | `VectorNative.cs` |

The second file reaches the main one as `./vector.js` in TypeScript (for both bundlers and NodeNext),
`super::vector` in Rust with the two files as sibling modules, `.vector` in Python and `"vector.h"` in C++. The
tests MUST compile that layout.

An import used by a function block is in the main file. It adds a dependency there if it is not from the standard
library.

## 6. Errors

### Parameters and results

A host block is the body of a generated method. A function block is the body of the private helper of
[section 2](#in-a-function).

- Parameters have the casing of [syntax.md, section 6](syntax.md#6-names): `min_cents` is `minCents` in Go and
  TypeScript. A block's signature escapes a name only when the language cannot use it: a keyword, Go's `h` and
  `ctx`, or `cancellationToken` in a C# host method, with the escape of that section: `type` is `type1` in Go.
  Built-in names such as `id` in Python stay, and the imports of a file rename nothing there.
- `<Name>Native`, and `New<Name>Native` in Go, join the collision check of that section, whatever `--lang` says.
- Types are those of the generated signature. A block builds structs with the generated types.
- A host block returns as its language does:

| Language | Success | Failure | Client |
| --- | --- | --- | --- |
| Go | `return v, nil` | `return "", err` | `h.client` |
| Python | `return v` | `raise` | `self.client` |
| TypeScript | `return v;` | `throw` | `this.client` |
| Rust | `Ok(v)` | `?` on any error | `self.client` |
| C++ | `return v;` | `throw` | `client_` |
| C# | `return v;` | `throw` | `this.client` |

In Rust the generated implementation sets `Error = Box<dyn std::error::Error + Send + Sync>`, so SDK errors and
polymorph's own both pass through `?`.

### Mistakes inside a block

- Go blocks SHOULD be parsed with the standard `go/parser`, which gives a line and column in the `.poly` file.
- Type errors in Go, and every error in the other languages, come from that language's compiler and point into the
  generated file. `//line` markers could point them back; that is left for later.
- The formatter and lint guarantees of [functions.md](functions.md#output) do not cover the text of a block. Go
  output still goes through `gofmt`.

## 7. Calling SDKs, and Cloudgear

- polymorph learns nothing about AWS, Google Cloud or Cloudgear, and MUST NOT import Cloudgear. A block is text to
  it.
- A Cloudgear client becomes a `.poly` file: a host with blocks for the SDK calls, and functions for the shared
  rules such as name checks.
- This changes one part of the earlier client plan: the hand-written adapters move from separate files into the
  `.poly` file, beside their signatures. The SDK code is still written once per language.
- SDK responses MUST be turned into polymorph types inside the block. There are no maps on `main` yet.
- Host calls keep their limits: a call is the whole result, and a function reaches one host. A function cannot yet
  call `put_object` and then publish an event; that needs host calls in `let`.
- Writing the infrastructure setup itself in `.poly` is not covered. A setup is a list of statements, and a body is
  one expression.

## 8. Testing

| What | Checked how |
| --- | --- |
| CEL body against each function block | conformance: `cel-go` against the compiled block, on the same cases, with Python's NumPy inputs |
| `require` around a block | conformance, as today |
| host blocks in polymorph's tests | each language compiles and runs a standard-library block against a fake client |
| host blocks in a user's file | not checked by polymorph. The user tests them as their own code |

Conformance runs on the files in `testdata/`, not on a user's file. So a wrong function block in a user's project
would break "every language gives the same result" without any warning. A command such as
`polymorph verify file.poly` closes this: it runs the conformance drivers on that file. Function blocks SHOULD NOT
ship before it.

## 9. Order of work

One pull request each:

1. Scanner and parser: blocks, `imports` and `client`, with error positions and the fuzz test.
2. Host blocks in Go, TypeScript and Python. Another language rejects a block written for it, with a message. The
   check MUST look at the blocks of the language being generated: `ir.File.Features` is per file, so a Rust run of
   a file with only Go blocks would fail.
3. `polymorph verify`.
4. Function blocks in the same three.
5. Rust, C++ and C#.

`.proto` input gets no blocks.

## 10. Choices

| Choice | Taken | Not taken |
| --- | --- | --- |
| Where blocks go | host methods and functions | hosts only: simpler, and nothing can differ from `cel-go` without saying so |
| A host without blocks for a language | that language gets the interface only | compile error, so no language is left without an implementation by accident |
| Function blocks | ship with `polymorph verify` | ship earlier, unchecked |
| End of a block | `}` at the opening line's indentation | backtick fences as in Markdown: no indentation rule, but less like code |
| First languages | Go, TypeScript and Python | all six at once |

One choice is still open, and belongs to the [catalog](catalog.md) design: its entries could use these blocks in
`.poly`, or also keep the one-line `call:` form for `.proto`.
