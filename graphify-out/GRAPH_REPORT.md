# Graph Report - polymorph  (2026-12-28)

## Corpus Check
- 104 files · ~91,833 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 5 file(s) not represented in the graph (top: (none) 4, .proto 1)

## Summary
- 1504 nodes · 5663 edges · 54 communities (44 shown, 10 thin omitted)
- Extraction: 74% EXTRACTED · 26% INFERRED · 0% AMBIGUOUS · INFERRED: 1480 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `f294451d`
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
- Portable functions
- with
- Expr
- File
- parser
- generator
- generator
- strings.Builder
- generator
- Type
- poly.go
- generator
- Contributor Covenant Code of Conduct
- interval
- polymorph
- README.md
- Stmt
- main.go
- load.go
- .comprehension
- updates
- Contributing
- The function catalog
- Enforcement Guidelines
- Load
- pattern_test.go
- Security policy
- pull_request_template.md
- reduceMacro
- Type
- regen.sh
- regenerate.sh
- github.com/elaous/polymorph
- Var
- testing.T
- Message
- patternReader
- baseOptions
- The polymorph source language
- polymorph/compile.go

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
- `Which failure is reported` --references--> `Result`  [INFERRED]
  docs/functions.md → fn/conformance/conformance.go
- `5. Modifiers` --references--> `Result`  [INFERRED]
  docs/syntax.md → fn/conformance/conformance.go
- `Setup` --references--> `node`  [INFERRED]
  CONTRIBUTING.md → fn/emit/rust/layout.go
- `Expressions` --references--> `abs()`  [INFERRED]
  docs/functions.md → fn/load/math.go
- `Conformance` --references--> `Runner`  [INFERRED]
  docs/functions.md → fn/conformance/conformance.go

## Import Cycles
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/build.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/compile/compile_test.go -> fn/compile/twins_test.go -> fn/compile/compile_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/build.go -> fn/load/poly_test.go`

## Communities (54 total, 10 thin omitted)

### Community 0 - "ir/expr.go"
Cohesion: 0.08
Nodes (54): tsMember, tsShape, helper, helper, scope, Register(), init(), init() (+46 more)

### Community 1 - "Type"
Cohesion: 0.05
Nodes (16): emptyConstant(), elem(), CheckedAt, Clone, Const, Count, FuncCall, Has (+8 more)

### Community 2 - "lowerer"
Cohesion: 0.20
Nodes (8): CanFail(), additive(), refs(), canFail(), path(), trivial(), lowerer, scope

### Community 3 - "body"
Cohesion: 0.11
Nodes (15): matches(), PatternOf(), boolean(), decision(), declared(), listPath(), loopBody(), returns() (+7 more)

### Community 4 - "body"
Cohesion: 0.12
Nodes (11): body, repr, allocates(), boolList(), snake(), byteList(), failures(), hint() (+3 more)

### Community 5 - "body"
Cohesion: 0.13
Nodes (11): body, rep, join(), sequenceRep(), elem(), escape(), isSequence(), narrow() (+3 more)

### Community 6 - "Kind"
Cohesion: 0.08
Nodes (27): float(), suffixed(), narrowing(), truncation(), zero(), bounds(), lossless(), allHelpers() (+19 more)

### Community 7 - "lower_test.go"
Cohesion: 0.17
Nodes (25): checkedArithmetic(), checkedIndexes(), compile(), function(), lowered(), messageCEL(), quoted(), TestCallersInheritFailureAndHost() (+17 more)

### Community 8 - "body"
Cohesion: 0.14
Nodes (8): positive(), quote(), zero(), indented(), init(), title(), big(), body

### Community 9 - "body"
Cohesion: 0.14
Nodes (13): plain(), abs(), builtin(), failingCall(), floatMath(), helperCall(), init(), replaceAll() (+5 more)

### Community 10 - "pages.yml"
Cohesion: 0.07
Nodes (26): concurrency, cancel-in-progress, group, environment, if, runs-on, steps, name (+18 more)

### Community 11 - "Portable functions"
Cohesion: 0.06
Nodes (27): cppRunner, csharpRunner, goRunner, pythonRunner, Runner, rustRunner, typescriptRunner, Calls between functions (+19 more)

### Community 12 - "with"
Cohesion: 0.08
Nodes (23): POLYMORPH_REQUIRE_TOOLCHAINS, jobs, test, name, on, pull_request, push, permissions (+15 more)

### Community 13 - "Expr"
Cohesion: 0.16
Nodes (14): isNaN(), same(), sameOperands(), ListOf(), Scalar(), asIndex(), boolConst(), constant() (+6 more)

### Community 14 - "File"
Cohesion: 0.11
Nodes (24): Program, Emitter, csharpCalls(), baseName(), NamesOf(), newGenerator(), RejectRestricted(), newGenerator() (+16 more)

### Community 15 - "parser"
Cohesion: 0.07
Nodes (37): catch(), invalid(), Parse(), FuzzParse(), TestErrors(), TestEveryBrokenDeclarationIsReportedOnce(), TestEveryProduction(), TestIndentedDeclarationAfterABadLineIsReported() (+29 more)

### Community 16 - "generator"
Cohesion: 0.13
Nodes (15): camel(), identifier(), pascal(), Doc(), TestDocWritesTheGeneratedName(), Words(), helperNames(), escape() (+7 more)

### Community 17 - "generator"
Cohesion: 0.12
Nodes (11): Namer, Pattern, comment(), rawString(), camel(), NewNamer(), Patterns(), Reads() (+3 more)

### Community 18 - "strings.Builder"
Cohesion: 0.30
Nodes (6): class, generator, docLines(), paramDoc(), signature(), summary()

### Community 19 - "generator"
Cohesion: 0.16
Nodes (10): Emitter, generator, Names, comment(), Declared(), includes(), multipliesFloats(), namespaces() (+2 more)

### Community 20 - "Type"
Cohesion: 0.11
Nodes (18): outcome, Names, failure(), fromCEL(), toCEL(), rustType(), canonical(), encode() (+10 more)

### Community 22 - "generator"
Cohesion: 0.27
Nodes (7): camel(), docComment(), newGenerator(), rangeNote(), HostMethod, HostService, generator

### Community 23 - "Contributor Covenant Code of Conduct"
Cohesion: 0.29
Nodes (7): Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Responsibilities, Our Pledge, Our Standards, Scope

### Community 24 - "interval"
Cohesion: 0.19
Nodes (4): combine(), interval, loop, stage

### Community 25 - "polymorph"
Cohesion: 0.17
Nodes (12): Code graph (optional), Documentation, Install, License, Limits, Output, polymorph, Quick start (+4 more)

### Community 27 - "Stmt"
Cohesion: 0.14
Nodes (19): only(), boolBranches(), returning(), returnsBool(), declarations(), consumed(), effective(), fold() (+11 more)

### Community 28 - "main.go"
Cohesion: 0.26
Nodes (10): compile(), TestCompileNeedsItsFlags(), TestCompileWritesEachLanguage(), TestCompileWritesNothingOnAProblem(), TestHelpPrintsUsage(), main(), printUsage(), run() (+2 more)

### Community 29 - "load.go"
Cohesion: 0.07
Nodes (12): read(), TestAdler32MatchesTheStandardLibrary(), TestGeneratedCodeIsCurrent(), baseNames(), countExt(), packageSegment(), File(), uncalled() (+4 more)

### Community 30 - ".comprehension"
Cohesion: 0.57
Nodes (6): children(), isBind(), isReduce(), strict(), mapping(), quantifier()

### Community 31 - "updates"
Cohesion: 0.29
Nodes (6): interval, updates, directory, package-ecosystem, schedule, version

### Community 32 - "Contributing"
Cohesion: 0.33
Nodes (6): Checks, Code style, Contributing, Generated files, Pull requests, Setup

### Community 33 - "The function catalog"
Cohesion: 0.33
Nodes (6): An entry, Direction, Equivalents that are not exact, Order of work, The function catalog, Where it lives

### Community 34 - "Enforcement Guidelines"
Cohesion: 0.40
Nodes (5): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Enforcement Guidelines

### Community 35 - "Load"
Cohesion: 0.11
Nodes (28): reference, Result, statement, 7. Effect on what exists, Implementation plan, Emitter, File(), Files() (+20 more)

### Community 36 - "pattern_test.go"
Cohesion: 0.47
Nodes (4): portablePattern(), TestPortablePatterns(), TestPortablePatternsKeepTheirMeaning(), TestRejectedPatterns()

### Community 37 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope, Security policy, Supported versions

### Community 40 - "Type"
Cohesion: 0.16
Nodes (13): Case, generator, texts, bounded(), Cases(), floats(), ranges(), reached() (+5 more)

### Community 47 - "Var"
Cohesion: 0.05
Nodes (73): For emitter authors, assignedAfter(), boolValue(), elseIf(), hint(), lateInit(), reads(), returned() (+65 more)

### Community 48 - "testing.T"
Cohesion: 0.19
Nodes (24): replaceExpected(), TestPolyTwinsMatchTheGoldenFiles(), regex(), TestGoldenFilesPassIndexedAccessCheck(), TestRegexUsesNamedEscapes(), build(), messageNames(), one() (+16 more)

### Community 50 - "Message"
Cohesion: 0.05
Nodes (28): RecordOf(), CELType(), builtin(), comments(), newEnv(), problemAt(), short(), typeName() (+20 more)

### Community 51 - "patternReader"
Cohesion: 0.26
Nodes (4): covered(), escaped(), patternReader, runeRange

### Community 54 - "baseOptions"
Cohesion: 0.33
Nodes (5): baseOptions(), ReduceMacro(), sqrt32(), GoValue(), TestCELStillFailsWhereCompilingIsAllowed()

### Community 55 - "The polymorph source language"
Cohesion: 0.20
Nodes (10): 1. Files, 2. Types, 3. Functions, 4. Grammar, 5. Modifiers, 6. Names, 8. Decisions, Finding and parsing the CEL (+2 more)

### Community 57 - "polymorph/compile.go"
Cohesion: 0.29
Nodes (6): TestFileRefusesBadLanguages(), TestFileReturnsEachLanguage(), service(), TestFilesOfOnePackageShareAnOutput(), TestFilesThatCannotBeJoined(), write()

## Knowledge Gaps
- **1 isolated node(s):** `github.com/elaous/polymorph`
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 211 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **10 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Expr` connect `Expr` to `ir/expr.go`, `Type`, `lowerer`, `body`, `body`, `body`, `body`, `body`, `interval`, `Stmt`, `.comprehension`, `Type`, `Var`, `Message`?**
  _High betweenness centrality (0.099) - this node is a cross-community bridge._
- **What connects `github.com/elaous/polymorph` to the rest of the system?**
  _1 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `ir/expr.go` be split into smaller, more focused modules?**
  _Cohesion score 0.07975206611570249 - nodes in this community are weakly interconnected._
- **Why does `Var` connect `Var` to `ir/expr.go`, `Type`, `lowerer`, `body`, `body`, `body`, `body`, `body`, `Expr`, `generator`, `generator`, `interval`, `Stmt`, `Type`?**
  _High betweenness centrality (0.050) - this node is a cross-community bridge._
- **Should `Type` be split into smaller, more focused modules?**
  _Cohesion score 0.04625346901017576 - nodes in this community are weakly interconnected._
- **Why does `Kind` connect `Kind` to `ir/expr.go`, `body`, `body`, `body`, `body`, `Expr`, `Type`, `poly.go`, `load.go`, `Var`?**
  _High betweenness centrality (0.044) - this node is a cross-community bridge._
- **Should `body` be split into smaller, more focused modules?**
  _Cohesion score 0.1090146750524109 - nodes in this community are weakly interconnected._