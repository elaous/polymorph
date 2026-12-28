# Graph Report - polymorph  (2026-12-28)

## Corpus Check
- 104 files · ~91,404 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 5 file(s) not represented in the graph (top: (none) 4, .proto 1)

## Summary
- 1501 nodes · 5666 edges · 55 communities (45 shown, 10 thin omitted)
- Extraction: 74% EXTRACTED · 26% INFERRED · 0% AMBIGUOUS · INFERRED: 1482 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `dc97c553`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- ir/expr.go
- node
- Expr
- body
- body
- body
- Kind
- lower_test.go
- body
- body
- pages.yml
- Check
- with
- loader
- File
- parser
- generator
- generator
- form
- generator
- .function
- poly.go
- strings.Builder
- Contributor Covenant Code of Conduct
- Portable functions
- polymorph
- README.md
- Function
- main.go
- load.go
- examples_test.go
- updates
- Contributing
- body
- Result
- Load
- pattern.go
- Security policy
- pull_request_template.md
- Type
- regen.sh
- regenerate.sh
- github.com/elaous/polymorph
- Var
- testing.T
- layout.go
- polyLoader
- patternReader
- provider
- .define
- The polymorph source language
- Files

## God Nodes (most connected - your core abstractions)
1. `Expr` - 168 edges
2. `Stmt` - 74 edges
3. `lowerer` - 73 edges
4. `Var` - 61 edges
5. `body` - 60 edges
6. `node` - 57 edges
7. `Kind` - 52 edges
8. `File` - 51 edges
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
- `Which failure is reported` --references--> `Result`  [INFERRED]
  docs/functions.md → fn/conformance/conformance.go

## Import Cycles
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/build.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/compile/compile_test.go -> fn/compile/twins_test.go -> fn/compile/compile_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/build.go -> fn/load/poly_test.go`

## Communities (55 total, 10 thin omitted)

### Community 0 - "ir/expr.go"
Cohesion: 0.07
Nodes (57): tsMember, tsShape, helper, helper, scope, Register(), init(), init() (+49 more)

### Community 1 - "node"
Cohesion: 0.21
Nodes (16): untried(), absurd(), borrow(), choose(), endsInCast(), extreme(), isCopy(), negate() (+8 more)

### Community 2 - "Expr"
Cohesion: 0.06
Nodes (59): declared(), only(), returns(), boolBranches(), returning(), returnsBool(), isNaN(), same() (+51 more)

### Community 3 - "body"
Cohesion: 0.11
Nodes (14): matches(), PatternOf(), boolean(), decision(), listPath(), loopBody(), bytesLiteral(), negation() (+6 more)

### Community 4 - "body"
Cohesion: 0.06
Nodes (21): body, repr, allocates(), boolList(), snake(), byteList(), failures(), hint() (+13 more)

### Community 5 - "body"
Cohesion: 0.13
Nodes (11): body, rep, join(), sequenceRep(), elem(), escape(), isSequence(), narrow() (+3 more)

### Community 6 - "Kind"
Cohesion: 0.07
Nodes (32): outcome, reference, statement, failure(), fromCEL(), toCEL(), narrow(), float() (+24 more)

### Community 7 - "lower_test.go"
Cohesion: 0.14
Nodes (27): ReduceMacro(), checkedArithmetic(), checkedIndexes(), compile(), function(), lowered(), messageCEL(), quoted() (+19 more)

### Community 8 - "body"
Cohesion: 0.14
Nodes (8): positive(), quote(), zero(), indented(), init(), title(), big(), body

### Community 9 - "body"
Cohesion: 0.12
Nodes (14): plain(), abs(), builtin(), failingCall(), floatMath(), helperCall(), init(), replaceAll() (+6 more)

### Community 10 - "pages.yml"
Cohesion: 0.07
Nodes (26): concurrency, cancel-in-progress, group, environment, if, runs-on, steps, name (+18 more)

### Community 11 - "Check"
Cohesion: 0.11
Nodes (8): cppRunner, csharpRunner, goRunner, pythonRunner, rustRunner, typescriptRunner, rustType(), Names

### Community 12 - "with"
Cohesion: 0.08
Nodes (23): POLYMORPH_REQUIRE_TOOLCHAINS, jobs, test, name, on, pull_request, push, permissions (+15 more)

### Community 13 - "loader"
Cohesion: 0.16
Nodes (6): RecordOf(), builtin(), comments(), problemAt(), loader, Problem

### Community 14 - "File"
Cohesion: 0.10
Nodes (27): Program, Emitter, Emitter, csharpCalls(), includes(), baseName(), NamesOf(), newGenerator() (+19 more)

### Community 15 - "parser"
Cohesion: 0.07
Nodes (37): catch(), invalid(), Parse(), FuzzParse(), TestErrors(), TestEveryBrokenDeclarationIsReportedOnce(), TestEveryProduction(), TestIndentedDeclarationAfterABadLineIsReported() (+29 more)

### Community 16 - "generator"
Cohesion: 0.14
Nodes (10): Pattern, rawString(), Patterns(), escape(), moduleName(), pascal(), docstring(), ranges() (+2 more)

### Community 17 - "generator"
Cohesion: 0.18
Nodes (8): Namer, comment(), camel(), NewNamer(), namer(), generator, HostMethod, HostService

### Community 18 - "form"
Cohesion: 0.33
Nodes (5): constantForm(), itemForm(), placeOf(), binding, form

### Community 19 - "generator"
Cohesion: 0.14
Nodes (14): generator, Names, Names, Declared(), namespaces(), newGenerator(), pascal(), camel() (+6 more)

### Community 20 - ".function"
Cohesion: 0.22
Nodes (7): escape(), quote(), quoteBytes(), helperNames(), helperOf(), typeName(), generator

### Community 22 - "strings.Builder"
Cohesion: 0.13
Nodes (16): class, generator, comment(), docLines(), paramDoc(), signature(), summary(), Doc() (+8 more)

### Community 23 - "Contributor Covenant Code of Conduct"
Cohesion: 0.17
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 24 - "Portable functions"
Cohesion: 0.12
Nodes (16): Calls between functions, Command, Declarations, Expressions, Host methods, Messages, Numbers, Output (+8 more)

### Community 25 - "polymorph"
Cohesion: 0.17
Nodes (12): Code graph (optional), Documentation, Install, License, Limits, Output, polymorph, Quick start (+4 more)

### Community 26 - "README.md"
Cohesion: 0.17
Nodes (7): An entry, Direction, Equivalents that are not exact, Order of work, The function catalog, Where it lives, Examples

### Community 27 - "Function"
Cohesion: 0.18
Nodes (11): Implementation plan, references(), callees(), File(), recursion(), File, Function, Position (+3 more)

### Community 28 - "main.go"
Cohesion: 0.26
Nodes (10): compile(), TestCompileNeedsItsFlags(), TestCompileWritesEachLanguage(), TestCompileWritesNothingOnAProblem(), TestHelpPrintsUsage(), main(), printUsage(), run() (+2 more)

### Community 29 - "load.go"
Cohesion: 0.11
Nodes (7): Runner, Conformance, Check(), execute(), Runners(), TestConformance(), encode()

### Community 30 - "examples_test.go"
Cohesion: 0.33
Nodes (3): read(), TestAdler32MatchesTheStandardLibrary(), TestGeneratedCodeIsCurrent()

### Community 31 - "updates"
Cohesion: 0.29
Nodes (6): interval, updates, directory, package-ecosystem, schedule, version

### Community 32 - "Contributing"
Cohesion: 0.33
Nodes (6): Checks, Code style, Contributing, Generated files, Pull requests, Setup

### Community 33 - "body"
Cohesion: 0.22
Nodes (8): boolValue(), elseIf(), hint(), simple(), itemHint(), ident(), snake(), body

### Community 34 - "Result"
Cohesion: 0.33
Nodes (6): Result, Semantics, What CEL would hide, Which failure is reported, 5. Modifiers, What is guaranteed

### Community 35 - "Load"
Cohesion: 0.22
Nodes (16): Emitter, TestHostCalls(), TestRestrictedFilesAreRejectedElsewhere(), TestGoldenFiles(), TestGoldenFiles(), Lookup(), TestGoldenFiles(), TestGoldenFiles() (+8 more)

### Community 36 - "pattern.go"
Cohesion: 0.23
Nodes (7): covered(), escaped(), portablePattern(), TestPortablePatterns(), TestPortablePatternsKeepTheirMeaning(), TestRejectedPatterns(), runeRange

### Community 37 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope, Security policy, Supported versions

### Community 40 - "Type"
Cohesion: 0.11
Nodes (17): Case, generator, texts, bounded(), Cases(), floats(), ranges(), reached() (+9 more)

### Community 47 - "Var"
Cohesion: 0.09
Nodes (27): For emitter authors, multipliesFloats(), assignedAfter(), lateInit(), reads(), returned(), selfChoice(), changing() (+19 more)

### Community 48 - "testing.T"
Cohesion: 0.16
Nodes (26): TestFileRefusesBadLanguages(), TestFileReturnsEachLanguage(), replaceExpected(), TestPolyTwinsMatchTheGoldenFiles(), TestToolsAccept(), regex(), TestGoldenFilesPassIndexedAccessCheck(), TestRegexUsesNamedEscapes() (+18 more)

### Community 49 - "layout.go"
Cohesion: 0.22
Nodes (13): column(), extend(), field(), joined(), pad(), question(), renderArgs(), statement() (+5 more)

### Community 50 - "polyLoader"
Cohesion: 0.16
Nodes (10): called(), element(), loadPoly(), plain(), Message, NewRecord, polyFile, polyFunction (+2 more)

### Community 54 - ".define"
Cohesion: 0.16
Nodes (9): baseOptions(), CELType(), newEnv(), short(), typeName(), sqrt32(), calls(), literal() (+1 more)

### Community 55 - "The polymorph source language"
Cohesion: 0.22
Nodes (9): 1. Files, 2. Types, 3. Functions, 4. Grammar, 6. Names, 8. Decisions, Finding and parsing the CEL, Host methods (+1 more)

### Community 57 - "Files"
Cohesion: 0.39
Nodes (8): 7. Effect on what exists, File(), Files(), service(), TestFilesOfOnePackageShareAnOutput(), TestFilesThatCannotBeJoined(), write(), Languages()

## Knowledge Gaps
- **1 isolated node(s):** `github.com/elaous/polymorph`
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 211 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **10 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Expr` connect `Expr` to `ir/expr.go`, `node`, `body`, `body`, `body`, `body`, `body`, `form`, `.function`, `body`, `Type`, `Var`, `polyLoader`?**
  _High betweenness centrality (0.096) - this node is a cross-community bridge._
- **What connects `github.com/elaous/polymorph` to the rest of the system?**
  _1 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `ir/expr.go` be split into smaller, more focused modules?**
  _Cohesion score 0.07140340575455079 - nodes in this community are weakly interconnected._
- **Why does `Var` connect `Var` to `ir/expr.go`, `node`, `Expr`, `body`, `body`, `body`, `body`, `body`, `generator`, `strings.Builder`, `body`, `Type`?**
  _High betweenness centrality (0.050) - this node is a cross-community bridge._
- **Should `Expr` be split into smaller, more focused modules?**
  _Cohesion score 0.05554002422886963 - nodes in this community are weakly interconnected._
- **Why does `Type` connect `Type` to `ir/expr.go`, `node`, `Expr`, `body`, `body`, `body`, `Kind`, `Check`, `loader`, `generator`, `generator`, `form`, `generator`, `.function`, `strings.Builder`, `Function`, `load.go`, `polyLoader`, `.define`?**
  _High betweenness centrality (0.046) - this node is a cross-community bridge._
- **Should `body` be split into smaller, more focused modules?**
  _Cohesion score 0.11320754716981132 - nodes in this community are weakly interconnected._