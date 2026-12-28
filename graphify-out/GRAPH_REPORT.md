# Graph Report - polymorph  (2026-12-28)

## Corpus Check
- 104 files · ~93,311 words
- Verdict: corpus is large enough that graph structure adds value.
- Unclassified: 5 file(s) not represented in the graph (top: (none) 4, .proto 1)

## Summary
- 1520 nodes · 5670 edges · 56 communities (43 shown, 13 thin omitted)
- Extraction: 74% EXTRACTED · 26% INFERRED · 0% AMBIGUOUS · INFERRED: 1481 edges (avg confidence: 0.85)
- Token cost: 0 input · 0 output

## Graph Freshness
- Built from commit: `a21ef263`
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
- File
- parser
- generator
- Function
- csharp/csharp.go
- generator
- .function
- reference.go
- Type
- Contributor Covenant Code of Conduct
- pattern.go
- polymorph
- README.md
- baseOptions
- polymorph/compile.go
- updates
- Contributing
- The function catalog
- Expr
- load.go
- pull_request_template.md
- .reduce
- Type
- regen.sh
- regenerate.sh
- github.com/elaous/polymorph
- body
- testing.T
- Portable functions
- Message
- patternReader
- interval
- The polymorph source language
- examples_test.go
- Result
- Protobuf input
- Security policy
- reduceMacro

## God Nodes (most connected - your core abstractions)
1. `Expr` - 174 edges
2. `Stmt` - 77 edges
3. `lowerer` - 73 edges
4. `Var` - 63 edges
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
- `For emitter authors` --references--> `Namer`  [INFERRED]
  docs/functions.md → fn/emit/names.go
- `For emitter authors` --references--> `Call`  [INFERRED]
  docs/functions.md → fn/ir/expr.go
- `For emitter authors` --references--> `Append`  [INFERRED]
  docs/functions.md → fn/ir/stmt.go

## Import Cycles
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/build.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/simplify.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/load/poly_test.go`
- 2-file cycle: `fn/compile/compile_test.go -> fn/compile/twins_test.go -> fn/compile/compile_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/build.go -> fn/load/poly_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/simplify.go -> fn/load/poly_test.go`
- 3-file cycle: `fn/load/poly_test.go -> fn/lower/lower_test.go -> fn/lower/lower.go -> fn/load/poly_test.go`

## Communities (56 total, 13 thin omitted)

### Community 0 - "ir/expr.go"
Cohesion: 0.07
Nodes (50): tsMember, tsShape, helper, helper, Register(), init(), init(), init() (+42 more)

### Community 1 - "Type"
Cohesion: 0.06
Nodes (16): For emitter authors, Pipeline, elem(), At, CheckedAt, Clone, Count, FuncCall (+8 more)

### Community 2 - "lowerer"
Cohesion: 0.27
Nodes (3): canFail(), lowerer, scope

### Community 3 - "body"
Cohesion: 0.06
Nodes (51): multipliesFloats(), Calls(), Reads(), boolean(), decision(), declared(), listPath(), loopBody() (+43 more)

### Community 4 - "body"
Cohesion: 0.10
Nodes (14): body, repr, allocates(), boolList(), byteList(), failures(), hint(), quote() (+6 more)

### Community 5 - "body"
Cohesion: 0.11
Nodes (13): body, class, rep, scope, join(), newScope(), sequenceRep(), elem() (+5 more)

### Community 6 - "Kind"
Cohesion: 0.07
Nodes (32): outcome, failure(), fromCEL(), toCEL(), narrow(), float(), suffixed(), narrowing() (+24 more)

### Community 7 - "lower_test.go"
Cohesion: 0.16
Nodes (30): TestToolsAccept(), regex(), TestGoldenFilesPassIndexedAccessCheck(), TestRegexUsesNamedEscapes(), checkedArithmetic(), checkedIndexes(), compile(), function() (+22 more)

### Community 8 - "body"
Cohesion: 0.14
Nodes (8): positive(), quote(), zero(), indented(), init(), title(), big(), body

### Community 9 - "body"
Cohesion: 0.13
Nodes (17): plain(), untyped(), abs(), builtin(), failingCall(), floatMath(), helperCall(), init() (+9 more)

### Community 10 - "pages.yml"
Cohesion: 0.07
Nodes (26): concurrency, cancel-in-progress, group, environment, if, runs-on, steps, name (+18 more)

### Community 11 - ".Language"
Cohesion: 0.12
Nodes (8): cppRunner, csharpRunner, goRunner, pythonRunner, Runner, rustRunner, typescriptRunner, Conformance

### Community 12 - "with"
Cohesion: 0.08
Nodes (23): POLYMORPH_REQUIRE_TOOLCHAINS, jobs, test, name, on, pull_request, push, permissions (+15 more)

### Community 14 - "File"
Cohesion: 0.12
Nodes (22): Program, csharpCalls(), rustType(), RejectRestricted(), newGenerator(), FunctionNames(), packageName(), ClassNames() (+14 more)

### Community 15 - "parser"
Cohesion: 0.07
Nodes (37): catch(), invalid(), Parse(), FuzzParse(), TestErrors(), TestEveryBrokenDeclarationIsReportedOnce(), TestEveryProduction(), TestIndentedDeclarationAfterABadLineIsReported() (+29 more)

### Community 16 - "generator"
Cohesion: 0.13
Nodes (12): Namer, Pattern, rawString(), camel(), NewNamer(), Patterns(), helperNames(), escape() (+4 more)

### Community 17 - "Function"
Cohesion: 0.15
Nodes (10): comment(), Doc(), TestDocWritesTheGeneratedName(), docstring(), ranges(), generator, Function, HostMethod (+2 more)

### Community 18 - "csharp/csharp.go"
Cohesion: 0.19
Nodes (17): Emitter, generator, Names, baseName(), camel(), docLines(), escape(), identifier() (+9 more)

### Community 19 - "generator"
Cohesion: 0.20
Nodes (8): Emitter, generator, Names, comment(), Declared(), includes(), namespaces(), newGenerator()

### Community 20 - ".function"
Cohesion: 0.18
Nodes (9): pascal(), snake(), Words(), attribute(), helperNames(), itemHint(), camel(), snake() (+1 more)

### Community 21 - "reference.go"
Cohesion: 0.24
Nodes (5): reference, requireError, statement, references(), Param

### Community 22 - "Type"
Cohesion: 0.17
Nodes (10): canonical(), normal(), view(), hasFloat(), camel(), docComment(), newGenerator(), rangeNote() (+2 more)

### Community 23 - "Contributor Covenant Code of Conduct"
Cohesion: 0.17
Nodes (12): 1. Correction, 2. Warning, 3. Temporary Ban, 4. Permanent Ban, Attribution, Contributor Covenant Code of Conduct, Enforcement, Enforcement Guidelines (+4 more)

### Community 24 - "pattern.go"
Cohesion: 0.24
Nodes (7): covered(), escaped(), portablePattern(), TestPortablePatterns(), TestPortablePatternsKeepTheirMeaning(), TestRejectedPatterns(), runeRange

### Community 25 - "polymorph"
Cohesion: 0.14
Nodes (14): Code graph (optional), Documentation, Install, License, Limits, Output, polymorph, Protobuf input (+6 more)

### Community 27 - "baseOptions"
Cohesion: 0.31
Nodes (5): baseOptions(), CELType(), ReduceMacro(), newEnv(), sqrt32()

### Community 28 - "polymorph/compile.go"
Cohesion: 0.12
Nodes (18): compile(), TestCompileNeedsItsFlags(), TestCompileWritesEachLanguage(), TestCompileWritesNothingOnAProblem(), TestHelpPrintsUsage(), main(), printUsage(), run() (+10 more)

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
Cohesion: 0.17
Nodes (16): isNaN(), same(), sameOperands(), Scalar(), apply(), asIndex(), boolConst(), constant() (+8 more)

### Community 35 - "load.go"
Cohesion: 0.07
Nodes (30): 7. Effect on what exists, Implementation plan, Emitter, File(), Files(), Check(), execute(), Runners() (+22 more)

### Community 39 - ".reduce"
Cohesion: 0.16
Nodes (14): ListOf(), additive(), children(), isBind(), isReduce(), refs(), strict(), mapping() (+6 more)

### Community 40 - "Type"
Cohesion: 0.19
Nodes (11): Case, generator, texts, bounded(), Cases(), floats(), ranges(), reached() (+3 more)

### Community 47 - "body"
Cohesion: 0.06
Nodes (56): Literal(), boolValue(), elseIf(), hint(), isConst(), simple(), untried(), untypedUse() (+48 more)

### Community 48 - "testing.T"
Cohesion: 0.20
Nodes (19): build(), messageNames(), one(), TestPolyClassAvoidsAFunction(), TestPolyClassAvoidsAStruct(), TestPolyClassIsAnIdentifier(), TestPolyFileSets(), TestPolyFunctionsMayShareNamesWithMethods() (+11 more)

### Community 49 - "Portable functions"
Cohesion: 0.13
Nodes (15): Calls between functions, Command, Declarations, Expressions, Host methods, Numbers, Output, Portable functions (+7 more)

### Community 50 - "Message"
Cohesion: 0.05
Nodes (28): RecordOf(), builtin(), comments(), problemAt(), short(), typeName(), called(), calls() (+20 more)

### Community 55 - "The polymorph source language"
Cohesion: 0.22
Nodes (9): 1. Files, 2. Types, 3. Functions, 4. Grammar, 6. Names, 8. Decisions, Finding and parsing the CEL, Host methods (+1 more)

### Community 56 - "examples_test.go"
Cohesion: 0.25
Nodes (5): read(), TestAdler32MatchesTheStandardLibrary(), TestGeneratedCodeIsCurrent(), unusedLet(), Statement

### Community 57 - "Result"
Cohesion: 0.33
Nodes (6): Result, Semantics, What CEL would hide, Which failure is reported, 5. Modifiers, What is guaranteed

### Community 59 - "Protobuf input"
Cohesion: 0.50
Nodes (4): Declarations, Host methods, Number fields, Protobuf input

### Community 60 - "Security policy"
Cohesion: 0.50
Nodes (4): Reporting a vulnerability, Scope, Security policy, Supported versions

## Knowledge Gaps
- **1 isolated node(s):** `github.com/elaous/polymorph`
  These have ≤1 connection - possible missing edges or undocumented components. (Counts symbols only; 216 node(s) total have ≤1 connection when file, concept and rationale nodes are included.)
- **13 thin communities (<3 nodes) omitted from report** — run `graphify query` to explore isolated nodes.

## Suggested Questions
_Questions this graph is uniquely positioned to answer:_

- **Why does `Expr` connect `Expr` to `ir/expr.go`, `Type`, `lowerer`, `body`, `body`, `body`, `body`, `body`, `.function`, `.learn`, `.reduce`, `Type`, `body`, `Message`, `interval`?**
  _High betweenness centrality (0.114) - this node is a cross-community bridge._
- **What connects `github.com/elaous/polymorph` to the rest of the system?**
  _1 weakly-connected nodes found - possible documentation gaps or missing edges._
- **Should `ir/expr.go` be split into smaller, more focused modules?**
  _Cohesion score 0.07257714037375054 - nodes in this community are weakly interconnected._
- **Why does `lowerer` connect `lowerer` to `body`, `poly.go`, `Function`, `.learn`, `Expr`, `.reduce`, `Message`, `interval`?**
  _High betweenness centrality (0.049) - this node is a cross-community bridge._
- **Should `Type` be split into smaller, more focused modules?**
  _Cohesion score 0.05813953488372093 - nodes in this community are weakly interconnected._
- **Why does `Stmt` connect `body` to `ir/expr.go`, `lowerer`, `body`, `body`, `body`, `body`, `Function`, `.reduce`, `body`?**
  _High betweenness centrality (0.046) - this node is a cross-community bridge._
- **Should `body` be split into smaller, more focused modules?**
  _Cohesion score 0.060781786941580755 - nodes in this community are weakly interconnected._