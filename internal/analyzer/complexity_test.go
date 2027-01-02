package analyzer

import (
	"context"
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
	"github.com/ludo-technologies/pyscn/internal/config"
	"github.com/ludo-technologies/pyscn/internal/parser"
)

func TestComplexityResult(t *testing.T) {
	t.Run("String", func(t *testing.T) {
		result := &ComplexityResult{
			FunctionName: "test_function",
			Complexity:   5,
			RiskLevel:    "low",
		}

		expected := "Function: test_function, Complexity: 5, Risk: low"
		if result.String() != expected {
			t.Errorf("Expected %q, got %q", expected, result.String())
		}
	})
}

func TestCalculateComplexity(t *testing.T) {
	testCases := []struct {
		name               string
		setupCFG           func() *CFG
		expectedComplexity int
		expectedRiskLevel  string
		expectedNodes      int
		expectedEdges      int
	}{
		{
			name: "NilCFG",
			setupCFG: func() *CFG {
				return nil
			},
			expectedComplexity: 0,
			expectedRiskLevel:  "low",
			expectedNodes:      0,
			expectedEdges:      0,
		},
		{
			name: "SimpleCFG",
			setupCFG: func() *CFG {
				// Simple linear function: entry -> block -> exit
				cfg := NewCFG("simple_function")
				block := cfg.CreateBlock("main")
				cfg.ConnectBlocks(cfg.Entry, block, EdgeNormal)
				cfg.ConnectBlocks(block, cfg.Exit, EdgeNormal)
				return cfg
			},
			expectedComplexity: 1,
			expectedRiskLevel:  "low",
			expectedNodes:      1, // Only main block (entry/exit excluded)
			expectedEdges:      2, // entry->main, main->exit
		},
		{
			name: "IfStatementCFG",
			setupCFG: func() *CFG {
				// if x > 0: return True else: return False
				cfg := NewCFG("if_function")

				condBlock := cfg.CreateBlock("condition")
				thenBlock := cfg.CreateBlock("then")
				elseBlock := cfg.CreateBlock("else")

				cfg.ConnectBlocks(cfg.Entry, condBlock, EdgeNormal)
				cfg.ConnectBlocks(condBlock, thenBlock, EdgeCondTrue)
				cfg.ConnectBlocks(condBlock, elseBlock, EdgeCondFalse)
				cfg.ConnectBlocks(thenBlock, cfg.Exit, EdgeNormal)
				cfg.ConnectBlocks(elseBlock, cfg.Exit, EdgeNormal)

				return cfg
			},
			expectedComplexity: 2,
			expectedRiskLevel:  "low",
			expectedNodes:      3, // condition, then, else
			expectedEdges:      5, // entry->cond, cond->then, cond->else, then->exit, else->exit
		},
		{
			name: "NestedIfCFG",
			setupCFG: func() *CFG {
				// if x > 0: if y > 0: return 1 else: return 2 else: return 3
				cfg := NewCFG("nested_if_function")

				cond1 := cfg.CreateBlock("condition1")
				cond2 := cfg.CreateBlock("condition2")
				then1 := cfg.CreateBlock("then1")
				else1 := cfg.CreateBlock("else1")
				else2 := cfg.CreateBlock("else2")

				cfg.ConnectBlocks(cfg.Entry, cond1, EdgeNormal)
				cfg.ConnectBlocks(cond1, cond2, EdgeCondTrue)
				cfg.ConnectBlocks(cond1, else2, EdgeCondFalse)
				cfg.ConnectBlocks(cond2, then1, EdgeCondTrue)
				cfg.ConnectBlocks(cond2, else1, EdgeCondFalse)
				cfg.ConnectBlocks(then1, cfg.Exit, EdgeNormal)
				cfg.ConnectBlocks(else1, cfg.Exit, EdgeNormal)
				cfg.ConnectBlocks(else2, cfg.Exit, EdgeNormal)

				return cfg
			},
			expectedComplexity: 3,
			expectedRiskLevel:  "low",
			expectedNodes:      5, // cond1, cond2, then1, else1, else2
			expectedEdges:      8, // All the connections above
		},
		{
			name: "LoopCFG",
			setupCFG: func() *CFG {
				// while x > 0: x -= 1
				cfg := NewCFG("loop_function")

				loopHeader := cfg.CreateBlock("loop_header")
				loopBody := cfg.CreateBlock("loop_body")

				cfg.ConnectBlocks(cfg.Entry, loopHeader, EdgeNormal)
				cfg.ConnectBlocks(loopHeader, loopBody, EdgeCondTrue)
				cfg.ConnectBlocks(loopHeader, cfg.Exit, EdgeCondFalse)
				cfg.ConnectBlocks(loopBody, loopHeader, EdgeLoop)

				return cfg
			},
			expectedComplexity: 2,
			expectedRiskLevel:  "low",
			expectedNodes:      2, // loop_header, loop_body
			expectedEdges:      4, // entry->header, header->body, header->exit, body->header
		},
		{
			name: "ComplexCFG",
			setupCFG: func() *CFG {
				// Complex function with multiple decision points
				cfg := NewCFG("complex_function")

				blocks := make([]*BasicBlock, 10)
				for i := 0; i < 10; i++ {
					blocks[i] = cfg.CreateBlock("")
				}

				// Create a complex control flow with multiple paths
				cfg.ConnectBlocks(cfg.Entry, blocks[0], EdgeNormal)
				cfg.ConnectBlocks(blocks[0], blocks[1], EdgeCondTrue)
				cfg.ConnectBlocks(blocks[0], blocks[2], EdgeCondFalse)
				cfg.ConnectBlocks(blocks[1], blocks[3], EdgeCondTrue)
				cfg.ConnectBlocks(blocks[1], blocks[4], EdgeCondFalse)
				cfg.ConnectBlocks(blocks[2], blocks[5], EdgeNormal)
				cfg.ConnectBlocks(blocks[3], blocks[6], EdgeNormal)
				cfg.ConnectBlocks(blocks[4], blocks[7], EdgeLoop)
				cfg.ConnectBlocks(blocks[7], blocks[4], EdgeLoop)
				cfg.ConnectBlocks(blocks[4], blocks[8], EdgeCondFalse)
				cfg.ConnectBlocks(blocks[5], cfg.Exit, EdgeNormal)
				cfg.ConnectBlocks(blocks[6], cfg.Exit, EdgeNormal)
				cfg.ConnectBlocks(blocks[8], cfg.Exit, EdgeNormal)

				return cfg
			},
			expectedComplexity: 4, // Multiple decision points (3 conditional blocks + 1)
			expectedRiskLevel:  "low",
			expectedNodes:      9, // All blocks except entry/exit
			expectedEdges:      13,
		},
		{
			name: "HighComplexityCFG",
			setupCFG: func() *CFG {
				// Create a high complexity function (>20)
				cfg := NewCFG("high_complexity_function")

				// Create 25 decision points to exceed high threshold
				current := cfg.Entry
				for i := 0; i < 25; i++ {
					condBlock := cfg.CreateBlock("")
					thenBlock := cfg.CreateBlock("")
					elseBlock := cfg.CreateBlock("")

					cfg.ConnectBlocks(current, condBlock, EdgeNormal)
					cfg.ConnectBlocks(condBlock, thenBlock, EdgeCondTrue)
					cfg.ConnectBlocks(condBlock, elseBlock, EdgeCondFalse)
					cfg.ConnectBlocks(thenBlock, elseBlock, EdgeNormal)

					current = elseBlock
				}
				cfg.ConnectBlocks(current, cfg.Exit, EdgeNormal)

				return cfg
			},
			expectedComplexity: 26, // Should be > 20 for high risk
			expectedRiskLevel:  "high",
		},
		{
			name: "ElifChainCFG",
			setupCFG: func() *CFG {
				// if x == 1: ... elif x == 2: ... elif x == 3: ... else: ...
				cfg := NewCFG("elif_chain_function")

				cond1 := cfg.CreateBlock("cond1") // if x == 1
				cond2 := cfg.CreateBlock("cond2") // elif x == 2
				cond3 := cfg.CreateBlock("cond3") // elif x == 3
				then1 := cfg.CreateBlock("then1")
				then2 := cfg.CreateBlock("then2")
				then3 := cfg.CreateBlock("then3")
				else_block := cfg.CreateBlock("else")

				cfg.ConnectBlocks(cfg.Entry, cond1, EdgeNormal)
				cfg.ConnectBlocks(cond1, then1, EdgeCondTrue)
				cfg.ConnectBlocks(cond1, cond2, EdgeCondFalse)
				cfg.ConnectBlocks(cond2, then2, EdgeCondTrue)
				cfg.ConnectBlocks(cond2, cond3, EdgeCondFalse)
				cfg.ConnectBlocks(cond3, then3, EdgeCondTrue)
				cfg.ConnectBlocks(cond3, else_block, EdgeCondFalse)
				cfg.ConnectBlocks(then1, cfg.Exit, EdgeNormal)
				cfg.ConnectBlocks(then2, cfg.Exit, EdgeNormal)
				cfg.ConnectBlocks(then3, cfg.Exit, EdgeNormal)
				cfg.ConnectBlocks(else_block, cfg.Exit, EdgeNormal)

				return cfg
			},
			expectedComplexity: 4, // 3 decision points (cond1, cond2, cond3) + 1
			expectedRiskLevel:  "low",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.setupCFG()
			result := CalculateComplexity(cfg)

			if result.Complexity != tc.expectedComplexity {
				t.Errorf("Expected complexity %d, got %d", tc.expectedComplexity, result.Complexity)
			}

			if result.RiskLevel != tc.expectedRiskLevel {
				t.Errorf("Expected risk level %q, got %q", tc.expectedRiskLevel, result.RiskLevel)
			}

			if tc.expectedNodes > 0 && result.Nodes != tc.expectedNodes {
				t.Errorf("Expected %d nodes, got %d", tc.expectedNodes, result.Nodes)
			}

			if tc.expectedEdges > 0 && result.Edges != tc.expectedEdges {
				t.Errorf("Expected %d edges, got %d", tc.expectedEdges, result.Edges)
			}
		})
	}
}

// Regression test for issue #396: module-level CFGs (the synthetic __main__)
// must report a real source span instead of 0-0.
func TestCalculateComplexity_ModuleLevelHasRealLineRange(t *testing.T) {
	source := `import sys

count = 0
for arg in sys.argv[1:]:
    if arg.startswith("--"):
        count += 1
    else:
        count -= 1
print(count)
`

	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(source))
	if err != nil {
		t.Fatalf("Failed to parse source: %v", err)
	}

	cfgs, err := NewCFGBuilder().BuildAll(result.AST)
	if err != nil {
		t.Fatalf("Failed to build CFGs: %v", err)
	}

	mainCFG, ok := findCFG(cfgs, domain.ModuleFunctionName)
	if !ok {
		t.Fatalf("Expected %q CFG to be present", domain.ModuleFunctionName)
	}
	if sourceNode, ok := pythonNode(mainCFG.FunctionNode); !ok || sourceNode.Type != parser.NodeModule {
		t.Fatalf("Expected module source node to be set on the %q CFG", domain.ModuleFunctionName)
	}

	res := CalculateComplexity(mainCFG)
	if res.StartLine < 1 {
		t.Errorf("StartLine should be >= 1 for non-empty module, got %d", res.StartLine)
	}
	if res.EndLine < res.StartLine {
		t.Errorf("EndLine (%d) should be >= StartLine (%d)", res.EndLine, res.StartLine)
	}
}

// Regression test for issue #394: the user-facing name for module-scope code
// must be the Python-conventional "<module>" label, not the internal "__main__"
// sentinel that surfaces as a fictitious function in reports.
func TestCalculateComplexity_ModuleLevelName(t *testing.T) {
	source := `import os
for path in os.listdir("."):
    if path.endswith(".py"):
        print(path)
`

	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(source))
	if err != nil {
		t.Fatalf("Failed to parse source: %v", err)
	}

	cfgs, err := NewCFGBuilder().BuildAll(result.AST)
	if err != nil {
		t.Fatalf("Failed to build CFGs: %v", err)
	}

	if _, ok := findCFG(cfgs, "__main__"); ok {
		t.Errorf("Module CFG must not be keyed as %q (user-facing leak); expected %q", "__main__", domain.ModuleFunctionName)
	}
	mainCFG, ok := findCFG(cfgs, domain.ModuleFunctionName)
	if !ok {
		t.Fatalf("Expected module CFG keyed as %q", domain.ModuleFunctionName)
	}
	if mainCFG.Name != domain.ModuleFunctionName {
		t.Errorf("CFG.Name = %q, want %q", mainCFG.Name, domain.ModuleFunctionName)
	}

	res := CalculateComplexity(mainCFG)
	if res.FunctionName != domain.ModuleFunctionName {
		t.Errorf("ComplexityResult.FunctionName = %q, want %q", res.FunctionName, domain.ModuleFunctionName)
	}
}

func TestCalculateComplexity_ClassSuiteOwnsControlFlow(t *testing.T) {
	source := `
class Config:
    if sys.version_info >= (3, 11):
        BACKEND = "fast"
    elif sys.version_info >= (3, 9):
        BACKEND = "medium"
    else:
        BACKEND = "slow"

    for name in ("a", "b", "c"):
        locals()[name.upper()] = name
`

	ast := parseSource(t, source)
	cfgs, err := NewCFGBuilder().BuildAll(ast)
	if err != nil {
		t.Fatalf("Failed to build CFGs: %v", err)
	}

	moduleResult := CalculateComplexity(requireScopedCFG(t, cfgs, domain.AnalysisScopeModule, domain.ModuleFunctionName))
	if moduleResult.Complexity != 1 || moduleResult.CognitiveComplexity != 0 {
		t.Fatalf("module complexity = %d/%d, want 1/0", moduleResult.Complexity, moduleResult.CognitiveComplexity)
	}
	if moduleResult.IfStatements != 0 || moduleResult.LoopStatements != 0 || moduleResult.NestingDepth != 0 {
		t.Fatalf("module retained class-suite metrics: %+v", moduleResult)
	}

	classResult := CalculateComplexity(requireScopedCFG(t, cfgs, domain.AnalysisScopeClass, "Config"))
	if classResult.Complexity != 4 {
		t.Fatalf("class cyclomatic complexity = %d, want 4", classResult.Complexity)
	}
	if classResult.CognitiveComplexity != 4 {
		t.Fatalf("class cognitive complexity = %d, want 4", classResult.CognitiveComplexity)
	}
	if classResult.IfStatements != 2 || classResult.LoopStatements != 1 {
		t.Fatalf("class statement metrics = if:%d loop:%d, want 2/1", classResult.IfStatements, classResult.LoopStatements)
	}
	// The if/elif/else chain is flat, so the deepest nesting is 1 (issue #728).
	if classResult.NestingDepth != 1 {
		t.Fatalf("class nesting depth = %d, want 1", classResult.NestingDepth)
	}
}

func TestCalculateComplexity_NestedClassScopesDoNotLeak(t *testing.T) {
	source := `
class Event:
    class Meta:
        if enabled:
            indexes = ["created_at"]
        else:
            indexes = []
`

	ast := parseSource(t, source)
	cfgs, err := NewCFGBuilder().BuildAll(ast)
	if err != nil {
		t.Fatalf("Failed to build CFGs: %v", err)
	}

	event := CalculateComplexity(requireScopedCFG(t, cfgs, domain.AnalysisScopeClass, "Event"))
	if event.Complexity != 1 || event.CognitiveComplexity != 0 || event.NestingDepth != 0 {
		t.Fatalf("outer class retained nested Meta metrics: %+v", event)
	}

	meta := CalculateComplexity(requireScopedCFG(t, cfgs, domain.AnalysisScopeClass, "Event.Meta"))
	if meta.Complexity != 2 || meta.CognitiveComplexity != 2 || meta.IfStatements != 1 || meta.NestingDepth != 1 {
		t.Fatalf("Meta metrics = %+v, want cyclomatic=2 cognitive=2 if=1 nesting=1", meta)
	}
}

func TestCalculateComplexity_StatementMetricsUseASTCounts(t *testing.T) {
	source := `def debug_no_ifs():
    values = []
    for var in [1, 2, 3]:
        values.append(var)
    for factor in [1, 2, 3]:
        for var in [1, 2, 3]:
            values.append(var * factor)
    for factor in [1, 2, 3]:
        for var in [1, 2, 3]:
            values.append(factor - var)
    return values
`

	res := calculateFunctionComplexityForSource(t, source, "debug_no_ifs")

	if res.Complexity != 6 {
		t.Fatalf("Complexity = %d, want 6", res.Complexity)
	}
	if res.IfStatements != 0 {
		t.Fatalf("IfStatements = %d, want 0", res.IfStatements)
	}
	if res.LoopStatements != 5 {
		t.Fatalf("LoopStatements = %d, want 5", res.LoopStatements)
	}
	if res.ExceptionHandlers != 0 {
		t.Fatalf("ExceptionHandlers = %d, want 0", res.ExceptionHandlers)
	}
}

func TestCalculateComplexity_ExceptionHandlersUseClauses(t *testing.T) {
	source := `def handle(value):
    try:
        risky(value)
    except ValueError:
        if value == 1:
            return 1
        elif value == 2:
            return 2
        return 3
    except TypeError:
        for item in value:
            print(item)
    except Exception:
        return 4
    return 0
`

	res := calculateFunctionComplexityForSource(t, source, "handle")

	if res.ExceptionHandlers != 3 {
		t.Fatalf("ExceptionHandlers = %d, want 3", res.ExceptionHandlers)
	}
	if res.IfStatements != 2 {
		t.Fatalf("IfStatements = %d, want 2", res.IfStatements)
	}
	if res.LoopStatements != 1 {
		t.Fatalf("LoopStatements = %d, want 1", res.LoopStatements)
	}
	if res.Complexity != 7 {
		t.Fatalf("Complexity = %d, want 7", res.Complexity)
	}
}

func TestCalculateComplexity_ComputesCognitiveComplexityInAnalyzer(t *testing.T) {
	source := `def branch(value):
    if value:
        return 1
    return 0
`

	res := calculateFunctionComplexityForSource(t, source, "branch")

	if res.CognitiveComplexity != 1 {
		t.Fatalf("CognitiveComplexity = %d, want 1", res.CognitiveComplexity)
	}
}

func TestCalculateComplexity_CFGOnlyKeepsDecisionFallback(t *testing.T) {
	cfg := NewCFG("manual")
	cond := cfg.CreateBlock("condition")
	thenBlock := cfg.CreateBlock("then")
	elseBlock := cfg.CreateBlock("else")

	cfg.ConnectBlocks(cfg.Entry, cond, EdgeNormal)
	cfg.ConnectBlocks(cond, thenBlock, EdgeCondTrue)
	cfg.ConnectBlocks(cond, elseBlock, EdgeCondFalse)
	cfg.ConnectBlocks(thenBlock, cfg.Exit, EdgeNormal)
	cfg.ConnectBlocks(elseBlock, cfg.Exit, EdgeNormal)

	res := CalculateComplexity(cfg)

	if res.Complexity != 2 {
		t.Fatalf("Complexity = %d, want 2", res.Complexity)
	}
	if res.IfStatements != 1 {
		t.Fatalf("IfStatements = %d, want 1 for CFG-only fallback", res.IfStatements)
	}
}

func TestCalculateComplexity_MatchCasesReplaceSingleCFGDecision(t *testing.T) {
	source := `def handle(value):
    match value:
        case 0:
            return "zero"
        case 1:
            return "one"
        case _:
            return "other"
`

	res := calculateFunctionComplexityForSource(t, source, "handle")

	if res.SwitchCases != 3 {
		t.Fatalf("SwitchCases = %d, want 3", res.SwitchCases)
	}
	if res.IfStatements != 0 {
		t.Fatalf("IfStatements = %d, want 0", res.IfStatements)
	}
	if res.Complexity != 4 {
		t.Fatalf("Complexity = %d, want 4", res.Complexity)
	}
}

func TestCalculateComplexity_ComprehensionsCountWherePlaced(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   int
	}{
		{"no filter", "def f(xs):\n    return [x for x in xs]\n", 2},
		{"direct", "def f(xs):\n    return [x for x in xs if x]\n", 3},
		{"two filters direct", "def f(xs):\n    return [x for x in xs if a(x) if b(x)]\n", 4},
		{"three filters direct", "def f(xs):\n    return [x for x in xs if a if b if c]\n", 5},
		{"wrapped", "def f(xs):\n    return len([x for x in xs if x])\n", 3},
		{"two filters wrapped", "def f(xs):\n    return len([x for x in xs if a(x) if b(x)])\n", 4},
		{"argument", "def f(xs):\n    print({x for x in xs if x})\n", 3},
		{"generator argument", "def f(xs):\n    return any(x for x in xs if x)\n", 3},
		{"two filters generator argument", "def f(xs):\n    return any(x for x in xs if a(x) if b(x))\n", 4},
		{"loop iterable", "def f(xs):\n    for y in [x for x in xs if x]:\n        print(y)\n", 4},
		{"condition", "def f(xs):\n    if [x for x in xs if x]:\n        return 1\n    return 0\n", 4},
		{"nested", "def f(rows):\n    return [[c for c in r if c] for r in rows]\n", 4},
		{"multiple for clauses", "def f(rows):\n    return {c: r for r in rows for c in r if c}\n", 4},
		{"multiple for clauses with multiple filters", "def f(rows):\n    return [y for r in rows if r if len(r) > 0 for y in r if y if y > 0]\n", 7},
		{"ternary in first filter", "def f(xs):\n    return [x for x in xs if (a if x else b) if c(x)]\n", 5},
		{"nested comprehension in first filter", "def f(rows):\n    return [r for r in rows if any(c for c in r if c) if len(r) > 1]\n", 6},
		{"lambda body", "def f(xs):\n    g = lambda: [x for x in xs if x]\n    return g\n", 3},
		{"yield from", "def f(xs):\n    yield from [x for x in xs if x]\n", 3},
		{"explicit loop", "def f(xs):\n    out = []\n    for x in xs:\n        if x:\n            out.append(x)\n    return out\n", 3},
		{"explicit loop two filters", "def f(xs):\n    out = []\n    for x in xs:\n        if a(x):\n            if b(x):\n                out.append(x)\n    return out\n", 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := calculateFunctionComplexityForSource(t, tt.source, "f")
			if res.Complexity != tt.want {
				t.Fatalf("Complexity = %d, want %d", res.Complexity, tt.want)
			}
		})
	}
}

func TestCalculateComplexity_ConditionalExpressionsCountWherePlaced(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   int
	}{
		{"if statement", "def f(v):\n    if v:\n        return 1\n    return 2\n", 2},
		{"return value", "def f(v):\n    return 1 if v else 2\n", 2},
		{"assignment", "def f(v):\n    x = 1 if v else 2\n    return x\n", 2},
		{"yield from", "def f(v):\n    yield from [1] if v else [2]\n", 2},
		{"call arguments", "def f(a, b, c):\n    print(1 if a else 2, 3 if b else 4, 5 if c else 6)\n", 4},
		{"dict spread", "def f(v):\n    return {**({'k': 1} if v else {})}\n", 2},
		{"second index", "def f(m, v):\n    return m[0, 1 if v else 2]\n", 2},
		{"second match subject", "def f(a, v):\n    match a, 1 if v else 2:\n        case x:\n            return x\n", 3},
		{"nested", "def f(a, b):\n    return (1 if b else 2) if a else 3\n", 3},
		{"condition", "def f(a, b):\n    if (1 if a else b):\n        return 1\n    return 0\n", 3},
		{"comprehension element", "def f(xs):\n    return [1 if x else 0 for x in xs]\n", 3},
		{"lambda body", "def f(v):\n    g = lambda y: 1 if y else 2\n    return g(v)\n", 2},
		{"nested function", "def f(v):\n    def g(y):\n        return 1 if y else 2\n    return g(v)\n", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := calculateFunctionComplexityForSource(t, tt.source, "f")
			if res.Complexity != tt.want {
				t.Fatalf("Complexity = %d, want %d", res.Complexity, tt.want)
			}
		})
	}
}

func calculateFunctionComplexityForSource(t *testing.T, source, functionName string) *ComplexityResult {
	t.Helper()

	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(source))
	if err != nil {
		t.Fatalf("Failed to parse source: %v", err)
	}

	cfgs, err := NewCFGBuilder().BuildAll(result.AST)
	if err != nil {
		t.Fatalf("Failed to build CFGs: %v", err)
	}

	cfg, ok := findCFG(cfgs, functionName)
	if !ok {
		t.Fatalf("Expected CFG for %q", functionName)
	}

	return CalculateComplexity(cfg)
}

func TestAssessRiskLevel(t *testing.T) {
	// Test using config.ComplexityConfig.AssessRiskLevel instead of deprecated function
	defaultConfig := config.DefaultConfig()

	testCases := []struct {
		complexity int
		expected   string
	}{
		{1, "low"},
		{5, "low"},
		{9, "low"},
		{10, "medium"},
		{15, "medium"},
		{19, "medium"},
		{20, "high"},
		{25, "high"},
		{100, "high"},
	}

	for _, tc := range testCases {
		t.Run("", func(t *testing.T) {
			result := defaultConfig.Complexity.AssessRiskLevel(tc.complexity, 0, 0)
			if result != tc.expected {
				t.Errorf("For complexity %d, expected %q, got %q", tc.complexity, tc.expected, result)
			}
		})
	}
}

func TestCalculateFileComplexity(t *testing.T) {
	t.Run("EmptySlice", func(t *testing.T) {
		results := CalculateFileComplexity([]*CFG{})
		if len(results) != 0 {
			t.Errorf("Expected empty results, got %d", len(results))
		}
	})

	t.Run("MultipleCFGs", func(t *testing.T) {
		cfg1 := NewCFG("function1")
		block1 := cfg1.CreateBlock("main")
		cfg1.ConnectBlocks(cfg1.Entry, block1, EdgeNormal)
		cfg1.ConnectBlocks(block1, cfg1.Exit, EdgeNormal)

		cfg2 := NewCFG("function2")
		cond := cfg2.CreateBlock("condition")
		then := cfg2.CreateBlock("then")
		cfg2.ConnectBlocks(cfg2.Entry, cond, EdgeNormal)
		cfg2.ConnectBlocks(cond, then, EdgeCondTrue)
		cfg2.ConnectBlocks(cond, cfg2.Exit, EdgeCondFalse)
		cfg2.ConnectBlocks(then, cfg2.Exit, EdgeNormal)

		cfgs := []*CFG{cfg1, cfg2, nil} // Include nil to test filtering
		results := CalculateFileComplexity(cfgs)

		if len(results) != 2 {
			t.Errorf("Expected 2 results, got %d", len(results))
		}

		if results[0].Complexity != 1 {
			t.Errorf("Expected complexity 1 for first function, got %d", results[0].Complexity)
		}

		if results[1].Complexity != 2 {
			t.Errorf("Expected complexity 2 for second function, got %d", results[1].Complexity)
		}
	})
}

func TestCalculateAggregateComplexity(t *testing.T) {
	t.Run("EmptyResults", func(t *testing.T) {
		agg := CalculateAggregateComplexity([]*ComplexityResult{})
		if agg.TotalFunctions != 0 {
			t.Errorf("Expected 0 total functions, got %d", agg.TotalFunctions)
		}
	})

	t.Run("MultipleResults", func(t *testing.T) {
		results := []*ComplexityResult{
			{Complexity: 1, RiskLevel: "low"},
			{Complexity: 5, RiskLevel: "low"},
			{Complexity: 15, RiskLevel: "medium"},
			{Complexity: 25, RiskLevel: "high"},
		}

		agg := CalculateAggregateComplexity(results)

		if agg.TotalFunctions != 4 {
			t.Errorf("Expected 4 total functions, got %d", agg.TotalFunctions)
		}

		expectedAverage := 11.5 // (1+5+15+25)/4
		if agg.AverageComplexity != expectedAverage {
			t.Errorf("Expected average complexity %.1f, got %.1f", expectedAverage, agg.AverageComplexity)
		}

		if agg.MinComplexity != 1 {
			t.Errorf("Expected min complexity 1, got %d", agg.MinComplexity)
		}

		if agg.MaxComplexity != 25 {
			t.Errorf("Expected max complexity 25, got %d", agg.MaxComplexity)
		}

		if agg.LowRiskCount != 2 {
			t.Errorf("Expected 2 low risk functions, got %d", agg.LowRiskCount)
		}

		if agg.MediumRiskCount != 1 {
			t.Errorf("Expected 1 medium risk function, got %d", agg.MediumRiskCount)
		}

		if agg.HighRiskCount != 1 {
			t.Errorf("Expected 1 high risk function, got %d", agg.HighRiskCount)
		}
	})
}

func TestCalculateComplexityWithConfig(t *testing.T) {
	// Create a test CFG
	cfg := NewCFG("test_function")
	condBlock := cfg.CreateBlock("condition")
	thenBlock := cfg.CreateBlock("then")
	elseBlock := cfg.CreateBlock("else")

	cfg.ConnectBlocks(cfg.Entry, condBlock, EdgeNormal)
	cfg.ConnectBlocks(condBlock, thenBlock, EdgeCondTrue)
	cfg.ConnectBlocks(condBlock, elseBlock, EdgeCondFalse)
	cfg.ConnectBlocks(thenBlock, cfg.Exit, EdgeNormal)
	cfg.ConnectBlocks(elseBlock, cfg.Exit, EdgeNormal)

	t.Run("CustomThresholds", func(t *testing.T) {
		// Create custom config with different thresholds
		customConfig := &config.ComplexityConfig{
			LowThreshold:    3,
			MediumThreshold: 10,
			Enabled:         true,
		}

		result := CalculateComplexityWithConfig(cfg, customConfig)

		if result.Complexity != 2 {
			t.Errorf("Expected complexity 2, got %d", result.Complexity)
		}

		// With custom thresholds, complexity 2 should be low risk
		if result.RiskLevel != "low" {
			t.Errorf("Expected low risk with custom thresholds, got %s", result.RiskLevel)
		}
	})

	t.Run("DefaultConfig", func(t *testing.T) {
		// Test that CalculateComplexity uses default config
		result1 := CalculateComplexity(cfg)

		defaultConfig := config.DefaultConfig()
		result2 := CalculateComplexityWithConfig(cfg, &defaultConfig.Complexity)

		if result1.Complexity != result2.Complexity {
			t.Errorf("Default and explicit config should give same complexity: %d vs %d",
				result1.Complexity, result2.Complexity)
		}

		if result1.RiskLevel != result2.RiskLevel {
			t.Errorf("Default and explicit config should give same risk level: %s vs %s",
				result1.RiskLevel, result2.RiskLevel)
		}
	})
}

func TestCalculateFileComplexityWithConfig(t *testing.T) {
	// Create test CFGs
	cfg1 := NewCFG("function1")
	block1 := cfg1.CreateBlock("main")
	cfg1.ConnectBlocks(cfg1.Entry, block1, EdgeNormal)
	cfg1.ConnectBlocks(block1, cfg1.Exit, EdgeNormal)

	cfg2 := NewCFG("function2")
	condBlock := cfg2.CreateBlock("condition")
	thenBlock := cfg2.CreateBlock("then")
	cfg2.ConnectBlocks(cfg2.Entry, condBlock, EdgeNormal)
	cfg2.ConnectBlocks(condBlock, thenBlock, EdgeCondTrue)
	cfg2.ConnectBlocks(condBlock, cfg2.Exit, EdgeCondFalse)
	cfg2.ConnectBlocks(thenBlock, cfg2.Exit, EdgeNormal)

	cfgs := []*CFG{cfg1, cfg2}

	t.Run("FilterUnchanged", func(t *testing.T) {
		// Config that doesn't report unchanged (complexity 1) functions
		customConfig := &config.ComplexityConfig{
			LowThreshold:    9,
			MediumThreshold: 19,
			Enabled:         true,
			ReportUnchanged: false,
		}

		results := CalculateFileComplexityWithConfig(cfgs, customConfig)

		// Should only get function2 (complexity 2), not function1 (complexity 1)
		if len(results) != 1 {
			t.Errorf("Expected 1 result (filtered unchanged), got %d", len(results))
		}

		if results[0].FunctionName != "function2" {
			t.Errorf("Expected function2 in results, got %s", results[0].FunctionName)
		}
	})

	t.Run("IncludeUnchanged", func(t *testing.T) {
		// Config that reports unchanged functions
		customConfig := &config.ComplexityConfig{
			LowThreshold:    9,
			MediumThreshold: 19,
			Enabled:         true,
			ReportUnchanged: true,
		}

		results := CalculateFileComplexityWithConfig(cfgs, customConfig)

		// Should get both functions
		if len(results) != 2 {
			t.Errorf("Expected 2 results (include unchanged), got %d", len(results))
		}
	})

	t.Run("DisabledAnalysis", func(t *testing.T) {
		// Config with analysis disabled
		customConfig := &config.ComplexityConfig{
			Enabled: false,
		}

		results := CalculateFileComplexityWithConfig(cfgs, customConfig)

		// Should get no results when disabled
		if len(results) != 0 {
			t.Errorf("Expected 0 results (disabled), got %d", len(results))
		}
	})

	t.Run("BackwardCompatibility", func(t *testing.T) {
		// Test that old function works the same as new with default config
		results1 := CalculateFileComplexity(cfgs)

		defaultConfig := config.DefaultConfig()
		results2 := CalculateFileComplexityWithConfig(cfgs, &defaultConfig.Complexity)

		if len(results1) != len(results2) {
			t.Errorf("Backward compatibility broken: %d vs %d results",
				len(results1), len(results2))
		}

		for i := range results1 {
			if results1[i].Complexity != results2[i].Complexity {
				t.Errorf("Backward compatibility broken for complexity at index %d", i)
			}
		}
	})
}

func TestComplexityConfigIntegration(t *testing.T) {
	// Create a CFG with medium complexity
	cfg := NewCFG("medium_complexity_function")
	current := cfg.Entry

	// Create 5 decision points (complexity = 6)
	for i := 0; i < 5; i++ {
		condBlock := cfg.CreateBlock("condition")
		thenBlock := cfg.CreateBlock("then")
		elseBlock := cfg.CreateBlock("else")

		cfg.ConnectBlocks(current, condBlock, EdgeNormal)
		cfg.ConnectBlocks(condBlock, thenBlock, EdgeCondTrue)
		cfg.ConnectBlocks(condBlock, elseBlock, EdgeCondFalse)
		cfg.ConnectBlocks(thenBlock, elseBlock, EdgeNormal)

		current = elseBlock
	}
	cfg.ConnectBlocks(current, cfg.Exit, EdgeNormal)

	t.Run("CustomRiskThresholds", func(t *testing.T) {
		testCases := []struct {
			name            string
			lowThreshold    int
			mediumThreshold int
			expectedRisk    string
		}{
			{"VeryLowThresholds", 2, 4, "high"},
			{"LowThresholds", 5, 8, "medium"},
			{"HighThresholds", 10, 20, "low"},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				customConfig := &config.ComplexityConfig{
					LowThreshold:    tc.lowThreshold,
					MediumThreshold: tc.mediumThreshold,
					Enabled:         true,
				}

				result := CalculateComplexityWithConfig(cfg, customConfig)

				if result.RiskLevel != tc.expectedRisk {
					t.Errorf("With thresholds low=%d, medium=%d, expected risk %s, got %s",
						tc.lowThreshold, tc.mediumThreshold, tc.expectedRisk, result.RiskLevel)
				}
			})
		}
	})
}
