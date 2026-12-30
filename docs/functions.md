# Portable functions

Status: early. `polymorph compile` implements this document for CPU code in all six languages; the format
may still change. The function catalog, packages and modules, automatic optimization and GPU output are not
built yet: see [To do](#to-do).

A portable function is declared once and compiled to readable, dependency-free source in Go, Python,
TypeScript, Rust, C++ and C#. A `.poly` file declares the types and signatures. CEL is the body.

```
package vector.v1

// dot returns the dot product of a and b.
function dot(a: list<float64>, b: list<float64>) -> float64 {
  require size(a) == size(b), "a and b must have the same length"
  reduce(lists.range(size(a)), i, acc, 0.0, acc + a[i] * b[i])
}
```

## Source files

A function is declared in a `.poly` file, whose syntax is described in [syntax.md](syntax.md), or in a `.proto`
file, described in [Protobuf input](#protobuf-input). Both generate the same code, apart from the differences listed
in [syntax.md, section 7](syntax.md#7-effect-on-what-exists). Files compiled together MUST all be of one kind.

The rules below hold for both unless they name one.

## Why CEL, and why its own syntax

- CEL is typed, has no side effects and always terminates. `cel-go` supplies the parser, the type checker
  and an evaluator, and that evaluator defines the correct result of every function.
- `cel-go` is used unmodified: new operations are CEL macros.
- `.poly` declares signatures without the request and response wrappers, field numbers and quoted bodies that
  Protobuf needs. Its grammar covers declarations only; every expression is CEL.
- Generated code MUST NOT depend on a protobuf or CEL runtime. Protobuf's generated classes box, wrap or copy lists
  in several languages, so a `.proto` file is read as a schema only.

## Declarations

- `function name(a: type) -> type { ... }` declares a function with one result.
  `-> (name: type, name: type)` declares [named results](#named-results).
- `require condition, message` is checked in order before the body. A message that is not a literal is evaluated only
  when its `require` is false, and one that can fail MUST be rejected. Without a message, the failure shows the source
  of the condition.
- `let name = expression` names a value, evaluated where it is written. `let (name, ...) = f(x)` reads
  [named results](#named-results).
- `private function` is left out of the public API. One that nothing calls MUST be rejected.
- `const NAME = expression`, or `const NAME: type = expression`, declares a number, `bool` or `string` that is
  evaluated when the file is compiled; see [syntax.md, section 4](syntax.md#constants). `private const` leaves it out
  of the public API.
- Types in this version: the numbers under "Numbers", `bool`, `string`, `bytes`, structs, `list` of those,
  [maps](#maps) and [sets](#sets). A struct is made of these types. Everything else MUST be rejected with its
  position. A result can also be a [stream](#streams).
- `name?: type` marks a struct field that MAY be absent. It MUST be a number, `bool` or `string`.
- The type of the body MUST equal the result type.
- The `//` lines directly above a declaration become the documentation comment of the generated code.
- A documentation comment whose first word is the source name of what it documents takes the generated name instead,
  such as `Dot` for `dot` in Go.

## Structs

An optional field is `name?: type` in `.poly` and `optional` in `.proto`. `has(m.field)` says whether one is set, and reading an unset one gives its zero value. `has` on
any other field MUST be rejected.

`Path{prefix: p, all: true}` builds a struct. Every field that is not optional MUST be
listed; an optional field left out stays unset. Field values fail in the order written.

| Language | An optional field | Unset |
| --- | --- | --- |
| Go | `*T` | `nil` |
| Python | `T \| None` | `None` |
| TypeScript | `name?: T \| undefined` | `undefined` |
| Rust | `Option<T>` | `None` |
| C++ | `std::optional<T>` | `std::nullopt` |
| C# | `T?` | `null` |


In Python only the optional fields after the last required one have a default.

## Calls between functions

A body can call another function of the same file, or of the same service in a `.proto` file, by its name:
`name == '' ? '' : path(region, name)`.

- A call MUST be the whole result of a body, or of a branch of `?:`, `&&`, `||` or `cel.bind`, or the whole value of
  a `let`. It cannot appear in a `require`, an argument or a larger expression.
- A `let` MUST NOT call a function that reaches a host method.
- Arguments are evaluated left to right. The `require` entries of the callee run, and its failure reaches the caller
  unchanged.
- Direct and indirect recursion MUST be rejected, even in a branch that never runs.
- A function that reaches a host method through a call takes the host too, and in Go the context. In TypeScript it is
  `async`.
- A function MUST NOT take the name of a CEL function or macro, such as `size`. In a `.poly` file this covers only
  names that CEL calls without a receiver, so `split` is free there.
- A private function is a non-`pub` `fn` in Rust, sits in an anonymous namespace in the C++ `.cc` file and is
  `private static` in C#.
## Named results

`-> (mean: float64, variance: float64)` declares two or more results, each `snake_case` and of a type that a parameter
can have. One named result MUST be rejected.

- `(mean: a, variance: b)` MUST be the whole body or a whole branch of `?:`, and MUST name every result once, in the
  declared order. It is not a value: a `let`, argument, field or list cannot hold it.
- A function MAY return a call to another one whose result names, types and order are the same. A plain `let` MUST NOT
  hold such a call.
- `let (mean, variance) = summarize(a)` binds results **by name**, in any order. A result that is not needed is left
  out, and `let (mean: m) = summarize(a)` names the local `m`. The value MUST be the call alone. The rules for unused and
  repeated `let` names apply to each name.
- A host method returns one value.
- The type `<Function>Result` MUST NOT clash with another name, whatever the languages generated.

| | Signature | Return |
| --- | --- | --- |
| Go | `func Summarize(a []float64) (mean, variance float64, err error)` | `return mean, variance, nil` |
| Python | `def summarize(a: Sequence[float]) -> SummarizeResult:`, a `NamedTuple` | `return SummarizeResult(mean=mean, variance=variance)` |
| TypeScript | `summarize(a: ArrayLike<number>): { readonly mean: number; readonly variance: number }` | `return { mean, variance };` |
| Rust | `pub fn summarize(a: &[f64]) -> Result<(f64, f64), Error>` | `Ok((mean, variance))` |
| C++ | `SummarizeResult Summarize(std::span<const double> a);`, a `struct` | `return SummarizeResult{.mean = mean, .variance = variance};` |
| C# | `(double Mean, double Variance) Summarize(ReadOnlySpan<double> a)` | `return (mean, variance);` |

- Functions with the same results share one type in Python and C++: the later name is an alias.
| | `let (mean, variance: spread) = summarize(a)` |
| --- | --- |
| Go | `mean, spread, err := Summarize(a)` |
| Python | `mean, spread = summarize(a)` |
| TypeScript | `const { mean, variance: spread } = summarize(a);` |
| Rust | `let (mean, spread) = summarize(a)?;` |
| C++ | `const auto [mean, spread] = Summarize(a);` |
| C# | `var (mean, spread) = Summarize(a);` |

- Rust loses the names, so the documentation comment lists them in order.
- In Go, a top-level `let` with the name and type of a result assigns it. A failure returns zero values.
- A result of a public function MUST NOT have a name that a target cannot keep, such as `count` or `item1`; see
  [names](syntax.md#6-names).

## Maps

`map<K, V>` is a parameter, result or struct field. Keys are strings or integers; values are what a list can hold.

- `{"x": x, "y": y}` builds a map. Entries are computed in the order written. A repeated key fails with
  `duplicate key`, after its value is computed; two equal literal or constant keys are a compile error, also through
  an integer conversion such as `int32(1)`.
- `m[k]` reads a value and fails with `key not found`. `k in m` tests for a key, and `size(m)` counts them.
- A lookup cannot fail, and does not make its function fallible, after `require k in m`, on the right of
  `k in m && ...` and `!(k in m) || ...`, and on the matching side of `?:`. `m` and `k` MUST be a name, a field or,
  for `k`, a constant or the `size` of a name or a field.
- `map`, `filter`, `all`, `exists` and `reduce` walk the keys in ascending order: integers by value, strings by code
  point. Inside such a loop, `m[k]` on the key being walked cannot fail. The same rules as for lists apply otherwise.
- `m.name`, `==` on maps, a list of maps and a map of lists or maps MUST be rejected.
- A returned parameter or field is a copy. A returned map has no guaranteed order, alone or as a named result.

| | Parameter | Result |
| --- | --- | --- |
| Go | `map[K]V` | `map[K]V` |
| Python | `Mapping[K, V]` | `dict[K, V]` |
| TypeScript | `ReadonlyMap<K, V>` | `Map<K, V>` |
| Rust | `&BTreeMap<K, V>` | `BTreeMap<K, V>` |
| C++ | `const std::map<K, V, std::less<>>&` | `std::map<K, V, std::less<>>` |
| C# | `IReadOnlyDictionary<K, V>` | `SortedDictionary<K, V>` |

A C# lookup uses the comparer of the dictionary that the caller passes, so with string keys `m[k]` and `k in m`
MUST fail with `ArgumentException` unless that comparer is ordinal. The caller MUST pass a `Dictionary`,
`SortedDictionary`, `ConcurrentDictionary`, `ImmutableDictionary`, `ImmutableSortedDictionary` (or the builder of an
immutable one) or `FrozenDictionary` whose comparer is `StringComparer.Ordinal`, `EqualityComparer<string>.Default`
or the one that generated code gives its results. Any other implementation, such as `ReadOnlyDictionary`, MUST be
rejected, because its comparer cannot be read. `Dictionary` is ordinal by default; a `SortedDictionary` and an
`ImmutableSortedDictionary` MUST be given `StringComparer.Ordinal`, as they compare by culture unless told. Integer
keys, loops and `size(m)` are not checked.

A C# host method that returns a map with string keys MUST give its `SortedDictionary` `StringComparer.Ordinal`,
otherwise a later lookup throws `ArgumentException`.

## Sets

`set<T>` is a parameter, result or struct field. Items are strings or integers.

- `set(items)` builds a set from any list; equal items merge without a failure.
- `x in s` tests for an item, `size(s)` counts them and `list(s)` gives them in ascending order: integers by value,
  strings by code point.
- To loop, write `list(s).map(...)`. A set as the source of a loop, `==` on sets, a list of sets and a map of sets
  MUST be rejected. `{x, y}` is not CEL.
- A returned parameter or field is a copy. A returned set has no guaranteed order, alone or as a named result.

| | Parameter | Result |
| --- | --- | --- |
| Go | `map[T]struct{}` | `map[T]struct{}` |
| Python | `collections.abc.Set[T]` | `set[T]` |
| TypeScript | `ReadonlySet<T>` | `Set<T>` |
| Rust | `&BTreeSet<T>` | `BTreeSet<T>` |
| C++ | `const std::set<T, std::less<>>&` | `std::set<T, std::less<>>` |
| C# | `IReadOnlySet<T>` | `SortedSet<T>` |

A C# membership test uses the comparer of the set that the caller passes, so with string items `x in s` MUST fail with
`ArgumentException` unless that comparer is ordinal. The caller MUST pass a `HashSet`, `SortedSet`,
`ImmutableHashSet`, `ImmutableSortedSet` or `FrozenSet` with a comparer that the rules for [maps](#maps) accept. Any
other implementation, including an immutable set builder, MUST be rejected. `HashSet` is ordinal by default; a
`SortedSet` and an `ImmutableSortedSet` MUST be given `StringComparer.Ordinal`. Integer items, `list(s)` and
`size(s)` are not checked.

A C# host method that returns a set of strings MUST give its `SortedSet` `StringComparer.Ordinal`, otherwise a later
lookup throws `ArgumentException`.

## Streams

`-> stream<T>` gives the items of a list one at a time. `T` follows the rules of a list element, and `stream` MUST NOT appear anywhere else.

```
function shares(total: int64, parts: list<int64>) -> stream<int64> {
  require total >= 0, "total is negative"
  parts.filter(x, x >= 0).map(x, total / x)
}
```

- The body is any list. These parts give their items as they are asked for:

  | Body | Items |
  | --- | --- |
  | `s.map(...)`, `s.filter(...)` | one source item goes through all steps before the next |
  | `[a, b]` | each element is computed when it is reached |
  | `a + b` | all of `a`, then `b`, which starts when `a` has ended |
  | `c ? a : b` | those of one side; `c` is computed at the first item |
  | a call of a stream function | its items; its `require` and `let` run when the stream reaches the call |
  | any other list | the list is computed at the first item |

- A stream call MUST be such a part. It MUST NOT be the source of `map` or `filter`, the value of a `let`, or occur in a
  `list<T>` function.
- Every `require` and `let` runs at the call. The body runs as items are asked for: one source item goes through all
  steps before the next, and each element of a list value is computed when it is reached.
- A failure in the body arrives in place of the item that failed, after all earlier items. The stream has then ended.
  What the caller does not ask for is not computed.
- So changing `list<T>` to `stream<T>` keeps the items of a run without a failure, but MAY change which failure is
  reported.
- A stream function MUST NOT reach a host method yet.
- A caller MUST NOT iterate a stream twice, or change an argument while iterating.

| | Result | An item fails | End |
| --- | --- | --- | --- |
| Go | `iter.Seq[T]`, or `iter.Seq2[T, error]` | the step gives a zero value and the error | the loop ends |
| Python | `Iterator[T]` | `next` raises | `StopIteration` |
| TypeScript | `Generator<T, void, undefined>` | `next()` throws | `done: true` |
| C# | `IEnumerable<T>` | `MoveNext()` throws | `false` |
| Rust | `impl Iterator` | the item is `Err` | `None` |
| C++ | `Stream<T>`, an input range | `begin()` or `++` throws | the iterator equals `end()` |

Where the call can fail, Go has a second result `error`, Rust returns a `Result`, and the others raise. A Go stream
needs `go 1.26` or newer in the user's `go.mod`.

In Rust the items are `Result<T, Error>` only where an item can fail, and the iterator borrows its `str`, slice and
struct arguments. A call of a stream function is boxed. Where its `str`, list or
struct arguments are computed, it calls a private copy of the function, `name_owned`, that takes them by value.

A C# stream takes a list or `bytes` parameter as `ReadOnlyMemory<T>`, which an array converts to.

In C++ the header defines `Stream<T>`, which can be moved but not copied. A stream copies string and struct arguments.
It borrows list and `bytes` arguments, which MUST outlive it and MUST NOT change while it is read; passing a temporary
vector does not compile.

## Host methods

A `host` block lists what the caller of the generated code implements, for example with a cloud SDK. A host method
has no body, and its parameters and result follow the rules of a function's.

```
host EventBus {
  function put_event(bus: string, detail: string) -> string
}

function publish(bus: string, detail: string) -> string {
  require size(bytes(detail)) <= 262144, "the detail is too large"
  put_event(bus, detail)
}
```

- The methods of a host form one interface, `<Name>Host`. A function that calls one takes it as its first argument.
  Only functions of the same file, or of the same service in a `.proto` file, can call them, and a function MUST NOT
  reach two hosts.
- A host call MUST be the whole result of a body, or of a branch of `?:`, `&&`, `||` or `cel.bind`. It cannot
  appear in a `require`, a `let`, an argument or a larger expression.
- Arguments are evaluated left to right, after every `require`.
- Go passes a `context.Context` first to the function and to the host method, and both return an `error`.
  TypeScript, Rust and C# functions that call the host are asynchronous, as their cloud SDKs are. Python and C++
  calls are synchronous. A failure of the host reaches the caller unchanged.
- A host method MUST NOT take the name of a CEL function or macro, such as `size`. In a `.poly` file this covers only
  names that CEL calls without a receiver.
- A file still needs at least one function.
- Host results are used as they come back: Python and TypeScript do not check their declared widths.
- A Rust host is a trait whose methods return a `Future`. Its `Error` type is the caller's; it MUST implement
  `From` for the module's `Error` when a function can fail on its own.
- A C# host is an interface `I<Name>Host`. Methods and the functions that call them end in `Async` and take a
  `CancellationToken`. They take lists as arrays, since an async method cannot take a span. Another function MUST NOT
  take the name the suffix gives, such as `send_async` beside a `send` that calls a host.
- A C++ host is an abstract class passed by reference.
- The reference evaluator cannot run them, so `testdata/host/` is tested with a fake host in each language
  instead of by conformance.

## Numbers

Every number has an exact width. Each language uses its closest type; where it has none, the generated
code keeps the declared range and precision.

| Type | Go | Rust | C++ | C# | Python | TypeScript |
| --- | --- | --- | --- | --- | --- | --- |
| `int8` | `int8` | `i8` | `std::int8_t` | `sbyte` | `int` | `number` |
| `int16` | `int16` | `i16` | `std::int16_t` | `short` | `int` | `number` |
| `int32` | `int32` | `i32` | `std::int32_t` | `int` | `int` | `number` |
| `int64` | `int64` | `i64` | `std::int64_t` | `long` | `int` | `bigint` |
| `uint8` | `uint8` | `u8` | `std::uint8_t` | `byte` | `int` | `number` |
| `uint16` | `uint16` | `u16` | `std::uint16_t` | `ushort` | `int` | `number` |
| `uint32` | `uint32` | `u32` | `std::uint32_t` | `uint` | `int` | `number` |
| `uint64` | `uint64` | `u64` | `std::uint64_t` | `ulong` | `int` | `bigint` |
| `float32` | `float32` | `f32` | `float` | `float` | `float` | `number` |
| `float64` | `float64` | `f64` | `double` | `double` | `float` | `number` |

- `int64`, `uint64` and `float64` are CEL's own `int`, `uint` and `double`. The others are CEL types that
  polymorph adds, with an overload of each operator, so `cel-go` still checks and evaluates them.
- Both operands of an operator MUST have the same type and the result has that type. There is no implicit
  widening. A conversion is written with the type's name: `int32(x)`, `float32(0.0)`, `float64(x)`.
- A conversion to an integer fails when the value is outside the range or is NaN, and truncates a
  fraction toward zero. A conversion of a literal is evaluated at compile time and MUST be emitted as a
  plain literal.
- Integer operations fail when the result is outside the type's range, at every width. Every `float32`
  operation rounds to `float32` (`Math.fround` in TypeScript).
- `int()`, `uint()` and `double()` MUST be rejected with a message that names `int64`, `uint64` or `float64`.
- The minimum of a signed type divided by `-1`, or its remainder by `-1`, fails at every width.
- Unary minus on an unsigned value MUST be rejected.
- In TypeScript, lists of numbers are `ArrayLike<number>`, so `Float32Array`, `Uint8Array` and plain arrays all
  work, and lists of 64-bit integers are `ArrayLike<bigint>`.
- A value passed from Python or TypeScript outside its declared range is a caller error that generated code
  does not check; the documentation comment states the range.
- Python output MUST convert every number it reads from the caller: integers with `operator.index`, floats with
  `float`, and anything typed `bytes` that is not `bytes` to a `bytes` of its items. NumPy scalars would otherwise
  wrap or round. A list is converted item by item as it is read, so it is not copied. A float given where an
  integer is declared raises `TypeError`. Values handed on unread, such as a returned record, and host results are
  not converted.
- `float16` is not included: Go, Python and stable Rust have no such type. It is reserved for GPU output,
  where it is a storage format.

## Strings and bytes

| Type | Go | Rust | C++ | C# | Python | TypeScript |
| --- | --- | --- | --- | --- | --- | --- |
| `string` parameter | `string` | `&str` | `std::string_view` | `string` | `str` | `string` |
| `string` result | `string` | `String` | `std::string` | `string` | `str` | `string` |
| `bytes` parameter | `[]byte` | `&[u8]` | `std::span<const std::uint8_t>` | `ReadOnlySpan<byte>` | `bytes` | `Uint8Array` |
| `bytes` result | `[]byte` | `Vec<u8>` | `std::vector<std::uint8_t>` | `byte[]` | `bytes` | `Uint8Array` |

- A string is valid Unicode text. Sizes and positions count code points, whatever the language stores.
- `size(b)` counts bytes and `b.at(i)` is the `uint8` at a position. `b[i]` MUST be rejected with a message
  that names `at`: `cel-go` type-checks an added index overload on bytes but fails when it evaluates it.
- `bytes(s)` encodes UTF-8. `string(b)` decodes it and fails on invalid input in every language; no backend
  may substitute a replacement character.
- Parameters are read-only views and are never kept or changed. Results are newly allocated. Writing into a
  buffer that the caller supplies is an optimization and comes with the tuning section.

- Concatenation and ordering follow `cel-go`. A bytes or list result is a new buffer; buffers nested in it
  MAY be shared with the arguments.

### String operations

| CEL | Result |
| --- | --- |
| `a + b` | the concatenation |
| `s.startsWith(t)`, `s.endsWith(t)`, `s.contains(t)` | `bool`; true for an empty `t` |
| `s.split(sep)` | the list of parts, at least one; `''.split(',')` is one empty part |
| `s.strip(cutset)` | `s` without the leading and trailing code points that are in `cutset` |
| `s.rstrip(cutset)` | the same, at the end only |
| `s.lowerAscii()` | `s` with `A` to `Z` lowered and every other code point kept |
| `s.replace(old, new)` | `s` with every `old` replaced by `new`, left to right |
| `s.matches(pattern)` | `bool` |

- `sep`, `cutset`, `pattern` and `old` MUST be non-empty string literals or [constants](syntax.md#5-modifiers), and
  `new` a literal or constant. `split` and `replace` have no limit argument.
- `s.split(sep)[0]` is a proven index.
- `strip` and `rstrip` are additions of polymorph; the others are `cel-go`'s, `split`, `replace` and
`lowerAscii` from `ext.Strings`.

A pattern MUST start with `^` and end with `$`, so it tests the whole string. Between them it takes only what
RE2, Python and ECMAScript read alike:

- literal characters, and ASCII punctuation escaped with `\`;
- classes such as `[a-z_-]` and `[^/]`. In a class, `[`, `]` and `\` MUST be escaped, and `-` too unless it is first
  or last. A negated class matches a newline;
- `*`, `+`, `?`, `{m}`, `{m,}` and `{m,n}` after a character or class, with counts up to 1000.

Groups, `|`, an unescaped `.`, `\d` and similar classes, lazy quantifiers and everything else MUST be rejected.
Python, JavaScript and .NET backtrack: a pattern SHOULD NOT put quantifiers side by side on overlapping classes, as in
`^a*a*a*b$`, when the text is untrusted and long.

No target needs a package at run time:

- Rust and C++ have no regular expression that fits, so the output carries a matcher for this grammar. It takes time
  linear in the text for each atom.
- C# uses `[GeneratedRegex]`, which makes the class `partial`. A pattern with a set that
  holds surrogates or code points above U+FFFF, such as `^[^/]*$`, uses the same matcher instead, because `Regex`
  counts UTF-16 units. So does a pattern that names a code point above U+FFFF.
- A computed `require` message changes the failure types: Rust holds `Cow<'static, str>` in
  `Error::RequirementFailed`, which then is not `Copy`; C++ throws `RequirementError`, an `std::invalid_argument`
  whose `message()` keeps the text after a NUL, where `what()` stops.
- In a C++ file that declares `RequirementError`, every failed `require` throws it. A constant message with a NUL
  also makes a file declare it.

## Expressions

Supported: literals, list, map and set values, parameters, constants, field access, indexing, `size`, `in` on maps
and sets, arithmetic, comparisons, `&&`, `||`, `!`, `?:`, the conversions above, the [string operations](#string-operations), `math.sqrt`, `math.abs`, `math.least`,
`math.greatest`, `lists.range(n)`, `cel.bind`, the `all`, `exists`, `filter` and `map` macros, and
`reduce(list, item, acc, initial, step)`, a left fold.

Functions beyond operators, sizes and conversions are one kind of IR node, a call that names the function. The
[catalog](catalog.md) will map each to its equivalent in every language.

- `math.sqrt` takes a float, `int64` or `uint64`; other integers MUST be converted first. `math.abs`,
  `math.least` and `math.greatest` take every width. `least` and `greatest` also take one list.
- `==` and `!=` take numbers, `bool`, `string` and `bytes`; ordering excludes `bool`. Comparing lists or
  messages, `in` on a list and `exists_one` MUST be rejected. [`has`](#structs) takes an
  optional field.
- `[x + y, x]` is a list value. All elements MUST have one type: `[1, 2.0]` MUST be rejected. They are computed left to
  right, and the first failure is reported. `[?x]` and a list of lists MUST be rejected. `[]`, `{}` and
  `set([])` take the type that their place gives them, such as the result, also as a branch of `?:` or the body of
  `cel.bind`; where nothing does, as in `size([])`, they MUST be rejected.
- `a + b` joins two lists of one element type into a new list. The step of a `reduce` MUST NOT use it on the
  accumulator, or on a value made from it: it would copy the list each time.

Any other function that CEL knows MUST be reported as unsupported at compile time, naming it. It MUST NOT
reach an emitter.

## Semantics

The reference is `cel-go`. Every backend MUST give the same value, or fail where the reference fails.

- Integer arithmetic that overflows, integer division or remainder by zero, and an index outside the list
  are failures. Integer division truncates toward zero and the remainder takes the sign of the dividend.
- Floats are IEEE 754. Folds run left to right. Division by zero gives an infinity or NaN. A backend
  MUST NOT reorder or fuse floating-point operations (Go needs an explicit `float64(x*y)` conversion, C++
  guards itself, see [C++ floating point](#c-floating-point)), so results are equal bit for bit, NaN payloads aside.
- `&&` and `||` stop at the first operand that decides. CEL also absorbs an error in the *left* operand
  when the right one decides; generated code does not, and the compiler MUST reject a left operand that can
  fail. It MUST NOT silently differ.
- `size` of a string counts code points.
- `math.least` and `math.greatest` return the first argument when neither is smaller, so `-0.0` and `0.0`
  keep their order. With floats they fail on a NaN operand, and over an empty list they fail.
- `lists.range(n)` fails when `n` is negative or above 2147483647. The reference is configured with that
  limit.
- A constant expression is evaluated at compile time. One that always fails MUST be rejected.

### What CEL would hide

`cel-go` can drop a failure that generated code would report. The compiler MUST reject these:

- an `all` or `exists` predicate that can fail, because another element may decide;
- a `reduce` whose initial value or step can fail, unless the step always uses the accumulator;
- a `cel.bind` whose value can fail, unless the body always uses the variable;
- a `cel.bind` whose value can fail, when its body can fail in another way before it first reads the variable.
  `cel-go` evaluates the value at that read, so write `q + a[n]`, not `a[n] + q`. A read under `&&` or `||`
  does not count, because the other side can absorb the failure;
- a `map`, `filter` or `reduce` in which a later element can replace an earlier failure with a different one.
  This happens when a part evaluated before the result so far can fail, and the element can fail in more than
  one way: the condition of `map` or `filter`, the condition of a `?:` step, or `t` in `t + acc`. Write
  `acc + t`, or use `filter()` and then `map()`;
- a `reduce` whose initial value can fail, when its step can fail in another way before it reads the accumulator.
  `cel-go` evaluates the initial value at the first read, so write `acc + m[x]`, not `m[x] + acc`.

"Always uses" means that no `&&`, `||`, untaken branch or empty loop can skip it.

### Which failure is reported

A backend MUST report the first failure in left-to-right order, with the same message as every other backend.
A `map` or `filter` is complete before the next operation reads it, and every argument of `math.least` and
`math.greatest` is evaluated before any is compared.

`cel-go` words a NaN inside a list given to `math.least` or `math.greatest` as `no such overload`; it means
`NaN values cannot be ordered`.

- Failures use the language's own convention: an `error` result in Go, an exception in Python, TypeScript,
  C++ and C#, a `Result` in Rust. A function that cannot fail MUST NOT have a failure in its signature.

## C++ floating point

A generated `.cc` file that computes with floats:

- MUST stop the build with `#error` when `__FAST_MATH__`, `__ASSOCIATIVE_MATH__` or `__RECIPROCAL_MATH__` is
  defined, or `__FINITE_MATH_ONLY__` is not zero;
- MUST turn off fused multiply-add where it multiplies floats: `#pragma GCC optimize("fp-contract=off")` for GCC,
  which ignores the standard pragma, and `#pragma STDC FP_CONTRACT OFF` for Clang.

These are not guarded, and the build MUST NOT use them:

- Clang `-ffp-contract=fast` and `-funsafe-math-optimizations`, which override the pragma and define no macro;
- Clang `-fassociative-math` and `-freciprocal-math`, which define no macro;
- x87 arithmetic (`-m32` without SSE, `-mfpmath=387`), which keeps extra precision;
- `-fno-signed-zeros`, and flush-to-zero set at run time, such as by linking with `-ffast-math`;
- a changed rounding mode.

## Names that clash

A name that a target cannot use MUST be rejected for that target; nothing is renamed to avoid it, so a public name
never changes without an error. [syntax.md, section 6](syntax.md#6-names) lists the keywords and built-in names that
MUST be rejected for every target, which includes package names that a target would rename.

- C++: the first segment of a package is a global namespace. It MUST NOT be a name that the C, POSIX or glibc
  headers declare, such as `log`, `system`, `abs`, `exit`, `div` or `size_t`, or a macro such as `linux` or
  `st_mtime`.
- C++: the header path, such as `math.h` for `math.proto` without a package, MUST NOT be that of a C or POSIX
  system header, nor lie in `bits/` or `asm/`: with `-I` on the output directory it would be found first. The whole
  path counts, so `sys/stat.h` is rejected and `a/math.h` is not.
- Go: the file name MUST NOT start with `_` or `.`, nor end in `_test`, `_<os>` or `_<arch>`, such as
  `x_linux.poly`: `go build` would leave the generated file out on some or all platforms.
- Python: the top-level module, `math` for `package math` and `math_v1` for `package math.v1`, MUST NOT be a
  standard library module of Python 3.9 to 3.14, which also covers the modules that generated code imports.

A `.poly` file also rejects some words that are not CEL's as names; see [syntax.md, section 4](syntax.md#4-grammar).

## Protobuf input

A `.proto` file declares the same functions with Protobuf. `buf` and `protoc` accept it: functions are a custom
method option. `returns (stream Item)` is a [stream](#streams) of the type of `Item`'s one field. An input MUST NOT be
a stream, nor anything a host method takes or returns.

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

### Declarations

- Every `rpc` with the `(polymorph.v1.function)` option is a function. One that returns `stream Item` is a
  [stream](#streams): `Item` MUST have one field, which MUST NOT be a list or map.
- The fields of the request message are the parameters, in declaration order.
- A response with one field returns that field's value directly. A response with more fields returns the response
  message, which the body [builds](#structs). A response without fields MUST be rejected.
- `require` is repeated. Each entry is a boolean CEL expression and a message, checked in order before
  the body.
- `message_cel` replaces `message` with a CEL string expression over the parameters, such as
  `"'invalid name: ' + name"`. It is evaluated only when its `require` is false. A message that can fail MUST be
  rejected, and so MUST an entry with both. An entry with neither reports the source of its expression.
- Types in this version: the numbers under "Numbers", `bool`, `string`, `bytes`, `repeated` and `map` of those, and messages
  made of those (read by field, singly or in a list). Everything else MUST be rejected with its position.
- Messages MUST be proto3. A `map` field is a [map](#maps); `bool` keys are rejected. Enums, oneofs, `sint`, `fixed` and `sfixed` integers, recursive messages and
  `google.protobuf` types MUST be rejected.
- `optional` is taken on a scalar field of a message used as a value, such as a configuration passed as one
  parameter. It MUST be rejected on a parameter, a single result, `bytes` and messages.
- The type of the body MUST equal the type of the response.
- Leading comments on the method become the documentation comment of the generated function.
- A documentation comment whose first word is the source name of what it documents takes the generated name instead,
  such as `dot` for `Dot` in Python.
- A body can only build messages that the signatures of the file reach.

### Host methods

An `rpc` with the `(polymorph.v1.host) = {}` option is a host method. The host methods of a service form one
interface, `<Service>Host`.

```proto
service EventBus {
  rpc PutEvent(Event) returns (EventId) { option (polymorph.v1.host) = {}; }

  rpc Publish(Event) returns (EventId) {
    option (polymorph.v1.function) = {
      require: { cel: "size(bytes(detail)) <= 262144", message: "the detail is too large" }
      body: "PutEvent(bus, detail)"
    };
  }
}
```

### Number fields

| Type | Protobuf field |
| --- | --- |
| `int8` | `int32` + `INT8` |
| `int16` | `int32` + `INT16` |
| `int32` | `int32` |
| `int64` | `int64` |
| `uint8` | `uint32` + `UINT8` |
| `uint16` | `uint32` + `UINT16` |
| `uint32` | `uint32` |
| `uint64` | `uint64` |
| `float32` | `float` |
| `float64` | `double` |

Protobuf has no 8 or 16 bit integers. The field option `(polymorph.v1.type)` narrows an `int32` or
`uint32` field: `uint32 level = 1 [(polymorph.v1.type) = UINT8]`. On any other field it MUST be rejected.

## Pipeline

```
.poly  --fn/syntax----> tree -----------.
                                         >--cel-go--> checked AST --lower--> IR --emit--> source
.proto --protocompile--> descriptors ---' 
```

- `fn/load` reads the files and builds one typed CEL environment for each function. `fn/syntax` parses `.poly` files.
- `fn/ir` is the typed tree all backends share. `fn/lower` builds it: it turns comprehensions into explicit loops with an
  accumulator (`reduce`, `filter`, `map`, `all`, `exists`), so no backend has to recognise CEL shapes.
  A loop over `lists.range(n)` is a counting loop and allocates nothing. A `map` or `filter` that feeds
  another loop is fused into it, unless the fused stage can fail: fusion would then change which failure is
  reported, or skip it.
- Lowering decides, once for all backends, which operations can fail. An index is proven when it is the
  counter of a range over `size(x)` and the list is `x`, or a `require` equates the two sizes. A proven
  index has no check of its own. An integer operation whose operand ranges cannot leave the result type
  has no check either.
- A `reduce` whose step is `acc + t`, `t + acc` or `acc - t`, or a `?:` of those and `acc`, is unchecked when
  no partial sum can leave the type: the initial value plus up to the number of steps times `t`. A list is
  taken to have at most 2^48 elements and `lists.range(n)` 2147483647 steps. `t` MUST NOT read `acc`.
- An accumulator of the widest type is the fast choice. A sum of `int8` products in `int64` needs no check; in
  `int32` every addition is checked, which also stops the target compiler from optimizing the loop.
  `reduce(a, x, acc, 0, acc + int64(x) * int64(x))`, not `int32(0)` and `int32(x)`.
- Lowering removes branches on constants, loops without effect and unread locals. It never removes an
  operation that could run and fail.
- Lazy operands in the IR (the branches of `?:` and the right side of `&&` and `||`) never fail. Lowering
  turns the others into statements.
- The IR separates `Index` (a list position or size, the language's natural index type) from `Int64`, with
  an explicit conversion between them.
- `fn/emit/<language>` turns the IR into source. An emitter MUST NOT make a semantic decision; one it needs
  belongs in the IR.

### For emitter authors

`fn/ir` is the contract between lowering and a backend.

- A `Var` is identified by pointer. Only parameter names are unique, so an emitter MUST choose local names
  (`emit.Namer`). Every path of a body ends in `Return` or `Fail`; requirements are ordinary statements.
- Operands evaluate left to right. `Cond.Then`, `Cond.Else` and the right side of `And` and `Or` never fail.
- An operation can fail only where `ir.Failure` says so. A `Checked` flag that is false is a proof; the
  emitter MUST NOT add a check. `Function.Fails` decides the signature.
- A float `Mul` MUST be rounded to its type before any other use.
- `Const.Value` is `int64` for signed kinds and `Index`, `uint64` for unsigned kinds, `float64` for floats
  (already rounded for `float32`; it may be infinite, NaN or `-0.0`), `bool`, `string` or `[]byte`.
- `Index` is the type of `Len`, `RuneCount`, `Count` and a `ForRange` variable. `IndexToInt64` leaves it.
  `At` takes a proven `Index`; `CheckedAt` takes an `int64`. Both also read bytes, giving `uint8`.
- `ForEach.List` is a parameter, local or field. `ForRange.Count` cannot fail and does not change during the
  loop. `ForEach.Item` is nil when unused.
- `NewList.Cap` is set when the final size is known. Its loop follows it and runs one `Append` in every
  iteration, whose `At` holds the position (`ForRange.Var`, or `ForEach.Index`). A backend MAY write by
  position or MAY ignore `At` and append.
- `Let` with a nil value declares a variable that every path assigns before reading it.
- Every list or bytes value that `At` reads at a `ForRange` variable starting at 0 has exactly as many elements as
  the loop has steps, so a backend MAY iterate over it directly. Lowering MUST keep this true.
- `Clone` marks a list or bytes value that would otherwise alias an argument.
- `Has` tests an `optional` field. A `Select` of one reads the zero value when unset. `NewRecord.Fields` follows
  `Message.Fields`, with nil for a field left unset.
- `Call` names a function: `math.sqrt`, `math.abs`, `math.least`, `math.greatest` or a string operation. A backend
  renders it from a table by name. The second argument of `split`, `strip` and `matches` is a constant; a pattern
  comes without its anchors, normalized to escapes that every engine accepts.
- `Fail.Text`, when set, is the message. Neither it nor the statements before it fail.
- `FuncCall` is the value of a `Return`, or its lazy right operand when the callee cannot fail. It is also the value
  of a `Let`, of a `LetResults` (which binds named results) and of a `YieldAll`. The callee can come later in the file.
  `Function.Host` is also set when only a callee needs the host.
- A stream has `Function.Stream` set. `Function.Body` runs at the call and `Function.Items` yields: `Yield` gives one
  item, `YieldAll` all items of a called stream.
- `ListValue`, `MapValue` and `NewSet` build values. `HasKey` tests a map or set, `Lookup` reads a map, and
  `SortedKeys` lists keys or items in ascending order. `Insert` adds a map entry and fails on a repeated key.
- `Discard` uses a local that nothing else reads.
- `File.Features` names what the file uses that a backend may lack. A backend lists what it translates when it
  registers, and `emit.Translate` rejects the file for a language that lacks one, as
  `rust: <feature> is not supported yet`. All six backends translate streams, maps and sets.

## Output

Generated code is meant to be read and reviewed like handwritten code. It MUST:

- use the names, casing, documentation comments and error handling that are normal in the language;
- pass its formatter and strict checks (`gofmt` and `go vet`; `rustfmt` and `clippy -D warnings`; `tsc
  --strict`; `-Wall -Wextra -Werror`; `dotnet build -warnaserror`; `python -m py_compile`);
- use loops rather than chains that allocate intermediate lists, and take inputs without copying
  (`&[f64]`, `std::span<const double>`, `ReadOnlySpan<double>`, `ArrayLike<number>`, `Sequence[float]`);
- carry a generated-code marker on the first line, and only the helpers the file uses;
- mark results that a caller SHOULD NOT drop (`[[nodiscard]]` in C++, `#[must_use]` in Rust), except where the call
  has effects through a host, and enable nullable analysis in C#.

The compiler lays out Rust itself, so that `rustfmt --check` passes with edition 2021 and with edition 2024.
Where the editions disagree, it writes a form that both accept: a `match` on a condition for a short `if` that
ends a block, `Vec::from([..])` for a `vec!` of one long chain, and a separate `use` where version sorting would
reorder names. `#[rustfmt::skip]` marks pattern tables, which keep one atom per line, items that hold text from
the source (native blocks, their imports and client types), and the functions and trait methods whose signature
the editions indent differently: a broken return type after an empty parameter list, on a method of a host trait,
or with several bounds.

Index values stay `number` in TypeScript.
Python writes one package directory, `vector_v1` for `vector.v1`: nested ones can be shadowed by the standard
library.
Targets: Go 1.21 (1.26 for a file with a [stream](#streams)), Python 3.9, TypeScript 5 (ES2022), Rust 2021, C++20 and .NET 8.

## Command

```sh
polymorph compile --lang go,python,typescript,rust,cpp,csharp --out gen vector.poly
```

It writes `gen/<language>/...`. Several files of one directory and one package compile together into one output
per language, named after the last segment of the package that is not a version: `vector` for `vector.v1`.
Function and struct names MUST be unique across them, and `.proto` files MUST import each other by file name
alone. Nothing is written when any function has a problem, and every
problem is reported with its position. Nothing is written either when two outputs would have the same path.

```sh
polymorph verify --lang go,python --seed 1 vector.poly
```

`verify` runs the [conformance](#conformance) check on your files: it compiles the output of each language with
that language's toolchain, runs it on the edge cases and random inputs of the seed, and compares every answer
with `cel-go`. It exits with an error when one differs. `verify` builds and runs the generated code on your
machine, so run it only on files you trust.

- A function that reaches a [host](#host-methods) is skipped, and host implementations are not built. A private
  function is checked through the functions that call it, and is named as skipped when no checked one does.
- A Python [block](native-blocks.md#in-a-function) gets the items of a list, set or map and the fields of a struct
  as the caller passed them. So when a file has one and NumPy 2 is installed, Python runs every case a second time
  with NumPy numbers and bytes. Bools stay Python bools.
- Each language needs its tools on the path: `go`; `python3`; `tsc` and `node`; `rustc`; `g++`, `clang++` and
  `sh`; `dotnet`.
- `cel-go` and each language's build and run have five minutes each. `cel-go` builds every list in memory, so a
  function that ranges over hundreds of millions of elements runs out of memory there.

## Conformance

`fn/conformance` compiles each file of `testdata/functions/`, `testdata/strings/` and `testdata/records/` for each
language. A `.poly` file with a `.proto` twin is left to the test that
compares their output. It runs every function on fixed edge cases and seeded random inputs, and compares the
value, or the failure message, with `cel-go`.
In a function that uses `lists.range`, generated integers between 4097 and 2147483647 are made smaller: the
reference would run out of memory. Values cross the
process boundary as text that keeps every bit (the hexadecimal bits of a double, decimal integers). A language
whose toolchain is missing is skipped locally; with `POLYMORPH_REQUIRE_TOOLCHAINS=1`, as in CI, it MUST
fail instead.

A language adds one file, `fn/conformance/<language>.go`, which imports its emitter and registers a
`Runner`. The runner returns the files of a driver, its build commands and its run command.

The driver reads one case per line from standard input and writes one line per case, in order. A case is the
index of the function among the public functions of `ir.File.Functions` followed by the tokens of its arguments, separated by single
spaces:

| Type | Tokens |
| --- | --- |
| `bool` | `0` or `1` |
| integer | decimal |
| `float32`, `float64` | 8 or 16 hex digits, the IEEE 754 bits |
| `string` | `s` and the hex of its UTF-8 bytes |
| list, `bytes` | the element count, then each element (bytes as `uint8`) |
| map | the entry count, then each key and value |
| set | the item count, then each item |
| message | each field in declaration order; an `optional` one is `0`, or `1` and its value |

The answer is `ok` and the tokens of the result, or `fail s<hex of the failure message>`. A failed `require`
MUST answer with its message. A driver MUST write the entries of a map or set result sorted.

A case of a stream function has one more token, the most items to take, where `-1` means all. The answer is `stream`,
the count, the items, and `end`, `stop` or `fail s<hex>`; a call that fails answers `fail s<hex>`.

## Proof before more work

Before the optimizer or GPU output, five real functions are written in this form. The Go output SHOULD run
within 1.2 times the time of handwritten Go and pass review without edits. Otherwise the approach is
reconsidered. The measured times are 1.00 to 1.06 times handwritten Go.

## To do

In the suggested order. The numbers are stable: a finished item is struck through, not removed.

1. ~~**Calls between functions.**~~ Done, with host methods, string operations and `message_cel`, for all
   six targets.
2. ~~**Several results and message construction.**~~ Done, with `optional` fields, for all six targets.
3. **Function catalog.** More strings, bytes, math and rounding first; see [catalog.md](catalog.md).
4. **Unrolled integer sums.** The optimizer takes four elements per step in a fold that only adds.
   - It MUST apply only to integer sums whose overflow check was proven unnecessary. With a check, a reordered
     partial sum could fail where the original does not.
   - It MUST NOT apply to `float32` or `float64`: reordering changes the result.
   - It MUST be measured inside a real caller, not only alone. A handwritten version made a full vector search
     about 7% faster than the generated loop in Go.
5. **Speed of the other languages.** Only Go has been timed.
6. **Tuning section.** Choices such as unrolling or a caller-supplied buffer, kept apart from the body.
7. **Packages and modules.** Several files of one package compile together. Modules that call across packages
   are not built.
8. **GPU output.** WGSL for functions that run in parallel, with `float16` as a storage format.
9. **MSVC.** The C++ output has only been built with g++ and clang++.
