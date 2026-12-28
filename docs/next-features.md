# Next language features

Status: proposal. Nothing here is built. It extends [syntax.md](syntax.md) and [functions.md](functions.md). The owner's
decisions are in [section 14](#14-decisions).

| # | Feature | Source | Decision |
| --- | --- | --- | --- |
| 1 | Lazy results | `-> stream<T>` | laziness is in the type, the body does not change, there is no `yield` |
| 2 | List values | `[x + y, x]` | plain CEL |
| 3 | Map values and type | `{"x": x}`, `map<K, V>` | plain CEL; polymorph code visits keys in sorted order |
| 4 | Set values and type | `set([x, y])`, `set<T>` | a function; `list(s)` gives the sorted items |
| 5 | Struct values | `Point{x: x, y: y}` | exists today; no anonymous structs |
| 6 | Several named results | `-> (low: T, high: T)`, `(low: a, high: b)` | read with `let (low, high) = f(x)` |
| 7 | Constants | `const MAX_ITEMS = 100` | the type MAY be written; also `private const` |
| 8 | Reserved words | `match`, `yield`, `mut` and others | first, because it can break files |

**The type always comes from the signature, never from a prefix.** `<int32>[x, y]` would repeat the result type, is not
CEL, and would hide a mistake behind a conversion. `[x, y]` is always a list, never a tuple: in five targets a tuple is a different
type, so one spelling for both would be ambiguous.

**Depends on work in progress.** Calls, string operations, optional fields, struct building and host methods are being
added to Rust, C++ and C#. This plan assumes they land. Only `let (...) = f(x)`, a call inside a stream and private stream
functions depend on it: they need calls in those targets.

**Grammar.** The changes to [syntax.md, section 4](syntax.md#4-grammar); `X` is CEL text:

```ebnf
decl      = struct | host | [ "private" ] ( function | const ) ;
const     = "const" CONSTANT [ ":" SCALAR ] "=" X NL ;
CONSTANT  = upper { upper | digit } { "_" ( upper | digit ) { upper | digit } } ;   (* upper is A-Z *)
signature = "function" name "(" [ param { "," param } [ "," ] ] ")" "->" result ;   (* a host method keeps "->" type *)
result    = type | "stream" "<" type ">" | "(" param "," param { "," param } [ "," ] ")" ;
type      = "list" "<" type ">" | "map" "<" type "," type ">" | "set" "<" type ">" | UPPER | SCALAR ;
statement = "require" X [ "," X ] | "let" name "=" X | "let" "(" bound { "," bound } [ "," ] ")" "=" X ;
bound     = name [ ":" name ] ;
```

## 1. Streams

```
// shares divides total by every part that is not negative.
function shares(total: int64, parts: list<int64>) -> stream<int64> {
  require total >= 0, "total is negative"
  parts.filter(x, x >= 0).map(x, total / x)
}
```

- `T` follows the rules of a list element. `stream` MUST NOT appear in a parameter, field, `let`, host method or another
  type. It is a word only in this position, so nothing needs reserving.
- For CEL the body has type `list<T>`; the loader keeps the stream mark.
- A stream function MUST NOT reach a host method yet (see "Later"), and a `list<T>` function MUST NOT return a call to one.

### What runs when

**At the call:** every `require` and `let`, once, in order. **When an item is asked for:** the body, one item at a time.

| Body, or branch of the body | Items |
| --- | --- |
| `s.map(...)`, `s.filter(...)`, nested | one source item goes through all steps before the next |
| `[a, b]` | each element is computed when it is reached |
| `a + b` | all of `a`, then `b`; `b` starts only when `a` has ended |
| `c ? a : b` | `c` is computed at the first item |
| a call to a stream function | its items; its `require` runs when the stream reaches the call |
| any other list | the list is computed at the first item, then its elements are given |

**Changing `list<T>` to `stream<T>` never changes the items of a run without a failure, but can change which failure is
reported.** In `a.map(x, f(x)).map(y, g(y))` a list runs every `f` first; a stream runs `f` and `g` for item 1, then for item 2.

### Failures

Every target MUST show the same items, then the same failure:

1. A failing `require` or `let` fails **the call**. There is no stream.
2. A failure in the body arrives **in place of the item that failed**, after all earlier items.
3. After a failure the stream **has ended**. Asking again gives the end, not a retry or a later item.
4. **Early stop:** what the caller does not ask for is not computed, so its failure never happens.
5. The signature has a failure only where one is possible, as today, now decided separately for the call and the items.

| | Call can fail | Item can fail | End |
| --- | --- | --- | --- |
| Go | second result `error` | `iter.Seq2[T, error]` gives a zero value and the error, else `iter.Seq[T]` | the loop ends |
| Python | raises | `next` raises | `StopIteration` |
| TypeScript | throws | `next()` throws | `done: true` |
| Rust | `Result<impl Iterator, Error>` | `Item = Result<T, Error>`, else `T` | `None` |
| C++ | throws | `begin()` or `++` throws | `it == end()` |
| C# | throws | `MoveNext()` throws | `false` |

### Iterating again, lifetimes, cleanup

- **A stream is iterated once.** Callers MUST NOT iterate it again. If they do, Go and C# start again with equal items, Python
  and TypeScript give nothing, Rust does not compile and C++ does not allow it. The documentation comment SHOULD say so.
- **Inputs are borrowed until the stream is dropped.** The caller MUST NOT change them in between. Rust enforces this.
  Go, Python, TypeScript and C# keep the memory alive but cannot stop a change.
- **C++ can dangle.** `for (auto x : Shares(9, std::vector<std::int64_t>{3}))` frees the vector before the loop runs
  (confirmed: heap-use-after-free). So in a stream function:
  - a list or `bytes` parameter stays a `std::span`, plus a deleted overload that takes `std::vector<T>&&`. That
    turned the case above into a compile error. The cost: `{}` as an argument becomes ambiguous;
  - strings, structs and maps MUST be taken by value, never as `std::string_view` or `const T&`. A deleted
    `std::string&&` overload is no option: it makes `f("abc")` ambiguous.
- **C# spans cannot live in an iterator** (`CS8344`), so list and `bytes` parameters become `ReadOnlyMemory<T>`. Arrays
  convert by themselves.
- **Cleanup.** A stream owns only memory: no host, file or lock. Stopping early needs no action from the caller.
  Generated Go MUST return as soon as `yield` returns false.

### Generated code

Go:

```go
func Shares(total int64, parts []int64) (iter.Seq2[int64, error], error) {
	if total < 0 {
		return nil, errors.New("total is negative")
	}
	return func(yield func(int64, error) bool) {
		for _, x := range parts {
			if x < 0 {
				continue
			}
			share, err := divInt(total, x)
			if !yield(share, err) || err != nil {
				return
			}
		}
	}, nil
}
```

Python uses a generator expression, or an inner `def` for several parts. Checks MUST NOT be in the generator itself,
where they would run at the first item.

```python
def shares(total: int, parts: Sequence[int]) -> Iterator[int]:
    if total < 0:
        raise ValueError("total is negative")
    return (_divide_int(total, x) for x in parts if x >= 0)
```

TypeScript returns `Generator<bigint, void, undefined>`. After the check (a plain `function*` when nothing runs at the call):

```ts
return (function* () {
  for (let i = 0; i < parts.length; i++) {
    const x = parts[i]!;
    if (x >= 0n) {
      yield divideInt(total, x);
    }
  }
})();
```

Rust. `gen` blocks are unstable (`E0658` on 1.97), so the output is iterator adapters:

```rust
// -> Result<impl Iterator<Item = Result<i64, Error>> + '_, Error>
Ok(until_error(
    parts
        .iter()
        .filter(|&&x| x >= 0)
        .map(move |&x| divide(total, x)),
))
```

- `until_error` is a private helper of about 15 lines on `std::iter::from_fn`. It gives `None` after the first `Err` (rule 3).
- Any loop that gives at most one item per turn becomes `.filter_map(move |&x| { ... })`, with `return None` to skip.
- `a + b` becomes `.chain(...)`, with the second part started late by `std::iter::once_with`.
- `?:` between two iterator types returns `Box<dyn Iterator<Item = T> + '_>`. With several borrowed parameters all share
  one lifetime `'a`.

C++. `Shares` checks `total`, then returns `SharesItems(total, parts)`, a coroutine in the anonymous namespace:

```cpp
Stream<std::int64_t> SharesItems(std::int64_t total,
                                 std::span<const std::int64_t> parts) {
  for (std::int64_t x : parts) {
    if (x >= 0) {
      co_yield Divide(total, x);
    }
  }
}
```

- `std::generator` is C++23, and neither installed compiler has `<generator>` (g++ 13.3, clang++ 18.1 with its library).
  The target is C++20, so the header MUST carry its own `Stream<T>`: a move-only coroutine type of about 80 lines that is
  a `std::ranges::input_range`. A trial version works in both compilers.
- It MUST NOT switch to `std::generator` by a feature test: the return type would then depend on a build flag.
- It goes in the file's namespace behind its own include guard. A stream function is never `noexcept`: the coroutine allocates.

C#. `IEnumerable<long> Shares(long total, ReadOnlyMemory<long> parts)` checks, then uses a local iterator function:

```csharp
return Items();

IEnumerable<long> Items()
{
    for (var i = 0; i < parts.Length; i++)
    {
        var x = parts.Span[i];
        if (x >= 0)
        {
            yield return Divide(total, x);
        }
    }
}
```

### Why there is no `yield` or `<-`

- Several yields are a list: `[x + y, x]`. A generator loop is `map` or `filter`. Joined parts are `+`.
- `<- x + y` would mean "return" or "yield" depending on how many there are, so adding a line would change the result type.
- A `yield` statement would need statement blocks: `for x in list { ... }`, `if`, scopes and an order between `yield` and
  `let`. That is a second body language beside CEL, which the reference evaluator could not run. `while` MUST NOT be
  added: every function terminates.
- Two things cannot be said today, and fit as macros later: `scan(list, item, acc, init, step)` gives every step of a
  `reduce`, such as running totals; `list.flatMap(x, [x, x * 2])` gives several items per item.

### Later

- **Stream parameters**, for `reduce` over a stream. One MUST be read exactly once, as the source of `map`, `filter`,
  `reduce`, `all` or `exists`, never by `size`, an index or inside another loop. Go and Rust would take the form with
  errors, and the first error would end the function unchanged.
- **`reduce(shares(9, a), ...)`** needs calls as a loop source. A stream call in a `let` MUST stay rejected: a `let` is a value.
- **Host streams**, such as paged SDK results, need `AsyncGenerator`, `IAsyncEnumerable`, a context in Go and real
  cleanup on early stop. They need their own design.

## 2. List values

`[x + y, x]` works wherever a list does.

- All elements MUST have one type. `[1, 2.0]` type-checks in CEL as a list of anything, so the compiler MUST reject it.
- Elements are computed left to right, and the first failure is reported. `[?x]` and lists of lists MUST be rejected.
- `a + b` on lists SHOULD follow. It MUST be rejected as the step of a `reduce`: it copies the list each time.

| Language | `[x + y, x]` as a result |
| --- | --- |
| Go | `return []int32{sum, x}, nil`, after `sum, err := addInt(x, y)` |
| Python | `return [_int32(x + y), x]` |
| TypeScript | `return [checkInt32(x + y), x];` |
| Rust | `Ok(vec![x.checked_add(y).ok_or(Error::Overflow)?, x])` |
| C++ | `return {CheckedAdd(x, y), x};` with result `std::vector<std::int32_t>` |
| C# | `return [Add(x, y), x];`, C# 12, the default of .NET 8 |

## 3. Maps

```
function axes(x: int32, y: int32) -> map<string, int32> {
  {"x": x, "y": y}
}

function price(prices: map<string, int64>, name: string) -> int64 {
  name in prices ? prices[name] : 0
}
```

- **Keys:** `string` and every integer type. Not `bool` (no order in Go), floats (NaN, `-0.0`), `bytes`, lists or
  structs. **Values:** what a list can hold.
- **Operations:** `m[k]`, `k in m`, `size(m)`, and `map`, `filter`, `all`, `exists` and `reduce` over the keys. `m.name` as a
  lookup and `m == n` MUST be rejected.
- **A missing key fails** with `key not found`. A lookup guarded by `k in m` cannot fail.
- **A duplicate key fails** with `duplicate key`, after the second entry's value is computed. Equal constant keys are a compile
  error. Last-one-wins would lose data silently.
- Returning a parameter gives a copy.
- **Building one from a list** needs a macro such as `a.toMap(x, key, value)`, later.

### Order

**Generated code MUST visit keys in ascending order: integers by value, strings by code point.** Without it, `reduce` and the
reported failure would differ between languages, and even between two runs in Go. This holds for polymorph's own loops only.

**A returned map or set has no guaranteed order**, in any language. Some result types happen to iterate in order; callers
MUST NOT rely on it, and the documentation comment MUST say so. A caller that needs an order gets a list, such as `list(s)`.

| | Parameter | Result | Order inside |
| --- | --- | --- | --- |
| Go | `map[K]V` | `map[K]V` | sort the keys |
| Python | `Mapping[K, V]` | `dict[K, V]` | `sorted(m)` |
| TypeScript | `ReadonlyMap<K, V>` | `Map<K, V>` | sort with `compareStrings` |
| Rust | `&BTreeMap<K, V>` | `BTreeMap<K, V>` | built in |
| C++ | `const std::map<K, V, std::less<>>&` | the same type by value | built in |
| C# | `IReadOnlyDictionary<K, V>` | `SortedDictionary<K, V>` | sort with `CompareCodePoints` |

- **UTF-16 is the trap.** U+FF5E sorts before U+1F600 by code point and by UTF-8 byte, but after it with JavaScript's default
  `sort()`, which compares UTF-16 units, as C#'s ordinal order does.
  Both backends have a code point comparer for `<`; it MUST be used here and given to `SortedDictionary`.
- TypeScript MUST NOT use a plain object: it moves integer-like keys to the front.
- `all` and `exists` MAY skip the sort, since their predicate cannot fail. So MAY a loop with one possible order.
- Go sorts with `slices.Sort`, which 1.21 has. `slices.Sorted(maps.Keys(m))` needs 1.23, so only a file with a stream
  could use it.

| | `{"x": x, "y": y}` | `prices[name]`, unguarded |
| --- | --- | --- |
| Go | `return map[string]int32{"x": x, "y": y}` | `price, ok := prices[name]`, then `if !ok { return 0, errKey }` |
| Python | `return {"x": x, "y": y}` | `if name not in prices: raise LookupError("key not found")` |
| TypeScript | `return new Map([["x", x], ["y", y]]);` | `prices.get(name)`, then a test for `undefined` |
| Rust | `BTreeMap::from([("x".to_owned(), x), ("y".to_owned(), y)])` | `prices.get(name).copied().ok_or(Error::KeyNotFound)?` |
| C++ | `return {{"x", x}, {"y", y}};` | `prices.find(name)`, then a test for `end()` |
| C# | `new SortedDictionary<string, int>(CodePoints) { { "x", x }, { "y", y } }` | `if (!prices.TryGetValue(name, out var price))` |

- Literal keys are written in sorted order when no value can fail; else values go to locals first, in source order.
- Keys that could be equal are inserted one by one with a check: `_, found := out[k]`, `insert(...).is_some()`,
  `emplace(...).second`, `TryAdd`.
- Python MUST NOT raise `KeyError`: its text gets quotes, `'key not found'`.

## 4. Sets

`set([x, y])` builds one; equal items merge without a failure. Items have the types of map keys.

- **Operations:** `x in s`, `size(s)`, and `list(s)`, the sorted items.
- **To loop, write `list(s).map(...)`.** CEL's checker accepts only lists and maps as a range (confirmed). This also makes the
  order visible in the source.
- `set(items)` takes any list, so a set can be built from data of any size.
- `{x, y}` is not CEL. Union and intersection come later. A user's function cannot be named `set` or `list` any more.

| | Parameter | Result | `set([x, y])` | `list(s)` |
| --- | --- | --- | --- | --- |
| Go | `map[T]struct{}` | same | `out := make(map[T]struct{}, 2)`, then one assignment each | keys, then `slices.Sort` |
| Python | `collections.abc.Set[T]` | `set[T]` | `{x, y}` | `sorted(s)` |
| TypeScript | `ReadonlySet<T>` | `Set<T>` | `new Set([x, y].sort(...))` | spread, then sort |
| Rust | `&BTreeSet<T>` | `BTreeSet<T>` | `BTreeSet::from([x, y])` | `iter().cloned().collect()` |
| C++ | `const std::set<T>&` | `std::set<T>` | `{x, y}` | copy to a vector |
| C# | `IReadOnlySet<T>` | `SortedSet<T>` | `[x, y]`, or with the comparer for strings | copy to an array |

### Empty values

`[]`, `{}` and `set([])` have no type of their own; `cel-go` gives them "anything".

- They MUST be accepted where the context gives the type: the result, the other branch of `?:`, a struct field, a call argument, one
  side of `+`. The loader's test for equal types needs an exception for them, and lowering needs the expected type.
- They MUST be rejected in a `let` or as a loop source: `let empty has no single type`, as today.

## 5. Structs

`Point{x: x, y: y}` stays the only form. An anonymous `struct {x: 10}` MUST NOT be added: Rust and C++ have no
such type that a signature can use. For values that only leave together, use section 6.

## 6. Several named results

```
function summarize(a: list<float64>) -> (mean: float64, variance: float64) {
  require size(a) > 0, "a is empty"
  let mean = reduce(a, x, acc, 0.0, acc + x) / float64(size(a))
  let squares = reduce(a, x, acc, 0.0, acc + (x - mean) * (x - mean))
  (mean: mean, variance: squares / float64(size(a)))
}

function spread(a: list<float64>) -> float64 {
  let (mean, variance) = summarize(a)
  math.sqrt(variance) / mean
}
```

- Two or more results, in `snake_case`, each with a type a parameter can have. One named result MUST be rejected.
- `(mean: a, variance: b)` MUST be the whole result or a whole branch of `?:`, and MUST name every result once, in the
  declared order. It is not a value: no `let`, argument, field, list or stream can hold it.
- A function MAY return a call to another one whose result names, types and order are the same.
- `let (...)` binds **by name**, in any order; a result that is not needed is left out. `let (mean: m) = f(a)` renames.
  Binding by position would let two `float64` values swap silently. The usual rules for unused and repeated `let` names hold.

**Parsing.** `(` name `:` is never valid CEL, so the scanner can find it at any depth. Replacing `(` and its `)` by `{`
and `}` gives a CEL map literal of the same width, so error columns stay right. After parsing and before the type check,
each replaced literal becomes a struct value of a hidden message. A trial confirmed the parse, the rewrite and the columns.
Only the replaced positions MUST be rewritten: a user's `{mean: 1}` is a map with a variable as its key.

**Calls in `let`.** `let x = f(a)` and `let (...) = f(a)` MUST become legal when the call is the whole value. A `let` is
evaluated where it stands, so the order is clear. In the IR, `Let` then accepts a `FuncCall`, and a new `LetResults`
binds several variables. Calls inside larger expressions stay rejected, and so do host calls in a `let`, for now.

| | Signature | Return | Caller |
| --- | --- | --- | --- |
| Go | `func Summarize(a []float64) (mean, variance float64, err error)` | `return mean, squares / float64(len(a)), nil` | `mean, variance, err := Summarize(a)` |
| Python | `def summarize(a: Sequence[float]) -> SummarizeResult:` | `return SummarizeResult(mean=mean, variance=...)` | `mean, variance = summarize(a)` |
| TypeScript | `summarize(a: ArrayLike<number>): { readonly mean: number; readonly variance: number }` | `return { mean, variance: ... };` | `const { mean, variance } = summarize(a);` |
| Rust | `pub fn summarize(a: &[f64]) -> Result<(f64, f64), Error>` | `Ok((mean, ...))` | `let (mean, variance) = summarize(a)?;` |
| C++ | `SummarizeResult Summarize(std::span<const double> a);` | `return {.mean = mean, .variance = ...};` | `const auto [mean, variance] = Summarize(a);` |
| C# | `(double Mean, double Variance) Summarize(ReadOnlySpan<double> a)` | `return (mean, ...);` | `var (mean, variance) = Summarize(a);` |

- Python's type is a `NamedTuple`, so callers can unpack it or read `.mean`. C++ gets a plain `struct`. The name
  `<Function>Result` MUST join the collision check, whatever the languages chosen.
- Go: a top-level `let` with the name and type of a result assigns it (`mean = ...`). Any other local with that name gets
  a number. A failure returns explicit zeros. Without a failure there is no `err`.
- Rust loses the names, so the documentation comment MUST list them in order.

## 7. Constants

```
// MAX_ITEMS is the largest order.
const MAX_ITEMS: int64 = 100
const RETRIES = 3
private const MINUTE: int64 = 60 * 1000
```

- Types: numbers, `bool` and `string`. Not `bytes`, lists, maps or structs: Go has no constant of those.
- A name is `UPPER_SNAKE_CASE`; any other style MUST be rejected. Each generator applies its language's style.
- The value is CEL over literals and constants declared **above** it. `cel-go` evaluates it once, at compile time; a
  failure is a compile error at its position. A string is `&str` in Rust and `std::string_view` in C++.
- NaN, infinities and `-0.0` MUST be rejected. Go has no such constants: its `const zero float64 = -0.0` is `+0` (confirmed).
- Constants join the public name check of [syntax.md, section 6](syntax.md#6-names): `MAX_ITEMS` and a function
  `max_items` MUST be rejected. A loop name MUST NOT repeat a constant's name. A private constant and a local can meet
  in a generated name (`maxItems` in Go); the local gets a number. An unused `private const` MUST be rejected.
- An import does not bring in constants, as with functions. A file MAY hold constants and no function.
- In the IR, `Const` gets an optional name. Folding and bounds see the value; an emitter prints the name.

### The type

**A written type wins.** A single number literal takes it if it fits: `const MASK: uint32 = 255`. Any other value MUST
already have that type, as today: `int32(60) * int32(60)`. An integer literal is not a float: write `1.0`.

**Without a written type:**

| Value | Type |
| --- | --- |
| an integer expression with no conversion and no constant in it | the first of `int8`, `int16`, `int32`, `int64` that holds the result; else `uint64` |
| any other expression with an integer result, such as `int64(5)` or `OTHER * OTHER` | the type the expression has |
| a float | `float64`; `float32` needs `: float32` or `float32(...)` |
| `bool`, `string` | the same |

- `0`, `100` and `-128` are `int8`; `128` is `int16`; `60 * 1000` is `int32`.
- The value decides, not the `u` suffix: `5u` is `int8`. Only a result above the `int64` maximum is unsigned, and CEL
  needs the suffix to write one: `18446744073709551615u`.
- The expression is evaluated first, in CEL's `int` or `uint`, and narrowed after. An overflow there is a compile error.

### What a narrow type means in a body

polymorph does not widen ([functions.md](functions.md#numbers)), and an integer literal in a body is `int64`. With
`const LIMIT = 100`, which is `int8`:

| Expression | Result |
| --- | --- |
| `x + LIMIT`, `x` is `int32` | compile error; write `x + int32(LIMIT)` |
| `size(a) <= LIMIT`, `lists.range(LIMIT)`, `LIMIT + 1` | compile error; write `int64(LIMIT)`, or `int8(1)` |
| `x + LIMIT`, `x` is `int8` | compiles; fails with an overflow when `x` is above 27 |
| `LIMIT * int8(2)`, `LIMIT * LIMIT` | always fails, so it is a compile error |
| `int32(LIMIT) * int32(LIMIT)` | `int32` 10000 |

- A constant that meets `size`, an index or an `int64` value SHOULD be declared `int64`.
- A conversion of a named constant that cannot fail SHOULD keep the name in generated code, not become a plain literal:
  `int64(MaxItems)` in Go, `BigInt(MAX_ITEMS)` in TypeScript, `i64::from(MAX_ITEMS)` in Rust. A conversion that cannot
  hold the value is a compile error.

**Without a written type, a new value can change the public type.**

| Change | Effect |
| --- | --- |
| `127` to `128`, `int8` to `int16` | Go, Rust, C++ and C# declare another type, and callers can stop compiling. In `.poly`, `x + LIMIT` with `x` of `int8` no longer compiles; `int32(LIMIT)` still does |
| `2147483647` to `2147483648`, `int32` to `int64` | also TypeScript changes, from `number` to `bigint`; `int32(LIMIT)` no longer compiles |

A public constant SHOULD therefore declare its type.

### Generated code

`const MAX_ITEMS = 100`, so `int8`:

| Source | Go | Python | TypeScript | Rust | C++ | C# |
| --- | --- | --- | --- | --- | --- | --- |
| `const` | `const MaxItems int8 = 100` | `MAX_ITEMS: Final[int] = 100` | `export const MAX_ITEMS = 100;` | `pub const MAX_ITEMS: i8 = 100;` | `inline constexpr std::int8_t kMaxItems = 100;` | `public const sbyte MaxItems = 100;` |
| `private const` | `const maxItems int8 = 100` | `_MAX_ITEMS: Final[int] = 100` | `const MAX_ITEMS = 100;` | `const MAX_ITEMS: i8 = 100;` | `constexpr`, anonymous namespace, `.cc` | `private const sbyte MaxItems = 100;` |

## 8. Reserved words

`match`, `switch`, `case`, `yield`, `await`, `try`, `catch`, `throw`, `defer`, `guard` and `mut` MUST be rejected in `.poly`
as the name of a parameter, `let`, function, host method, named result or loop variable. Fields stay free.

- They form a second list beside `reserved` in `fn/load/poly.go`: these are not CEL words. `.proto` files keep accepting them.
- `set` and `list` SHOULD be rejected as function names in the same step (section 4).
- No `.poly` file under `testdata/` or `examples/` uses any of the 11.

## 9. Language versions

| | Target today | Needed here | Fallback |
| --- | --- | --- | --- |
| Go | 1.21 | 1.26 or newer for a file with a stream | none; other files stay on 1.21 |
| Rust | edition 2021 | the same | adapters instead of `gen` |
| C++ | C++20 | the same | own `Stream<T>` instead of `std::generator` |

Python 3.9, TypeScript 5 (ES2022) and .NET 8 are enough as they are. TypeScript output MUST NOT use iterator helpers such as
`.map()`, which are newer. The targets are in [functions.md](functions.md#output); the 1.24 in `go.mod` is for the compiler itself.
A file with a stream needs `iter` and `range` over a function; polymorph supports them from Go 1.26, and the
documentation MUST say that the user's `go.mod` needs `go 1.26` or newer.

## 10. Protobuf input

Bodies are shared, so list, map and struct values work in `.proto` too. The rest follows the rule that `.proto` gets only what
Protobuf can already say:

| Feature | `.proto` |
| --- | --- |
| stream | `returns (stream Item)`, where `Item` has one field. Rejected today. A client stream stays rejected |
| map | a `map<string, int32>` field. `bool` keys rejected |
| named results | already a response with several fields, returned as a struct. No change |
| set type, constants, `let`, reserved words | not available |

## 11. Conformance

- **Expected items.** `cel-go` gives a list or a failure, not the items before the failure. The reference therefore walks the result:
  parts of `+` in order, one branch of `?:`, each element of a literal. For `map` and `filter` it replaces the innermost
  source by a one-item list and evaluates the whole chain once per item. A trial on `a.filter(x, x >= 0).map(x, 100 / x)`
  gave the right items and failure. A stream case MAY therefore also test failures that
  [functions.md](functions.md#which-failure-is-reported) excludes for lists.
- **Maps in the reference.** A trial showed that `cel-go` keeps the last of two equal keys without a failure, visits keys in random order, and
  cannot look up the widths polymorph adds (`invalid qualifier type`). The reference MUST replace map literals and
  lookups, after the type check, with calls to its own functions, and pass its own sorted map for parameters.
- **Case line:** a stream function has one more token, the most items to take; `-1` means all.
- **Answer:** `fail s<hex>` when the call fails, else `stream`, the count, the items, and `end`, `stop` or `fail s<hex>`.
- **Laziness:** for each case with a failure after `n` items there MUST be one that takes `n`, and it MUST answer `stop`. An
  eager backend fails it.
- **After the end or a failure** the driver MUST ask once more and get the end. Go is excepted: its loop cannot.
- **Maps and sets:** the count, then the entries. A result has no guaranteed order, so every driver MUST sort them by key
  before writing. The order inside is tested by functions whose value or failure depends on it, such as a `reduce` that
  concatenates keys. Key cases MUST include U+FF5E with U+1F600, negative integers and the limits of each type.
- **Named results** use the encoding of a struct. C++ streams SHOULD also run under AddressSanitizer.
- **Constants** are printed once. Cases MUST include both sides of each type limit (`127`, `128`, `-128`, `-129` and so
  on), a value above the `int64` maximum, `5u`, a float, and a function that overflows `int8` with a constant.
- **Compile errors** (tests of `fn/load` and `fn/lower`): a constant mixed with another width, `LIMIT * LIMIT` past the
  type, a name in another style, and a name that collides with a function.

## 12. Order of work

One pull request each. Every step MUST pass the checks in `CONTRIBUTING.md`, add a file under `testdata/`, and update
`syntax.md` and `functions.md`. No existing golden file changes in any step.

1. **Reserved words**, with `set` and `list` as function names. Only `fn/load`.
2. **Constants.** Parser, loader, type inference, name on `ir.Const` and through conversions, six emitters, collisions.
3. **List values.** `ir.ListValue`, type of empty lists, six emitters. Then **`+` on lists**, on its own.
4. **Feature gate.** `ir.File.Restricted` is all or nothing. Each feature SHOULD be a named entry that a backend supports
   or not, so a step can ship for some languages.
5. **Calls in `let`**, single result. Needs calls in Rust, C++ and C#, or the gate.
6. **Named results:** the signature and the result, without `let (...)`. Then, in its own pull request, `let (...)`.
7. **Streams, front end:** parser, loader, the split of `Fails` into call and items, `ir.Yield`, the reference and the driver
   protocol. Only a `map`/`filter` chain or a list value. Go first, as the model. The Go driver's `go.mod` says `go 1.21`,
   and CI takes its Go version from `go.mod` (1.24): both MUST move to 1.26 or newer for stream files.
8. **Streams in Python and TypeScript**, then **C#**, then **C++** with `Stream<T>`, then **Rust**.
9. **Stream parts:** `+`, `?:` and calls, with `ir.YieldAll` for a call.
10. **Maps:** types, parameters, lookup, `in` and `size`; then literals; then loops in sorted order.
11. **Sets.**

Maps and sets (steps 10 and 11) MUST NOT be built before the streams. In step 7, `Function.Body` keeps what runs at the
call, and a new `Function.Items` holds the statements that yield. A `Fail` inside `Items` ends the stream.

## 13. What was checked

The forms above come from hand-written files that compiled and ran. The `shares` example gave the same items and failures in all six.

- **Go** 1.27.5 with `go 1.23` in `go.mod`: `go vet`, `gofmt`. **Rust** 1.97: `clippy-driver -D warnings`, edition 2021, the
  `shares` file also with 2024. **C#**: .NET 8 SDK, `-warnaserror`.
- **Python** 3.9 and 3.13 with `mypy --strict`. **TypeScript**: `tsc --strict` 5.0.4 and 6.0.3, ES2022, Node 22.
- **C++**: g++ 13.3 and clang++ 18.1, `-std=c++20` with the warnings of the conformance tests; streams with AddressSanitizer in g++.

**Not checked:** Go with `go 1.26` in `go.mod`; MSVC; `std::generator`; clang++ with AddressSanitizer (its runtime is not installed here); the speed of any
stream or map; in the reference, the replacement for maps, and streams with `+`, `?:` or calls.

## 14. Decisions

Taken by the owner on 2026-12-28.

1. `require` and `let` run at the call.
2. A stream is iterated once.
3. C++ streams borrow lists and copy strings, structs and maps.
4. A file with a stream needs Go 1.26 or newer.
5. Rust returns several results as a tuple.
6. `let (...)` binds by name.
7. A constant's type MAY be omitted. An integer constant then has the smallest type that holds its value, signed if a
   signed type can.
8. Constants are `UPPER_SNAKE_CASE` in the source; each language applies its own style.
9. A duplicate map key fails; equal set items merge.
10. A returned map or set has no guaranteed order.
11. A set is looped over with `list(s)`.
12. Maps are not built before streams.
