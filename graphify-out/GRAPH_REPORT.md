# Graph Report - polymorph  (2026-12-28)

## Corpus Check
- 104 files · ~92,526 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 5 file(s) not represented in the graph (top: (none) 4, .proto 1)

## Summary
- 1510 nodes · 5625 edges · 60 communities (45 shown, 15 thin omitted)
- Extraction: 74% EXTRACTED · 26% INFERRED · 0% AMBIGUOUS · INFERRED: 1481 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `57a64cc2`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- ir/expr.go
- Type
- Expr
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
- strings.Builder
- csharp/csharp.go
- generator
- Type
- .define
- generator
- Contributor Covenant Code of Conduct
- Files
- polymorph
- README.md
- Function
- main.go
- provider
- Has
- updates
- Contributing
- The function catalog
- FuncCall
- Load
- For emitter authors
- Unary
- pull_request_template.md
- Count
- Type
- regen.sh
- regenerate.sh
- github.com/elaous/polymorph
- Var
- testing.T
- Portable functions
- loader
- patternReader
- .stmt
- HostCall
- IndexToInt64
- The polymorph source language
- Namer
- Check
- File
- Len

## God Nodes (most connected - your core abstractions)
1. `Expr` - 168 edges
2. `Stmt` - 74 edges
3. `lowerer` - 73 edges
4. `Var` - 61 edges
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
- `Limits` --references--> `Files()`  [INFERRED]
  README.md → fn/compile/compile.go
- `What is guaranteed` --references--> `Result`  [INFERRED]
  README.md → fn/conformance/conformance.go
- `Which failure is reported` --references--> `Result`  [INFERRED]
  docs/functions.md → fn/conformance/conformance.go

## Import Cycles
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/build.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/compile/compile_test.go -> fn/compile/twins_test.go -> fn/compile/compile_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/build.go -> fn/load/poly_test.go`

## Communities (60 total, 15 thin omitted)

### Community 0 - "ir/expr.go"
Cohesion: 0.06
Nodes (40): requireError, tsMember, tsShape, helper, TestAdler32MatchesTheStandardLibrary(), Register(), init(), init() (+32 more)

### Community 1 - "Type"
Cohesion: 0.24
Nodes (3): elem(), Const, NewRecord

### Community 2 - "Expr"
Cohesion: 0.06
Nodes (55): multipliesFloats(), only(), changing(), planLoop(), root(), ListOf(), Scalar(), Blocks() (+47 more)

### Community 3 - "body"
Cohesion: 0.12
Nodes (13): boolean(), decision(), declared(), listPath(), loopBody(), returns(), bytesLiteral(), negation() (+5 more)

### Community 4 - "body"
Cohesion: 0.11
Nodes (14): body, repr, allocates(), boolList(), snake(), byteList(), hint(), narrow() (+6 more)

### Community 5 - "body"
Cohesion: 0.12
Nodes (13): body, rep, scope, join(), newScope(), sequenceRep(), elem(), isSequence() (+5 more)

### Community 6 - "Kind"
Cohesion: 0.05
Nodes (43): outcome, reference, statement, helper, failure(), fromCEL(), references(), toCEL() (+35 more)

### Community 7 - "lower_test.go"
Cohesion: 0.17
Nodes (25): checkedArithmetic(), checkedIndexes(), compile(), function(), lowered(), messageCEL(), quoted(), TestCallersInheritFailureAndHost() (+17 more)

### Community 8 - "body"
Cohesion: 0.12
Nodes (12): float(), positive(), quote(), regex(), signed(), zero(), indented(), init() (+4 more)

### Community 9 - "body"
Cohesion: 0.14
Nodes (15): plain(), abs(), builtin(), failingCall(), floatMath(), helperCall(), init(), matches() (+7 more)

### Community 10 - "pages.yml"
Cohesion: 0.07
Nodes (26): concurrency, cancel-in-progress, group, environment, if, runs-on, steps, name (+18 more)

### Community 11 - ".Language"
Cohesion: 0.13
Nodes (6): cppRunner, csharpRunner, goRunner, pythonRunner, rustRunner, typescriptRunner

### Community 12 - "with"
Cohesion: 0.08
Nodes (23): POLYMORPH_REQUIRE_TOOLCHAINS, jobs, test, name, on, pull_request, push, permissions (+15 more)

### Community 13 - "polyLoader"
Cohesion: 0.21
Nodes (8): called(), element(), loadPoly(), plain(), polyFile, polyFunction, polyLoader, polyStruct

### Community 14 - "File"
Cohesion: 0.13
Nodes (18): Program, csharpCalls(), RejectRestricted(), FunctionNames(), packageName(), ClassNames(), FunctionNames(), ModulePath() (+10 more)

### Community 15 - "parser"
Cohesion: 0.08
Nodes (35): invalid(), Parse(), FuzzParse(), TestErrors(), TestEveryBrokenDeclarationIsReportedOnce(), TestEveryProduction(), TestIndentedDeclarationAfterABadLineIsReported(), TestLargeFilesStayLinear() (+27 more)

### Community 16 - "generator"
Cohesion: 0.13
Nodes (12): Pattern, rawString(), Doc(), Patterns(), helperNames(), escape(), moduleName(), pascal() (+4 more)

### Community 17 - "strings.Builder"
Cohesion: 0.31
Nodes (4): comment(), newGenerator(), camel(), generator

### Community 18 - "csharp/csharp.go"
Cohesion: 0.13
Nodes (20): class, Emitter, generator, Names, pascal(), baseName(), camel(), docLines() (+12 more)

### Community 19 - "generator"
Cohesion: 0.18
Nodes (9): Emitter, generator, Names, comment(), Declared(), includes(), namespaces(), newGenerator() (+1 more)

### Community 20 - "Type"
Cohesion: 0.14
Nodes (12): rustType(), typescriptShape(), canonical(), normal(), attribute(), helperNames(), docComment(), hasFloat() (+4 more)

### Community 21 - ".define"
Cohesion: 0.23
Nodes (6): CELType(), short(), typeName(), calls(), literal(), vague()

### Community 22 - "generator"
Cohesion: 0.22
Nodes (10): Calls(), camel(), docComment(), generate(), newGenerator(), rangeNote(), Function, HostMethod (+2 more)

### Community 23 - "Contributor Covenant Code of Conduct"
Cohesion: 0.17
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 24 - "Files"
Cohesion: 0.27
Nodes (10): 7. Effect on what exists, Implementation plan, File(), Files(), service(), TestFilesOfOnePackageShareAnOutput(), TestFilesThatCannotBeJoined(), write() (+2 more)

### Community 25 - "polymorph"
Cohesion: 0.15
Nodes (13): Code graph (optional), Documentation, Install, License, Output, polymorph, Protobuf input, Quick start (+5 more)

### Community 26 - "README.md"
Cohesion: 0.22
Nodes (5): Examples, Reporting a vulnerability, Scope, Security policy, Supported versions

### Community 27 - "Function"
Cohesion: 0.21
Nodes (7): newEnv(), callees(), recursion(), Function, Position, program, rejection

### Community 28 - "main.go"
Cohesion: 0.28
Nodes (10): compile(), TestCompileNeedsItsFlags(), TestCompileWritesEachLanguage(), TestCompileWritesNothingOnAProblem(), TestHelpPrintsUsage(), main(), printUsage(), run() (+2 more)

### Community 31 - "updates"
Cohesion: 0.29
Nodes (6): interval, updates, directory, package-ecosystem, schedule, version

### Community 32 - "Contributing"
Cohesion: 0.33
Nodes (6): Checks, Code style, Contributing, Generated files, Pull requests, Setup

### Community 33 - "The function catalog"
Cohesion: 0.33
Nodes (6): An entry, Direction, Equivalents that are not exact, Order of work, The function catalog, Where it lives

### Community 35 - "Load"
Cohesion: 0.22
Nodes (16): Emitter, TestHostCalls(), TestRestrictedFilesAreRejectedElsewhere(), TestGoldenFiles(), TestGoldenFiles(), Lookup(), TestGoldenFiles(), TestGoldenFiles() (+8 more)

### Community 36 - "For emitter authors"
Cohesion: 0.18
Nodes (5): For emitter authors, At, CheckedAt, Clone, RuneCount

### Community 40 - "Type"
Cohesion: 0.20
Nodes (11): Case, generator, texts, bounded(), Cases(), floats(), ranges(), reached() (+3 more)

### Community 47 - "Var"
Cohesion: 0.06
Nodes (71): assignedAfter(), boolBranches(), boolValue(), direct(), elseIf(), hint(), lateInit(), reads() (+63 more)

### Community 48 - "testing.T"
Cohesion: 0.11
Nodes (29): read(), TestGeneratedCodeIsCurrent(), TestFileRefusesBadLanguages(), TestFileReturnsEachLanguage(), replaceExpected(), TestPolyTwinsMatchTheGoldenFiles(), TestDocWritesTheGeneratedName(), TestToolsAccept() (+21 more)

### Community 49 - "Portable functions"
Cohesion: 0.10
Nodes (20): Calls between functions, Command, Declarations, Declarations, Expressions, Host methods, Host methods, Number fields (+12 more)

### Community 50 - "loader"
Cohesion: 0.16
Nodes (6): RecordOf(), builtin(), comments(), problemAt(), loader, Problem

### Community 51 - "patternReader"
Cohesion: 0.19
Nodes (8): covered(), escaped(), portablePattern(), TestPortablePatterns(), TestPortablePatternsKeepTheirMeaning(), TestRejectedPatterns(), patternReader, runeRange

### Community 52 - ".stmt"
Cohesion: 0.14
Nodes (6): Append, Assign, Break, Fail, Let, Return

### Community 55 - "The polymorph source language"
Cohesion: 0.13
Nodes (15): Result, Semantics, What CEL would hide, Which failure is reported, 1. Files, 2. Types, 3. Functions, 4. Grammar (+7 more)

### Community 56 - "Namer"
Cohesion: 0.53
Nodes (3): Namer, NewNamer(), namer()

### Community 57 - "Check"
Cohesion: 0.33
Nodes (7): Runner, Conformance, Check(), execute(), Runners(), TestConformance(), encode()

### Community 58 - "File"
Cohesion: 0.47
Nodes (4): File(), uncalled(), File, Problems

## Knowledge Gaps
- **1 isolated node(s):** `github.com/elaous/polymorph`
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 215 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **15 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Expr` connect `Expr` to `ir/expr.go`, `Type`, `body`, `body`, `body`, `body`, `body`, `Has`, `FuncCall`, `For emitter authors`, `Unary`, `Count`, `Type`, `Var`, `HostCall`, `IndexToInt64`, `Len`?**
  _High betweenness centrality (0.118) - this node is a cross-community bridge._
- **What connects `github.com/elaous/polymorph` to the rest of the system?**
  _1 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `ir/expr.go` be split into smaller, more focused modules?**
  _Cohesion score 0.05833499435253472 - nodes in this community are weakly interconnected._
- **Why does `Portable functions` connect `Portable functions` to `README.md`, `The polymorph source language`, `Check`?**
  _High betweenness centrality (0.044) - this node is a cross-community bridge._
- **Should `Expr` be split into smaller, more focused modules?**
  _Cohesion score 0.06279547790339157 - nodes in this community are weakly interconnected._
- **Why does `Kind` connect `Kind` to `ir/expr.go`, `Expr`, `body`, `body`, `body`, `body`, `csharp/csharp.go`, `Type`, `Var`?**
  _High betweenness centrality (0.038) - this node is a cross-community bridge._
- **Should `body` be split into smaller, more focused modules?**
  _Cohesion score 0.11607843137254902 - nodes in this community are weakly interconnected._