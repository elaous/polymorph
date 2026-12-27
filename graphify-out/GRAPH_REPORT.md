# Graph Report - polymorph  (2026-12-27)

## Corpus Check
- 104 files · ~91,372 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 5 file(s) not represented in the graph (top: (none) 4, .proto 1)

## Summary
- 1500 nodes · 5665 edges · 59 communities (50 shown, 9 thin omitted)
- Extraction: 74% EXTRACTED · 26% INFERRED · 0% AMBIGUOUS · INFERRED: 1482 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `b42638b3`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- ir/expr.go
- node
- scope
- body
- body
- body
- Kind
- compile
- body
- body
- pages.yml
- Check
- with
- loader
- File
- parser
- Message
- strings.Builder
- rust/expr.go
- generator
- generator
- Type
- generator
- Contributor Covenant Code of Conduct
- Portable functions
- polymorph
- README.md
- Function
- main.go
- Words
- examples_test.go
- updates
- Contributing
- body
- Result
- Load
- Expr
- Security policy
- pull_request_template.md
- Stmt
- Type
- regen.sh
- regenerate.sh
- github.com/elaous/polymorph
- Var
- testing.T
- layout.go
- polyLoader
- patternReader
- .iterate
- provider
- .define
- The polymorph source language
- lowered
- Files
- reduceMacro

## God Nodes (most connected - your core abstractions)
1. `Expr` - 168 edges
2. `Stmt` - 73 edges
3. `lowerer` - 73 edges
4. `body` - 60 edges
5. `Var` - 60 edges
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
- `Conformance` --references--> `Runner`  [INFERRED]
  docs/functions.md → fn/conformance/conformance.go
- `Which failure is reported` --references--> `Result`  [INFERRED]
  docs/functions.md → fn/conformance/conformance.go
- `5. Modifiers` --references--> `Result`  [INFERRED]
  docs/syntax.md → fn/conformance/conformance.go

## Import Cycles
- 2-file cycle: `fn/compile/compile_test.go -> fn/compile/twins_test.go -> fn/compile/compile_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/build.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/load/poly_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/build.go -> fn/load/poly_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`

## Communities (59 total, 9 thin omitted)

### Community 0 - "ir/expr.go"
Cohesion: 0.06
Nodes (45): requireError, tsMember, tsShape, helper, helper, Register(), init(), init() (+37 more)

### Community 1 - "node"
Cohesion: 0.26
Nodes (14): borrow(), choose(), endsInCast(), isCopy(), negate(), receiver(), helperOf(), atLeast() (+6 more)

### Community 2 - "scope"
Cohesion: 0.19
Nodes (12): CanFail(), additive(), children(), isBind(), isReduce(), refs(), strict(), canFail() (+4 more)

### Community 3 - "body"
Cohesion: 0.12
Nodes (13): boolean(), decision(), declared(), listPath(), loopBody(), returns(), bytesLiteral(), negation() (+5 more)

### Community 4 - "body"
Cohesion: 0.11
Nodes (15): body, repr, allocates(), boolList(), snake(), byteList(), failures(), hint() (+7 more)

### Community 5 - "body"
Cohesion: 0.11
Nodes (14): body, class, rep, scope, join(), newScope(), sequenceRep(), elem() (+6 more)

### Community 6 - "Kind"
Cohesion: 0.06
Nodes (38): outcome, reference, statement, failure(), fromCEL(), toCEL(), float(), suffixed() (+30 more)

### Community 7 - "compile"
Cohesion: 0.17
Nodes (15): compile(), function(), messageCEL(), quoted(), TestCallersInheritFailureAndHost(), TestEveryProblemIsReportedWithItsPosition(), TestHostCallFoldedAwayNeedsNoHost(), TestHostMethodNamesThatAreBuiltins() (+7 more)

### Community 8 - "body"
Cohesion: 0.12
Nodes (12): float(), positive(), quote(), regex(), signed(), zero(), indented(), init() (+4 more)

### Community 9 - "body"
Cohesion: 0.14
Nodes (15): plain(), abs(), builtin(), failingCall(), floatMath(), helperCall(), init(), matches() (+7 more)

### Community 10 - "pages.yml"
Cohesion: 0.07
Nodes (26): concurrency, cancel-in-progress, group, environment, if, runs-on, steps, name (+18 more)

### Community 11 - "Check"
Cohesion: 0.09
Nodes (16): cppRunner, csharpRunner, goRunner, Program, pythonRunner, Runner, rustRunner, typescriptRunner (+8 more)

### Community 12 - "with"
Cohesion: 0.08
Nodes (23): POLYMORPH_REQUIRE_TOOLCHAINS, jobs, test, name, on, pull_request, push, permissions (+15 more)

### Community 13 - "loader"
Cohesion: 0.14
Nodes (7): RecordOf(), builtin(), comments(), problemAt(), short(), loader, Problem

### Community 14 - "File"
Cohesion: 0.11
Nodes (27): Emitter, Names, Emitter, Declared(), includes(), namespaces(), newGenerator(), baseName() (+19 more)

### Community 15 - "parser"
Cohesion: 0.08
Nodes (35): invalid(), Parse(), FuzzParse(), TestErrors(), TestEveryBrokenDeclarationIsReportedOnce(), TestEveryProduction(), TestIndentedDeclarationAfterABadLineIsReported(), TestLargeFilesStayLinear() (+27 more)

### Community 16 - "Message"
Cohesion: 0.17
Nodes (11): Names, csharpCalls(), NamesOf(), Doc(), TestDocWritesTheGeneratedName(), docstring(), ranges(), Field (+3 more)

### Community 17 - "strings.Builder"
Cohesion: 0.18
Nodes (9): generator, docLines(), paramDoc(), signature(), summary(), comment(), camel(), Reads() (+1 more)

### Community 18 - "rust/expr.go"
Cohesion: 0.12
Nodes (19): absurd(), constantForm(), emptyConstant(), escape(), extreme(), isNaN(), limitOf(), paired() (+11 more)

### Community 20 - "generator"
Cohesion: 0.24
Nodes (5): helperNames(), camel(), docComment(), hasFloat(), generator

### Community 21 - "Type"
Cohesion: 0.05
Nodes (14): elem(), CheckedAt, Clone, Count, FuncCall, Has, HostCall, IndexToInt64 (+6 more)

### Community 22 - "generator"
Cohesion: 0.21
Nodes (8): Namer, NewNamer(), namer(), camel(), docComment(), newGenerator(), rangeNote(), generator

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
Cohesion: 0.13
Nodes (12): Implementation plan, references(), newEnv(), callees(), File(), recursion(), HostMethod, HostService (+4 more)

### Community 28 - "main.go"
Cohesion: 0.28
Nodes (10): compile(), TestCompileNeedsItsFlags(), TestCompileWritesEachLanguage(), TestCompileWritesNothingOnAProblem(), TestHelpPrintsUsage(), main(), printUsage(), run() (+2 more)

### Community 29 - "Words"
Cohesion: 0.13
Nodes (12): Pattern, pascal(), camel(), identifier(), pascal(), rawString(), Patterns(), Words() (+4 more)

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
Cohesion: 0.13
Nodes (21): assignedAfter(), attribute(), boolBranches(), boolValue(), direct(), elseIf(), hint(), lateInit() (+13 more)

### Community 34 - "Result"
Cohesion: 0.33
Nodes (6): Result, Semantics, What CEL would hide, Which failure is reported, 5. Modifiers, What is guaranteed

### Community 35 - "Load"
Cohesion: 0.20
Nodes (17): Emitter, TestHostCalls(), TestRestrictedFilesAreRejectedElsewhere(), TestGoldenFiles(), TestGoldenFiles(), Lookup(), TestGoldenFiles(), TestGoldenFiles() (+9 more)

### Community 36 - "Expr"
Cohesion: 0.17
Nodes (14): ListOf(), Scalar(), asIndex(), boolConst(), constant(), isZero(), smallConst(), path() (+6 more)

### Community 37 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope, Security policy, Supported versions

### Community 39 - "Stmt"
Cohesion: 0.13
Nodes (25): multipliesFloats(), only(), changing(), planLoop(), root(), Blocks(), Exprs(), Operands() (+17 more)

### Community 40 - "Type"
Cohesion: 0.13
Nodes (16): Case, generator, texts, bounded(), Cases(), floats(), ranges(), reached() (+8 more)

### Community 47 - "Var"
Cohesion: 0.10
Nodes (14): For emitter authors, reads(), selfChoice(), Append, Assign, At, Break, Fail (+6 more)

### Community 48 - "testing.T"
Cohesion: 0.14
Nodes (24): TestFileRefusesBadLanguages(), TestFileReturnsEachLanguage(), replaceExpected(), TestPolyTwinsMatchTheGoldenFiles(), TestToolsAccept(), TestGoldenFilesPassIndexedAccessCheck(), build(), messageNames() (+16 more)

### Community 49 - "layout.go"
Cohesion: 0.22
Nodes (13): column(), extend(), field(), joined(), pad(), question(), renderArgs(), statement() (+5 more)

### Community 50 - "polyLoader"
Cohesion: 0.24
Nodes (7): called(), element(), loadPoly(), plain(), polyFile, polyLoader, polyStruct

### Community 51 - "patternReader"
Cohesion: 0.19
Nodes (8): covered(), escaped(), portablePattern(), TestPortablePatterns(), TestPortablePatternsKeepTheirMeaning(), TestRejectedPatterns(), patternReader, runeRange

### Community 52 - ".iterate"
Cohesion: 0.18
Nodes (4): combine(), trivial(), interval, loop

### Community 53 - "provider"
Cohesion: 0.23
Nodes (3): CELType(), vague(), provider

### Community 54 - ".define"
Cohesion: 0.33
Nodes (4): typeName(), calls(), literal(), polyFunction

### Community 55 - "The polymorph source language"
Cohesion: 0.22
Nodes (9): 1. Files, 2. Types, 3. Functions, 4. Grammar, 6. Names, 8. Decisions, Finding and parsing the CEL, Host methods (+1 more)

### Community 56 - "lowered"
Cohesion: 0.25
Nodes (9): checkedArithmetic(), checkedIndexes(), lowered(), TestDeadCode(), TestFoldProofs(), TestIndexProofs(), TestMessageCELKeepsSizeProofs(), TestOnlyFallibleFunctionsFail() (+1 more)

### Community 57 - "Files"
Cohesion: 0.36
Nodes (8): 7. Effect on what exists, File(), Files(), service(), TestFilesOfOnePackageShareAnOutput(), TestFilesThatCannotBeJoined(), write(), Languages()

## Knowledge Gaps
- **1 isolated node(s):** `github.com/elaous/polymorph`
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 211 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **9 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Expr` connect `Expr` to `ir/expr.go`, `node`, `scope`, `body`, `body`, `body`, `body`, `body`, `rust/expr.go`, `Type`, `body`, `Stmt`, `Type`, `Var`, `.iterate`?**
  _High betweenness centrality (0.111) - this node is a cross-community bridge._
- **What connects `github.com/elaous/polymorph` to the rest of the system?**
  _1 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `ir/expr.go` be split into smaller, more focused modules?**
  _Cohesion score 0.06270792793923796 - nodes in this community are weakly interconnected._
- **Why does `Stmt` connect `Stmt` to `ir/expr.go`, `scope`, `body`, `body`, `body`, `body`, `body`, `strings.Builder`, `body`, `Expr`, `Type`, `Var`, `.iterate`?**
  _High betweenness centrality (0.040) - this node is a cross-community bridge._
- **Should `body` be split into smaller, more focused modules?**
  _Cohesion score 0.11607843137254902 - nodes in this community are weakly interconnected._
- **Why does `Function` connect `Type` to `ir/expr.go`, `body`, `body`, `Kind`, `body`, `body`, `Message`, `strings.Builder`, `generator`, `generator`, `generator`, `Function`, `body`, `Stmt`, `Var`, `lowered`?**
  _High betweenness centrality (0.035) - this node is a cross-community bridge._
- **Should `body` be split into smaller, more focused modules?**
  _Cohesion score 0.10572390572390572 - nodes in this community are weakly interconnected._