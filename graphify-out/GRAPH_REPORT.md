# Graph Report - polymorph  (2026-12-28)

## Corpus Check
- 104 files · ~91,885 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 5 file(s) not represented in the graph (top: (none) 4, .proto 1)

## Summary
- 1504 nodes · 5645 edges · 59 communities (49 shown, 10 thin omitted)
- Extraction: 74% EXTRACTED · 26% INFERRED · 0% AMBIGUOUS · INFERRED: 1480 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `044e12f6`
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
- Expr
- File
- parser
- generator
- Words
- strings.Builder
- generator
- .function
- .natural
- generator
- Contributor Covenant Code of Conduct
- interval
- polymorph
- README.md
- Stmt
- main.go
- examples_test.go
- node
- updates
- Contributing
- The function catalog
- rust/expr.go
- Load
- Walk
- lowerer
- pull_request_template.md
- reduceMacro
- Type
- regen.sh
- regenerate.sh
- github.com/elaous/polymorph
- Var
- testing.T
- Portable functions
- Message
- patternReader
- .stmt
- lowered
- Field
- The polymorph source language
- Namer
- Check
- File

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
- `Conformance` --references--> `Runner`  [INFERRED]
  docs/functions.md → fn/conformance/conformance.go
- `Which failure is reported` --references--> `Result`  [INFERRED]
  docs/functions.md → fn/conformance/conformance.go
- `5. Modifiers` --references--> `Result`  [INFERRED]
  docs/syntax.md → fn/conformance/conformance.go

## Import Cycles
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/build.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/compile/compile_test.go -> fn/compile/twins_test.go -> fn/compile/compile_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/build.go -> fn/load/poly_test.go`

## Communities (59 total, 10 thin omitted)

### Community 0 - "ir/expr.go"
Cohesion: 0.06
Nodes (43): requireError, helper, helper, Register(), init(), init(), init(), init() (+35 more)

### Community 1 - "Type"
Cohesion: 0.05
Nodes (14): elem(), CheckedAt, Clone, Count, FuncCall, Has, HostCall, IndexToInt64 (+6 more)

### Community 2 - "lowerer"
Cohesion: 0.20
Nodes (13): CanFail(), additive(), children(), isBind(), isReduce(), refs(), strict(), canFail() (+5 more)

### Community 3 - "body"
Cohesion: 0.12
Nodes (13): boolean(), decision(), declared(), listPath(), loopBody(), returns(), bytesLiteral(), negation() (+5 more)

### Community 4 - "body"
Cohesion: 0.11
Nodes (15): body, repr, allocates(), boolList(), snake(), byteList(), failures(), hint() (+7 more)

### Community 5 - "body"
Cohesion: 0.12
Nodes (13): body, rep, scope, join(), newScope(), sequenceRep(), elem(), escape() (+5 more)

### Community 6 - "Kind"
Cohesion: 0.06
Nodes (34): reference, statement, references(), float(), suffixed(), narrowing(), truncation(), bounds() (+26 more)

### Community 7 - "lower_test.go"
Cohesion: 0.16
Nodes (16): compile(), function(), messageCEL(), quoted(), TestCallersInheritFailureAndHost(), TestEveryProblemIsReportedWithItsPosition(), TestHostCallFoldedAwayNeedsNoHost(), TestHostMethodNamesThatAreBuiltins() (+8 more)

### Community 8 - "body"
Cohesion: 0.11
Nodes (16): service(), TestFilesOfOnePackageShareAnOutput(), TestFilesThatCannotBeJoined(), write(), float(), positive(), quote(), regex() (+8 more)

### Community 9 - "body"
Cohesion: 0.13
Nodes (16): plain(), abs(), builtin(), failingCall(), floatMath(), helperCall(), init(), matches() (+8 more)

### Community 10 - "pages.yml"
Cohesion: 0.07
Nodes (26): concurrency, cancel-in-progress, group, environment, if, runs-on, steps, name (+18 more)

### Community 11 - ".Language"
Cohesion: 0.13
Nodes (6): cppRunner, csharpRunner, goRunner, pythonRunner, rustRunner, typescriptRunner

### Community 12 - "with"
Cohesion: 0.08
Nodes (23): POLYMORPH_REQUIRE_TOOLCHAINS, jobs, test, name, on, pull_request, push, permissions (+15 more)

### Community 13 - "Expr"
Cohesion: 0.20
Nodes (11): ListOf(), Scalar(), asIndex(), boolConst(), constant(), isZero(), smallConst(), position() (+3 more)

### Community 14 - "File"
Cohesion: 0.11
Nodes (24): Program, Emitter, csharpCalls(), baseName(), NamesOf(), newGenerator(), RejectRestricted(), newGenerator() (+16 more)

### Community 15 - "parser"
Cohesion: 0.08
Nodes (35): invalid(), Parse(), FuzzParse(), TestErrors(), TestEveryBrokenDeclarationIsReportedOnce(), TestEveryProduction(), TestIndentedDeclarationAfterABadLineIsReported(), TestLargeFilesStayLinear() (+27 more)

### Community 16 - "generator"
Cohesion: 0.15
Nodes (10): comment(), Doc(), Reads(), TestDocWritesTheGeneratedName(), docstring(), ranges(), generator, HostMethod (+2 more)

### Community 17 - "Words"
Cohesion: 0.12
Nodes (15): Pattern, camel(), identifier(), pascal(), rawString(), camel(), Patterns(), Words() (+7 more)

### Community 18 - "strings.Builder"
Cohesion: 0.30
Nodes (6): class, generator, docLines(), paramDoc(), signature(), summary()

### Community 19 - "generator"
Cohesion: 0.16
Nodes (10): Emitter, generator, Names, comment(), Declared(), includes(), multipliesFloats(), namespaces() (+2 more)

### Community 20 - ".function"
Cohesion: 0.29
Nodes (5): attribute(), helperNames(), docComment(), hasFloat(), generator

### Community 21 - ".natural"
Cohesion: 0.19
Nodes (14): absurd(), borrow(), choose(), extreme(), isCopy(), negate(), receiver(), helperOf() (+6 more)

### Community 22 - "generator"
Cohesion: 0.14
Nodes (13): outcome, failure(), fromCEL(), toCEL(), canonical(), encode(), normal(), camel() (+5 more)

### Community 23 - "Contributor Covenant Code of Conduct"
Cohesion: 0.17
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 25 - "polymorph"
Cohesion: 0.11
Nodes (18): Result, Semantics, What CEL would hide, Which failure is reported, 5. Modifiers, Code graph (optional), Documentation, Install (+10 more)

### Community 26 - "README.md"
Cohesion: 0.21
Nodes (5): Examples, Reporting a vulnerability, Scope, Security policy, Supported versions

### Community 27 - "Stmt"
Cohesion: 0.14
Nodes (19): only(), boolBranches(), returning(), returnsBool(), declarations(), consumed(), effective(), fold() (+11 more)

### Community 28 - "main.go"
Cohesion: 0.28
Nodes (10): compile(), TestCompileNeedsItsFlags(), TestCompileWritesEachLanguage(), TestCompileWritesNothingOnAProblem(), TestHelpPrintsUsage(), main(), printUsage(), run() (+2 more)

### Community 29 - "examples_test.go"
Cohesion: 0.25
Nodes (5): read(), TestAdler32MatchesTheStandardLibrary(), TestGeneratedCodeIsCurrent(), unusedLet(), Statement

### Community 30 - "node"
Cohesion: 0.26
Nodes (14): column(), extend(), field(), joined(), pad(), question(), renderArgs(), statement() (+6 more)

### Community 31 - "updates"
Cohesion: 0.29
Nodes (6): interval, updates, directory, package-ecosystem, schedule, version

### Community 32 - "Contributing"
Cohesion: 0.33
Nodes (6): Checks, Code style, Contributing, Generated files, Pull requests, Setup

### Community 33 - "The function catalog"
Cohesion: 0.33
Nodes (6): An entry, Direction, Equivalents that are not exact, Order of work, The function catalog, Where it lives

### Community 34 - "rust/expr.go"
Cohesion: 0.13
Nodes (17): constantForm(), emptyConstant(), endsInCast(), escape(), isNaN(), limitOf(), paired(), quote() (+9 more)

### Community 35 - "Load"
Cohesion: 0.16
Nodes (21): 7. Effect on what exists, Implementation plan, Emitter, File(), Files(), TestHostCalls(), TestRestrictedFilesAreRejectedElsewhere(), TestGoldenFiles() (+13 more)

### Community 36 - "Walk"
Cohesion: 0.17
Nodes (13): reads(), selfChoice(), changing(), placeOf(), planLoop(), root(), Blocks(), Exprs() (+5 more)

### Community 37 - "lowerer"
Cohesion: 0.22
Nodes (3): path(), loop, lowerer

### Community 40 - "Type"
Cohesion: 0.17
Nodes (13): Case, generator, texts, bounded(), Cases(), floats(), ranges(), reached() (+5 more)

### Community 47 - "Var"
Cohesion: 0.13
Nodes (25): For emitter authors, assignedAfter(), boolValue(), elseIf(), hint(), lateInit(), returned(), simple() (+17 more)

### Community 48 - "testing.T"
Cohesion: 0.14
Nodes (25): TestFileRefusesBadLanguages(), TestFileReturnsEachLanguage(), replaceExpected(), TestPolyTwinsMatchTheGoldenFiles(), TestToolsAccept(), TestGoldenFilesPassIndexedAccessCheck(), build(), messageNames() (+17 more)

### Community 49 - "Portable functions"
Cohesion: 0.12
Nodes (16): Calls between functions, Command, Declarations, Expressions, Host methods, Messages, Numbers, Output (+8 more)

### Community 50 - "Message"
Cohesion: 0.05
Nodes (27): RecordOf(), CELType(), builtin(), comments(), newEnv(), problemAt(), short(), typeName() (+19 more)

### Community 51 - "patternReader"
Cohesion: 0.19
Nodes (8): covered(), escaped(), portablePattern(), TestPortablePatterns(), TestPortablePatternsKeepTheirMeaning(), TestRejectedPatterns(), patternReader, runeRange

### Community 53 - "lowered"
Cohesion: 0.25
Nodes (9): checkedArithmetic(), checkedIndexes(), lowered(), TestDeadCode(), TestFoldProofs(), TestIndexProofs(), TestMessageCELKeepsSizeProofs(), TestOnlyFallibleFunctionsFail() (+1 more)

### Community 54 - "Field"
Cohesion: 0.29
Nodes (7): tsMember, tsShape, Names, rustType(), typescriptShape(), Field, Names

### Community 55 - "The polymorph source language"
Cohesion: 0.22
Nodes (9): 1. Files, 2. Types, 3. Functions, 4. Grammar, 6. Names, 8. Decisions, Finding and parsing the CEL, Host methods (+1 more)

### Community 56 - "Namer"
Cohesion: 0.48
Nodes (3): Namer, NewNamer(), namer()

### Community 57 - "Check"
Cohesion: 0.40
Nodes (6): Runner, Conformance, Check(), execute(), Runners(), TestConformance()

### Community 58 - "File"
Cohesion: 0.47
Nodes (4): File(), uncalled(), File, Problems

## Knowledge Gaps
- **1 isolated node(s):** `github.com/elaous/polymorph`
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 211 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **10 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Expr` connect `Expr` to `ir/expr.go`, `Type`, `lowerer`, `body`, `body`, `body`, `body`, `body`, `.natural`, `Stmt`, `rust/expr.go`, `Walk`, `lowerer`, `Type`, `Var`?**
  _High betweenness centrality (0.096) - this node is a cross-community bridge._
- **What connects `github.com/elaous/polymorph` to the rest of the system?**
  _1 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `ir/expr.go` be split into smaller, more focused modules?**
  _Cohesion score 0.06201993271122961 - nodes in this community are weakly interconnected._
- **Why does `Type` connect `generator` to `ir/expr.go`, `body`, `body`, `body`, `Kind`, `Expr`, `generator`, `strings.Builder`, `generator`, `.function`, `.natural`, `rust/expr.go`, `Type`, `Var`, `Message`, `Field`?**
  _High betweenness centrality (0.052) - this node is a cross-community bridge._
- **Should `Type` be split into smaller, more focused modules?**
  _Cohesion score 0.0463768115942029 - nodes in this community are weakly interconnected._
- **Why does `Result` connect `polymorph` to `ir/expr.go`, `Check`?**
  _High betweenness centrality (0.047) - this node is a cross-community bridge._
- **Should `body` be split into smaller, more focused modules?**
  _Cohesion score 0.11529411764705882 - nodes in this community are weakly interconnected._