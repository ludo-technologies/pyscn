# Cyclomatic Complexity Analysis

This document describes how pyscn computes McCabe cyclomatic complexity for Python execution scopes: modules, functions, methods, and executable class suites. The implementation spans three main phases: parsing, control-flow graph construction, and metric calculation.

## Overview

Cyclomatic complexity, introduced by Thomas J. McCabe in 1976, quantifies the number of linearly independent paths through a program's source code. A scope with complexity 1 has a single straight-line path; each decision point (branch, loop, exception handler) adds one to the count.

High cyclomatic complexity correlates with code that is harder to understand, test, and maintain. pyscn uses this metric to flag execution scopes that may benefit from refactoring.

## End-to-End Pipeline

```mermaid
flowchart LR
    A["Python Source"] --> B["tree-sitter Parse"]
    B --> C["AST Builder"]
    C --> D["Internal AST"]
    D --> E["CFG Builder"]
    E --> F["Control Flow Graph"]
    F --> G["polyscan core/cfg Metrics"]
    G --> H["Python AST Projection"]
    H --> I["ComplexityResult"]
```

1. **Parse** -- tree-sitter produces a concrete syntax tree (CST) from raw Python source.
2. **AST Build** -- `ASTBuilder` converts the CST into an internal `parser.Node` tree.
3. **CFG Build** -- `CFGBuilder` walks the AST and emits one control flow graph per execution scope.
4. **Calculate** -- `CalculateComplexity` uses `polyscan/core/cfg` for structural metrics, then applies Python AST counters and risk scoring.

## Phase 1: Tree-sitter Python Parsing

### Parser Setup

pyscn uses the [go-tree-sitter](https://github.com/smacker/go-tree-sitter) binding with the Python grammar (`internal/parser/parser.go`):

```go
parser := sitter.NewParser()
parser.SetLanguage(python.GetLanguage())
```

Parsing is invoked via `Parser.Parse(ctx, source)`, which returns a `ParseResult` containing the tree-sitter tree, root node, source bytes, and the converted internal AST.

### AST Conversion

The `ASTBuilder` (`internal/parser/ast_builder.go`) recursively maps tree-sitter node types to internal `parser.Node` types. Each tree-sitter node type has a dedicated builder method:

| tree-sitter type | Internal NodeType | Builder method |
|---|---|---|
| `function_definition` | `FunctionDef` / `AsyncFunctionDef` | `buildFunctionDef` |
| `if_statement` | `If` | `buildIfStatement` |
| `for_statement` | `For` / `AsyncFor` | `buildForStatement` |
| `while_statement` | `While` | `buildWhileStatement` |
| `try_statement` | `Try` | `buildTryStatement` |
| `with_statement` | `With` / `AsyncWith` | `buildWithStatement` |
| `match_statement` | `Match` | `buildMatchStatement` |
| `boolean_operator` | `BoolOp` | `buildBoolOp` |
| `except_clause` | `ExceptHandler` | `buildExceptHandler` |

The internal `Node` structure (`internal/parser/ast.go`) stores typed fields for body statements, else branches, exception handlers, test conditions, and iterator expressions, making downstream CFG construction straightforward.

### Location Tracking

Every node records its source position (`Location` struct with `StartLine`, `StartCol`, `EndLine`, `EndCol`), which the complexity results carry forward to map scopes back to their source locations.

## Phase 2: Control Flow Graph Construction

### Core Data Structures

The CFG types are owned by [`polyscan/core/cfg`](https://github.com/ludo-technologies/polyscan/tree/main/core/cfg) and re-exported as aliases from `internal/analyzer/cfg.go`:

- **BasicBlock** -- A sequence of statements with no internal branching. Each block has a unique ID, opaque Python AST statements, and predecessor/successor edge lists.
- **Edge** -- A directed connection between two blocks. Each edge carries a type that describes the kind of control transfer.
- **CFG** -- Holds a map of all blocks, plus distinguished `Entry` and `Exit` blocks. Also stores the `FunctionNode` pointer for nesting depth calculation.

### Edge Types

```go
const (
    EdgeNormal    // Sequential flow
    EdgeCondTrue  // True branch of a conditional
    EdgeCondFalse // False branch of a conditional
    EdgeException // Exception flow to handler
    EdgeLoop      // Back-edge to loop header
    EdgeBreak     // Break out of loop
    EdgeContinue  // Continue to loop header
    EdgeReturn    // Return to function exit
)
```

### CFG Builder Algorithm

The `CFGBuilder` (`internal/analyzer/cfg_builder.go`) maintains:

- `currentBlock` -- the block being populated with statements
- `loopStack` -- tracks nested loops for break/continue resolution
- `exceptionStack` -- tracks nested try blocks for exception routing
- `scopeStack` -- tracks nested scopes for fully qualified naming
- `scopedCFGs` -- stores typed module, function, method, and class-suite CFG ownership in source order

#### Building Process

```mermaid
flowchart TD
    Start["Build(funcNode)"] --> Init["Create ENTRY block"]
    Init --> Body["Create func_body block"]
    Body --> Walk["Walk function body statements"]
    Walk --> Stmt{"Statement type?"}
    Stmt -->|if/elif/else| IfHandler["processIfStatement"]
    Stmt -->|for/async for| ForHandler["processForStatement"]
    Stmt -->|while| WhileHandler["processWhileStatement"]
    Stmt -->|try/except/finally| TryHandler["processTryStatement"]
    Stmt -->|with| WithHandler["processWithStatement"]
    Stmt -->|match| MatchHandler["processMatchStatement"]
    Stmt -->|return| RetHandler["Connect to EXIT via EdgeReturn"]
    Stmt -->|break| BreakHandler["Connect to loop exit via EdgeBreak"]
    Stmt -->|continue| ContHandler["Connect to loop header via EdgeContinue"]
    Stmt -->|raise| RaiseHandler["Connect to handlers via EdgeException"]
    Stmt -->|other| SimpleHandler["Add to currentBlock"]
    IfHandler --> Walk
    ForHandler --> Walk
    WhileHandler --> Walk
    TryHandler --> Walk
    WithHandler --> Walk
    MatchHandler --> Walk
    RetHandler --> Walk
    BreakHandler --> Walk
    ContHandler --> Walk
    RaiseHandler --> Walk
    SimpleHandler --> Walk
    Walk --> Done["Connect last block to EXIT"]
```

#### If/Elif/Else Handling

For an `if` statement, the builder:

1. Uses the current block as the condition block.
2. Creates a `then` block connected via `EdgeCondTrue`.
3. If there is an `elif`, creates a new condition block connected via `EdgeCondFalse`, then recurses.
4. If there is an `else`, creates an else block connected via `EdgeCondFalse`.
5. Creates a `merge` block where all branches converge.

Each condition test produces one decision point (one `EdgeCondTrue` + one `EdgeCondFalse` pair from the same block).

#### Loop Handling (for/while)

Loops produce a four-block pattern:

```mermaid
flowchart TD
    Pre["Previous block"] --> H["Loop Header"]
    H -->|"EdgeCondTrue (has items)"| B["Loop Body"]
    H -->|"EdgeCondFalse (exhausted)"| X["Loop Exit"]
    B --> H2["Loop Header (EdgeLoop)"]
    H2 -.-> H
```

- `for` loops: the header evaluates the iterator; `EdgeCondTrue` enters the body, `EdgeCondFalse` exits.
- `while` loops: the header evaluates the condition similarly.
- Both support optional `else` clauses (executed when the loop completes normally without `break`).
- `break` connects to the loop exit block; `continue` connects to the loop header.

#### Exception Handling (try/except/finally)

The try handler creates:

1. A `try_block` connected from the current block.
2. Handler blocks for each `except` clause, connected from the try block via `EdgeException`.
3. An optional `else` block (executed if no exception occurred).
4. An optional `finally` block (always executed).
5. A `try_exit` merge block.

The `exceptionStack` tracks nesting so that `raise`, `break`, `continue`, and `return` inside try blocks properly route through `finally` blocks before reaching their destination.

#### Match Statement Handling (Python 3.10+)

Each `case` clause creates a separate block connected from the match evaluation block via `EdgeCondTrue`. A fallback `EdgeCondFalse` connects to the merge block for the no-match scenario.

#### Nested Functions and Executable Class Suites

When the builder encounters a nested function or class definition, it creates a separate `CFGBuilder` instance and builds an independent CFG for that execution scope. The outer CFG retains the definition statement because function defaults, decorators, class decorators, bases, and class-name binding execute there. Function bodies and executable class-suite statements belong only to their respective child CFGs.

`BuildAll(moduleNode)` returns an ordered `ControlFlowGraphs` collection. Each entry combines a graph with typed `CFGScope` metadata: `module`, `function`, or `class`, its qualified display name, and its source location. The collection permits same-named scopes without encoding identity into a map key or losing one definition.

## Phase 3: Complexity Calculation

### McCabe Formula

pyscn uses the **decision point** method:

```
Complexity = (number of decision points) + 1
```

A decision point is any CFG node that produces a branching choice. This is equivalent to the classic graph-theoretic formula `E - N + 2P` for a single connected component, but is more robust for CFGs with synthetic entry/exit nodes.

### Core Complexity Kernel

`CalculateComplexity` (`internal/analyzer/complexity.go`) passes the structurally reachable CFG blocks to `core/cfg.ComputeComplexity`. The shared kernel provides deterministic edge breakdowns and decision metrics. pyscn projects those metrics into its existing Python result model:

| Counter | What it tracks |
|---|---|
| Conditional decisions | Unique reachable blocks with `EdgeCondTrue`/`EdgeCondFalse` outgoing edges |
| Loop statements | Core `EdgeLoop` breakdown for CFG-only callers |
| Exception handlers | Core `EdgeException` breakdown for CFG-only callers |

When the CFG has its original AST node, user-facing statement counters are derived from the AST instead of CFG edge types:

| Public field | AST source |
|---|---|
| `IfStatements` | `if` / `elif` syntax nodes |
| `LoopStatements` | `for`, `async for`, and `while` syntax nodes |
| `ExceptionHandlers` | `except` clauses |
| `SwitchCases` | `match` cases |

For parser-backed CFGs, Python AST metrics replace the synthetic single match decision with the actual number of `case` clauses and retain per-`except` counting. CFG-only callers use the core edge breakdown. This preserves pyscn's established output while sharing the language-neutral graph computation.

The final complexity is then:

```go
complexity := decisionPoints + 1
```

The minimum complexity for any scope is 1 (a scope with no branching has one linear path).

### Python Syntax Elements and Their Contribution

The following table maps Python syntax to how it affects the complexity count:

| Python Construct | CFG Edges Created | Decision Points Added |
|---|---|---|
| `if` / `elif` | `EdgeCondTrue` + `EdgeCondFalse` | +1 per condition |
| `for` / `async for` | `EdgeCondTrue` + `EdgeCondFalse` + `EdgeLoop` | +1 (loop condition) |
| `while` | `EdgeCondTrue` + `EdgeCondFalse` + `EdgeLoop` | +1 (loop condition) |
| `except` clause | `EdgeException` from try block | +1 per handler |
| `match` / `case` | `EdgeCondTrue` per case | +1 per case (via switchCases counter) |
| Conditional expression (`a if c else b`) | Not modeled in CFG | +1 each, counted from the AST wherever it appears (return values, assignments, call arguments, nested conditional expressions, lambda bodies) |
| `and` / `or` | Not directly modeled in CFG | Not counted (short-circuit not modeled) |
| `try` / `finally` | Normal + exception flow edges | 0 (structural, not a decision) |
| `with` | Normal + exception flow | 0 (structural) |
| `break` | `EdgeBreak` to loop exit | 0 (terminates path, not a decision) |
| `continue` | `EdgeContinue` to loop header | 0 (terminates path, not a decision) |
| `return` | `EdgeReturn` to function exit | 0 (terminates path) |
| `raise` | `EdgeException` to handlers/exit | 0 (terminates path) |
| Comprehension (`[x for ...]`) | Implicit loop in CFG only when it is the direct value of a statement | +1 per `for` clause; +1 per `if` filter, counted from the AST wherever it appears (call arguments, loop iterables, conditions, nested comprehensions, lambda bodies) |

**Note**: Boolean operators (`and`/`or`) introduce short-circuit evaluation in Python, but the current implementation does not model them as separate CFG branches. This is a deliberate simplification; the complexity impact of short-circuit operators is typically modest and adding CFG branches for them would inflate scores beyond standard McCabe values.

### Nesting Depth

In addition to cyclomatic complexity, pyscn calculates the maximum nesting depth for each execution scope via `CalculateMaxNestingDepth` (`internal/analyzer/nesting_depth.go`). This traverses the owned AST scope (not the CFG) and increments depth for each nesting construct:

- `if`, `for`, `async for`, `while`, `with`, `async with`
- `try`, `match`
- `lambda`, list/dict/set comprehensions, generator expressions

The arms of a statement (`elif`, `else`, `except`, `finally`, `case`) do not add nesting depth. They are at the same level as the statement they belong to.

### Function Length (SLOC)

Function length is a maintainability signal orthogonal to cyclomatic complexity: a flat 200-line function has a McCabe value of 1 but is still hard to maintain. Each function therefore also carries a source-lines-of-code count.

`CalculateRawMetrics` (`internal/analyzer/raw_metrics.go`) classifies every line of a file once and stores a prefix sum of source lines. `RawMetricsResult.FunctionSLOC(startLine, endLine)` then answers any line range in constant time, so per-function length uses exactly the same classification as the file-level `sloc` metric: comments, blank lines, and docstrings are excluded.

The range is measured verbatim, so lines belonging to nested definitions count toward the enclosing function as well — the value reflects the physical length of the definition.

Both tiers are evaluated independently of the McCabe value. They apply only to function scopes; module spans restate file-level SLOC, while class-suite spans measure a different construct (`FunctionComplexity.ExceedsSLOC`, `domain/complexity.go`):

- **Warn tier** (`function_sloc_warn_threshold`, default 50): the HTML report's complexity tab lists these under **Longest Functions**. The neighbouring *Top Complex Scopes* table is ranked by McCabe, where a flat 200-line function never surfaces, so length gets its own ranking.
- **Critical tier** (`function_sloc_critical_threshold`, default 100): `pyscn check` reports these as issues (`file:line:col: name is too long (N SLOC > M)`) and counts them toward its exit code, alongside `--max-complexity` violations. A single function can trip both gates; they are separate issues.

Configuring one tier moves the other with it, at the 2x ratio of the defaults: `function_sloc_warn_threshold = 150` alone yields a critical tier of 300, and `function_sloc_critical_threshold = 60` alone yields a warn tier of 30. Setting a single knob therefore cannot collide with the other tier's default. Setting both is taken verbatim, and an inverted pair (`critical <= warn`, which would make the warn tier unreachable) is rejected when the configuration or the request is validated.

Functions are subject to the report's `min_complexity` filter before the length check runs, so raising `min_complexity` above 1 can hide long functions with a low McCabe value.

## Risk Level Classification

Each function receives a risk level based on configurable thresholds (`internal/config/config.go`):

| Risk Level | Complexity Range (default) | Interpretation |
|---|---|---|
| **Low** | 1 -- 9 | Simple, well-structured function. Easy to understand and test. |
| **Medium** | 10 -- 19 | Moderately complex. Consider simplification but acceptable. |
| **High** | 20+ | Highly complex. Strong candidate for refactoring. |

These thresholds are derived from McCabe's original 1976 paper and align with widely accepted industry standards.

### Configuration

Thresholds are configurable via `.pyscn.toml` or `pyproject.toml`:

```toml
[complexity]
low_threshold = 9       # Upper bound for "low" risk (inclusive)
medium_threshold = 19   # Upper bound for "medium" risk (inclusive)
cognitive_complexity_threshold = 25 # High-risk cognitive complexity threshold
nesting_depth_threshold = 7         # High-risk nesting depth threshold
function_sloc_warn_threshold = 50      # Function length listed as long in the report
function_sloc_critical_threshold = 100 # Function length failing `pyscn check` (defaults to 2x the warn tier)
enabled = true          # Enable/disable complexity analysis
report_unchanged = true # Report functions with complexity 1
max_complexity = 0      # Maximum allowed complexity (0 = no limit)
```

The `AssessRiskLevel` method determines the category:

```go
func (c *ComplexityConfig) AssessRiskLevel(complexity, cognitiveComplexity, nestingDepth int) string {
    if cognitiveComplexity > c.CognitiveComplexityThreshold || nestingDepth > c.NestingDepthThreshold {
        return "high"
    }
    if complexity <= c.LowThreshold {
        return "low"
    } else if complexity <= c.MediumThreshold {
        return "medium"
    }
    return "high"
}
```

When `max_complexity` is set to a positive value, complexity checks fail for any analyzed module, function, or executable class suite that exceeds the limit. Presentation filters such as `min_complexity` and `report_unchanged` do not hide gate violations.

## Output

### ComplexityResult

Each analyzed scope produces a `ComplexityResult` (`internal/analyzer/complexity.go`) with:

| Field | Description |
|---|---|
| `Complexity` | McCabe cyclomatic complexity value |
| `Edges` | Number of edges in the CFG |
| `Nodes` | Number of non-entry/exit blocks in the CFG |
| `ConnectedComponents` | Always 1 (single execution scope) |
| `FunctionName` | Fully qualified scope name (historical field name) |
| `StartLine`, `StartCol`, `EndLine` | Source location |
| `NestingDepth` | Maximum nesting depth |
| `CognitiveComplexity` | SonarQube-style cognitive complexity |
| `IfStatements` | Count of `if` / `elif` syntax nodes |
| `LoopStatements` | Count of `for`, `async for`, and `while` syntax nodes |
| `ExceptionHandlers` | Count of `except` clauses |
| `SwitchCases` | Count of `match` cases |
| `SLOC` | Source lines of code within `StartLine`..`EndLine` |
| `RiskLevel` | `"low"`, `"medium"`, or `"high"` |

Scope ownership is canonical on the `ScopedCFG` that accompanies this result. The service projects that typed owner into `FunctionComplexity.ScopeKind`; `ComplexityResult` remains metric-only.

### Aggregate Metrics

Function aggregates retain their established contract: the module pseudo-record and function scopes determine `total_functions`, averages, minima, maxima, risk distribution, module rollups, and directory rollups. Executable class suites are published in a separate `class_scopes` collection with their own count and hotspot maxima.

- Total function population (including the module pseudo-record)
- Function average, minimum, and maximum complexity
- Function risk distribution
- Class-scope count and maximum cyclomatic, cognitive, and nesting values

### Report Formats

The `ComplexityAnalyzer` (`internal/analyzer/complexity_analyzer.go`) coordinates analysis and delegates formatting to `reporter.ComplexityReporter`, which supports JSON, YAML, CSV, and HTML output. HTML reports include interactive visualizations.

## Performance Considerations

- **Per-scope CFGs**: Each function, method, and executable class suite gets its own CFG built by an independent `CFGBuilder`, avoiding interference with the parent scope.
- **Shared graph kernel**: `polyscan/core/cfg` performs structural reachability and edge accounting with visited sets that prevent loops on back-edges.
- **Parallel file analysis**: Multiple files are analyzed concurrently (default: 4 goroutines), with each file independently parsed, CFG-built, and scored.
- **Filtering**: presentation filters are applied independently to function and class-scope collections. Complete pre-filter populations remain available for summaries and gates.

## Related Metrics

Alongside the McCabe count, pyscn computes two more measurements per analyzed file. They share the complexity output pipeline but use independent algorithms:

- **Cognitive Complexity** (`internal/analyzer/cognitive_complexity.go`). SonarQube-style metric that increments per branch, applies an additional `+nestingLevel` penalty for nested branches, and counts boolean operator runs as a single increment. It walks the owned AST scope directly and stops at nested function/class boundaries. Surfaces as `CognitiveComplexity` per scope in the JSON output and on the HTML complexity tab.
- **Nesting Depth** (`internal/analyzer/nesting_depth.go`). Maximum depth of nested branch, loop, exception, context-manager, lambda, and comprehension constructs within the owned scope. Nested functions and classes are separate owners and do not inflate their parent. Surfaces as `NestingDepth` per scope in reports.
- **Raw code metrics** (`internal/analyzer/raw_metrics.go`). Per-file line accounting: SLOC, LLOC, comment lines, docstring lines, blank lines, total lines, and comment ratio. Produced without AST parsing — a small state machine over source lines that tracks docstrings and multiline strings. Aggregates are exposed in the `raw_metrics` / `raw_metrics_summary` JSON fields.

Cognitive complexity and nesting depth participate in risk classification. A scope is high risk if either value exceeds its configured threshold, even when McCabe complexity is low. The `complexity.max_complexity` gate remains a McCabe-only limit.

## Integration with Health Score

The overall project health score (`docs/ANALYZE_SCORING.md`) retains its established function-average inputs:

```
penalty = max(
  linear(avg_complexity, start=2, max=15),
  linear(avg_cognitive_complexity, start=15, max=25),
  linear(avg_nesting_depth, start=3, max=7),
)
```

Class-scope maxima and high-risk counts are reported as separate metrics for hotspot discovery. They do not change the health score until a separately calibrated scoring policy is defined.
