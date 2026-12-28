# Graph Report - polymorph  (2026-12-28)

## Corpus Check
- 104 files · ~92,983 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 5 file(s) not represented in the graph (top: (none) 4, .proto 1)

## Summary
- 1516 nodes · 5633 edges · 62 communities (51 shown, 11 thin omitted)
- Extraction: 74% EXTRACTED · 26% INFERRED · 0% AMBIGUOUS · INFERRED: 1476 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `59154b54`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- ir/expr.go
- Type
- lowerer
- body
- body
- body
- Kind
- lower_test.go
- body
- body
- pages.yml
- .Language
- with
- polyLoader
- File
- parser
- generator
- Stmt
- csharp/csharp.go
- generator
- generator
- .define
- strings.Builder
- Contributor Covenant Code of Conduct
- Files
- polymorph
- README.md
- Function
- main.go
- provider
- node
- updates
- Contributing
- The function catalog
- Expr
- Load
- rust/expr.go
- layout.go
- pull_request_template.md
- .transform
- Type
- regen.sh
- regenerate.sh
- github.com/elaous/polymorph
- body
- testing.T
- Portable functions
- loader
- patternReader
- .stmt
- .comprehension
- interval
- The polymorph source language
- examples_test.go
- Result
- Message
- Protobuf input
- Security policy
- reduceMacro

## God Nodes (most connected - your core abstractions)
1. `Expr` - 171 edges
2. `Stmt` - 76 edges
3. `lowerer` - 73 edges
4. `Var` - 62 edges
5. `body` - 60 edges
6. `node` - 57 edges
7. `File` - 52 edges
8. `Kind` - 52 edges
9. `body` - 46 edges
10. `body` - 44 edges

## Surprising Connections (you probably didn't know these)
- `Setup` --references--> `node`  [INFERRED]
  CONTRIBUTING.md → fn/emit/rust/layout.go
- `Expressions` --references--> `abs()`  [INFERRED]
  docs/functions.md → fn/load/math.go
- `For emitter authors` --references--> `Call`  [INFERRED]
  docs/functions.md → fn/ir/expr.go
- `For emitter authors` --references--> `FuncCall`  [INFERRED]
  docs/functions.md → fn/ir/expr.go
- `Implementation plan` --references--> `Function`  [INFERRED]
  docs/syntax.md → fn/load/load.go

## Import Cycles
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/build.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/compile/compile_test.go -> fn/compile/twins_test.go -> fn/compile/compile_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/build.go -> fn/load/poly_test.go`

## Communities (62 total, 11 thin omitted)

### Community 0 - "ir/expr.go"
Cohesion: 0.06
Nodes (36): requireError, helper, Register(), init(), init(), init(), init(), init() (+28 more)

### Community 1 - "Type"
Cohesion: 0.05
Nodes (14): elem(), CheckedAt, Clone, Const, Count, FuncCall, Has, HostCall (+6 more)

### Community 2 - "lowerer"
Cohesion: 0.24
Nodes (6): additive(), children(), refs(), canFail(), lowerer, scope

### Community 3 - "body"
Cohesion: 0.12
Nodes (13): boolean(), decision(), declared(), listPath(), loopBody(), returns(), bytesLiteral(), negation() (+5 more)

### Community 4 - "body"
Cohesion: 0.11
Nodes (13): body, repr, allocates(), boolList(), byteList(), hint(), narrow(), quote() (+5 more)

### Community 5 - "body"
Cohesion: 0.10
Nodes (14): body, class, rep, scope, join(), newScope(), sequenceRep(), elem() (+6 more)

### Community 6 - "Kind"
Cohesion: 0.06
Nodes (43): outcome, reference, statement, helper, failure(), fromCEL(), references(), toCEL() (+35 more)

### Community 7 - "lower_test.go"
Cohesion: 0.17
Nodes (25): checkedArithmetic(), checkedIndexes(), compile(), function(), lowered(), messageCEL(), quoted(), TestCallersInheritFailureAndHost() (+17 more)

### Community 8 - "body"
Cohesion: 0.12
Nodes (12): float(), positive(), quote(), regex(), signed(), zero(), indented(), init() (+4 more)

### Community 9 - "body"
Cohesion: 0.14
Nodes (16): plain(), untyped(), abs(), builtin(), failingCall(), floatMath(), helperCall(), init() (+8 more)

### Community 10 - "pages.yml"
Cohesion: 0.07
Nodes (26): concurrency, cancel-in-progress, group, environment, if, runs-on, steps, name (+18 more)

### Community 11 - ".Language"
Cohesion: 0.10
Nodes (13): cppRunner, csharpRunner, goRunner, pythonRunner, Runner, rustRunner, typescriptRunner, Conformance (+5 more)

### Community 12 - "with"
Cohesion: 0.08
Nodes (23): POLYMORPH_REQUIRE_TOOLCHAINS, jobs, test, name, on, pull_request, push, permissions (+15 more)

### Community 13 - "polyLoader"
Cohesion: 0.21
Nodes (8): called(), element(), loadPoly(), plain(), polyFile, polyFunction, polyLoader, polyStruct

### Community 14 - "File"
Cohesion: 0.09
Nodes (31): Program, Emitter, Names, csharpCalls(), rustType(), Declared(), includes(), namespaces() (+23 more)

### Community 15 - "parser"
Cohesion: 0.08
Nodes (35): invalid(), Parse(), FuzzParse(), TestErrors(), TestEveryBrokenDeclarationIsReportedOnce(), TestEveryProduction(), TestIndentedDeclarationAfterABadLineIsReported(), TestLargeFilesStayLinear() (+27 more)

### Community 16 - "generator"
Cohesion: 0.11
Nodes (14): Pattern, rawString(), camel(), Doc(), Patterns(), TestDocWritesTheGeneratedName(), helperNames(), escape() (+6 more)

### Community 17 - "Stmt"
Cohesion: 0.13
Nodes (26): multipliesFloats(), failures(), Calls(), only(), Blocks(), CanFail(), Exprs(), Walk() (+18 more)

### Community 18 - "csharp/csharp.go"
Cohesion: 0.13
Nodes (20): tsMember, tsShape, Emitter, generator, Names, typescriptShape(), pascal(), snake() (+12 more)

### Community 20 - "generator"
Cohesion: 0.28
Nodes (4): helperNames(), docComment(), hasFloat(), generator

### Community 21 - ".define"
Cohesion: 0.29
Nodes (4): short(), typeName(), calls(), literal()

### Community 22 - "strings.Builder"
Cohesion: 0.13
Nodes (12): Namer, comment(), NewNamer(), Reads(), camel(), docComment(), newGenerator(), rangeNote() (+4 more)

### Community 23 - "Contributor Covenant Code of Conduct"
Cohesion: 0.17
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 24 - "Files"
Cohesion: 0.31
Nodes (9): 7. Effect on what exists, Implementation plan, File(), Files(), service(), TestFilesOfOnePackageShareAnOutput(), TestFilesThatCannotBeJoined(), write() (+1 more)

### Community 25 - "polymorph"
Cohesion: 0.14
Nodes (14): Code graph (optional), Documentation, Install, License, Limits, Output, polymorph, Protobuf input (+6 more)

### Community 27 - "Function"
Cohesion: 0.24
Nodes (5): newEnv(), callees(), recursion(), Function, Position

### Community 28 - "main.go"
Cohesion: 0.28
Nodes (10): compile(), TestCompileNeedsItsFlags(), TestCompileWritesEachLanguage(), TestCompileWritesNothingOnAProblem(), TestHelpPrintsUsage(), main(), printUsage(), run() (+2 more)

### Community 29 - "provider"
Cohesion: 0.23
Nodes (3): CELType(), vague(), provider

### Community 30 - "node"
Cohesion: 0.26
Nodes (15): borrow(), choose(), endsInCast(), negate(), receiver(), helperOf(), atLeast(), callOf() (+7 more)

### Community 31 - "updates"
Cohesion: 0.29
Nodes (6): interval, updates, directory, package-ecosystem, schedule, version

### Community 32 - "Contributing"
Cohesion: 0.33
Nodes (6): Checks, Code style, Contributing, Generated files, Pull requests, Setup

### Community 33 - "The function catalog"
Cohesion: 0.33
Nodes (6): An entry, Direction, Equivalents that are not exact, Order of work, The function catalog, Where it lives

### Community 34 - "Expr"
Cohesion: 0.20
Nodes (10): Scalar(), asIndex(), boolConst(), constant(), isZero(), smallConst(), fold(), appended() (+2 more)

### Community 35 - "Load"
Cohesion: 0.22
Nodes (16): Emitter, TestHostCalls(), TestRestrictedFilesAreRejectedElsewhere(), TestGoldenFiles(), TestGoldenFiles(), Lookup(), TestGoldenFiles(), TestGoldenFiles() (+8 more)

### Community 36 - "rust/expr.go"
Cohesion: 0.12
Nodes (18): absurd(), constantForm(), emptyConstant(), escape(), extreme(), isNaN(), limitOf(), paired() (+10 more)

### Community 37 - "layout.go"
Cohesion: 0.23
Nodes (11): column(), joined(), pad(), question(), renderArgs(), statement(), unbreakable(), vertical() (+3 more)

### Community 39 - ".transform"
Cohesion: 0.20
Nodes (5): ListOf(), path(), position(), trivial(), loop

### Community 40 - "Type"
Cohesion: 0.14
Nodes (15): Case, generator, texts, bounded(), Cases(), floats(), ranges(), reached() (+7 more)

### Community 47 - "body"
Cohesion: 0.11
Nodes (26): assignedAfter(), attribute(), boolBranches(), boolValue(), direct(), elseIf(), hint(), lateInit() (+18 more)

### Community 48 - "testing.T"
Cohesion: 0.13
Nodes (26): TestFileRefusesBadLanguages(), TestFileReturnsEachLanguage(), replaceExpected(), TestPolyTwinsMatchTheGoldenFiles(), TestToolsAccept(), TestGoldenFilesPassIndexedAccessCheck(), build(), messageNames() (+18 more)

### Community 49 - "Portable functions"
Cohesion: 0.12
Nodes (16): Calls between functions, Command, Declarations, Expressions, Host methods, Numbers, Output, Pipeline (+8 more)

### Community 50 - "loader"
Cohesion: 0.16
Nodes (5): builtin(), comments(), problemAt(), loader, Problem

### Community 51 - "patternReader"
Cohesion: 0.19
Nodes (8): covered(), escaped(), portablePattern(), TestPortablePatterns(), TestPortablePatternsKeepTheirMeaning(), TestRejectedPatterns(), patternReader, runeRange

### Community 52 - ".stmt"
Cohesion: 0.10
Nodes (18): For emitter authors, changing(), placeOf(), planLoop(), root(), Append, Assign, At (+10 more)

### Community 53 - ".comprehension"
Cohesion: 0.47
Nodes (6): isBind(), isReduce(), strict(), mapping(), quantifier(), stage

### Community 55 - "The polymorph source language"
Cohesion: 0.22
Nodes (9): 1. Files, 2. Types, 3. Functions, 4. Grammar, 6. Names, 8. Decisions, Finding and parsing the CEL, Host methods (+1 more)

### Community 56 - "examples_test.go"
Cohesion: 0.33
Nodes (3): read(), TestAdler32MatchesTheStandardLibrary(), TestGeneratedCodeIsCurrent()

### Community 57 - "Result"
Cohesion: 0.33
Nodes (6): Result, Semantics, What CEL would hide, Which failure is reported, 5. Modifiers, What is guaranteed

### Community 58 - "Message"
Cohesion: 0.21
Nodes (7): RecordOf(), File(), uncalled(), Message, NewRecord, File, Problems

### Community 59 - "Protobuf input"
Cohesion: 0.50
Nodes (4): Declarations, Host methods, Number fields, Protobuf input

### Community 60 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope, Security policy, Supported versions

## Knowledge Gaps
- **1 isolated node(s):** `github.com/elaous/polymorph`
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 216 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **11 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Expr` connect `Expr` to `ir/expr.go`, `Type`, `lowerer`, `body`, `body`, `body`, `body`, `body`, `Stmt`, `node`, `rust/expr.go`, `.transform`, `Type`, `body`, `.stmt`, `.comprehension`, `Message`?**
  _High betweenness centrality (0.141) - this node is a cross-community bridge._
- **What connects `github.com/elaous/polymorph` to the rest of the system?**
  _1 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `ir/expr.go` be split into smaller, more focused modules?**
  _Cohesion score 0.06272362175976634 - nodes in this community are weakly interconnected._
- **Why does `Portable functions` connect `Portable functions` to `.Language`, `README.md`, `Result`, `Protobuf input`?**
  _High betweenness centrality (0.055) - this node is a cross-community bridge._
- **Should `Type` be split into smaller, more focused modules?**
  _Cohesion score 0.05094130675526024 - nodes in this community are weakly interconnected._
- **Why does `Result` connect `Result` to `ir/expr.go`, `.Language`?**
  _High betweenness centrality (0.055) - this node is a cross-community bridge._
- **Should `body` be split into smaller, more focused modules?**
  _Cohesion score 0.11607843137254902 - nodes in this community are weakly interconnected._