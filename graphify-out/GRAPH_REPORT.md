# Graph Report - polymorph  (2026-12-26)

## Corpus Check
- 86 files · ~64,594 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 5 file(s) not represented in the graph (top: (none) 4, .proto 1)

## Summary
- 1176 nodes · 4406 edges · 47 communities (34 shown, 13 thin omitted)
- Extraction: 72% EXTRACTED · 28% INFERRED · 0% AMBIGUOUS · INFERRED: 1221 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `c5b63ddf`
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
- Check
- with
- .function
- File
- Type
- Message
- Function
- strings.Builder
- generator
- generator
- cases.go
- generator
- Contributor Covenant Code of Conduct
- Portable functions
- polymorph
- README.md
- File
- CELType
- Function
- At
- updates
- Contributing
- The function catalog
- Result
- .Emit
- Unary
- Security policy
- pull_request_template.md
- IndexToInt64
- Ref
- regen.sh
- regenerate.sh
- github.com/elaous/polymorph

## God Nodes (most connected - your core abstractions)
1. `Expr` - 162 edges
2. `Stmt` - 65 edges
3. `body` - 60 edges
4. `node` - 57 edges
5. `lowerer` - 56 edges
6. `Var` - 55 edges
7. `Kind` - 48 edges
8. `body` - 46 edges
9. `body` - 44 edges
10. `File` - 43 edges

## Surprising Connections (you probably didn't know these)
- `Setup` --references--> `node`  [INFERRED]
  CONTRIBUTING.md → fn/emit/rust/layout.go
- `Expressions` --references--> `abs()`  [INFERRED]
  docs/functions.md → fn/load/math.go
- `Conformance` --references--> `Runner`  [INFERRED]
  docs/functions.md → fn/conformance/conformance.go
- `For emitter authors` --references--> `Namer`  [INFERRED]
  docs/functions.md → fn/emit/names.go
- `For emitter authors` --references--> `Len`  [INFERRED]
  docs/functions.md → fn/ir/expr.go

## Import Cycles
- None detected.

## Communities (47 total, 13 thin omitted)

### Community 0 - "ir/expr.go"
Cohesion: 0.07
Nodes (37): helper, Emitter, Register(), init(), init(), init(), init(), init() (+29 more)

### Community 1 - "body"
Cohesion: 0.08
Nodes (50): untried(), absurd(), borrow(), choose(), constantForm(), emptyConstant(), endsInCast(), escape() (+42 more)

### Community 2 - "Expr"
Cohesion: 0.08
Nodes (37): boolValue(), hint(), simple(), isNaN(), Scalar(), CanFail(), reduceMacro(), additive() (+29 more)

### Community 3 - "Stmt"
Cohesion: 0.05
Nodes (49): For emitter authors, multipliesFloats(), Reads(), boolean(), decision(), declared(), listPath(), loopBody() (+41 more)

### Community 4 - "body"
Cohesion: 0.07
Nodes (28): body, repr, Namer, allocates(), boolList(), pascal(), snake(), byteList() (+20 more)

### Community 5 - "body"
Cohesion: 0.10
Nodes (19): body, helper, rep, scope, join(), newScope(), sequenceRep(), elem() (+11 more)

### Community 6 - "Kind"
Cohesion: 0.08
Nodes (29): toCEL(), narrow(), float(), suffixed(), narrowing(), truncation(), bounds(), lossless() (+21 more)

### Community 7 - "testing.T"
Cohesion: 0.08
Nodes (34): compile(), TestCompileNeedsItsFlags(), TestCompileWritesEachLanguage(), TestCompileWritesNothingOnAProblem(), TestHelpPrintsUsage(), main(), printUsage(), run() (+26 more)

### Community 8 - "body"
Cohesion: 0.13
Nodes (9): float(), positive(), quote(), signed(), indented(), init(), title(), big() (+1 more)

### Community 9 - "body"
Cohesion: 0.14
Nodes (11): plain(), abs(), builtin(), failingCall(), floatMath(), init(), direct(), Failure() (+3 more)

### Community 10 - "pages.yml"
Cohesion: 0.07
Nodes (26): concurrency, cancel-in-progress, group, environment, if, runs-on, steps, name (+18 more)

### Community 11 - "Check"
Cohesion: 0.10
Nodes (12): cppRunner, csharpRunner, goRunner, pythonRunner, Runner, rustRunner, typescriptRunner, Conformance (+4 more)

### Community 12 - "with"
Cohesion: 0.08
Nodes (23): POLYMORPH_REQUIRE_TOOLCHAINS, jobs, test, name, on, pull_request, push, permissions (+15 more)

### Community 13 - ".function"
Cohesion: 0.16
Nodes (6): ListOf(), RecordOf(), comments(), problemAt(), typeName(), loader

### Community 14 - "File"
Cohesion: 0.21
Nodes (13): Program, csharpCalls(), NamesOf(), newGenerator(), FunctionNames(), ClassNames(), FunctionNames(), ModulePath() (+5 more)

### Community 15 - "Type"
Cohesion: 0.12
Nodes (10): outcome, failure(), fromCEL(), canonical(), encode(), normal(), Const, Count (+2 more)

### Community 16 - "Message"
Cohesion: 0.14
Nodes (13): tsMember, tsShape, Names, Names, rustType(), typescriptShape(), docstring(), ranges() (+5 more)

### Community 17 - "Function"
Cohesion: 0.18
Nodes (8): comment(), TestGoldenFiles(), packageName(), checkedArithmetic(), checkedIndexes(), Emitter, generator, Function

### Community 18 - "strings.Builder"
Cohesion: 0.22
Nodes (9): class, Emitter, generator, baseName(), docLines(), newGenerator(), paramDoc(), signature() (+1 more)

### Community 19 - "generator"
Cohesion: 0.24
Nodes (7): Emitter, generator, comment(), Declared(), includes(), namespaces(), newGenerator()

### Community 20 - "generator"
Cohesion: 0.18
Nodes (8): attribute(), helperNames(), camel(), docComment(), hasFloat(), moduleName(), Emitter, generator

### Community 21 - "cases.go"
Cohesion: 0.30
Nodes (7): Case, generator, bounded(), Cases(), floats(), ranges(), utf()

### Community 22 - "generator"
Cohesion: 0.33
Nodes (5): docComment(), generate(), newGenerator(), rangeNote(), generator

### Community 23 - "Contributor Covenant Code of Conduct"
Cohesion: 0.17
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 24 - "Portable functions"
Cohesion: 0.18
Nodes (11): Command, Declarations, Expressions, Numbers, Output, Pipeline, Portable functions, Proof before more work (+3 more)

### Community 25 - "polymorph"
Cohesion: 0.18
Nodes (11): Code graph (optional), Documentation, Install, License, Limits, Output, polymorph, Quick start (+3 more)

### Community 27 - "File"
Cohesion: 0.25
Nodes (5): reference, references(), File(), File, Problems

### Community 29 - "Function"
Cohesion: 0.32
Nodes (4): Function, Param, Problem, Require

### Community 30 - "At"
Cohesion: 0.29
Nodes (3): elem(), At, CheckedAt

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

### Community 37 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope, Security policy, Supported versions

## Knowledge Gaps
- **1 isolated node(s):** `github.com/elaous/polymorph`
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 174 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **13 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Expr` connect `Expr` to `ir/expr.go`, `body`, `Stmt`, `body`, `body`, `body`, `body`, `Type`, `At`, `Unary`, `IndexToInt64`?**
  _High betweenness centrality (0.164) - this node is a cross-community bridge._
- **What connects `github.com/elaous/polymorph` to the rest of the system?**
  _1 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `ir/expr.go` be split into smaller, more focused modules?**
  _Cohesion score 0.06759545923632611 - nodes in this community are weakly interconnected._
- **Why does `Type` connect `Type` to `ir/expr.go`, `body`, `Expr`, `Stmt`, `body`, `body`, `Kind`, `body`, `.function`, `Message`, `Function`, `generator`, `generator`, `cases.go`, `generator`, `CELType`, `Function`, `At`, `Unary`, `IndexToInt64`, `Ref`?**
  _High betweenness centrality (0.064) - this node is a cross-community bridge._
- **Should `body` be split into smaller, more focused modules?**
  _Cohesion score 0.07927927927927927 - nodes in this community are weakly interconnected._
- **Why does `Var` connect `Stmt` to `ir/expr.go`, `body`, `Expr`, `body`, `body`, `body`, `body`, `Type`, `Function`, `Ref`?**
  _High betweenness centrality (0.058) - this node is a cross-community bridge._
- **Should `Expr` be split into smaller, more focused modules?**
  _Cohesion score 0.08014375561545373 - nodes in this community are weakly interconnected._