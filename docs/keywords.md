# Keyword and operator inventory

Input for choosing the common syntax of `.poly` files ([syntax.md](syntax.md)). Lists were read on 2026-12-28 from the
sources below. Nothing here changes the compiler.

## Sources

| Language | Version | Source |
| --- | --- | --- |
| Go | Go 1.27 (specification dated 2026-05-26) | https://go.dev/ref/spec |
| Rust | Rust Reference, `master`, edition 2024 (stable is 1.101.0) | https://doc.rust-lang.org/reference/keywords.html<br>https://doc.rust-lang.org/reference/tokens.html |
| Python | Python 3.15 | https://docs.python.org/3.15/reference/lexical_analysis.html |
| TypeScript | TypeScript 7.1.2 | https://www.npmjs.com/package/typescript/v/7.1.2 (`dist/ast/scanner.js`, `enums/syntaxKind.d.ts`) |
| Kotlin | Kotlin 2.5.0 | https://kotlinlang.org/docs/keyword-reference.html |
| Swift | The Swift Programming Language 6.4 | https://docs.swift.org/swift-book/documentation/the-swift-programming-language/lexicalstructure/<br>https://docs.swift.org/swift-book/documentation/the-swift-programming-language/declarations/ |
| C# | C# 15 (language reference), checked against the draft-v8 standard | https://learn.microsoft.com/dotnet/csharp/language-reference/keywords/<br>https://learn.microsoft.com/dotnet/csharp/language-reference/operators/<br>https://github.com/dotnet/csharpstandard/blob/draft-v8/standard/lexical-structure.md |
| C++ | Working draft of the C++ standard (`main` branch, C++26 and later) | https://eel.is/c++draft/lex.key<br>https://github.com/cplusplus/draft/blob/main/source/lex.tex |
| CEL | CEL language definition, `master` | https://github.com/google/cel-spec/blob/master/doc/langdef.md |
| polymorph | this branch | `fn/syntax/parse.go`, `fn/load/poly.go`, `docs/syntax.md` |

Notes:

- Go: Cross-checked with `go/token` of go1.27.5.
- Python: Cross-checked with the `keyword` module of 3.13, which lacks only `lazy`.
- TypeScript: The handbook has no complete list, so the lists come from the scanner of the published package. Categories follow the ranges of its `SyntaxKind` enum. The installed 6.0.3 differs only by lacking `source`.
- Swift: The book's keyword lists are incomplete: its own note says so for contextual keywords. Operators are not a closed token set, because code can define new ones; the table takes them from the guide.
- C#: Reserved keywords are identical in both sources.
- C++: The keyword table matches that of draft N5032. Preprocessor directive names are left out.
- No keyword list is unverified. The concept rows and the short meanings in the operator table are editorial: a script
  checks that each word or symbol exists in its language, not that it is filed under the right concept.
- Division and range meanings come from the Go specification, the Rust operator and range expression chapters, the
  Python expression chapter, MDN (JavaScript division and remainder), Kotlin's numbers and ranges pages, the Swift
  guide, the C# arithmetic and member access references, and the C++ draft. CEL's specification gives no rounding rule
  for `int / int` or the sign of `%`; the values here are those of `cel-go` 0.33.4, which polymorph uses.

  - https://doc.rust-lang.org/reference/expressions/operator-expr.html
  - https://doc.rust-lang.org/reference/expressions/range-expr.html
  - https://docs.python.org/3.15/reference/expressions.html
  - https://developer.mozilla.org/docs/Web/JavaScript/Reference/Operators/Division and `.../Remainder`
  - https://kotlinlang.org/docs/numbers.html and https://kotlinlang.org/docs/ranges.html
  - https://docs.swift.org/swift-book/documentation/the-swift-programming-language/basicoperators/
  - https://learn.microsoft.com/dotnet/csharp/language-reference/operators/arithmetic-operators
  - https://learn.microsoft.com/dotnet/csharp/language-reference/operators/member-access-operators
  - https://eel.is/c++draft/expr.mul

## 1. Comparison by concept

| Mark | Meaning |
| --- | --- |
| `word` | keyword |
| *`word`* | contextual keyword: a name elsewhere |
| `word`‡ | reserved, with no meaning yet |
| `word`† | predeclared or library name, not a keyword |
| empty | the language has no such word |

A cell lists words, not every way to do something. Go makes a name public by capitalizing it, Python marks privacy with
`_`, C++ writes `public:` sections, and many languages spell generics, optionals and error returns with symbols.
The CEL column shows what the language definition reserves or predeclares. CEL has expressions only.
C++ integer widths are minimums. Its exact-width types (`std::int32_t`) and `std::string` are library names.

### Declarations

| Concept | Go | Rust | Python | TS | Kotlin | Swift | C# | C++ | polymorph | CEL |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| named function | `func` | `fn` | `def` | `function` | `fun` | `func` |  |  | `function` | `function`‡ |
| anonymous function word | `func` |  | `lambda` | `function` | `fun` |  | `delegate` |  |  |  |
| record | `struct` | `struct` | `class` | `interface` *`type`* `class` | *`data`* `class` | `struct` | `struct` *`record`* `class` | `struct` `class` | `struct` |  |
| class and construction |  |  | `class` | `class` `new` *`constructor`* | `class` `object` *`constructor`* *`init`* | `class` `init` `deinit` | `class` `new` | `class` `new` `delete` |  |  |
| interface or contract | `interface` | `trait` |  | `interface` | `interface` | `protocol` | `interface` | `concept` | `host` |  |
| implement or extend |  | `impl` |  | `implements` `extends` | *`by`* | `extension` | *`extension`* |  |  |  |
| enum |  | `enum` |  | `enum` | *`enum`* `class` | `enum` | `enum` | `enum` |  |  |
| union |  | *`union`* `enum` |  |  | *`sealed`* |  | *`union`* | `union` |  |  |
| type alias | `type` | `type` | *`type`* | *`type`* | `typealias` | `typealias` | `using` | `using` `typedef` |  |  |
| constant | `const` | `const` `static` |  | `const` | *`const`* `val` | `let` `static` | `const` `readonly` | `const` `constexpr` `constinit` `consteval` |  |  |
| local binding | `var` | `let` `mut` |  | `const` `let` `var` | `val` `var` | `let` `var` | *`var`* | `auto` | `let` | `let`‡ |
| module or namespace | `package` | `mod` `crate` |  | *`namespace`* *`module`* `package` | `package` |  | `namespace` | `namespace` *`module`* | `package` | `package`‡ `namespace`‡ |
| import | `import` | `use` `extern` | `import` `from` *`lazy`* | `import` *`from`* | *`import`* | `import` | `using` `extern` *`alias`* | *`import`* | `import` | `import`‡ |
| generic constraint |  | `where` |  |  | *`where`* | `where` | *`where`* | `concept` `requires` `template` `typename` |  |  |
| generated or derived accessor |  |  |  | *`get`* *`set`* *`accessor`* | *`get`* *`set`* *`field`* | *`get`* *`set`* *`willSet`* *`didSet`* | *`get`* *`set`* *`init`* *`add`* *`remove`* *`value`* *`field`* |  |  |  |
| precondition or assertion |  |  | `assert` | *`asserts`* |  |  |  | `contract_assert` `static_assert` *`pre`* *`post`* | `require` |  |

### Visibility and other modifiers

| Concept | Go | Rust | Python | TS | Kotlin | Swift | C# | C++ | polymorph | CEL |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| public |  | `pub` |  | `public` `export` | *`public`* | `public` `open` | `public` | `public` `export` |  |  |
| private |  | `priv`‡ |  | `private` | *`private`* | `private` `fileprivate` | `private` *`file`* | `private` | `private` |  |
| protected |  |  |  | `protected` | *`protected`* |  | `protected` | `protected` |  |  |
| module or assembly only |  | `crate` |  |  | *`internal`* | `internal` *`package`* | `internal` |  |  |  |
| static or type member |  | `static` |  | `static` | *`companion`* | `static` `class` | `static` | `static` |  |  |
| no further override or subclass |  | `final`‡ |  |  | *`final`* *`sealed`* | *`final`* | `sealed` *`closed`* | *`final`* |  |  |
| overridable |  | `virtual`‡ |  |  | *`open`* | `open` *`dynamic`* | `virtual` | `virtual` |  |  |
| override |  | `override`‡ |  | *`override`* | *`override`* | *`override`* | `override` | *`override`* |  |  |
| abstract |  | `abstract`‡ |  | *`abstract`* | *`abstract`* |  | `abstract` |  |  |  |
| hide or shadow |  |  |  |  |  |  | `new` |  |  |  |
| mutability and passing |  | `mut` `ref` `move` |  | *`readonly`* | `val` *`out`* *`vararg`* | `inout` `borrowing` `consuming` *`mutating`* *`nonmutating`* | `readonly` `ref` `in` `out` `params` *`scoped`* | `mutable` `const` `volatile` |  |  |
| inlining |  |  |  |  | *`inline`* *`noinline`* *`crossinline`* |  |  | `inline` |  |  |
| foreign or unsafe |  | `unsafe` `extern` *`safe`* |  |  | *`external`* |  | `extern` `unsafe` `fixed` | `extern` `asm` |  |  |
| split or platform |  |  |  |  | *`expect`* *`actual`* |  | *`partial`* |  |  |  |

### Control flow

| Concept | Go | Rust | Python | TS | Kotlin | Swift | C# | C++ | polymorph | CEL |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| conditional | `if` `else` | `if` `else` | `if` `else` `elif` | `if` `else` | `if` `else` | `if` `else` `guard` | `if` `else` | `if` `else` |  | `if`‡ `else`‡ |
| multiway branch | `switch` `case` `default` `select` | `match` | *`match`* *`case`* | `switch` `case` `default` | `when` `else` | `switch` `case` `default` `where` | `switch` `case` `default` *`when`* | `switch` `case` `default` |  |  |
| iteration | `for` `range` | `for` `in` `loop` `while` | `for` `in` `while` | `for` *`of`* `in` `while` `do` | `for` `in` `while` `do` | `for` `in` `while` `repeat` | `for` `foreach` `in` `while` `do` | `for` `while` `do` |  | `for`‡ `while`‡ `loop`‡ |
| jumps | `break` `continue` `goto` `fallthrough` | `break` `continue` | `break` `continue` | `break` `continue` | `break` `continue` | `break` `continue` `fallthrough` | `break` `continue` `goto` | `break` `continue` `goto` |  | `break`‡ `continue`‡ |
| return | `return` | `return` | `return` | `return` | `return` | `return` | `return` | `return` |  | `return`‡ |
| generator |  | `gen`‡ `yield`‡ | `yield` | `yield` |  |  | *`yield`* | `co_yield` `co_return` |  |  |
| scope cleanup | `defer` |  | `with` | *`using`* `with` | *`finally`* | `defer` | `using` `lock` |  |  |  |
| empty statement |  |  | `pass` |  |  |  |  |  |  |  |

### Error handling

| Concept | Go | Rust | Python | TS | Kotlin | Swift | C# | C++ | polymorph | CEL |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| raise | `panic`† |  | `raise` | `throw` | `throw` | `throw` | `throw` | `throw` |  |  |
| try |  | `try`‡ | `try` | `try` | `try` | `do` `try` | `try` | `try` |  |  |
| handle | `recover`† |  | `except` | `catch` | *`catch`* | `catch` | `catch` *`when`* | `catch` |  |  |
| always run |  |  | `finally` | `finally` | *`finally`* |  | `finally` |  |  |  |
| declares failure | `error`† |  |  |  |  | `throws` `rethrows` |  | `noexcept` |  |  |

### Async and concurrency

| Concept | Go | Rust | Python | TS | Kotlin | Swift | C# | C++ | polymorph | CEL |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| asynchronous function |  | `async` | `async` | *`async`* | *`suspend`* | *`async`* | *`async`* |  |  |  |
| wait |  | `await` | `await` | *`await`* |  | `await` | *`await`* | `co_await` |  |  |
| tasks, channels, isolation | `go` `chan` `select` |  |  |  |  | *`actor`* `nonisolated` | `lock` | `thread_local` |  |  |

### Types

| Concept | Go | Rust | Python | TS | Kotlin | Swift | C# | C++ | polymorph | CEL |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| boolean | `bool`† | `bool`† | `bool`† | *`boolean`* | `Boolean`† | `Bool`† | `bool` | `bool` | `bool` | `bool`† |
| 32-bit signed | `int32`† | `i32`† | `int`† | *`number`* | `Int`† | `Int32`† | `int` | `int` | `int32` |  |
| 64-bit signed | `int64`† | `i64`† | `int`† | *`bigint`* | `Long`† | `Int64`† | `long` | `long` `long` | `int64` | `int`† |
| 64-bit unsigned | `uint64`† | `u64`† |  |  | `ULong`† | `UInt64`† | `ulong` | `unsigned` `long` `long` | `uint64` | `uint`† |
| 32-bit float | `float32`† | `f32`† |  |  | `Float`† | `Float`† | `float` | `float` | `float32` |  |
| 64-bit float | `float64`† | `f64`† | `float`† | *`number`* | `Double`† | `Double`† | `double` | `double` | `float64` | `double`† |
| character | `rune`† | `char`† |  |  | `Char`† | `Character`† | `char` | `char` `char8_t` `char16_t` `char32_t` `wchar_t` |  |  |
| string | `string`† | `str`† `String`† | `str`† | *`string`* | `String`† | `String`† | `string` |  | `string` | `string`† |
| byte or byte string | `byte`† | `u8`† | `bytes`† |  | `ByteArray`† | `UInt8`† | `byte` | `unsigned` `char` | `bytes` | `bytes`† |
| list |  |  | `list`† |  |  |  |  |  | `list` | `list`† |
| map | `map` |  | `dict`† |  |  |  |  |  | `map`‡ | `map`† |
| any value | `any`† |  |  | *`any`* *`unknown`* | `Any`† | `Any` | `object` *`dynamic`* |  |  |  |
| no value |  |  |  | `void` *`never`* *`undefined`* | `Unit`† `Nothing`† | `Void`† | `void` | `void` |  | `void`‡ |
| opaque or existential |  | `dyn` `impl` |  | *`unique`* |  | *`some`* |  |  |  |  |
| type query | `type` | `typeof`‡ |  | `typeof` *`keyof`* *`infer`* |  | *`Type`* | `typeof` `sizeof` | `decltype` `typeid` `sizeof` `alignof` |  | `type`† |

### Literals, receivers and expression words

| Concept | Go | Rust | Python | TS | Kotlin | Swift | C# | C++ | polymorph | CEL |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| true and false | `true`† `false`† | `true` `false` | `True` `False` | `true` `false` | `true` `false` | `true` `false` | `true` `false` | `true` `false` | `true` `false` | `true` `false` |
| absent value | `nil`† |  | `None` | `null` *`undefined`* | `null` | `nil` *`none`* | `null` | `nullptr` |  | `null` |
| receiver |  | `self` `Self` |  | `this` `super` | `this` `super` | `self` `Self` `super` | `this` `base` | `this` |  |  |
| cast and type test |  | `as` |  | *`as`* *`is`* `instanceof` *`satisfies`* | `as` `is` | `as` `is` | `as` `is` | `static_cast` `dynamic_cast` `const_cast` `reinterpret_cast` |  |  |
| membership |  |  | `in` | `in` | `in` |  |  |  |  | `in` |
| logic as words |  |  | `and` `or` `not` |  |  |  | *`and`* *`or`* *`not`* | `and` `or` `not` |  |  |
| delete | `delete`† |  | `del` | `delete` |  |  |  | `delete` |  |  |

## 2. Operators and punctuation

Brackets `()`, `[]`, `{}`, the comma and compound assignments (`+=` and so on) are left out: all eight languages have them.
An empty cell means that the language gives the symbol no use of its own. `<` and `>` compare everywhere and also delimit generics
in Rust, TypeScript, Kotlin, Swift, C#, C++ and polymorph. `//` starts a comment in every column except Python. In the
polymorph column, `?` marks an optional field and is part of `?:`.

| Symbol | Go | Rust | Python | TS | Kotlin | Swift | C# | C++ | polymorph | CEL |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `+` | add, concat | add | add, concat | add, concat | add, concat | add, concat | add, concat | add | add, concat | add, concat |
| `-` | subtract, negate | subtract, negate | subtract, negate | subtract, negate | subtract, negate | subtract, negate | subtract, negate | subtract, negate | subtract, negate | subtract, negate |
| `*` | multiply, pointer | multiply, deref | multiply, unpack | multiply | multiply, spread | multiply | multiply, pointer | multiply, deref | multiply | multiply |
| `/` | int truncates | int truncates | always float | float; bigint truncates | int truncates | int truncates | int truncates | int truncates | int truncates | int truncates |
| `%` | remainder, sign of dividend | remainder, sign of dividend | modulo, sign of divisor | remainder, sign of dividend | remainder, sign of dividend | remainder, sign of dividend | remainder, sign of dividend | remainder, sign of dividend | remainder, sign of dividend | remainder, sign of dividend |
| `//` |  |  | floor division |  |  |  |  |  |  |  |
| `**` |  |  | power | power |  |  |  |  |  |  |
| `==` | equal | equal | equal | loose equal | equal | equal | equal | equal | equal | equal |
| `===` |  |  |  | strict equal | same object | same object |  |  |  |  |
| `!=` | not equal | not equal | not equal | loose not equal | not equal | not equal | not equal | not equal | not equal | not equal |
| `<=>` |  |  |  |  |  |  |  | three-way compare |  |  |
| `&&` | and | and |  | and | and | and | and | and | and | and |
| `\|\|` | or | or |  | or | or | or | or | or | or | or |
| `!` | not | not (also bitwise), macro | in f-string conversion | not, non-null assertion | not | not, force unwrap | not, null-forgiving | not | not | not |
| `!!` |  |  |  |  | non-null assertion |  |  |  |  |  |
| `&` | bit and, address | bit and, borrow | bit and | bit and, type intersection |  | bit and | bit and, address | bit and, address, reference |  |  |
| `\|` | bit or | bit or, pattern or, closure | bit or, pattern or | bit or, type union |  | bit or | bit or | bit or |  |  |
| `^` | xor, complement | xor | xor | xor |  | xor | xor, index from end | xor |  |  |
| `&^` | and not |  |  |  |  |  |  |  |  |  |
| `~` | type constraint |  | complement | complement |  | complement | complement | complement |  |  |
| `<<` | shift | shift | shift | shift |  | shift | shift | shift |  |  |
| `>>>` |  |  |  | unsigned shift |  |  | unsigned shift |  |  |  |
| `&+` |  |  |  |  |  | wrapping add |  |  |  |  |
| `++` | statement only |  |  | increment | increment |  | increment | increment |  |  |
| `?` |  | return early on error |  | conditional, optional member | nullable type | optional, conditional | nullable type, conditional | conditional | optional field, conditional | conditional |
| `?:` |  |  |  |  | elvis: default if null |  |  |  |  |  |
| `??` |  |  |  | default if null or undefined |  | default if nil | default if null |  |  |  |
| `?.` |  |  |  | optional access | safe access | optional chaining | null-conditional access |  |  |  |
| `..` |  | range, end excluded |  |  | range, end included |  | range, end excluded |  |  |  |
| `..=` |  | range, end included |  |  |  |  |  |  |  |  |
| `..<` |  |  |  |  | range, end excluded | range, end excluded |  |  |  |  |
| `...` | variadic, spread | old range pattern | Ellipsis value | spread, rest |  | range, end included |  | parameter pack |  |  |
| `->` |  | return type, function type | return annotation |  | lambda, when branch, function type | return type | pointer member | pointer member, trailing return type | return type |  |
| `=>` |  | match arm |  | arrow function |  |  | lambda, switch arm, expression body |  |  |  |
| `<-` | channel send and receive | unused token |  |  |  |  |  |  |  |  |
| `:=` | declare and assign |  | assign inside expression |  |  |  |  |  |  |  |
| `=` | assign | assign | assign | assign | assign | assign | assign | assign | bind a let |  |
| `::` |  | path |  |  | member reference |  | namespace alias | scope |  |  |
| `:` | label, slice, case | type annotation | type annotation, slice, block | type annotation | type annotation | type annotation | label, base list, conditional | label, base list, conditional | type annotation, conditional | conditional, map entry |
| `.` | member | member | member | member | member | member | member | member | member, package | member |
| `^^` |  |  |  |  |  |  |  | reflect |  |  |
| `@` |  | pattern binding | decorator, matrix multiply | decorator | annotation, label | attribute | verbatim name |  |  |  |
| `#` |  | attribute, raw string | comment | private member |  | directive |  | preprocessor |  |  |
| `$` |  | macro variable |  |  | string template |  |  |  |  |  |
| `_` | blank identifier | wildcard | wildcard in match |  | unused | wildcard | discard |  |  |  |
| `` ` `` | raw string |  |  | template string |  | escaped identifier |  |  |  |  |
| `;` | terminator, optional | terminator | optional separator | terminator, optional | separator, optional | separator, optional | terminator | terminator |  |  |

### Where one symbol means different things

| Symbol | Trap |
| --- | --- |
| `/` | Python and TypeScript `number` give `7 / 2 == 3.5`; the others give `3` for integers |
| `%` | `-7 % 2` is `1` in Python and `-1` where the sign follows the dividend |
| `//` | floor division in Python (`-7 // 2 == -4`), a comment elsewhere |
| `**` | power in Python and TypeScript only |
| `^` | exclusive or in most languages, never power; C# also uses it to index from the end |
| `..` | end excluded in Rust and C#, included in Kotlin |
| `...` | a range with its end in Swift; spread or variadic elsewhere |
| `?:` | a default for null in Kotlin; TypeScript, Swift, C#, C++, CEL and polymorph write `a ? b : c` |
| `?` | error propagation in Rust, nullability in Kotlin and C#, optional in Swift and TypeScript |
| `!` | logical not in front of a value; after it, an unchecked unwrap in TypeScript, Swift and C# |
| `->` | return type in Rust, Python, Swift and polymorph; a lambda in Kotlin; a pointer member in C# and C++ |
| `=>` | a function in TypeScript and C#, a match arm in Rust |
| `==` | TypeScript needs `===` to compare without conversion |

## 3. Full lists

### Go

**Keywords** (25)

```text
break case chan const continue default defer else fallthrough for func go goto if import interface
map package range return select struct switch type var
```

**Predeclared identifiers (not keywords; a program can redeclare them)** (44)

```text
any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune
string uint uint8 uint16 uint32 uint64 uintptr true false iota nil append cap clear close complex
copy delete imag len make max min new panic print println real recover
```

### Rust

**Strict keywords** (39)

```text
_ as async await break const continue crate dyn else enum extern false fn for if impl in let loop
match mod move mut pub ref return self Self static struct super trait true type unsafe use where
while
```

**Reserved for future use** (14)

```text
abstract become box do final gen macro override priv try typeof unsized virtual yield
```

**Weak (contextual) keywords** (5)

```text
'static macro_rules raw safe union
```

**Built-in type names used below (not keywords)** (10)

```text
bool i32 i64 u64 f32 f64 u8 char str String
```

### Python

**Keywords** (35)

```text
and as assert async await break class continue def del elif else except False finally for from
global if import in is lambda None nonlocal not or pass raise return True try while with yield
```

**Soft keywords** (5)

```text
match case _ type lazy
```

**Built-in type names used below (not keywords)** (7)

```text
bool int float str bytes list dict
```

### TypeScript

**Reserved words** (36)

```text
break case catch class const continue debugger default delete do else enum export extends false
finally for function if import in instanceof new null return super switch this throw true try typeof
var void while with
```

**Reserved in strict mode (modules are strict)** (9)

```text
implements interface let package private protected public static yield
```

**Contextual keywords** (40)

```text
abstract accessor any as assert asserts async await bigint boolean constructor declare defer from
get global infer intrinsic is keyof module namespace never number object of out override readonly
require satisfies set source string symbol type undefined unique unknown using
```

### Kotlin

**Hard keywords** (31)

```text
as as? break class continue do else false for fun if in !in interface is !is null object package
return super this throw true try typealias typeof val var when while
```

**Soft keywords** (19)

```text
by catch constructor context delegate dynamic field file finally get import init param property
receiver set setparam value where
```

**Modifier keywords** (29)

```text
abstract actual annotation companion const crossinline data enum expect external final infix inline
inner internal lateinit noinline open operator out override private protected public reified sealed
suspend tailrec vararg
```

**Special identifiers** (2)

```text
field it
```

**Built-in type names used below (not keywords)** (12)

```text
Boolean Int Long ULong Float Double String Char ByteArray Any Unit Nothing
```

### Swift

**Reserved keywords** (59)

```text
_ Any as associatedtype await borrowing break case catch class consuming continue default defer
deinit do else enum extension fallthrough false fileprivate for func guard if import in init inout
internal is let nil nonisolated open operator precedencegroup private protocol public repeat
rethrows return self Self static struct subscript super switch throw throws true try typealias var
where while
```

**Keywords that begin with `#`** (12)

```text
#available #colorLiteral #else #elseif #endif #fileLiteral #if #imageLiteral #keyPath #selector
#sourceLocation #unavailable
```

**Contextual keywords** (29)

```text
associativity async convenience didSet dynamic final get indirect infix lazy left mutating none
nonmutating optional override package postfix precedence prefix Protocol required right set some
Type unowned weak willSet
```

**In the declaration grammar, absent from the keyword lists above** (2)

```text
actor macro
```

**Built-in type names used below (not keywords)** (10)

```text
Bool Int32 Int64 UInt64 Float Double String Character UInt8 Void
```

### C#

**Keywords** (77)

```text
abstract as base bool break byte case catch char checked class const continue decimal default
delegate do double else enum event explicit extern false finally fixed float for foreach goto if
implicit in int interface internal is lock long namespace new null object operator out override
params private protected public readonly ref return sbyte sealed short sizeof stackalloc static
string struct switch this throw true try typeof uint ulong unchecked unsafe ushort using virtual
void volatile while
```

**Contextual keywords** (49)

```text
add allows alias and ascending args async await by closed descending dynamic equals extension field
file from get global group init into join let managed nameof nint not notnull nuint on or orderby
partial record remove required safe scoped select set unmanaged union value var when where with
yield
```

### C++

**Keywords** (82)

```text
alignas alignof asm auto bool break case catch char char8_t char16_t char32_t class concept const
consteval constexpr constinit const_cast continue contract_assert co_await co_return co_yield
decltype default delete do double dynamic_cast else enum explicit export extern false float for
friend goto if inline int long mutable namespace new noexcept nullptr operator private protected
public register reinterpret_cast requires return short signed sizeof static static_assert
static_cast struct switch template this thread_local throw true try typedef typeid typename union
unsigned using virtual void volatile wchar_t while
```

**Alternative operator spellings (reserved)** (11)

```text
and and_eq bitand bitor compl not not_eq or or_eq xor xor_eq
```

**Identifiers with special meaning (contextual)** (6)

```text
final import module override post pre
```

### CEL

**Language keywords** (4)

```text
false in null true
```

**Reserved, never an identifier or function name** (17)

```text
as break const continue else for function if import let loop package namespace return var void while
```

**Standard macro, function and type names (not reserved)** (16)

```text
has all exists exists_one map filter size int uint double bool string bytes list type null_type
```

### polymorph

**Declaration and statement words** (8)

```text
package import struct host function private require let
```

**Type names** (14)

```text
int8 int16 int32 int64 uint8 uint16 uint32 uint64 float32 float64 bool string bytes list
```

**Words inside expressions** (5)

```text
true false has size reduce
```

**Type names rejected as "not supported yet"** (4)

```text
map array enum float16
```

**Type names rejected with the name to use** (5)

```text
int uint float double optional
```

## 4. Findings

### Words most languages share

Counted over the eight languages, keywords and contextual keywords together, spelled exactly the same. Predeclared and
library names do not count.

| Languages | Words |
| --- | --- |
| 8 | `break`, `continue`, `else`, `for`, `if`, `return` |
| 7 | `while` |
| 6 | `as`, `case`, `class`, `const`, `enum`, `false`, `import`, `in`, `true`, `try` |
| 5 | `async`, `await`, `catch`, `default`, `do`, `is`, `override`, `private`, `public`, `static`, `struct`, `switch`, `throw`, `var` |

- Control flow and literals agree. Declaration words do not: a function is `func`, `fn`, `def`, `function` or `fun`.
- `struct` and `enum` are common, but not universal.
- Visibility differs most: a word, a capital letter, an underscore or a section label.

### Words to reserve

Where a word can break an old file depends on where it appears:

| Position | Can a new keyword break a file? |
| --- | --- |
| declaration start (`enum`, `const`, `tune`, `public`, `async` before `function`) | no: only declaration words fit there |
| type (`enum`, `optional`, `tuple`) | no for lower-case words: a user's type is PascalCase |
| built-in PascalCase type (`Result`, `Any`) | yes: it takes a name from structs |
| field | no, if selection and construction keep accepting any name, as `type`, `all`, `any` and `kind` need |
| parameter, `let` or function name, used at the start of a line or inside an expression | **yes** |

Already rejected as parameter, `let` and function names, from CEL (21): `as`, `break`, `const`, `continue`, `else`, `false`, `for`, `function`, `if`, `import`, `in`, `let`, `loop`, `namespace`, `null`, `package`, `return`, `true`, `var`, `void`, `while`. `require` is rejected
there too. CEL also keeps `in`, `true`, `false` and `null` from being field names. CEL function names such as `size`
are not free for functions.

So `if`, `else`, `for`, `while`, `loop`, `break`, `continue`, `return`, `var`, `const`, `let`, `import` and
`namespace` are safe already.

**Suggestion:** polymorph SHOULD also reject these 11 as parameter, `let` and function names now:
`match`, `switch`, `case`, `yield`, `await`, `try`, `catch`, `throw`, `defer`, `guard`, `mut`.

- None of them is a name in a `.poly` file under `testdata/` or `examples/` today.
- Fields SHOULD stay free.
- `case` and `match` are plausible parameter names. Reserving them costs a little now and more later.
- `default` is left out: `testdata/records/records.poly` has a function of that name. A later `match` MAY use `else`
  for its fallback.
- `type`, `value`, `where`, `is`, `self` and `of` SHOULD NOT be reserved: they are common names, and each can be a
  contextual keyword.
- Host method names share the function scope, so the same rule SHOULD cover them.
- `syntax.md` calls `tune` and `native` reserved. No code reserves them as names, and by the table above none needs it.

### Suggested common syntax

Suggestions only. None is decided or built.

| Topic | Suggestion | Why |
| --- | --- | --- |
| declarations | keep `function`, `struct`, `host`, `private`, `let`, `require` | built, and none needs a second spelling |
| types | keep exact widths, `name: type`, `list<T>`, `-> T` | `name: type` is the form of Rust, Python, TypeScript, Kotlin and Swift |
| constants | `const name: type = value` | the word Go, Rust, TypeScript, Kotlin, C# and C++ share |
| enum | `enum Name { ... }` | the word of six languages |
| optional | keep `name?: type` | TypeScript's form; no wrapper type |
| several results | keep a struct; `(a, b)` MAY follow | maps to Go and Python returns and a TypeScript array or object |
| branching | keep `?:`; add `match` only with enums | one spelling for one thing |
| loops | keep `reduce`, `map`, `filter`; if a statement comes, `for x in xs` | the form of Rust, Python, Kotlin and Swift |
| logic | `&&`, `\|\|`, `!` | CEL's, and seven of eight languages |
| integer division | keep `/` truncating by operand type; add named functions for floor | matches CEL; `//` is taken by comments |
| power and ranges | functions (`math.pow`, `lists.range`), no symbol | `**`, `^` and `..` disagree between languages |
| modifiers | keep only `private`; public by default | the other modifiers need classes or change no result |
