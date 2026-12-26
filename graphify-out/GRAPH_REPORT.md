# Graph Report - polymorph  (2026-12-26)

## Corpus Check
- 89 files · ~67,675 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 5 file(s) not represented in the graph (top: (none) 4, .proto 1)

## Summary
- 1207 nodes · 4545 edges · 45 communities (36 shown, 9 thin omitted)
- Extraction: 73% EXTRACTED · 27% INFERRED · 0% AMBIGUOUS · INFERRED: 1242 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `1b3022f2`
- Run `git rev-parse HEAD` and compare to check if the graph is stale.
- Run `graphify update .` after code changes (no API cost).

## Community Hubs (Navigation)
- ir/expr.go
- body
- Expr
- Stmt
- body
- body
- Kind
- testing.T
- body
- body
- pages.yml
- .Language
- with
- loader
- File
- Check
- generator
- Function
- csharp/csharp.go
- generator
- Message
- Type
- generator
- Contributor Covenant Code of Conduct
- Portable functions
- polymorph
- README.md
- File
- main.go
- Namer
- examples_test.go
- updates
- Contributing
- The function catalog
- Result
- Load
- ReduceMacro
- Security policy
- pull_request_template.md
- regen.sh
- regenerate.sh
- github.com/elaous/polymorph

## God Nodes (most connected - your core abstractions)
1. `Expr` - 163 edges
2. `Stmt` - 67 edges
3. `body` - 60 edges
4. `lowerer` - 58 edges
5. `node` - 57 edges
6. `Var` - 56 edges
7. `Kind` - 48 edges
8. `body` - 46 edges
9. `File` - 45 edges
10. `body` - 44 edges

## Surprising Connections (you probably didn't know these)
- `Setup` --references--> `node`  [INFERRED]
  CONTRIBUTING.md → fn/emit/rust/layout.go
- `Expressions` --references--> `abs()`  [INFERRED]
  docs/functions.md → fn/load/math.go
- `For emitter authors` --references--> `Call`  [INFERRED]
  docs/functions.md → fn/ir/expr.go
- `For emitter authors` --references--> `Count`  [INFERRED]
  docs/functions.md → fn/ir/expr.go
- `For emitter authors` --references--> `At`  [INFERRED]
  docs/functions.md → fn/ir/expr.go

## Import Cycles
- None detected.

## Communities (45 total, 9 thin omitted)

### Community 0 - "ir/expr.go"
Cohesion: 0.06
Nodes (47): tsMember, tsShape, helper, Emitter, TestFileRefusesBadLanguages(), TestFileReturnsEachLanguage(), Register(), init() (+39 more)

### Community 1 - "body"
Cohesion: 0.09
Nodes (44): boolValue(), elseIf(), hint(), selfChoice(), simple(), untried(), absurd(), borrow() (+36 more)

### Community 2 - "Expr"
Cohesion: 0.07
Nodes (38): isNaN(), same(), sameOperands(), ListOf(), Scalar(), CanFail(), reduceMacro(), additive() (+30 more)

### Community 3 - "Stmt"
Cohesion: 0.05
Nodes (50): For emitter authors, multipliesFloats(), Reads(), boolean(), decision(), declared(), listPath(), loopBody() (+42 more)

### Community 4 - "body"
Cohesion: 0.11
Nodes (11): body, repr, allocates(), boolList(), snake(), byteList(), hint(), narrow() (+3 more)

### Community 5 - "body"
Cohesion: 0.11
Nodes (13): body, class, rep, scope, join(), newScope(), sequenceRep(), elem() (+5 more)

### Community 6 - "Kind"
Cohesion: 0.06
Nodes (36): outcome, helper, failure(), fromCEL(), toCEL(), float(), suffixed(), division() (+28 more)

### Community 7 - "testing.T"
Cohesion: 0.20
Nodes (17): TestToolsAccept(), TestGoldenFilesPassIndexedAccessCheck(), compile(), function(), lowered(), quoted(), TestDeadCode(), TestEveryProblemIsReportedWithItsPosition() (+9 more)

### Community 8 - "body"
Cohesion: 0.13
Nodes (9): float(), positive(), quote(), signed(), indented(), init(), title(), big() (+1 more)

### Community 9 - "body"
Cohesion: 0.15
Nodes (11): plain(), abs(), builtin(), failingCall(), floatMath(), init(), direct(), Failure() (+3 more)

### Community 10 - "pages.yml"
Cohesion: 0.07
Nodes (26): concurrency, cancel-in-progress, group, environment, if, runs-on, steps, name (+18 more)

### Community 11 - ".Language"
Cohesion: 0.13
Nodes (6): cppRunner, csharpRunner, goRunner, pythonRunner, rustRunner, typescriptRunner

### Community 12 - "with"
Cohesion: 0.08
Nodes (23): POLYMORPH_REQUIRE_TOOLCHAINS, jobs, test, name, on, pull_request, push, permissions (+15 more)

### Community 13 - "loader"
Cohesion: 0.09
Nodes (11): CELType(), builtin(), comments(), problemAt(), typeName(), Function, loader, Param (+3 more)

### Community 14 - "File"
Cohesion: 0.25
Nodes (10): Program, csharpCalls(), newGenerator(), FunctionNames(), ClassNames(), FunctionNames(), ModulePath(), newGenerator() (+2 more)

### Community 15 - "Check"
Cohesion: 0.22
Nodes (9): reference, Runner, Conformance, Check(), execute(), Runners(), TestConformance(), references() (+1 more)

### Community 16 - "generator"
Cohesion: 0.20
Nodes (9): docstring(), ranges(), checkedArithmetic(), checkedIndexes(), Function, HostMethod, HostService, Emitter (+1 more)

### Community 17 - "Function"
Cohesion: 0.24
Nodes (5): comment(), TestGoldenFiles(), packageName(), Emitter, generator

### Community 18 - "csharp/csharp.go"
Cohesion: 0.18
Nodes (17): Emitter, generator, Names, baseName(), camel(), docLines(), escape(), identifier() (+9 more)

### Community 19 - "generator"
Cohesion: 0.16
Nodes (11): Emitter, generator, Names, comment(), Declared(), includes(), namespaces(), newGenerator() (+3 more)

### Community 20 - "Message"
Cohesion: 0.15
Nodes (16): rustType(), typescriptShape(), attribute(), quote(), helperNames(), docComment(), hasFloat(), moduleName() (+8 more)

### Community 21 - "Type"
Cohesion: 0.06
Nodes (22): Case, generator, bounded(), Cases(), floats(), ranges(), utf(), canonical() (+14 more)

### Community 22 - "generator"
Cohesion: 0.32
Nodes (6): camel(), docComment(), generate(), newGenerator(), rangeNote(), generator

### Community 23 - "Contributor Covenant Code of Conduct"
Cohesion: 0.17
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 24 - "Portable functions"
Cohesion: 0.17
Nodes (12): Command, Declarations, Expressions, Host methods, Numbers, Output, Pipeline, Portable functions (+4 more)

### Community 25 - "polymorph"
Cohesion: 0.17
Nodes (12): Code graph (optional), Documentation, Install, License, Limits, Output, polymorph, Quick start (+4 more)

### Community 27 - "File"
Cohesion: 0.40
Nodes (3): File(), File, Problems

### Community 28 - "main.go"
Cohesion: 0.26
Nodes (10): compile(), TestCompileNeedsItsFlags(), TestCompileWritesEachLanguage(), TestCompileWritesNothingOnAProblem(), TestHelpPrintsUsage(), main(), printUsage(), run() (+2 more)

### Community 29 - "Namer"
Cohesion: 0.20
Nodes (10): Namer, camel(), NewNamer(), Words(), escape(), moduleName(), pascal(), snake() (+2 more)

### Community 30 - "examples_test.go"
Cohesion: 0.33
Nodes (3): read(), TestAdler32MatchesTheStandardLibrary(), TestGeneratedCodeIsCurrent()

### Community 31 - "updates"
Cohesion: 0.29
Nodes (6): interval, updates, directory, package-ecosystem, schedule, version

### Community 32 - "Contributing"
Cohesion: 0.33
Nodes (6): Checks, Code style, Contributing, Generated files, Pull requests, Setup

### Community 33 - "The function catalog"
Cohesion: 0.33
Nodes (6): An entry, Direction, Equivalents that are not exact, Order of work, The function catalog, Where it lives

### Community 34 - "Result"
Cohesion: 0.40
Nodes (5): Result, Semantics, What CEL would hide, Which failure is reported, What is guaranteed

### Community 35 - "Load"
Cohesion: 0.20
Nodes (11): File(), TestHostCalls(), TestHostCallsAreRejectedElsewhere(), TestGoldenFiles(), Languages(), Lookup(), TestGoldenFiles(), TestGoldenFiles() (+3 more)

### Community 37 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope, Security policy, Supported versions

## Knowledge Gaps
- **1 isolated node(s):** `github.com/elaous/polymorph`
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 178 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **9 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Expr` connect `Expr` to `ir/expr.go`, `body`, `Stmt`, `body`, `body`, `body`, `body`, `Type`?**
  _High betweenness centrality (0.119) - this node is a cross-community bridge._
- **What connects `github.com/elaous/polymorph` to the rest of the system?**
  _1 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `ir/expr.go` be split into smaller, more focused modules?**
  _Cohesion score 0.0588109495295124 - nodes in this community are weakly interconnected._
- **Why does `Type` connect `Type` to `ir/expr.go`, `body`, `Expr`, `Stmt`, `body`, `body`, `Kind`, `body`, `loader`, `Check`, `generator`, `Function`, `generator`, `Message`, `generator`?**
  _High betweenness centrality (0.071) - this node is a cross-community bridge._
- **Should `body` be split into smaller, more focused modules?**
  _Cohesion score 0.08673267326732673 - nodes in this community are weakly interconnected._
- **Why does `Stmt` connect `Stmt` to `ir/expr.go`, `body`, `Expr`, `body`, `body`, `body`, `body`, `generator`?**
  _High betweenness centrality (0.047) - this node is a cross-community bridge._
- **Should `Expr` be split into smaller, more focused modules?**
  _Cohesion score 0.07448519948519948 - nodes in this community are weakly interconnected._