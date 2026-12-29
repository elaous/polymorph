# The polymorph source language

Status: design approved on 2026-12-27 (section 8). All eight steps of the plan are built. Statements about "today"
describe the compiler before these steps.

polymorph gets its own source files as the main input. They feed the same compiler core as `.proto` files, which
keep working. Bodies stay [CEL](https://cel.dev), so `cel-go` remains the reference for every result.

```
package vector.v1

// dot returns the dot product of a and b.
function dot(a: list<float64>, b: list<float64>) -> float64 {
  require size(a) == size(b), "a and b must have the same length"
  reduce(lists.range(size(a)), i, acc, 0.0, acc + a[i] * b[i])
}
```

The cost: a small grammar to maintain, for declarations only, and no `buf` or `protoc` tooling on these files. In
return, request and response wrappers, field numbers, options and CEL inside strings disappear.

## 1. Files

| Topic | Decision |
| --- | --- |
| Extension | `.poly`. `.pm` is Perl's. Some map and mesh tools use `.poly` too, so an editor MAY guess wrong |
| Encoding | UTF-8 |
| First line of code | `package vector.v1`, REQUIRED: lower-case names separated by dots |
| Imports | `import "money.poly"`, found beside the file, then in the working directory, as today. A `.proto` file cannot be imported |
| Comments | `//` to the end of the line, the same as in CEL. No block comments |
| Doc comments | the `//` lines directly above a function, constant, struct, field or host method |

The package maps as the protobuf package does today. The file name is the unit name:

| `vector.poly`, `package vector.v1` | Output | Namespace |
| --- | --- | --- |
| Go | `vectorv1/vector.go` | `package vectorv1` |
| Python | `vector_v1/vector.py` | module `vector_v1.vector` |
| TypeScript, Rust | `vector.ts`, `vector.rs` | the module; the package is not used |
| C++ | `vector/v1/vector.h`, `.cc` | `vector::v1` |
| C# | `Vector.cs` | `Vector.V1`, static class `Vector` |

- Several files of one directory and one package compile together, as `.proto` files do today: one output per
  language, named after the last segment of the package that is not a version. Function and struct names MUST be unique
  across them, and they MUST all be `.poly` or all `.proto`.
- There is no `service`. In C#, where a function needs a class, the class takes the output's name. If a struct, a constant or a function
  has that name, ignoring case and `_`, the class is `<Name>Functions`.
- An import brings in the structs of the other file, by their bare names, not its functions. Two structs with one name
  and import cycles MUST be rejected.
- Every struct of the files compiled together is written to the output, used or not. An imported one that is not
  compiled with them is written only if used, into each output, as today.
- Structs are written dependencies first, in order of first use by a signature, as today; unused ones follow in source
  order.
- The files compiled together MUST declare at least one function or constant; an imported file need not.
- An import does not bring in constants.

## 2. Types

| Source | Meaning |
| --- | --- |
| `int8` `int16` `int32` `int64` `uint8` `uint16` `uint32` `uint64` | exact-width integers |
| `float32` `float64` | IEEE 754 |
| `bool` `string` `bytes` | as in [functions.md](functions.md#strings-and-bytes) |
| `list<T>` | `T` is a scalar, `string`, `bytes` or a struct |
| `map<K, V>` | `K` is `string` or an integer, `V` as `T` above; see [functions.md](functions.md#maps) |
| `set<T>` | `T` is `string` or an integer; see [functions.md](functions.md#sets) |
| `Line` | a struct |

A body builds a list with a value such as `[x + y, x]`; see [functions.md](functions.md#expressions).

These are the names the compiler already uses in its messages and conversions, such as `int32(x)`. 8 and 16 bit
integers need no option any more. `int`, `uint`, `float` and `double` MUST be rejected with the name to use instead.

```
// One product in an order.
struct Line {
  name: string
  // Price of one unit in cents.
  unit_cents: int64
  quantity: int32
  note?: string
}
```

- Fields end at a newline or a comma: `struct Point { x: float64, y: float64 }`.
- A struct cannot be declared inside another, or contain itself, directly or indirectly. A field MAY be a struct.
- `name?: T` marks a field that MAY be absent. `has(line.note)` tells whether it is set, and reading an unset one gives
  its zero value. `has` on any other field MUST be rejected. Only a numeric, `bool` or `string` field can be marked: not
  `bytes`, a list, a struct, a parameter or a single result. It is a property of the field, not a type, so there is no
  `optional<T>`.
- `Line{name: n, unit_cents: 5, quantity: int32(1)}` builds a struct. It is CEL's own syntax. Every field that is not
  optional MUST be given, so adding a field never silently means zero. An optional one left out stays unset.

Optional fields and building a struct also work from `.proto`.

Reserved, and rejected with "not supported yet": `array<T, N>`, `enum`, `float16`, `list<list<T>>` and type
parameters such as `function f<T>`. All fit the grammar later without changing old files.

## 3. Functions

- Parameters are `name: type`. No defaults, overloads or variable argument lists.
- `-> T` or `-> (name: T, ...)` is REQUIRED. **One result is a type; two or more are named:**

  ```
  function summarize(a: list<float64>) -> (mean: float64, variance: float64) {
    require size(a) > 0, "a is empty"
    let mean = reduce(a, x, acc, 0.0, acc + x) / float64(size(a))
    let squares = reduce(a, x, acc, 0.0, acc + (x - mean) * (x - mean))
    (mean: mean, variance: squares / float64(size(a)))
  }
  ```

  The rules are in [functions.md](functions.md#named-results).

- `-> stream<T>` gives a list item by item; see [functions.md](functions.md#streams).

## 4. Grammar

Newlines matter only where `NL` appears. `X` is CEL text, kept whole.

```ebnf
file      = package { import } { decl } ;
package   = "package" name { "." name } NL ;
import    = "import" STRING NL ;
decl      = struct | host | [ "private" ] ( function | constant ) ;

constant  = "const" CONSTANT [ ":" SCALAR ] "=" X NL ;

struct    = "struct" UPPER "{" [ field { sep field } [ sep ] ] "}" ;
field     = name [ "?" ] ":" type ;
sep       = "," | NL ;

host      = "host" UPPER "{" signature { NL signature } "}" ;
function  = signature "{" { statement NL } X "}" ;
signature = "function" name "(" [ param { "," param } [ "," ] ] ")" "->" ( type | results | stream ) ;
stream    = "stream" "<" type ">" ;                         (* not in a host block *)
results   = "(" param "," param { "," param } [ "," ] ")" ;   (* not in a host block *)
param     = name ":" type ;
statement = "require" X [ "," X ]
          | "let" name "=" X
          | "let" "(" binding { "," binding } [ "," ] ")" "=" X ;
binding   = name [ ":" name ] ;   (* result, then its local name *)

type      = "list" "<" type ">" | "map" "<" type "," type ">" | "set" "<" type ">" | UPPER | SCALAR ;

name      = lower { "_" ( letter | digit ) { letter | digit } } ;
lower     = letter { letter | digit } ;                       (* a-z, 0-9 *)
UPPER     = "A".."Z" { "A".."Z" | "a".."z" | "0".."9" } ;
CONSTANT  = "A".."Z" { "A".."Z" | "0".."9" } { "_" ( "A".."Z" | "0".."9" ) { "A".."Z" | "0".."9" } } ;
STRING    = '"' { any character except '"', "\" and newline } '"' ;
SCALAR    = one of the names in section 2 ;
NL        = one or more newlines, with any comments between them ;
```

Outside `sep`, `NL` and `X`, whitespace, newlines and comments MAY appear between any two tokens. A comma can be
followed by newlines, and `NL` is optional before `}` and at the end of the file. `package`, `import`, `function`, `let`
and `return` are already reserved in CEL. A parameter, `let` or function MUST NOT be a CEL reserved word (`as`, `break`,
`const`, `continue`, `else`, `false`, `for`, `function`, `if`, `import`, `in`, `let`, `loop`, `namespace`, `null`,
`package`, `return`, `true`, `var`, `void`, `while`), and a field MUST NOT be `in`, `true`, `false` or `null`: CEL
cannot read it. `require` MUST NOT name a parameter, `let` or function. `struct`, `host` and
`private` are keywords only where a declaration starts, so fields and parameters MAY use them.

A parameter, `let`, function, host method or loop variable MUST NOT be `await`, `case`, `catch`, `defer`, `guard`,
`match`, `mut`, `switch`, `throw`, `try` or `yield`. These are kept for later features. A function or host method
MUST NOT be `list` or `set` either. Fields MAY use all of these words unless [section 6](#6-names) rejects the name,
and `.proto` files still accept them.

### Finding and parsing the CEL

One scanner reads the whole file. It uses CEL's rules for strings (`'`, `"`, triple, `r` and `b` prefixes) and comments,
so it never mistakes a bracket or comma inside a string for a real one. An `X` ends:

- in a statement, at a newline outside brackets, unless the last token is a binary operator, `?`, `:`, `,` or `.`; in a
  `require`, also at a comma outside brackets;
- in the result, at the `}` that closes the function. Newlines there are free.

So a long `let` breaks after an operator or inside parentheses.

Each `X` then goes to `cel-go`, unmodified, in the environment of `fn/load/env.go`. **To get file positions for free,
the text passed is the file up to the end of `X`, with every character before `X` except newlines and tabs replaced by a
space.** A trial with the `cel-go` version in use confirmed that parse and type errors then carry the line and column of
the source file. Its default limit of 100,000 code points then counts the whole file, so
`cel.ParserExpressionSizeLimit(-1)` MUST be set and the compiler MUST set its own limit of 1 MiB for a file.

- `c.proto:2:13: Mk: body:1:2: undeclared reference to 'P'` today becomes `c.poly:4:4: mk: undeclared reference to 'P'`.
- Errors found while lowering MUST have the same precision. Columns count code points from 1.
- The scanner and parser report one error per declaration and continue at the next one, so one run shows several.
- Nothing is written when there is any error, as today.

### Constants

```
// MAX_ITEMS is the largest order.
const MAX_ITEMS = 100
const RETRIES: int32 = 3
private const MINUTE = 60 * 1000
const HOUR = 60 * MINUTE
```

- A constant is a number, `bool` or `string`. `bytes`, lists, maps, sets and structs MUST be rejected.
- The value is CEL over literals and the constants declared above it in the same file. It is evaluated once, when the
  file is compiled; a failure is a compile error. NaN, infinities and `-0.0` MUST be rejected, and so is a string over
  1 MiB.
- A written type wins. A single number literal takes it if it fits; any other value MUST already have that type. An
  integer literal is not a float.
- Without a written type, an integer is `int64`, so `5u` is `int64`. Only a value above the `int64` maximum is
  `uint64`, and it needs the suffix: `18446744073709551615u`. A float is
  `float64`. A conversion or another constant keeps its type.
- A body does not widen a constant: with `const SMALL: int8 = 100`, `x + SMALL` needs `x` to be `int8`.
- A conversion that cannot fail keeps the name in the generated code.
- A loop name MUST NOT repeat a constant. A `private const` that nothing reads MUST be rejected.
- A constant MAY stand wherever a literal is required, such as the pattern of `matches`. Its value MUST meet the same
  rules; an expression such as `"a" + SEP` MUST NOT stand there.
- `.proto` files have no constants.

## 5. Modifiers

**There is one modifier, `private`, on functions and constants. Everything else is public.** `host` is a kind of declaration, not a
modifier.

`private` marks a function that only this file calls. It belongs in the source because it is a promise about the public
API that no generator can guess. It MUST NOT change a result. A private function that nothing calls MUST be rejected:
several target compilers warn about one. A private struct is not needed yet.

A private function is always reached through a call.

| Source | Go | Python | TypeScript | Rust | C++ | C# |
| --- | --- | --- | --- | --- | --- | --- |
| `function dot` (today) | `func Dot` | `def dot` | `export function dot` | `pub fn dot` | `Dot` in the namespace and the header | `public static` in a `public static class` |
| `private function dot` (new) | `func dot` | `def _dot` | `function dot` | `fn dot` | anonymous namespace, `.cc` only | `private static` |
| `struct Line` (today) | exported struct and fields | `@dataclass(frozen=True)` | `export interface`, `readonly` fields | `pub struct`, `pub` fields, derives | plain `struct` | `public readonly record struct` |
| compiler's own helpers (today) | unexported | `_name` | not exported | no `pub` | anonymous namespace | `private static` |

The other modifiers:

| Modifier | Where it goes | Why |
| --- | --- | --- |
| `public`, `export`, `pub` | nowhere | the default |
| `internal`, `pub(crate)`, package-private | tuning, later | differs per target and changes no result |
| `protected`, `virtual`, `override`, `abstract`, `sealed`, `shadow`/`new`, `friend`, `final` on classes and methods | do not apply | there are no classes, inheritance or methods |
| `static` | generator | every function is free; C# needs the word, the others do not |
| `const`, `final`, `readonly`, `mut` on values | generator | every value is immutable; emitted where the language has the idiom |
| `const&`, `ref`, `in`, `out` | generator | inputs are read-only views, results are new |
| `throws`, `error`, `Result`, `noexcept` | generator | derived: the compiler knows if a function can fail. C++ gets `noexcept` today when nothing throws or allocates |
| `async` | generator | derived: TypeScript functions that reach a host |
| `inline`, `constexpr`, `[[nodiscard]]`, `#[must_use]`, `partial` | tuning, if ever | idiom or speed; none is emitted today |
| `unsafe`, `volatile`, `synchronized` | do not apply | no pointers, no shared state |
| `deprecated` | source, later | a real API promise, but no one needs it yet |

**The test for a new modifier:** if it changes the result or what callers may rely on in every language, it belongs in
the source. If it only changes how one language writes it, it is a generator default. If a user needs to override that
default, it goes in the tuning section (to-do 6): separate blocks such as `tune csharp { visibility: internal }`. The word
`tune` is reserved; the content is not designed here. Removing every `tune` block MUST NOT change a result or a failure.

## 6. Names

The source has one style, and the compiler MUST reject others: `snake_case` for functions, parameters, fields and `let`;
`PascalCase` for structs and hosts, `UPPER_SNAKE_CASE` for constants. Each generator then applies its language's style, as it does today:

| Source | Go | Python | TypeScript | Rust | C++ | C# |
| --- | --- | --- | --- | --- | --- | --- |
| function `item_count` | `ItemCount` | `item_count` | `itemCount` | `item_count` | `ItemCount` | `ItemCount` |
| parameter `min_cents` | `minCents` | `min_cents` | `minCents` | `min_cents` | `min_cents` | `minCents` |
| field `unit_cents` | `UnitCents` | `unit_cents` | `unitCents` | `unit_cents` | `unit_cents` | `UnitCents` |
| `const MAX_ITEMS` | `MaxItems` | `MAX_ITEMS` | `MAX_ITEMS` | `MAX_ITEMS` | `kMaxItems` | `MaxItems` |
| `private const MAX_ITEMS` | `maxItems` | `_MAX_ITEMS` | `MAX_ITEMS`, not exported | `MAX_ITEMS`, no `pub` | `kMaxItems`, in the `.cc` | `private const MaxItems` |
| parameter `new` | `new1` | `new` | `new1` | `new` | `new_` | `@new` |

- **Public built-in names are errors.** A name in the public API that a target would have to rename or could not
  compile, because a keyword, built-in or framework name has it, MUST be rejected in every target, whatever `--lang`
  says. The error names the clash, and the author MUST rename. The tables below are what is enforced. `.proto` input
  follows the same rule. A name that a target can write unchanged, such as `r#type` or `@class`, MUST NOT be rejected.
- **Local and private names are the generator's problem.** They MAY be renamed: a number in Go and TypeScript, `_` in
  Python and C++, `r#` in Rust, `@` in C#. A parameter is public only in Python and C#, where a caller can name it.
- **Collisions between public names become errors.** Today they get a number without a warning: a message `Total` and a
  function `total` make Go's function `Total1`. A new declaration can then rename an existing API.
  Two names of constants, functions, structs and host interfaces (`<Name>Host`) in one output, two fields of one struct, or two
  methods of one host, MUST be rejected when they are equal after removing `_` and ignoring case, whatever `--lang` says. Local names keep getting numbers.

The words of the targets, which the tables below name:

| Name of the set | Words |
| --- | --- |
| Python keywords | `and`, `as`, `assert`, `async`, `await`, `break`, `class`, `continue`, `def`, `del`, `elif`, `else`, `except`, `finally`, `for`, `from`, `global`, `if`, `import`, `in`, `is`, `lambda`, `nonlocal`, `not`, `or`, `pass`, `raise`, `return`, `try`, `while`, `with`, `yield` |
| Python built-ins | `abs`, `all`, `any`, `bin`, `bool`, `bytearray`, `bytes`, `chr`, `complex`, `ctypes`, `dataclass`, `dict`, `dir`, `divmod`, `enumerate`, `eval`, `exec`, `filter`, `float`, `format`, `hash`, `hex`, `id`, `input`, `int`, `isinstance`, `iter`, `len`, `list`, `map`, `math`, `max`, `memoryview`, `min`, `next`, `object`, `oct`, `open`, `operator`, `ord`, `pow`, `print`, `range`, `re`, `repr`, `reversed`, `round`, `set`, `slice`, `sorted`, `str`, `sum`, `super`, `tuple`, `type`, `vars`, `zip` |
| C++ words | `alignas`, `alignof`, `and`, `and_eq`, `asm`, `assert`, `auto`, `bitand`, `bitor`, `bool`, `break`, `case`, `catch`, `char`, `char8_t`, `char16_t`, `char32_t`, `class`, `co_await`, `co_return`, `co_yield`, `compl`, `concept`, `const`, `const_cast`, `consteval`, `constexpr`, `constinit`, `continue`, `decltype`, `default`, `delete`, `do`, `double`, `dynamic_cast`, `else`, `enum`, `errno`, `explicit`, `export`, `extern`, `false`, `float`, `for`, `friend`, `goto`, `if`, `inline`, `int`, `long`, `main`, `mutable`, `namespace`, `new`, `noexcept`, `not`, `not_eq`, `nullptr`, `offsetof`, `operator`, `or`, `or_eq`, `private`, `protected`, `public`, `register`, `reinterpret_cast`, `requires`, `return`, `short`, `signed`, `sizeof`, `static`, `static_assert`, `static_cast`, `std`, `stderr`, `stdin`, `stdout`, `struct`, `switch`, `template`, `this`, `thread_local`, `throw`, `true`, `try`, `typedef`, `typeid`, `typename`, `union`, `unsigned`, `using`, `virtual`, `void`, `volatile`, `wchar_t`, `while`, `xor`, `xor_eq` |
| TypeScript keywords | `arguments`, `await`, `break`, `case`, `catch`, `class`, `const`, `continue`, `debugger`, `default`, `delete`, `do`, `else`, `enum`, `eval`, `export`, `extends`, `false`, `finally`, `for`, `function`, `if`, `implements`, `import`, `in`, `instanceof`, `interface`, `let`, `new`, `null`, `package`, `private`, `protected`, `public`, `return`, `static`, `super`, `switch`, `this`, `throw`, `true`, `try`, `typeof`, `undefined`, `var`, `void`, `while`, `with`, `yield` |
| C# framework types | `ArgumentException`, `ArgumentOutOfRangeException`, `ArithmeticException`, `ArrayBufferWriter`, `CancellationToken`, `DecoderFallbackException`, `DivideByZeroException`, `Encoding`, `Func`, `GeneratedRegex`, `IBinaryInteger`, `IEnumerable`, `IMinMaxValue`, `INumber`, `IReadOnlyList`, `IndexOutOfRangeException`, `InvalidOperationException`, `KeyNotFoundException`, `List`, `Math`, `MathF`, `OverflowException`, `ReadOnlyMemory`, `ReadOnlySpan`, `Regex`, `RegexOptions`, `Rune`, `StringBuilder`, `StringComparison`, `System`, `Task`, `Utf8` |

**Structs**, and for C# also the class of a file or service:

| Rejected | When | Target |
| --- | --- | --- |
| C# framework types | always; struct or class | C# |
| `IReadOnlySet`, `SortedSet` | the file has sets; struct or class | C# |
| `Deconstruct`, `Equals`, `GetHashCode`, `PrintMembers`, `ToString` | always; struct | C# |
| `I<Name>Host` | the file has the host `<Name>` | C# |
| `ArithmeticError`, `Exception`, `False`, `Final`, `IndexError`, `Iterator`, `LookupError`, `Mapping`, `NamedTuple`, `None`, `OverflowError`, `Protocol`, `Sequence`, `True`, `TypeVar`, `UnicodeDecodeError`, `ValueError`, `ZeroDivisionError` | always | Python |
| `AbstractSet` | the file has sets | Python |
| `Array`, `ArrayLike`, `BigInt`, `Error`, `Generator`, `Map`, `Math`, `Number`, `Promise`, `RangeError`, `ReadonlyMap`, `TextDecoder`, `TextEncoder`, `Uint8Array` | always | TypeScript |
| `ReadonlySet`, `Set` | the file has sets | TypeScript |
| `Box`, `Clone`, `Debug`, `Default`, `Eq`, `Err`, `Error`, `None`, `Ok`, `Option`, `PartialEq`, `Result`, `Self`, `Some`, `String`, `Vec` | always | Rust |
| `Iterator`, `FnOnce` | the file has streams | Rust |
| `BTreeMap` | the file has maps | Rust |
| `BTreeSet` | the file has sets | Rust |
| `Atom` | the file uses `matches` | Rust |
| `From` | a function that calls a host can fail by itself | Rust |
| `PartialOrd` | the file uses `math.least` or `math.greatest` | Rust |
| `Stream` | the file has streams | C++ |
| `RequirementError` | a `require` message is computed or holds a NUL | C++ |

**Public functions:**

| Rejected | When | Target |
| --- | --- | --- |
| Python keywords and built-ins | always | Python |
| TypeScript keywords, such as `delete` | always | TypeScript |
| the name of a helper the file needs, such as `lower_ascii` | the file needs the helper | TypeScript |
| `self`, `super`, `crate` | always | Rust |
| `item_at`, `range_len`, `matches_pattern`, `checked_min`, `checked_max` | always | Rust |
| `to_i8` to `to_u64`, `div_i8` to `div_i64`, `rem_i8` to `rem_i64` | always, for 8, 16, 32 and 64 bits | Rust |
| `started`, `until_error` | the file has streams | Rust |
| `stream` | the file has streams | C++ |
| `requirement_error` | as for the struct | C++ |

**Parameters of public functions:**

| Rejected | When | Target |
| --- | --- | --- |
| Python keywords and built-ins, such as `id`, `type`, `len`, `list` | always | Python |
| `out`, `nameof`, `dynamic`, `nint`, `nuint`, `await`, `var` | always | C# |
| `host` | the function calls a host | Python, C# |
| `cancellation_token` | the function calls a host | C# |
| the name of a public function that this function calls | always | Python |

**Struct fields and named results:**

| Rejected | When | Public name | Target |
| --- | --- | --- | --- |
| Python keywords and `bool`, `bytes`, `dataclass`, `dict`, `float`, `int`, `list`, `str` | always | both | Python |
| `count`, `index` | always | result | Python |
| `set` | the file has sets | both | Python |
| C++ words | always | both | C++ |
| `self`, `super`, `crate` | always | field | Rust |
| `equals`, `get_hash_code`, `to_string`, `deconstruct` | always | both | C# |
| `print_members`, the name of its own struct | always | field | C# |
| `item1`, `item2`, ..., `rest`, `compare_to` | always | result | C# |

**Host methods and their parameters:**

| Rejected | When | Public name | Target |
| --- | --- | --- | --- |
| Python keywords and `bool`, `bytes`, `dataclass`, `dict`, `float`, `int`, `list`, `str` | always | method | Python |
| `set` | the file has sets | method | Python |
| `constructor` | always | method | TypeScript |
| `self`, `super`, `crate` | always | method | Rust |
| the name of a struct or of its host interface | always | method | C++ |
| Python keywords and `self` | always | parameter | Python |
| `cancellation_token` | always | parameter | C# |

**Constants:** a C# framework type or a member of `object`, such as `MATH`, `TASK` or `TO_STRING`, MUST be rejected.

**Packages and files:**

| Rejected | Target |
| --- | --- |
| a package with a part that is one of the C++ words, such as `a.default.v1` | C++ |
| a package, without dots and `_`, that is a Go keyword or `main` | Go |
| a package or file name that is a Python keyword | Python |

- **Package names** that C++ or Python cannot use are rejected for that target only: see
  [names that clash](functions.md#names-that-clash).
- **CEL names.** A function cannot take the name of a CEL function or macro. With `snake_case` this bites more often:
  `trim`, `join` and `split` are rejected today although CEL has them only as methods (`s.trim()`). In `.poly`, the rule SHOULD cover
  only names that CEL calls without a receiver, such as `size`; a trial showed `trim(s)` and `s.trim()` can coexist. New
  catalog functions SHOULD have a prefix, such as `strings.`, so they never take a name from a user.
- **Doc comments.** When the first word is the source name, each generator writes its own name there: `// dot returns`
  becomes `// Dot returns` in Go and stays `dot returns` in Python, which prints `Dot returns` today.

## 7. Effect on what exists

**`.proto` input** stays supported and takes the same bodies. It gets new features only where CEL and protobuf can
already say them, such as building a message. `private`, `let` and file positions are only in `.poly`. What `.proto`
can say maps like this:

| `.proto` | `.poly` |
| --- | --- |
| `rpc` with the function option, request and response messages | `function`, parameters, `-> T` |
| `rpc` with the host option | a `function` in a `host` block |
| `message`, nested message | `struct`; a nested one gets a full name, such as `OrderLine` |
| `optional` field | `name?: type` |
| response with several fields | a `struct` as the result |
| `(polymorph.v1.type) = INT8` | `int8` |
| `require`, `message`, `message_cel`, `body` | `require x, message` and the result |
| several services in one file | several `host` blocks. Functions form one group; to keep separate C# classes, use separate files |
| no package | not allowed: a package MUST be named |

**Compatibility.** Generated code for existing `.proto` files MUST NOT change, except for the doc comment rule. An
equivalent `.poly` file MUST give the same output apart from the source name in the first line and the C# class name.
`compile.File`, `compile.Files` and the command keep their form; the extension picks the front end.

**To-do list.**

| Item | Effect |
| --- | --- |
| 1 Calls | unchanged |
| 2 Several results | done; `.poly` writes the result as a struct |
| 3 Catalog | entries are written in `.poly`; `native` is reserved for their mappings |
| 6 Tuning | gets its place: `tune` blocks |
| 7 Packages | files of one package compile together, in `.poly` as in `.proto`. `import` brings in structs only; calls across packages are not built |
| 4, 5, 8, 9 | unaffected. `float16` is reserved for 8 |

### Implementation plan

One pull request each, in order. Every step MUST leave `go test ./...` passing, follow `CONTRIBUTING.md` and change no
golden file unless the step says so.

1. **Prepare the core.** Give the errors of `fn/lower` a line and column instead of text, and let `load.Function` format
   them; `.proto` messages stay the same. `load.File.Name` already sets the output name, so the `.poly` front end fills it.
2. **Parser.** New package `fn/syntax`: scanner, parser and tree with positions, following section 4. It does not import
   CEL. Test every production, every error position, strings that contain `}` and `,`, CRLF, and a fuzz test that never
   panics.
3. **Loader.** `fn/load` turns that tree into a `load.File`, without `let` and `private`: types, structs and optional
   fields, imports, several files, hosts, `require` and the result, including building a struct. `load.Load` picks the
   front end by extension.
4. **Names.** Style and collision errors for `.poly`, the narrower CEL name rule, the doc comment rule (golden files
   change).
5. **Prove equivalence.** Write a `.poly` twin of each file in `testdata/` and compare its output with the existing golden
   files. Two services become one group. The C# class differs where the service is not named after the file
   (`edges`, `records`). Declarations that test names outside the style, such as
   `message item` in `records`, move to their own `.proto` file first.
6. **`let`.** Make `load.Function` hold an ordered list of `let` and `require`. Lower a `let` with the code of `cel.bind`,
   without its restriction. Evaluate it eagerly in `fn/conformance/reference.go`. Add cases where an early `let` fails.
7. **`private`.** A flag in the IR and the forms of section 5. The conformance drivers skip private functions and test
   them through their callers.
8. **Make it the main input.** Move the README, examples, `about/` and `docs/functions.md` to `.poly`, with `.proto` in
   its own section.

Steps 1 to 5 are a usable first version. A formatter and editor highlighting come after step 8.

## 8. Decisions

Taken by the owner on 2026-12-27.

1. The extension is `.poly`.
2. A function has one result, or two or more named ones.
3. `let` is added, and is evaluated where it is written.
4. `private` is the only modifier; public is the default.
5. `host Name { ... }` blocks declare what the caller implements.
6. `.poly` rejects other name styles and colliding names; `.proto` stays as it is.
7. A `.poly` file cannot import a `.proto` file for now.
8. `.proto` gets new features only where CEL and protobuf can already say them. Its future is decided after step 8.
9. An optional field is written `name?: type`.
