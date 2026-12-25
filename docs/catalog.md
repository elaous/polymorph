# The function catalog

Status: design, not built. The core has `bytes` and the call node; there is no catalog and `native` lines
are not accepted yet.

The catalog maps one portable function to its equivalent in each language: first the standard libraries, later
third-party packages. It is data, not compiler code, so a mapping is added without changing an emitter.

## An entry

An entry is a portable function, in the same format as any other, with a `native` line for each language that
has an equivalent.

```proto
service Strings {
  // HasPrefix reports whether s starts with prefix.
  rpc HasPrefix(HasPrefixRequest) returns (HasPrefixResponse) {
    option (polymorph.v1.function) = {
      body: "s.startsWith(prefix)"
      native: { language: GO import: "strings" call: "strings.HasPrefix({s}, {prefix})" }
      native: { language: PYTHON call: "{s}.startswith({prefix})" }
      native: { language: TYPESCRIPT call: "{s}.startsWith({prefix})" }
      native: { language: RUST call: "{s}.starts_with({prefix})" }
      native: { language: CPP call: "{s}.starts_with({prefix})" }
      native: { language: CSHARP import: "System" call: "{s}.StartsWith({prefix}, StringComparison.Ordinal)" }
    };
  }
}
```

- The body is the definition. `cel-go` evaluates it, and conformance compares every `native` line with it.
- The body is also the fallback: a language without a `native` line gets the function compiled from the body.
  An entry MUST therefore have a body, or a reference implementation in Go for what CEL cannot express, in which
  case every language needs a `native` line or the function is unavailable there.
- `{name}` is a parameter. The emitter parenthesises an argument when precedence requires it, and MUST NOT
  evaluate an argument twice.

## Equivalents that are not exact

Standard libraries differ in small ways: which characters `trim` removes, how a float is printed, whether an
index counts bytes, UTF-16 units or code points. A mapping states it:

```proto
native: { language: TYPESCRIPT call: "{s}.trim()" differs: "also removes U+FEFF" }
```

- A `native` line without `differs` MUST pass conformance.
- A `native` line with `differs` MUST NOT be used unless the caller sets `allow_differences` on the function.
  Without it, the fallback is used. The difference is then written in the generated documentation comment.
- A mapping MUST NOT be described as exact because it looks equivalent; the test decides.

## Order of work

1. Strings, bytes and math: what CEL and its string extension define already.
2. Encoding and hashing: base64, hex, UTF-8, CRC-32, SHA-256.
3. Sorting, searching and number formatting.
4. Libraries: a `native` line gains a package and a version range, such as
   `package: "numpy" version: ">=2.0"`. A project chooses which packages generated code may import; without
   that choice generated code keeps to the standard library.

Functions that read a clock, a file, the network or a random source are out of scope: they have no reference
result to compare with.

## Where it lives

The catalog starts in `catalog/` in this repository, because its format will change with the compiler. It
moves to its own repository when the format is stable and it is released apart from the compiler.

## Direction

Mappings translate portable functions into each language. Reading existing Go or Python and finding the
portable equivalent uses the same table backwards, but needs a front end for each source language; it is a
separate project.
