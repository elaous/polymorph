# Keyword, operator and syntax inventory

Input for choosing the common syntax of `.poly` files ([syntax.md](syntax.md)). Lists were read on 2026-12-28 from the
sources below. Nothing here changes the compiler.

## Contents

- [Sources](#sources)
- [1. Comparison by concept](#1-comparison-by-concept)
- [2. Operators and punctuation](#2-operators-and-punctuation)
- [3. Full lists](#3-full-lists)
- [4. Findings](#4-findings)
- [5. Syntax by construct](#5-syntax-by-construct)
- [6. Suggested syntax per construct](#6-suggested-syntax-per-construct)

Constructs: [Package and module](#51-package-and-module) ·
[Import](#52-import) ·
[Comment and doc comment](#53-comment-and-doc-comment) ·
[Variable](#54-variable) ·
[Constant](#55-constant) ·
[Literals](#56-literals) ·
[Primitive types](#57-primitive-types) ·
[List and array](#58-list-and-array) ·
[Map](#59-map) ·
[Optional](#510-optional) ·
[Tuple](#511-tuple) ·
[Struct and record](#512-struct-and-record) ·
[Field access](#513-field-access) ·
[Enum](#514-enum) ·
[Union and sum type](#515-union-and-sum-type) ·
[Interface and trait](#516-interface-and-trait) ·
[Class and method](#517-class-and-method) ·
[Generics](#518-generics) ·
[Function declaration](#519-function-declaration) ·
[Parameters](#520-parameters) ·
[Returns and destructuring](#521-returns-and-destructuring) ·
[Lambda](#522-lambda) ·
[If](#523-if) ·
[Switch and match](#524-switch-and-match) ·
[Loops](#525-loops) ·
[Comprehension](#526-comprehension) ·
[Errors](#527-errors) ·
[Async](#528-async) ·
[Modifiers](#529-modifiers) ·
[Annotations and attributes](#530-annotations-and-attributes)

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

## 5. Syntax by construct

Examples are fragments of one file per language: names used in a block MAY be declared in another block, and
surrounding functions or classes are sometimes left out. "none" means that the language lacks the construct.

### How the examples were checked

| Language | Check |
| --- | --- |
| Go | `go vet`, go1.27.5 |
| Rust | `rustc --edition 2024 --emit=metadata`, 1.97.0 |
| Python | run with CPython 3.14.6; 3.15's `lazy import` is not shown |
| TypeScript | `tsc --strict --noEmit`, 7.1.2 |
| Kotlin | compiled with `kotlinc` 2.5.0 |
| Swift | `swiftc -typecheck -swift-version 6`, 6.4.4 |
| C# | `dotnet build`, SDK 11.0.101, default language version (C# 15) |
| C++ | `g++ -std=c++23 -fsyntax-only`, 13.3.0; no C++26 syntax is shown |
| polymorph | `go run ./cmd/polymorph compile` on this branch |

The checks cover the code, not the claims in comments or "none" notes; those are unverified. A block assembled
from a checked file is not checked again on its own.

`polymorph` blocks compile for Go, Python and TypeScript. Rust, C++ and C# reject some of them:

| Construct | Rust | C++ | C# |
| --- | --- | --- | --- |
| literals | no: not supported yet: string concatenation | no: not supported yet: string concatenation | no: not supported yet: string concatenation |
| optional | no: not supported yet: optional fields | no: not supported yet: optional fields | no: not supported yet: optional fields |
| struct and record | no: not supported yet: message construction | no: not supported yet: message construction | no: not supported yet: message construction |
| interface and trait | no: host methods are not supported yet | no: host methods are not supported yet | no: host methods are not supported yet |
| parameters | no: not supported yet: string concatenation, calls between functions | no: not supported yet: string concatenation, calls between functions | no: not supported yet: string concatenation, calls between functions |
| returns and destructuring | no: not supported yet: message construction | no: not supported yet: message construction | no: not supported yet: message construction |
| errors | no: not supported yet: message_cel, string concatenation | no: not supported yet: message_cel, string concatenation | no: not supported yet: message_cel, string concatenation |
| modifiers | no: not supported yet: string concatenation, calls between functions | no: not supported yet: string concatenation, calls between functions | no: not supported yet: string concatenation, calls between functions |

A `polymorph` block that is not listed compiles for all six targets.

### 5.1 Package and module

**Go**

```go
package main // directory = package; module path is in go.mod
```

**Rust**

```rust
mod geometry {
    //! a crate is a tree of modules; files are modules too
    pub fn origin() -> (f64, f64) { (0.0, 0.0) }
}
```

**Python**

```python
# a file is a module; a directory with __init__.py is a package
```

**TypeScript**

```ts
// a file with import or export is a module
```

**Kotlin**

```kotlin
package geometry.v1 // need not match the directory
```

**Swift**

```swift
// none in source: a module is a build target (Package.swift)
```

**C#**

```csharp
namespace Geometry.V1; // file scoped; or a { } block
```

**C++**

```cpp
// C++20 modules: "export module geometry;"; most code uses headers
namespace geometry::v1 {
inline double origin() { return 0.0; }
}  // namespace geometry::v1
```

**polymorph**: REQUIRED as the first line of code.

```text
package shop.v1
```

### 5.2 Import

**Go**

```go
import (
	"context"
	"errors"
	"fmt"
	str "strings" // alias
)
```

**Rust**

```rust
use std::collections::HashMap;
use std::fmt::{self, Display as Show};
use geometry::origin;
```

**Python**

```python
import asyncio
import math as m
from dataclasses import dataclass, field
from enum import Enum, auto
from typing import Final, NamedTuple, Optional, Protocol, final, override
```

**TypeScript**

```ts
import { readFile } from "node:fs/promises";
import * as path from "node:path";
import type { Stats as FileStats } from "node:fs";
```

**Kotlin**

```kotlin
import kotlin.math.abs
import kotlin.math.*
import kotlin.text.StringBuilder as Text // alias
```

**Swift**

```swift
import Foundation
import struct Foundation.URL // one declaration
```

**C#**

```csharp
using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using static System.Math; // members without the class name
using Text = System.Text.StringBuilder; // alias
```

**C++**

```cpp
#include <algorithm>
#include <cstdint>
#include <expected>
#include <format>
#include <future>
#include <map>
#include <optional>
#include <ranges>
#include <stdexcept>
#include <string>
#include <tuple>
#include <variant>
#include <vector>
using geometry::v1::origin;
namespace geo = geometry::v1;
```

**polymorph**

```text
import "money.poly"
```

### 5.3 Comment and doc comment

**Go**

```go
// line comment
/* block comment */

// Area returns w times h. A doc comment is the comment above a declaration.
func Area(w, h int) int { return w * h }
```

**Rust**

```rust
// line comment
/* block /* nests */ */

/// Returns w times h. Doc comment, Markdown.
fn area(w: u32, h: u32) -> u32 { w * h }
```

**Python**

```python
# line comment; no block comment
def area(w: int, h: int) -> int:
    """Return w times h. A docstring is the first string of the body."""
    return w * h
```

**TypeScript**

```ts
// line comment
/* block comment */

/** Returns w times h. TSDoc comment. */
export function area(w: number, h: number): number {
  return w * h;
}
```

**Kotlin**

```kotlin
// line comment
/* block /* nests */ */

/** Returns w times h. KDoc comment. */
fun area(w: Int, h: Int) = w * h
```

**Swift**

```swift
// line comment
/* block /* nests */ */

/// Returns w times h. Doc comment, Markdown.
func area(_ w: Int, _ h: Int) -> Int { w * h }
```

**C#**

```csharp
// line comment
/* block comment */

/// <summary>Returns w times h. XML doc comment.</summary>
public static int Area(int w, int h) => w * h;
```

**C++**

```cpp
// line comment
/* block comment */

/// Returns w times h. Doxygen convention, not part of C++.
int area(int w, int h) { return w * h; }
```

**polymorph**

```text
// area returns w times h. A doc comment is the comment above a declaration.
function area(w: int32, h: int32) -> int32 {
  w * h // line comment; there is no block comment
}
```

### 5.4 Variable

**Go**

```go
func variables() {
	var a int = 1
	var b = 2 // inferred
	c := 3    // short form, only in functions
	var x, y int
	a, b = b, a
	_, _, _, _, _ = a, b, c, x, y
}
```

**Rust**

```rust
fn variables() {
    let a = 1; // immutable
    let mut b: i64 = 2;
    b += 1;
    let (x, y) = (b, a);
    let a = a + 1; // shadowing
}
```

**Python**

```python
a = 1
b: int = 2  # annotation is not enforced at run time
a, b = b, a
if (n := len("ab")) > 1:  # assign inside an expression
    pass
```

**TypeScript**

```ts
let a = 1;
let b: number = 2;
[a, b] = [b, a];
var old = 3; // function scoped; avoid
```

**Kotlin**

```kotlin
fun variables() {
    val a = 1          // read only
    var b: Long = 2    // mutable
    b += a
    val (x, y) = 1 to 2
}
```

**Swift**

```swift
func variables() {
    let a = 1          // constant binding
    var b: Int64 = 2   // mutable
    b += Int64(a)
    let (x, y) = (1, 2)
}
```

**C#**

```csharp
static void Variables()
{
    int a = 1;
    var b = 2; // inferred
    (a, b) = (b, a);
    int x, y = 0;
}
```

**C++**

```cpp
void variables() {
  int a = 1;
  auto b = 2;  // inferred
  long long c{3};  // braces reject narrowing
  auto [x, y] = std::pair{b, a};
}
```

**polymorph**

```text
function swap_sum(a: int64, b: int64) -> int64 {
  let x = b // a name for a value, never reassigned
  let y = a
  x + y
}
```

### 5.5 Constant

**Go**

```go
const MaxSize int64 = 100
const Name = "poly" // untyped

const (
	Low  = iota // 0
	High        // 1
)
```

**Rust**

```rust
const MAX_SIZE: u64 = 100; // inlined; type required
static NAME: &str = "poly"; // one memory location
```

**Python**

```python
MAX_SIZE: Final = 100  # checked by type checkers only
```

**TypeScript**

```ts
const maxSize = 100; // the binding is fixed
const roles = ["admin", "user"] as const; // deeply readonly type
```

**Kotlin**

```kotlin
const val MAX_SIZE = 100          // compile time
val roles = listOf("admin")       // set once at run time
```

**Swift**

```swift
let maxSize = 100      // no separate compile-time word
struct Limits { static let ports = [80] }
```

**C#**

```csharp
const int MaxSize = 100;              // compile time
static readonly int[] Ports = [80];   // set once at run time
```

**C++**

```cpp
const int max_size = 100;
constexpr double ratio = 1.5;  // known at compile time
constinit int started = 0;  // initialised statically, mutable
consteval int square(int n) { return n * n; }
```

**polymorph**: None. Write the value where it is used.

### 5.6 Literals

**Go**

```go
var literals = []any{
	42, 1_000_000, 0x2A, 0o52, 0b101010, // integers
	3.14, 1e9, 0x1p-2, 2i, // floats, imaginary
	true, nil,
	'a', '\u00e9', // rune
	"tab\t", `raw \n
two lines`, // strings; no interpolation
	[]byte("ab"), []int{1, 2}, map[string]int{"a": 1}, struct{ X int }{1},
}
```

**Rust**

```rust
fn literals() {
    let ints = (42, 1_000_000, 0x2A, 0o52, 0b101010, 42u8, -7i64);
    let floats = (3.14, 1e9, 2.5f32);
    let other = (true, false, 'é', (), b'A');
    let strings = ("a\n", r"raw\n", r#"with "quotes""#, "two
lines", c"c string");
    let bytes = (b"bytes", br"raw bytes");
    let collections = ([1, 2], [0; 4], (1, "a"), vec![1, 2]);
    let name = "x";
    let formatted = format!("{name} {:>5}", 1); // a macro
}
```

**Python**

```python
literals = [
    42, 1_000_000, 0x2A, 0o52, 0b101010,  # integers, unbounded
    3.14, 1e9, 2j,  # float, imaginary
    True, False, None, ...,
    "a", 'b', """two
lines""",
    r"raw\n", f"{a + b:>5}", t"template {a}",  # t-strings: 3.14+
    b"bytes", rb"raw",
    [1, 2], (1, 2), {1, 2}, {"a": 1},
]
```

**TypeScript**

```ts
const literals = [
  42, 1_000_000, 0x2a, 0o52, 0b101010, 3.14, 1e9, // number
  10n, // bigint
  true, null, undefined,
  "double", 'single', `two
lines ${a + b}`,
  /ab+c/gi, // regular expression
  [1, 2], { x: 1, "y z": 2 },
];
```

**Kotlin**

```kotlin
fun literals() {
    val ints = listOf(42, 1_000_000, 0x2A, 0b101010, 42L, 42u)
    val reals = listOf(3.14, 1e9, 2.5f)
    val other = listOf(true, false, null, 'a')
    val name = "x"
    val strings = listOf("a\n", "hi $name ${name.length}", """raw \n
        multi-line""")
    // no collection or byte literals: listOf, mapOf, byteArrayOf
}
```

**Swift**

```swift
func literals() {
    let ints = [42, 1_000_000, 0x2A, 0o52, 0b101010]
    let reals = [3.14, 1e9, 0x1p-2]
    let flag = true, off = false
    let absent: Int? = nil
    let ch: Character = "é"
    let name = "x"
    let strings = ["a\n", "hi \(name)", #"raw \n"#, """
        multi-line
        """]
    let collections: ([Int], [String: Int], Set<Int>) = ([1, 2], ["a": 1], [1, 2])
    let pattern = /ab+c/ // regular expression
}
```

**C#**

```csharp
static void Literals()
{
    object?[] ints = [42, 1_000_000, 0x2A, 0b101010, 42u, 42L, 42UL];
    object?[] reals = [3.14, 1e9, 2.5f, 2.5m]; // m: decimal
    object?[] other = [true, false, null, 'a', default(int)];
    var name = "x";
    string[] strings = ["a\n", @"raw\n", $"hi {name,5}", """
        raw "multi-line"
        """];
    ReadOnlySpan<byte> utf8 = "bytes"u8;
    int[] list = [1, 2, .. new[] { 3 }]; // spread
    Dictionary<string, int> map = new() { ["a"] = 1 };
    var anonymous = new { X = 1 };
}
```

**C++**

```cpp
void literals() {
  auto ints = {42, 1'000'000, 0x2A, 052, 0b101010};
  auto sized = std::tuple{42u, 42l, 42ull, 42uz};
  auto floats = std::tuple{3.14, 1e9, 2.5f, 0x1p-2};
  auto other = std::tuple{true, false, nullptr};
  auto chars = std::tuple{'a', u8'a', u'é', U'é', L'a'};
  auto text = "a\n";
  auto raw = R"(raw\n)";
  auto joined = "two " "parts";
  using namespace std::string_literals;
  auto owned = "std::string"s;
  int array[] = {1, 2};  // no interpolation: std::format
  auto formatted = std::format("{:>5}", 1);
}
```

**polymorph**: `null`, list and map literals, `0o`, `0b` and `_` separators are rejected.

```text
function literals(n: int64) -> string {
  let integer = n + 42 + 0x2A        // int64
  let unsigned = uint64(n) + 42u
  let real = float64(n) * 3.14 + 1e9
  let flag = true || false
  let text = 'single' + "double" + r'raw\n' + """two
lines"""
  let raw = b'bytes'
  flag && integer > 0 && unsigned > 0u && real > 0.0 && size(raw) > 0 ? text : ''
}
```

### 5.7 Primitive types

**Go**

```go
var (
	i8  int8
	i16 int16
	i32 int32 // rune
	i64 int64
	u8  uint8 // byte
	u16 uint16
	u32 uint32
	u64 uint64
	i   int // 32 or 64 bits
	u   uint
	f32 float32
	f64 float64
	c64 complex64
	ok  bool
	s   string
)
```

**Rust**

```rust
fn primitives(
    a: i8, b: i16, c: i32, d: i64, e: i128, f: isize,
    g: u8, h: u16, i: u32, j: u64, k: u128, l: usize,
    m: f32, n: f64, o: bool, p: char, q: &str, r: String, s: (), ) {}
```

**Python**

```python
i: int = 1        # any size
f: float = 1.0    # 64-bit
c: complex = 1j
ok: bool = True
s: str = "text"
raw: bytes = b"\x00"
# no fixed widths; no char type
```

**TypeScript**

```ts
let n: number = 1; // 64-bit float; no integer types
let big: bigint = 1n;
let ok: boolean = true;
let s: string = "text";
let sym: symbol = Symbol("id");
let u8 = new Uint8Array(4); // typed arrays give widths
```

**Kotlin**

```kotlin
fun primitives(a: Byte, b: Short, c: Int, d: Long, e: UByte, f: UShort, g: UInt, h: ULong,
               i: Float, j: Double, k: Boolean, l: Char, m: String, n: Any, o: Unit) {}
```

**Swift**

```swift
func primitives(a: Int8, b: Int16, c: Int32, d: Int64, e: Int, f: UInt8, g: UInt16,
                h: UInt32, i: UInt64, j: UInt, k: Float, l: Double, m: Bool,
                n: String, o: Character, p: Any, q: Void) {}
```

**C#**

```csharp
static void Primitives(sbyte a, short b, int c, long d, byte e, ushort f, uint g, ulong h,
    nint i, nuint j, Int128 k, Half l, float m, double n, decimal o, bool p, char q, string r, object s) { }
```

**C++**

```cpp
void primitives(bool a, char b, signed char c, unsigned char d,
                short e, int f, long g, long long h, unsigned u,
                float i, double j, long double k,
                char8_t l, char16_t m, char32_t n,
                std::int8_t o, std::uint64_t p, std::size_t q) {}
```

**polymorph**: No `int`, `uint`, `float` or `double`.

```text
function widths(a: int8, b: int16, c: int32, d: int64, e: uint8, f: uint16, g: uint32,
                h: uint64, i: float32, j: float64, k: bool, l: string, m: bytes) -> int64 {
  int64(a) + int64(b) + int64(c) + d + int64(e) + int64(f) + int64(g) + int64(h)
    + int64(i) + int64(j) + (k ? 1 : 0) + size(l) + size(m)
}
```

### 5.8 List and array

**Go**

```go
func lists() {
	var fixed [3]int = [3]int{1, 2, 3}
	s := []int{1, 2, 3} // slice
	s = append(s, 4)
	part := s[1:3] // end excluded
	fmt.Println(fixed, part, s[0], len(s))
}
```

**Rust**

```rust
fn lists() {
    let fixed: [i32; 3] = [1, 2, 3];
    let mut v: Vec<i32> = vec![1, 2, 3];
    v.push(4);
    let part: &[i32] = &v[1..3]; // slice, end excluded
    let first = v.get(0); // Option<&i32>
}
```

**Python**

```python
xs: list[int] = [1, 2, 3]
xs.append(4)
part = xs[1:3]  # end excluded
last = xs[-1]
```

**TypeScript**

```ts
const xs: number[] = [1, 2, 3]; // or Array<number>
xs.push(4);
const part = xs.slice(1, 3); // end excluded
const frozen: readonly number[] = xs;
```

**Kotlin**

```kotlin
fun lists() {
    val fixed = intArrayOf(1, 2, 3)
    val xs = listOf(1, 2, 3)          // read-only view
    val ys = mutableListOf(1)
    ys.add(2)
    val part = xs.slice(1..<3)
}
```

**Swift**

```swift
func lists() {
    var xs: [Int] = [1, 2, 3]   // Array<Int>, a value type
    xs.append(4)
    let part = xs[1..<3]        // end excluded; 1...3 includes it
    let fixed: InlineArray<3, Int> = [1, 2, 3]
}
```

**C#**

```csharp
static void Lists()
{
    int[] array = [1, 2, 3];
    List<int> list = [1, 2, 3];
    list.Add(4);
    int[] part = array[1..3]; // end excluded
    int last = array[^1];
}
```

**C++**

```cpp
void lists() {
  int fixed[3] = {1, 2, 3};
  std::vector<int> v{1, 2, 3};
  v.push_back(4);
  auto part = v | std::views::drop(1) | std::views::take(2);
  int first = v.at(0);  // checked; v[0] is not
}
```

**polymorph**: No list literals: a list comes from a parameter, `lists.range`, `filter`, `map` or `split`.

```text
function pick(xs: list<int64>, at: int64) -> int64 {
  require at >= 0 && at < size(xs), "out of range"
  xs[at]
}
```

### 5.9 Map

**Go**

```go
func maps() {
	m := map[string]int{"a": 1}
	m["b"] = 2
	v, found := m["a"]
	delete(m, "a")
	fmt.Println(v, found, len(m))
}
```

**Rust**

```rust
fn maps() {
    let mut ages = HashMap::from([("ann", 30)]); // no map literal
    ages.insert("bo", 25);
    let v = ages.get("cy").copied().unwrap_or(0);
    ages.remove("ann");
}
```

**Python**

```python
ages: dict[str, int] = {"ann": 30}
ages["bo"] = 25
v = ages.get("cy", 0)
del ages["ann"]
```

**TypeScript**

```ts
const ages = new Map<string, number>([["ann", 30]]);
ages.set("bo", 25);
const v = ages.get("cy") ?? 0;
const byName: Record<string, number> = { ann: 30 };
```

**Kotlin**

```kotlin
fun maps() {
    val ages = mutableMapOf("ann" to 30)
    ages["bo"] = 25
    val v = ages["cy"] ?: 0
    ages.remove("ann")
}
```

**Swift**

```swift
func maps() {
    var ages: [String: Int] = ["ann": 30]
    ages["bo"] = 25
    let v = ages["cy"] ?? 0
    ages["ann"] = nil
}
```

**C#**

```csharp
static void Maps()
{
    var ages = new Dictionary<string, int> { ["ann"] = 30 };
    ages["bo"] = 25;
    if (ages.TryGetValue("cy", out var v)) { }
    ages.Remove("ann");
}
```

**C++**

```cpp
void maps() {
  std::map<std::string, int> ages{{"ann", 30}};
  ages["bo"] = 25;
  auto it = ages.find("cy");
  int v = it == ages.end() ? 0 : it->second;
  ages.erase("ann");
}
```

**polymorph**: None. `map<K, V>` is rejected as not supported yet, and so are map literals.

### 5.10 Optional

**Go**

```go
func optional(p *int) int { // a pointer; nil means absent
	if p == nil {
		return 0
	}
	return *p
}
```

**Rust**

```rust
fn length(name: Option<&str>) -> usize {
    if let Some(n) = name { n.len() } else { 0 }
}
fn call() { length(None); length(Some("a")); }
```

**Python**

```python
def length(name: str | None = None) -> int:  # also Optional[str]
    return 0 if name is None else len(name)
```

**TypeScript**

```ts
function length(name?: string): number { // string | undefined
  return name?.length ?? 0;
}
let maybe: string | null = null;
```

**Kotlin**

```kotlin
fun length(name: String? = null): Int = name?.length ?: 0 // enforced by the type system
fun force(name: String?) = name!!.length                  // throws if null
```

**Swift**

```swift
func length(_ name: String? = nil) -> Int {
    if let name { return name.count }
    guard let other = name else { return 0 }
    return other.count
}
func chain(_ name: String?) -> Int? { name?.count }
```

**C#**

```csharp
static int Length(string? name = null) => name?.Length ?? 0; // checked by the compiler as a warning
static int Value(int? n) => n.HasValue ? n.Value : 0;
```

**C++**

```cpp
std::size_t length(std::optional<std::string> name = std::nullopt) {
  return name ? name->size() : 0;  // or name.value_or("")
}
```

**polymorph**: Only a numeric, `bool` or `string` field. There is no optional type for parameters or results.

```text
struct Profile {
  name: string
  nickname?: string
}

function shown(profile: Profile) -> string {
  has(profile.nickname) ? profile.nickname : profile.name
}
```

### 5.11 Tuple

**Go**

```go
// none: no tuple type; see multiple return
```

**Rust**

```rust
fn tuples() {
    let pair: (i32, &str) = (1, "a");
    let (number, text) = pair;
    let first = pair.0;
    let one = (1,);
}
```

**Python**

```python
pair: tuple[int, str] = (1, "a")
one = (1,)
number, text = pair
head, *rest = (1, 2, 3)
```

**TypeScript**

```ts
const pair: [number, string] = [1, "a"];
const [num, text] = pair;
const named: [x: number, y?: number] = [1];
```

**Kotlin**

```kotlin
fun tuples() {
    val pair: Pair<Int, String> = 1 to "a"
    val (number, text) = pair
    val triple = Triple(1, 2, 3)
    // no other tuple type: declare a data class
}
```

**Swift**

```swift
func tuples() {
    let pair: (Int, String) = (1, "a")
    let (number, text) = pair
    let first = pair.0
    let named = (x: 1, y: 2)
    let sum = named.x + named.y
}
```

**C#**

```csharp
static void Tuples()
{
    (int Number, string Text) pair = (1, "a");
    var (number, text) = pair;
    int first = pair.Number; // or pair.Item1
}
```

**C++**

```cpp
void tuples() {
  std::tuple<int, std::string> pair{1, "a"};
  auto [number, text] = pair;
  int first = std::get<0>(pair);
}
```

**polymorph**: None. `-> (a: T, b: T)` is reserved; use a struct.

### 5.12 Struct and record

**Go**

```go
type Point struct {
	X, Y float64
	Tag  string `json:"tag,omitempty"`
}

var p = Point{X: 1, Y: 2} // omitted fields are zero
var q = &Point{1, 2, ""}  // positional, pointer
```

**Rust**

```rust
#[derive(Debug, Clone, Default)]
pub struct Point {
    pub x: f64,
    pub y: f64,
    tag: Option<String>,
}
struct Meters(f64); // tuple struct
struct Marker; // unit struct

fn build() {
    let p = Point { x: 1.0, y: 2.0, tag: None };
    let q = Point { x: 3.0, ..p.clone() };
    let d = Point::default();
}
```

**Python**

```python
@dataclass(frozen=True)
class Point:
    x: float
    y: float = 0.0
    tags: list[str] = field(default_factory=list)

p = Point(1.0, y=2.0)
```

**TypeScript**

```ts
interface Point {
  x: number;
  y: number;
  tag?: string;
}
type Size = { readonly w: number; readonly h: number };
const p: Point = { x: 1, y: 2 };
const moved = { ...p, x: 3 };
```

**Kotlin**

```kotlin
data class Point(val x: Double, val y: Double = 0.0, var tag: String? = null)
@JvmInline value class Meters(val value: Double)

val p = Point(1.0, y = 2.0)
val q = p.copy(x = 3.0)
```

**Swift**

```swift
struct Point: Equatable {     // value type
    var x: Double
    var y: Double = 0
    let tag: String? = nil
}
func build() {
    var p = Point(x: 1, y: 2) // memberwise initialiser
    p.x = 3
}
```

**C#**

```csharp
public record struct Point(double X, double Y);
public record Person(string Name, int Age);       // reference type
public struct Size { public required int W { get; init; } }

static void Build()
{
    var p = new Point(1, 2);
    var q = p with { X = 3 };
    var s = new Size { W = 1 };
}
```

**C++**

```cpp
struct Point {
  double x{};
  double y{};
  std::optional<std::string> tag{};
};
void build() {
  Point p{1.0, 2.0};
  Point q{.x = 3.0, .y = 4.0};  // designated, in order
}
```

**polymorph**: Every field that is not optional MUST be given.

```text
// Line is one product in an order.
struct Line {
  name: string
  unit_cents: int64
  quantity: int32
}

function build(name: string) -> Line {
  Line{name: name, unit_cents: 5, quantity: int32(1)}
}
```

### 5.13 Field access

**Go**

```go
var px = p.X
var qx = q.X // pointers use the same dot
```

**Rust**

```rust
fn fields(p: Point, q: Point) {
    let px = p.x;
    let Point { x, y, .. } = q;
    let m = Meters(1.0).0;
}
```

**Python**

```python
px = p.x
```

**TypeScript**

```ts
const px = p.x;
const py = p["y"];
const { x, y } = p;
```

**Kotlin**

```kotlin
val px = p.x
fun unpack() { val (x, y) = p } // by position
```

**Swift**

```swift
func fields(_ p: Point, _ maybe: Point?) {
    let px = p.x
    let y = maybe?.y
}
```

**C#**

```csharp
static void Fields(Point p, Person? person)
{
    double px = p.X;
    var (x, y) = p;
    int? age = person?.Age;
}
```

**C++**

```cpp
void fields(Point p, Point q) {
  double px = p.x;
  Point* pointer = &p;
  double py = pointer->y;
  auto [x, y, tag] = q;
}
```

**polymorph**

```text
function cost(line: Line, fee: Money) -> int64 {
  line.unit_cents * int64(line.quantity) + fee.cents
}
```

### 5.14 Enum

**Go**

```go
type Color int

const (
	Red Color = iota
	Green
	Blue
)
```

**Rust**

```rust
#[derive(Clone, Copy)]
enum Color { Red = 1, Green, Blue }
```

**Python**

```python
class Color(Enum):
    RED = auto()
    GREEN = auto()
```

**TypeScript**

```ts
enum Color { Red, Green = "g" }
type Mode = "read" | "write"; // the usual alternative
```

**Kotlin**

```kotlin
enum class Color(val code: Int) { RED(1), GREEN(2), BLUE(3) }
```

**Swift**

```swift
enum Color: Int { case red = 1, green, blue }
```

**C#**

```csharp
enum Color : byte { Red = 1, Green, Blue }
```

**C++**

```cpp
enum class Color { red = 1, green, blue };
enum Legacy { legacy_value };  // unscoped
```

**polymorph**: None. `enum` is rejected as not supported yet.

### 5.15 Union and sum type

**Go**

```go
// none: an interface with an unexported method stands in
type Shape interface{ isShape() }
type Circle struct{ R float64 }
type Square struct{ Side float64 }

func (Circle) isShape() {}
func (Square) isShape() {}

// type sets work only as generic constraints
type Number interface{ ~int | ~float64 }
```

**Rust**

```rust
enum Shape {
    Circle { r: f64 },
    Square(f64),
    Empty,
}
// also: union { a: u32, b: f32 }, untagged and unsafe to read
union Bits { a: u32, b: f32 }
```

**Python**

```python
@dataclass
class Circle:
    r: float

@dataclass
class Square:
    side: float

type Shape = Circle | Square  # not tagged; match on the class
```

**TypeScript**

```ts
type Shape =
  | { kind: "circle"; r: number }
  | { kind: "square"; side: number };
type Id = string | number;
```

**Kotlin**

```kotlin
sealed interface Shape
data class Circle(val r: Double) : Shape
data class Square(val side: Double) : Shape
data object Empty : Shape
```

**Swift**

```swift
enum Shape {                  // cases carry values
    case circle(r: Double)
    case square(side: Double)
    case empty
}
```

**C#**

```csharp
public record Circle(double R);
public record Square(double Side);
public union Shape(Circle, Square); // C# 15
```

**C++**

```cpp
struct Circle { double r; };
struct Square { double side; };
using Shape = std::variant<Circle, Square>;
union Bits { unsigned a; float b; };  // untagged
```

**polymorph**: None.

### 5.16 Interface and trait

**Go**

```go
type Greeter interface {
	Greet(name string) string
}

type English struct{}

func (English) Greet(name string) string { return "Hi " + name } // implicit

var _ Greeter = English{}
```

**Rust**

```rust
trait Greeter {
    fn greet(&self, name: &str) -> String;
    fn hello(&self) -> String { self.greet("you") } // default
}
struct English;
impl Greeter for English {
    fn greet(&self, name: &str) -> String { format!("Hi {name}") }
}
```

**Python**

```python
class Greeter(Protocol):  # structural
    def greet(self, name: str) -> str: ...

class English:
    def greet(self, name: str) -> str:
        return f"Hi {name}"
```

**TypeScript**

```ts
interface Greeter {
  greet(name: string): string;
}
const english: Greeter = { greet: (name) => `Hi ${name}` }; // structural
```

**Kotlin**

```kotlin
interface Greeter {
    fun greet(name: String): String
    fun hello() = greet("you") // default
}
class English : Greeter { override fun greet(name: String) = "Hi $name" }
```

**Swift**

```swift
protocol Greeter {
    func greet(_ name: String) -> String
}
extension Greeter {           // default implementation
    func hello() -> String { greet("you") }
}
struct English: Greeter {
    func greet(_ name: String) -> String { "Hi \(name)" }
}
```

**C#**

```csharp
public interface IGreeter
{
    string Greet(string name);
    string Hello() => Greet("you"); // default member
}
public class English : IGreeter { public string Greet(string name) => $"Hi {name}"; }
```

**C++**

```cpp
struct Greeter {
  virtual ~Greeter() = default;
  virtual std::string greet(const std::string& name) const = 0;
};
struct English final : Greeter {
  std::string greet(const std::string& name) const override { return "Hi " + name; }
};
template <typename T>
concept Named = requires(T t) { t.name(); };  // structural, for templates
```

**polymorph**: A `host` block is the only interface: the caller of the generated code implements it.

```text
host Clock {
  // Returns seconds since 1970.
  function now_seconds() -> int64
}

function stamp() -> int64 {
  now_seconds()
}
```

### 5.17 Class and method

**Go**

```go
// none: methods on any named type, embedding instead of inheritance
type Counter struct {
	Point // embedded
	n     int
}

func NewCounter() *Counter   { return &Counter{} }
func (c *Counter) Add(d int) { c.n += d }
```

**Rust**

```rust
// none: a struct plus impl blocks; no inheritance
pub struct Counter { n: i32 }
impl Counter {
    pub const ZERO: i32 = 0;
    pub fn new() -> Self { Counter { n: 0 } } // no constructors
    pub fn add(&mut self, d: i32) { self.n += d; }
}
```

**Python**

```python
class Base:
    count = 0  # shared by the class

    def __init__(self, n: int) -> None:
        self._n = n  # "_": private by convention

    @property
    def n(self) -> int:
        return self._n

    def show(self) -> str:
        return str(self._n)

    @staticmethod
    def zero() -> "Base":
        return Base(0)

class Child(Base):
    @override
    def show(self) -> str:
        return "child " + super().show()
```

**TypeScript**

```ts
abstract class Base {
  static count = 0;
  #secret = 1; // private at run time
  constructor(protected readonly id: string) {} // declares a field
  abstract show(): string;
  get size(): number { return this.#secret; }
}
class Child extends Base implements Greeter {
  override show(): string { return this.id; }
  greet(name: string): string { return name; }
}
const child = new Child("c1");
```

**Kotlin**

```kotlin
abstract class Base(val id: String) {     // primary constructor
    private var secret = 1
    val size: Int get() = secret          // property
    abstract fun show(): String
    open fun reset() {}                   // final unless open
    companion object { var count = 0 }    // "static"
}
class Child(id: String) : Base(id) { override fun show() = id }
object Registry { val all = mutableListOf<Base>() } // singleton
fun String.shout() = uppercase() + "!"    // extension
```

**Swift**

```swift
class Base {                  // reference type
    static let kind = "base"  // a static var needs isolation
    private var secret = 1
    var size: Int { secret }  // computed property
    let id: String
    init(id: String) { self.id = id }
    deinit {}
    func show() -> String { id }
}
final class Child: Base {
    override func show() -> String { "child " + super.show() }
}
actor Tally { var n = 0; func add() { n += 1 } }
extension String { func shout() -> String { uppercased() + "!" } }
```

**C#**

```csharp
public abstract class Base(string id) // primary constructor
{
    public static int Count;
    private int _secret = 1;
    public string Id { get; } = id;          // property
    public int Secret { get => _secret; private set => _secret = value; }
    public abstract string Show();
    public virtual void Reset() { }
}
public sealed class Child(string id) : Base(id)
{
    public override string Show() => Id;
}
```

**C++**

```cpp
class Counter {
 public:
  explicit Counter(int n = 0) : n_(n) {}
  virtual ~Counter() = default;
  int value() const { return n_; }
  virtual void add(int d) { n_ += d; }
  static Counter zero() { return Counter{}; }
 protected:
  int n_;
 private:
  friend struct Inspector;
};
class Doubler : public Counter {
 public:
  using Counter::Counter;
  void add(int d) override { n_ += 2 * d; }
};
```

**polymorph**: None. There are no classes, methods or inheritance.

### 5.18 Generics

**Go**

```go
type Stack[T any] struct{ items []T }

func Sum[T Number](xs []T) (total T) {
	for _, x := range xs {
		total += x
	}
	return
}

var total = Sum[int]([]int{1, 2}) // [int] can be inferred
```

**Rust**

```rust
struct Stack<T> { items: Vec<T> }
fn biggest<T: PartialOrd + Copy>(xs: &[T]) -> Option<T> {
    xs.iter().copied().reduce(|a, b| if b > a { b } else { a })
}
fn sum<T>(xs: &[T]) -> T where T: Copy + std::iter::Sum<T> { xs.iter().copied().sum() }
fn turbofish() { let n = sum::<i32>(&[1]); }
struct Buffer<const N: usize>([u8; N]);
```

**Python**

```python
class Stack[T]:
    def __init__(self) -> None:
        self.items: list[T] = []

def biggest[T: (int, float)](xs: list[T]) -> T:
    return max(xs)
```

**TypeScript**

```ts
class Stack<T> {
  items: T[] = [];
}
function first<T extends { length: number }>(xs: T[]): T | undefined {
  return xs[0];
}
first<string>(["a"]);
```

**Kotlin**

```kotlin
class Stack<T> { val items = mutableListOf<T>() }
fun <T : Comparable<T>> biggest(a: T, b: T): T = if (a < b) b else a
class Source<out T>(val item: T)          // declaration-site variance
inline fun <reified T> isA(x: Any) = x is T
```

**Swift**

```swift
struct Stack<Element> { var items: [Element] = [] }
func biggest<T: Comparable>(_ a: T, _ b: T) -> T { a < b ? b : a }
func show<T>(_ x: T) where T: CustomStringConvertible {}
func anyGreeter(_ g: some Greeter, _ other: any Greeter) {}
```

**C#**

```csharp
public class Stack<T> { public List<T> Items { get; } = []; }
static T Biggest<T>(T a, T b) where T : IComparable<T> => a.CompareTo(b) < 0 ? b : a;
static int three = Biggest<int>(1, 2);
```

**C++**

```cpp
template <typename T>
struct Stack { std::vector<T> items; };

template <std::totally_ordered T>
T biggest(T a, T b) { return a < b ? b : a; }

auto sum(auto... xs) { return (xs + ...); }  // parameter pack
int n3 = biggest<int>(1, 2);
```

**polymorph**

```text
function count(xs: list<string>) -> int64 { // list<T> is the only generic type
  size(xs)
}
```

### 5.19 Function declaration

**Go**

```go
func add(a int, b int) int {
	return a + b
}
```

**Rust**

```rust
fn add(a: i32, b: i32) -> i32 {
    a + b // the last expression is the result
}
```

**Python**

```python
def add(a: int, b: int) -> int:
    return a + b
```

**TypeScript**

```ts
function add(a: number, b: number): number {
  return a + b;
}
```

**Kotlin**

```kotlin
fun add(a: Int, b: Int): Int {
    return a + b
}
fun twice(a: Int) = a * 2 // expression body
```

**Swift**

```swift
func add(a: Int, b: Int) -> Int {
    return a + b              // return MAY be left out for one expression
}
```

**C#**

```csharp
static int Add(int a, int b) { return a + b; }
static int Twice(int a) => a * 2; // expression body
// functions are members of a type, or local
```

**C++**

```cpp
int add(int a, int b) { return a + b; }
auto subtract(int a, int b) -> int { return a - b; }  // trailing type
```

**polymorph**

```text
function add(a: int64, b: int64) -> int64 {
  a + b
}
```

### 5.20 Parameters

**Go**

```go
// no defaults, no named arguments
func join(sep string, parts ...string) string { // variadic
	return str.Join(parts, sep)
}
func bump(n *int) { *n++ } // by reference: a pointer

var joined = join(",", []string{"a", "b"}...)
```

**Rust**

```rust
// no defaults, named arguments or variadics
fn bump(n: &mut i32, label: &str) { *n += 1; } // by reference
fn total(parts: &[i32]) -> i32 { parts.iter().sum() } // slice instead
fn use_them() { let mut n = 1; bump(&mut n, "a"); total(&[1, 2]); }
```

**Python**

```python
def f(pos, /, x, y=2, *args, key, opt=None, **kwargs):
    pass  # "/": positional before; "*": named after

f(0, x=1, key="k", extra=True)
f(0, 1, 2, 3, key="k")
# no by-reference parameters: objects are shared, names are local
```

**TypeScript**

```ts
function f(x: number, y = 2, z?: string, ...rest: number[]): void {}
function g({ width = 1, height = 1 }: { width?: number; height?: number }): void {}
f(1, undefined, "z", 3, 4);
g({ height: 2 }); // named arguments: an object
// no by-reference parameters
```

**Kotlin**

```kotlin
fun f(x: Int, y: Int = 2, vararg rest: Int, key: String = "") {}
fun useThem() {
    f(x = 1, key = "k")          // named
    f(1, 2, 3, 4)                // variadic
    f(1, rest = intArrayOf(3))
}
// no by-reference parameters
```

**Swift**

```swift
func f(_ x: Int, y: Int = 2, to target: Int = 0, rest: Int...) {}
func bump(_ n: inout Int) { n += 1 }
func useThem() {
    f(1, y: 3, to: 4)         // labels are part of the call
    f(1, rest: 5, 6)
    var n = 0
    bump(&n)
}
```

**C#**

```csharp
static void F(int x, int y = 2, params int[] rest) { }
static void G(ref int both, out int result, in int readOnly) { result = readOnly; both++; }
static void UseThem()
{
    F(y: 3, x: 1);        // named
    F(1, 2, 3, 4);        // variadic
    int n = 0;
    G(ref n, out var r, in n);
}
```

**C++**

```cpp
void f(int x, int y = 2) {}  // no named arguments
void g(int& out, const std::string& in, std::string&& moved) {}
template <typename... Args>
void h(Args&&... args) {}  // variadic
void use_them() {
  int n = 0;
  f(1);
  g(n, "in", "moved");
  h(1, 2.0);
}
```

**polymorph**

```text
// name: type only: no defaults, named arguments, variadics or references
function join_path(region: string, name: string) -> string {
  region + '/' + name
}

function of_name(name: string) -> string {
  join_path('eu', name) // a call is positional
}
```

### 5.21 Returns and destructuring

**Go**

```go
func half(n int) int { return n / 2 }

func divmod(a, b int) (q, r int) { // named results
	return a / b, a % b
}

func returns() {
	h := half(4)
	q, r := divmod(7, 2) // destructure
	q2, _ := divmod(9, 2)
	fmt.Println(h, q, r, q2)
}
```

**Rust**

```rust
fn half(n: i32) -> i32 { n / 2 }
fn divmod(a: i32, b: i32) -> (i32, i32) { (a / b, a % b) }
struct Stats { mean: f64, max: f64 } // names need a struct
fn stats() -> Stats { Stats { mean: 1.0, max: 2.0 } }
fn destructure() {
    let (q, r) = divmod(7, 2);
    let Stats { mean, max: biggest } = stats();
    let mut a = 0;
    let b;
    (a, b) = divmod(9, 2);
}
```

**Python**

```python
def half(n: int) -> int:
    return n // 2

def div(a: int, b: int) -> tuple[int, int]:
    return a // b, a % b

q, r = div(7, 2)

class Stats(NamedTuple):  # named results
    mean: float
    max: float

mean, biggest_value = Stats(1.0, 2.0)  # by position, or .mean
```

**TypeScript**

```ts
function half(n: number): number { return n / 2; }
function divmod(a: number, b: number): [q: number, r: number] {
  return [Math.trunc(a / b), a % b];
}
function stats(): { mean: number; max: number } {
  return { mean: 1, max: 2 };
}
const [q, r] = divmod(7, 2);
const { mean, max: biggest } = stats();
```

**Kotlin**

```kotlin
fun half(n: Int) = n / 2
data class DivMod(val q: Int, val r: Int)
fun divMod(a: Int, b: Int) = DivMod(a / b, a % b)
fun minMax() = 1 to 2
fun destructure() {
    val (q, r) = divMod(7, 2)
    val (lo, _) = minMax()
    val total = divMod(9, 2).r
}
```

**Swift**

```swift
func half(_ n: Int) -> Int { n / 2 }
func divMod(_ a: Int, _ b: Int) -> (q: Int, r: Int) { (a / b, a % b) }
func destructure() {
    let (q, r) = divMod(7, 2)
    let result = divMod(9, 2)
    let total = result.q + result.r
    let (only, _) = divMod(9, 2)
}
```

**C#**

```csharp
static int Half(int n) => n / 2;
static (int Q, int R) DivMod(int a, int b) => (a / b, a % b); // named
static void Destructure()
{
    var (q, r) = DivMod(7, 2);
    var result = DivMod(9, 2);
    int total = result.Q + result.R;
    var (only, _) = DivMod(9, 2);
}
```

**C++**

```cpp
int half(int n) { return n / 2; }
std::pair<int, int> divmod(int a, int b) { return {a / b, a % b}; }
struct Stats { double mean; double max; };
Stats stats() { return {.mean = 1, .max = 2}; }
void destructure() {
  auto [q, r] = divmod(7, 2);
  auto [mean, biggest_value] = stats();  // by position, not name
  int a, b;
  std::tie(a, b) = divmod(9, 2);
}
```

**polymorph**: One result. The caller of the generated code reads the struct's fields.

```text
struct Stats {
  mean: float64
  variance: float64
}

function summarize(a: list<float64>) -> Stats {
  require size(a) > 0, "a is empty"
  let mean = reduce(a, x, acc, 0.0, acc + x) / float64(size(a))
  let squares = reduce(a, x, acc, 0.0, acc + (x - mean) * (x - mean))
  Stats{mean: mean, variance: squares / float64(size(a))}
}
```

### 5.22 Lambda

**Go**

```go
var double = func(x int) int { return x * 2 } // closures, no short form
```

**Rust**

```rust
fn lambdas() {
    let double = |x: i32| x * 2;
    let k = 3;
    let add_k = move |x| { x + k };
    add_k(double(1));
}
```

**Python**

```python
double = lambda x: x * 2  # one expression only
```

**TypeScript**

```ts
const double = (x: number): number => x * 2;
const block = (x: number) => { return x; };
```

**Kotlin**

```kotlin
val double = { x: Int -> x * 2 }
val ys = listOf(1, 2).map { it * 2 } // "it": the only parameter
val block: (Int, Int) -> Int = { a, b -> a + b }
```

**Swift**

```swift
func lambdas() {
    let double = { (x: Int) -> Int in x * 2 }
    let ys = [1, 2].map { $0 * 2 }   // trailing closure, implicit name
}
```

**C#**

```csharp
static void Lambdas()
{
    Func<int, int> twice = x => x * 2;
    var add = (int a, int b = 1) => { return a + b; };
}
```

**C++**

```cpp
void lambdas() {
  int k = 3;
  auto twice = [](int x) { return x * 2; };
  auto add_k = [k](int x) -> int { return x + k; };  // [&] by reference
}
```

**polymorph**: None. `all`, `exists`, `filter`, `map` and `reduce` take a variable name and an expression.

### 5.23 If

**Go**

```go
func sign(n int) string {
	if m := n % 2; n < 0 { // optional init statement
		return "neg"
	} else if m == 0 {
		return "even"
	} else {
		return "odd"
	}
}

// no conditional expression
```

**Rust**

```rust
fn sign(n: i32) -> &'static str {
    let parity = if n % 2 == 0 { "even" } else { "odd" }; // an expression
    if n < 0 { "neg" } else if n == 0 { "zero" } else { parity }
}
```

**Python**

```python
def sign(n: int) -> str:
    if n < 0:
        return "neg"
    elif n == 0:
        return "zero"
    return "odd" if n % 2 else "even"  # conditional expression
```

**TypeScript**

```ts
function sign(n: number): string {
  if (n < 0) {
    return "neg";
  } else if (n === 0) {
    return "zero";
  }
  return n % 2 ? "odd" : "even";
}
```

**Kotlin**

```kotlin
fun sign(n: Int): String =
    if (n < 0) "neg" else if (n == 0) "zero" else "pos" // an expression; no ?:
```

**Swift**

```swift
func sign(_ n: Int) -> String {
    let parity = if n % 2 == 0 { "even" } else { "odd" } // an expression
    if n < 0 { return "neg" } else if n == 0 { return "zero" }
    return n > 10 ? "big" : parity
}
```

**C#**

```csharp
static string Sign(int n)
{
    if (n < 0) { return "neg"; }
    else if (n == 0) { return "zero"; }
    return n % 2 == 0 ? "even" : "odd";
}
```

**C++**

```cpp
std::string sign(int n) {
  if (int m = n % 2; n < 0) {
    return "neg";
  } else if (m == 0) {
    return "even";
  }
  return n > 0 ? "odd" : "?";
}
template <typename T>
void pick() { if constexpr (sizeof(T) > 4) {} }
```

**polymorph**

```text
function sign(n: int64) -> string {
  n < 0 ? 'neg' : n == 0 ? 'zero' : 'pos'
}
```

### 5.24 Switch and match

**Go**

```go
func describe(s Shape, n int) string {
	switch {
	case n < 0:
		return "neg"
	}
	switch n {
	case 1, 2:
		return "small" // no fall through by default
	default:
	}
	switch v := s.(type) { // type switch
	case Circle:
		return fmt.Sprint(v.R)
	}
	return ""
}
```

**Rust**

```rust
fn surface(s: &Shape, n: i32) -> f64 {
    let size = match n {
        0 => "none",
        1 | 2 => "few",
        3..=9 => "some",
        x if x < 0 => "neg",
        _ => "many",
    };
    match s { // MUST cover every case
        Shape::Circle { r } => 3.0 * r * r,
        Shape::Square(side) => side * side,
        Shape::Empty => 0.0,
    }
}
```

**Python**

```python
def describe(shape: object) -> str:
    match shape:
        case Circle(r=r) if r > 0:
            return f"circle {r}"
        case Square(side=1 | 2):
            return "small"
        case [x, *_]:
            return "list"
        case {"kind": kind}:
            return kind
        case _:
            return "?"
```

**TypeScript**

```ts
function surface(shape: Shape): number {
  switch (shape.kind) { // no pattern matching
    case "circle":
      return 3 * shape.r ** 2;
    case "square":
      return shape.side ** 2;
    default: {
      const unreachable: never = shape; // exhaustiveness check
      return unreachable;
    }
  }
}
```

**Kotlin**

```kotlin
fun surface(s: Shape, n: Int): Double {
    val size = when (n) {
        0 -> "none"
        1, 2 -> "few"
        in 3..9 -> "some"
        else -> "many"
    }
    return when (s) { // exhaustive for sealed types
        is Circle -> 3 * s.r * s.r
        is Square if s.side > 0 -> s.side * s.side
        is Square -> 0.0
        Empty -> 0.0
    }
}
```

**Swift**

```swift
func surface(_ s: Shape, _ n: Int) -> Double {
    switch n {                // no fall through; MUST be exhaustive
    case 0: print("none")
    case 1, 2: print("few")
    case 3...9: print("some")
    case let x where x < 0: print(x)
    default: break
    }
    return switch s {
    case .circle(let r): 3 * r * r
    case .square(let side): side * side
    case .empty: 0
    }
}
```

**C#**

```csharp
static double Surface(Shape shape) => shape switch // expression
{
    Circle { R: > 0 } c => 3 * c.R * c.R,
    Circle => 0,
    Square s when s.Side > 0 => s.Side * s.Side,
    Square => 0,
};
static void Old(int n)
{
    switch (n) // statement
    {
        case 1 or 2: break;
        case > 10 and not 20: break;
        default: break;
    }
}
```

**C++**

```cpp
double surface(const Shape& s, int n) {
  switch (n) {  // integers and enums only
    case 1:
    case 2:
      break;  // without it, control falls through
    default:
      break;
  }
  // no pattern matching: visit a variant
  struct Visitor {
    double operator()(const Circle& c) const { return 3 * c.r * c.r; }
    double operator()(const Square& s) const { return s.side * s.side; }
  };
  return std::visit(Visitor{}, s);
}
```

**polymorph**: None. Chain `?:`.

### 5.25 Loops

**Go**

```go
func loops(xs []int) {
	for i := 0; i < 3; i++ {
	}
	for len(xs) > 10 { // "while"
		xs = xs[1:]
	}
	for i, x := range xs {
		fmt.Println(i, x)
	}
	for i := range 3 {
		fmt.Println(i)
	}
outer:
	for {
		break outer
	}
}
```

**Rust**

```rust
fn loops(mut v: Vec<i32>) {
    for i in 0..3 {}
    for (i, x) in v.iter().enumerate() {}
    while let Some(x) = v.pop() {}
    while v.len() > 1 {}
    let found = 'outer: loop { break 'outer 42; };
}
```

**Python**

```python
for x in range(3):
    continue
for i, x in enumerate(xs):
    pass
while xs:
    xs.pop()
else:
    pass  # runs when the loop ends without break
```

**TypeScript**

```ts
for (let i = 0; i < 3; i++) {}
for (const value of xs) {}
for (const key in byName) {}
while (xs.length > 10) { xs.pop(); }
do { n--; } while (n > 0);
outer: for (;;) { break outer; }
```

**Kotlin**

```kotlin
fun loops(v: MutableList<Int>) {
    for (i in 0..<3) {}
    for (i in 10 downTo 0 step 2) {}
    for ((i, x) in v.withIndex()) {}
    while (v.size > 10) v.removeAt(0)
    do { v.clear() } while (v.isNotEmpty())
    outer@ for (i in v) { break@outer }
}
```

**Swift**

```swift
func loops(_ v: [Int]) {
    var v = v
    for i in 0..<3 {}
    for (i, x) in v.enumerated() {}
    for x in v where x > 0 {}
    while v.count > 10 { v.removeLast() }
    repeat { v.removeAll() } while !v.isEmpty
    outer: for i in v { break outer }
}
```

**C#**

```csharp
static void Loops(List<int> v)
{
    for (int i = 0; i < 3; i++) { }
    foreach (var x in v) { }
    while (v.Count > 10) v.RemoveAt(0);
    do { v.Clear(); } while (v.Count > 0);
}
```

**C++**

```cpp
void loops(std::vector<int> v) {
  for (int i = 0; i < 3; ++i) {}
  for (const auto& x : v) {}
  while (v.size() > 10) v.pop_back();
  do { v.clear(); } while (!v.empty());
}
```

**polymorph**

```text
// no loop statement: reduce is a left fold
function total(xs: list<int64>) -> int64 {
  reduce(xs, x, sum, 0, sum + x)
}
```

### 5.26 Comprehension

**Go**

```go
// none: write a loop
```

**Rust**

```rust
// none: iterator adapters
fn iterators() {
    let squares: Vec<i32> = (0..5).filter(|x| x % 2 == 1).map(|x| x * x).collect();
}
```

**Python**

```python
squares = [x * x for x in range(5) if x % 2]
by_name = {name: len(name) for name in ["a"]}
unique = {x % 3 for x in range(9)}
lazy = (x for x in range(5))  # generator
def numbers():
    yield 1
```

**TypeScript**

```ts
// none: array methods
const squares = xs.filter((x) => x % 2).map((x) => x * x);
function* numbers() { yield 1; }
```

**Kotlin**

```kotlin
// none: collection functions
val squares = (0..<5).filter { it % 2 == 1 }.map { it * it }
val numbers = sequence { yield(1) }
```

**Swift**

```swift
// none: collection methods
let squares = (0..<5).filter { $0 % 2 == 1 }.map { $0 * $0 }
```

**C#**

```csharp
static void Queries()
{
    var squares = from x in Enumerable.Range(0, 5) where x % 2 == 1 select x * x;
    var same = Enumerable.Range(0, 5).Where(x => x % 2 == 1).Select(x => x * x);
}
static IEnumerable<int> Numbers() { yield return 1; }
```

**C++**

```cpp
// none: ranges views
void views() {
  auto squares = std::views::iota(0, 5)
      | std::views::filter([](int x) { return x % 2; })
      | std::views::transform([](int x) { return x * x; });
}
```

**polymorph**

```text
function odd_squares(xs: list<int64>) -> list<int64> {
  xs.filter(x, x % 2 == 1).map(x, x * x)
}

function checks(n: int64) -> bool {
  lists.range(n).all(i, i >= 0) ? lists.range(n).exists(i, i == 2) : false
}
```

### 5.27 Errors

**Go**

```go
var ErrEmpty = errors.New("empty")

type ParseError struct{ Line int }

func (e *ParseError) Error() string { return fmt.Sprintf("line %d", e.Line) }

func first(xs []int) (int, error) {
	if len(xs) == 0 {
		return 0, fmt.Errorf("first: %w", ErrEmpty) // raise = return
	}
	return xs[0], nil
}

func handle() {
	defer fmt.Println("done")
	v, err := first(nil)
	var pe *ParseError
	switch {
	case errors.Is(err, ErrEmpty):
	case errors.As(err, &pe):
	case err != nil:
		panic(err) // for bugs; recover() in a deferred call
	}
	_ = v
}
```

**Rust**

```rust
#[derive(Debug)]
enum ParseError { Empty, Line(u32) }
impl fmt::Display for ParseError {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result { write!(f, "{self:?}") }
}
impl std::error::Error for ParseError {}

fn parse(s: &str) -> Result<i32, ParseError> {
    if s.is_empty() { return Err(ParseError::Empty); }
    s.parse().map_err(|_| ParseError::Line(1))
}
fn chain() -> Result<(), ParseError> {
    let n = parse("1")?; // return early on error
    match parse("") {
        Ok(v) => {}
        Err(ParseError::Line(l)) => {}
        Err(e) => return Err(e),
    }
    let Ok(m) = parse("2") else { panic!("bug") };
    Ok(())
}
```

**Python**

```python
class ParseError(Exception):
    def __init__(self, line: int) -> None:
        super().__init__(f"line {line}")
        self.line = line

try:
    raise ParseError(3)
except ParseError as e:
    pass
except (ValueError, TypeError):
    raise
else:
    pass
finally:
    pass

with open(__file__) as handle:  # scope cleanup
    pass
```

**TypeScript**

```ts
class ParseError extends Error {
  constructor(readonly line: number) { super(`line ${line}`); }
}
try {
  throw new ParseError(3);
} catch (e) { // e is unknown
  if (!(e instanceof ParseError)) throw e;
} finally {
}
// functions do not declare what they throw
```

**Kotlin**

```kotlin
class ParseError(val line: Int) : Exception("line $line")
fun handle() {
    try { throw ParseError(3) }
    catch (e: ParseError) {}
    finally {}
    val n = try { "1".toInt() } catch (e: NumberFormatException) { 0 }
    val r: Result<Int> = runCatching { "x".toInt() }
}
// no checked exceptions
```

**Swift**

```swift
enum ParseError: Error { case empty, line(Int) }
func parse(_ s: String) throws(ParseError) -> Int { // the type is optional
    if s.isEmpty { throw .empty }
    return 1
}
func handle() {
    defer { print("done") }
    do {
        let n = try parse("")
    } catch .line(let l) {
    } catch {
    }
    let maybe = try? parse("1")
}
```

**C#**

```csharp
public class ParseException(int line) : Exception($"line {line}") { public int Line => line; }
static void Handle()
{
    try { throw new ParseException(3); }
    catch (ParseException e) when (e.Line > 0) { }
    catch (Exception) { throw; }
    finally { }
    using var writer = new System.IO.StringWriter(); // disposed at scope end
}
```

**C++**

```cpp
struct ParseError : std::runtime_error {
  explicit ParseError(int line) : std::runtime_error("parse"), line(line) {}
  int line;
};
void handle() noexcept {
  try {
    throw ParseError(3);
  } catch (const ParseError& e) {
  } catch (...) {
  }
}
std::expected<int, std::string> parse(int n) {  // C++23: error as value
  if (n < 0) return std::unexpected("negative");
  return n;
}
```

**polymorph**

```text
// require raises; nothing declares or handles errors
function ratio(a: int64, b: int64, unit: string) -> int64 {
  require b != 0, "b is zero"
  require a >= 0, "negative " + unit
  a / b
}
```

### 5.28 Async

**Go**

```go
// no async/await: goroutines and channels
func async(ctx context.Context) {
	ch := make(chan int, 1)
	go func() { ch <- 42 }()
	select {
	case v := <-ch:
		fmt.Println(v)
	case <-ctx.Done():
	}
}
```

**Rust**

```rust
async fn fetch() -> i32 { 1 }
async fn run() -> i32 {
    let a = fetch().await; // lazy; an executor crate runs it
    let block = async move { a + 1 };
    block.await
}
fn closures() { let f = async |x: i32| x; }
```

**Python**

```python
async def fetch() -> int:
    await asyncio.sleep(0)
    return 1

async def run() -> None:
    a, b = await asyncio.gather(fetch(), fetch())

asyncio.run(run())
```

**TypeScript**

```ts
async function load(file: string): Promise<string> {
  const [a, b] = await Promise.all([readFile(file, "utf8"), readFile(file, "utf8")]);
  return a + b;
}
```

**Kotlin**

```kotlin
suspend fun fetch(): Int = 1
suspend fun run2() {
    val a = fetch() // no await word; suspension is implicit
}
// async { } and await() come from kotlinx.coroutines
```

**Swift**

```swift
func fetch() async -> Int { 1 }
func run() async {
    async let a = fetch()
    async let b = fetch()
    let total = await a + b
    Task { await fetch() }
}
```

**C#**

```csharp
static async Task<int> Fetch() { await Task.Delay(0); return 1; }
static async Task Run()
{
    var results = await Task.WhenAll(Fetch(), Fetch());
}
```

**C++**

```cpp
// coroutines (co_await, co_return) need a library task type
int run() {
  auto future = std::async(std::launch::async, [] { return 1; });
  return future.get();
}
```

**polymorph**: None in source. TypeScript functions that reach a host are generated `async`.

### 5.29 Modifiers

**Go**

```go
type Public struct {
	Exported   int // capital letter: public
	unexported int // otherwise package-private
}

// no static, final, readonly, protected, virtual or override
```

**Rust**

```rust
pub mod m {
    pub struct Public;
    pub(crate) struct CrateOnly;
    pub(super) struct ParentOnly;
    struct Private; // the default
    pub const fn at_compile_time() -> u8 { 1 }
    pub unsafe fn raw() {}
    pub extern "C" fn c_abi() {}
}
```

**Python**

```python
@final
class Sealed:
    def __mangled(self): ...  # "__": name mangling
    @classmethod
    def make(cls): ...
# no public, private, protected, const or readonly words
```

**TypeScript**

```ts
export default class Service {
  public a = 1; // the default
  private b = 2; // checked at compile time only
  protected c = 3;
  readonly d = 4;
  static e = 5;
  declare f: number; // type only
}
export declare const external: string;
```

**Kotlin**

```kotlin
open class Modifiers {
    public val a = 1; private val b = 2; protected val c = 3; internal val d = 4
    lateinit var e: String
    open fun f() {}
}
final class Closed
private const val HIDDEN = 1
tailrec fun gcd(a: Int, b: Int): Int = if (b == 0) a else gcd(b, a % b)
infix fun Int.plusOne(n: Int) = this + n + 1
```

**Swift**

```swift
open class Modifiers {
    public var a = 1
    internal var b = 2            // the default
    fileprivate var c = 3
    private(set) var d = 4
    package var e = 5
    lazy var f = 6
    weak var g: Base?
    open func h() {}
}
struct Counter { var n = 0; mutating func add() { n += 1 } }
nonisolated func anywhere() {}
```

**C#**

```csharp
public partial class Modifiers
{
    public int a; private int b; protected int c; internal int d;
    protected internal int e; private protected int f;
    static int g; readonly int h; const int i = 1; volatile int j;
    public virtual void V() { }
    public new string ToString() => "";   // hides the base member
}
file class OnlyHere { }
```

**C++**

```cpp
class Base {
 public:
  static int shared;
  virtual void f() const noexcept {}
 private:
  mutable int cache_ = 0;
  volatile int port_ = 0;
};
class Leaf final : public Base {
  void f() const noexcept override {}
};
static int file_local;  // or an anonymous namespace
extern int elsewhere;
inline int in_header = 1;
thread_local int per_thread;
```

**polymorph**

```text
function label(name: string) -> string {
  name == '' ? '' : bracket(name)
}

private function bracket(name: string) -> string {
  '[' + name + ']'
}
```

### 5.30 Annotations and attributes

**Go**

```go
//go:noinline
func annotated() {} // only directive comments and struct tags
```

**Rust**

```rust

```

**Python**

```python
def logged(fn):
    return fn

@logged
def decorated() -> None: ...
```

**TypeScript**

```ts
function logged(value: Function, context: ClassMethodDecoratorContext) {}
class Api {
  @logged
  call(): void {}
}
```

**Kotlin**

```kotlin
@Deprecated("use add")
fun annotated() {}
annotation class Tag(val name: String)
@Tag("x") class Tagged
```

**Swift**

```swift
@available(*, deprecated, message: "use add")
func annotated() {}
@discardableResult
func result() -> Int { 1 }
@propertyWrapper struct Clamped { var wrappedValue: Int }
```

**C#**

```csharp
[Obsolete("use Add")]
static void Annotated() { }
[Flags] enum Access { Read = 1, Write = 2 }
```

**C++**

```cpp
[[nodiscard]] int annotated() { return 1; }
[[deprecated("use annotated")]] void old_one();
void unused([[maybe_unused]] int x) {}
```

**polymorph**: None.

## 6. Suggested syntax per construct

Suggestions only. None is decided, and a row marked "proposal" is not built.

| Construct | Suggestion | Status |
| --- | --- | --- |
| package, import | `package shop.v1`, `import "money.poly"` | built |
| comment, doc comment | `//`, and the lines above a declaration | built |
| variable | `let name = value`; no reassignment | built |
| constant | `const name: type = value` at file level | proposal |
| literals | CEL's; add `[a, b]` before `{k: v}` | list and map literals are proposals |
| primitive types | exact widths | built |
| list, map | `list<T>`, `map<K, V>` | `map` is a proposal |
| optional | `name?: type` on fields; no wrapper type | built for fields |
| tuple | none: named results cover the need | proposal |
| struct, field access | `struct Name { field: type }`, `Name{field: value}`, `value.field` | built |
| enum | `enum Color { red, green }`, read as `Color.red` | proposal |
| union | cases with fields inside `enum`, as in Rust and Swift | proposal, after `enum` |
| interface | `host Name { function ... }` | built |
| class, method | none: functions and structs | keep |
| generics | built-in `list<T>` and `map<K, V>` only | `map` is a proposal |
| function, parameters | `function name(a: type) -> type`; positional only | built |
| returns | one type, or named results | named results are a proposal |
| lambda | none: the macros name their variable | keep |
| if, match | `a ? b : c`; `match` only with `enum` | `match` is a proposal |
| loops, comprehension | `reduce`, `filter`, `map`, `all`, `exists` | built |
| errors | `require condition, message`; nothing declares failure | built |
| async | derived by the compiler | built for TypeScript |
| modifiers | `private` only | built |
| annotations | `tune` blocks for per-language choices | proposal in `syntax.md` |
| logic | `&&`, `\|\|`, `!` | built |
| integer division | `/` truncates by operand type; named functions for floor | floor functions are a proposal |
| power, ranges | functions (`math.pow`, `lists.range`), no symbol | `math.pow` is a proposal |

### Constants (proposal, does not compile)

```text
const max_detail: int64 = 256 * 1024

function fits(detail: string) -> bool {
  size(bytes(detail)) <= max_detail
}
```

- The value MUST be a constant expression, folded at compile time. The type MUST be written.
- The name SHOULD be `snake_case`, as other values are. Each generator applies its own constant style.
- A constant SHOULD be public by default, and `private const` SHOULD hide it, as with functions.
- `const` is already rejected as a name, so no existing file breaks.

### Named multiple results (proposal, does not compile)

```text
function div_mod(a: int64, b: int64) -> (quotient: int64, remainder: int64) {
  require b != 0, "b is zero"
  (quotient: a / b, remainder: a % b)
}

function digits(n: int64) -> int64 {
  let (quotient, remainder) = div_mod(n, 10)
  quotient + remainder
}
```

- `-> (name: type, ...)` is the form that `syntax.md` reserves. Every result MUST be named.
- The result list `(name: value, ...)` is not CEL, so the parser would have to split it, and `?:` could not choose between
  two lists without more work. A struct already can.
- The caller's `let (a, b) = f(x)` needs calls inside `let`, which are rejected today.
- Possible targets: named results in Go, a `NamedTuple` in Python, an object type in TypeScript, a named tuple in C#, a
  struct in Rust and C++.
