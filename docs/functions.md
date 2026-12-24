# Portable functions

Status: design for the first version. It covers CPU code. Packages and modules, automatic
optimization and GPU output come later.

A portable function is declared once and compiled to readable, dependency-free source in Go, Python,
TypeScript, Rust, C++ and C#. Protobuf declares the types and signatures. CEL is the body.

```proto
syntax = "proto3";
package vector.v1;

import "polymorph/v1/function.proto";

service Vector {
  // Dot returns the dot product of a and b.
  rpc Dot(DotRequest) returns (DotResponse) {
    option (polymorph.v1.function) = {
      require: { cel: "size(a) == size(b)", message: "a and b must have the same length" }
      body: "reduce(lists.range(size(a)), i, acc, 0.0, acc + a[i] * b[i])"
    };
  }
}

message DotRequest {
  repeated double a = 1;
  repeated double b = 2;
}
message DotResponse { double value = 1; }
```

## Why protobuf and CEL

- Both are used unmodified. Functions are a custom method option and new operations are CEL macros, so
  `buf` and `protoc` accept the files, and there is no grammar to maintain.
- CEL is typed, has no side effects and always terminates. `cel-go` supplies the parser, the type checker
  and an evaluator, and that evaluator defines the correct result of every function.
- Generated code MUST NOT depend on a protobuf or CEL runtime. Protobuf is the schema here, not the
  in-memory format: its generated classes box, wrap or copy lists in several languages.

## Declarations

- Every `rpc` with the `(polymorph.v1.function)` option is a function. Streaming methods MUST be rejected.
- The fields of the request message are the parameters, in declaration order. The response message MUST
  have exactly one field; the function returns that field's value directly.
- `require` is repeated. Each entry is a boolean CEL expression and a message, checked in order before
  the body.
- Types in this version: `double`, `int64`, `bool`, `string`, `repeated` of those, and messages made of
  those (read by field, singly or in a list). Everything else MUST be rejected with its position. In
  particular `float` is rejected: CEL computes in `double`, and silently widening would misstate the cost.
- The type of the body MUST equal the type of the response field. A body cannot construct a message yet.
- Leading comments on the method become the documentation comment of the generated function.

## Expressions

Supported: literals, parameters, field access, indexing, `size`, arithmetic, comparisons, `&&`, `||`, `!`,
`?:`, `double(int)`, `int(int)`, `math.sqrt`, `math.abs`, `math.least`, `math.greatest`, `lists.range(n)`, `cel.bind`, the
`all`, `exists`, `filter` and `map` macros, and
`reduce(list, item, acc, initial, step)`, a left fold.

Any other function that CEL knows MUST be reported as unsupported at compile time, naming it. It MUST NOT
reach an emitter.

## Semantics

The reference is `cel-go`. Every backend MUST give the same value, or fail where the reference fails.

- `int64` arithmetic that overflows, integer division or remainder by zero, and an index outside the list
  are failures. Integer division truncates toward zero and the remainder takes the sign of the dividend.
- `double` is IEEE 754. Folds run left to right. Division by zero gives an infinity or NaN. A backend
  MUST NOT reorder or fuse floating-point operations (Go needs an explicit `float64(x*y)` conversion, C++
  needs `-ffp-contract=off`), so results are equal bit for bit, NaN payloads aside.
- `&&` and `||` stop at the first operand that decides. CEL also absorbs an error in the *left* operand
  when the right one decides; generated code does not, and the compiler MUST reject a left operand that can
  fail. It MUST NOT silently differ.
- `size` of a string counts code points.
- Failures use the language's own convention: an `error` result in Go, an exception in Python, TypeScript,
  C++ and C#, a `Result` in Rust. A function that cannot fail MUST NOT have a failure in its signature.

## Pipeline

```
.proto --protocompile--> descriptors --cel-go--> checked AST --lower--> IR --emit--> source
```

- `fn/load` reads the file and builds one typed CEL environment for each function.
- `fn/ir` is the typed tree all backends share. Lowering turns comprehensions into explicit loops with an
  accumulator (`reduce`, `filter`, `map`, `all`, `exists`), so no backend has to recognise CEL shapes.
  A loop over `lists.range(n)` is a counting loop and allocates nothing.
- Lowering decides, once for all backends, which operations can fail. An index is proven when it is the
  counter of a range over `size(x)` and the list is `x`, or a `require` equates the two sizes. A proven
  index has no check of its own.
- The IR separates `Index` (a list position or size, the language's natural index type) from `Int64`, with
  an explicit conversion between them.
- `fn/emit/<language>` turns the IR into source. An emitter MUST NOT make a semantic decision; one it needs
  belongs in the IR.

## Output

Generated code is meant to be read and reviewed like handwritten code. It MUST:

- use the names, casing, documentation comments and error handling that are normal in the language;
- pass its formatter and strict checks (`gofmt` and `go vet`; `rustfmt` and `clippy -D warnings`; `tsc
  --strict`; `-Wall -Wextra -Werror`; `dotnet build -warnaserror`; `python -m py_compile`);
- use loops rather than chains that allocate intermediate lists, and take inputs without copying
  (`&[f64]`, `std::span<const double>`, `ReadOnlySpan<double>`, `readonly number[]`, `Sequence[float]`);
- carry a generated-code marker on the first line, and only the helpers the file uses.

`int64` is `bigint` in TypeScript, because `number` cannot hold it. Index values stay `number`.
Targets: Go 1.21, Python 3.9, TypeScript 5 (ES2022), Rust 2021, C++20 and .NET 8.

## Command

```sh
polymorph compile --lang go,python,typescript,rust,cpp,csharp --out gen vector.proto
```

It writes `gen/<language>/...`. Nothing is written when any function has a problem, and every
problem is reported with its position.

## Conformance

`fn/conformance` compiles each file of `testdata/functions/` for each language, runs every function on
fixed edge cases and seeded random inputs, and compares value or failure with `cel-go`. Values cross the
process boundary as text that keeps every bit (the hexadecimal bits of a double, decimal integers). A language
whose toolchain is missing is skipped locally; with `POLYMORPH_REQUIRE_TOOLCHAINS=1`, as in CI, it MUST
fail instead.

## Proof before more work

Before the optimizer or GPU output, five real functions are written in this form. The Go output SHOULD run
within 1.2 times the time of handwritten Go and pass review without edits. Otherwise the approach is
reconsidered.

## Later

`float` and fixed-width types, constructing messages, functions that call each other, packages and
modules, a tuning section kept apart from the body, and WGSL for functions that run in parallel.
