package analyzer

import (
	"context"
	"testing"

	"github.com/ludo-technologies/pyscn/internal/parser"
)

func TestCalculateMaxNestingDepth_NilNode(t *testing.T) {
	result := CalculateMaxNestingDepth(nil)

	if result.MaxDepth != 0 {
		t.Errorf("Expected max depth 0 for nil node, got %d", result.MaxDepth)
	}
}

func TestCalculateMaxNestingDepth_SimpleFunction(t *testing.T) {
	// Create a simple function with no nesting
	funcNode := &parser.Node{
		Type: parser.NodeFunctionDef,
		Name: "simple_func",
		Location: parser.Location{
			StartLine: 1,
			EndLine:   3,
		},
		Body: []*parser.Node{
			{
				Type: parser.NodeReturn,
				Location: parser.Location{
					StartLine: 2,
				},
			},
		},
	}

	result := CalculateMaxNestingDepth(funcNode)

	if result.MaxDepth != 0 {
		t.Errorf("Expected max depth 0 for simple function, got %d", result.MaxDepth)
	}
	if result.FunctionName != "simple_func" {
		t.Errorf("Expected function name 'simple_func', got '%s'", result.FunctionName)
	}
}

func TestCalculateMaxNestingDepth_SingleIfStatement(t *testing.T) {
	// Create a function with a single if statement (depth 1)
	funcNode := &parser.Node{
		Type: parser.NodeFunctionDef,
		Name: "func_with_if",
		Location: parser.Location{
			StartLine: 1,
			EndLine:   5,
		},
		Body: []*parser.Node{
			{
				Type: parser.NodeIf,
				Location: parser.Location{
					StartLine: 2,
				},
				Body: []*parser.Node{
					{
						Type: parser.NodeReturn,
						Location: parser.Location{
							StartLine: 3,
						},
					},
				},
			},
		},
	}

	result := CalculateMaxNestingDepth(funcNode)

	if result.MaxDepth != 1 {
		t.Errorf("Expected max depth 1 for single if statement, got %d", result.MaxDepth)
	}
	if result.DeepestNestingLine != 2 {
		t.Errorf("Expected deepest nesting at line 2, got %d", result.DeepestNestingLine)
	}
}

func TestCalculateMaxNestingDepth_NestedIfStatements(t *testing.T) {
	// Create a function with nested if statements (depth 3)
	funcNode := &parser.Node{
		Type: parser.NodeFunctionDef,
		Name: "nested_ifs",
		Location: parser.Location{
			StartLine: 1,
			EndLine:   10,
		},
		Body: []*parser.Node{
			{
				Type: parser.NodeIf,
				Location: parser.Location{
					StartLine: 2,
				},
				Body: []*parser.Node{
					{
						Type: parser.NodeIf,
						Location: parser.Location{
							StartLine: 3,
						},
						Body: []*parser.Node{
							{
								Type: parser.NodeIf,
								Location: parser.Location{
									StartLine: 4,
								},
								Body: []*parser.Node{
									{
										Type: parser.NodeReturn,
										Location: parser.Location{
											StartLine: 5,
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	result := CalculateMaxNestingDepth(funcNode)

	if result.MaxDepth != 3 {
		t.Errorf("Expected max depth 3 for nested if statements, got %d", result.MaxDepth)
	}
	if result.DeepestNestingLine != 4 {
		t.Errorf("Expected deepest nesting at line 4, got %d", result.DeepestNestingLine)
	}
}

func TestCalculateMaxNestingDepth_ForAndWhileLoop(t *testing.T) {
	// Create a function with for loop nested inside while loop (depth 2)
	funcNode := &parser.Node{
		Type: parser.NodeFunctionDef,
		Name: "nested_loops",
		Location: parser.Location{
			StartLine: 1,
			EndLine:   8,
		},
		Body: []*parser.Node{
			{
				Type: parser.NodeWhile,
				Location: parser.Location{
					StartLine: 2,
				},
				Body: []*parser.Node{
					{
						Type: parser.NodeFor,
						Location: parser.Location{
							StartLine: 3,
						},
						Body: []*parser.Node{
							{
								Type: parser.NodePass,
								Location: parser.Location{
									StartLine: 4,
								},
							},
						},
					},
				},
			},
		},
	}

	result := CalculateMaxNestingDepth(funcNode)

	if result.MaxDepth != 2 {
		t.Errorf("Expected max depth 2 for nested loops, got %d", result.MaxDepth)
	}
}

func TestCalculateMaxNestingDepth_TryExcept(t *testing.T) {
	// Create a function with try-except (depth 1: the handler is an arm of the try)
	funcNode := &parser.Node{
		Type: parser.NodeFunctionDef,
		Name: "try_except_func",
		Location: parser.Location{
			StartLine: 1,
			EndLine:   8,
		},
		Body: []*parser.Node{
			{
				Type: parser.NodeTry,
				Location: parser.Location{
					StartLine: 2,
				},
				Body: []*parser.Node{
					{
						Type: parser.NodePass,
						Location: parser.Location{
							StartLine: 3,
						},
					},
				},
				Handlers: []*parser.Node{
					{
						Type: parser.NodeExceptHandler,
						Location: parser.Location{
							StartLine: 4,
						},
						Body: []*parser.Node{
							{
								Type: parser.NodePass,
								Location: parser.Location{
									StartLine: 5,
								},
							},
						},
					},
				},
			},
		},
	}

	result := CalculateMaxNestingDepth(funcNode)

	// The except handler is an arm of the try, not one more level.
	if result.MaxDepth != 1 {
		t.Errorf("Expected max depth 1 for try-except, got %d", result.MaxDepth)
	}
}

// Regression test for issue #891: code in an except block must sit at the same
// depth as code in the try, else and finally blocks of the same statement.
func TestCalculateMaxNestingDepth_TryArmsShareDepth(t *testing.T) {
	source := `def a_try_body(x):
    try:
        if x:
            x.go()
    except ValueError:
        pass


def b_except_body(x):
    try:
        x.go()
    except ValueError:
        if x:
            x.stop()


def c_else_body(x):
    try:
        x.go()
    except ValueError:
        pass
    else:
        if x:
            x.stop()


def d_finally_body(x):
    try:
        x.go()
    finally:
        if x:
            x.stop()
`

	p := parser.New()
	parseResult, err := p.Parse(context.Background(), []byte(source))
	if err != nil {
		t.Fatalf("Failed to parse source: %v", err)
	}

	wantDeepestLine := map[string]int{
		"a_try_body":     3,
		"b_except_body":  13,
		"c_else_body":    23,
		"d_finally_body": 31,
	}

	seen := 0
	for _, stmt := range parseResult.AST.Body {
		wantLine, ok := wantDeepestLine[stmt.Name]
		if stmt.Type != parser.NodeFunctionDef || !ok {
			continue
		}
		seen++

		result := CalculateMaxNestingDepth(stmt)
		if result.MaxDepth != 2 {
			t.Errorf("%s: expected max depth 2, got %d", stmt.Name, result.MaxDepth)
		}
		if result.DeepestNestingLine != wantLine {
			t.Errorf("%s: expected deepest nesting line %d, got %d", stmt.Name, wantLine, result.DeepestNestingLine)
		}
	}
	if seen != len(wantDeepestLine) {
		t.Fatalf("Expected %d functions in parsed AST, found %d", len(wantDeepestLine), seen)
	}
}

func TestCalculateMaxNestingDepth_WithStatement(t *testing.T) {
	// Create a function with nested with statements (depth 2)
	funcNode := &parser.Node{
		Type: parser.NodeFunctionDef,
		Name: "with_func",
		Location: parser.Location{
			StartLine: 1,
			EndLine:   6,
		},
		Body: []*parser.Node{
			{
				Type: parser.NodeWith,
				Location: parser.Location{
					StartLine: 2,
				},
				Body: []*parser.Node{
					{
						Type: parser.NodeWith,
						Location: parser.Location{
							StartLine: 3,
						},
						Body: []*parser.Node{
							{
								Type: parser.NodePass,
								Location: parser.Location{
									StartLine: 4,
								},
							},
						},
					},
				},
			},
		},
	}

	result := CalculateMaxNestingDepth(funcNode)

	if result.MaxDepth != 2 {
		t.Errorf("Expected max depth 2 for nested with statements, got %d", result.MaxDepth)
	}
}

func TestCalculateMaxNestingDepth_ComplexNesting(t *testing.T) {
	// Create a function with complex nesting: if > for > while > try (depth 4)
	funcNode := &parser.Node{
		Type: parser.NodeFunctionDef,
		Name: "complex_func",
		Location: parser.Location{
			StartLine: 1,
			EndLine:   15,
		},
		Body: []*parser.Node{
			{
				Type: parser.NodeIf,
				Location: parser.Location{
					StartLine: 2,
				},
				Body: []*parser.Node{
					{
						Type: parser.NodeFor,
						Location: parser.Location{
							StartLine: 3,
						},
						Body: []*parser.Node{
							{
								Type: parser.NodeWhile,
								Location: parser.Location{
									StartLine: 4,
								},
								Body: []*parser.Node{
									{
										Type: parser.NodeTry,
										Location: parser.Location{
											StartLine: 5,
										},
										Body: []*parser.Node{
											{
												Type: parser.NodePass,
												Location: parser.Location{
													StartLine: 6,
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	result := CalculateMaxNestingDepth(funcNode)

	if result.MaxDepth != 4 {
		t.Errorf("Expected max depth 4 for complex nesting, got %d", result.MaxDepth)
	}
}

func TestCalculateMaxNestingDepth_ListComprehension(t *testing.T) {
	// Create a function with list comprehension (depth 1)
	funcNode := &parser.Node{
		Type: parser.NodeFunctionDef,
		Name: "comprehension_func",
		Location: parser.Location{
			StartLine: 1,
			EndLine:   3,
		},
		Body: []*parser.Node{
			{
				Type: parser.NodeReturn,
				Location: parser.Location{
					StartLine: 2,
				},
				Children: []*parser.Node{
					{
						Type: parser.NodeListComp,
						Location: parser.Location{
							StartLine: 2,
						},
					},
				},
			},
		},
	}

	result := CalculateMaxNestingDepth(funcNode)

	if result.MaxDepth != 1 {
		t.Errorf("Expected max depth 1 for list comprehension, got %d", result.MaxDepth)
	}
}

func TestCalculateMaxNestingDepth_LambdaExpression(t *testing.T) {
	// Create a function with lambda expression (depth 1)
	funcNode := &parser.Node{
		Type: parser.NodeFunctionDef,
		Name: "lambda_func",
		Location: parser.Location{
			StartLine: 1,
			EndLine:   3,
		},
		Body: []*parser.Node{
			{
				Type: parser.NodeReturn,
				Location: parser.Location{
					StartLine: 2,
				},
				Children: []*parser.Node{
					{
						Type: parser.NodeLambda,
						Location: parser.Location{
							StartLine: 2,
						},
					},
				},
			},
		},
	}

	result := CalculateMaxNestingDepth(funcNode)

	if result.MaxDepth != 1 {
		t.Errorf("Expected max depth 1 for lambda expression, got %d", result.MaxDepth)
	}
}

func TestCalculateMaxNestingDepth_StopsAtNestedScopes(t *testing.T) {
	functionNode := &parser.Node{
		Type: parser.NodeFunctionDef,
		Name: "outer",
		Body: []*parser.Node{{
			Type: parser.NodeClassDef,
			Name: "Config",
			Body: []*parser.Node{{
				Type: parser.NodeIf,
				Body: []*parser.Node{{Type: parser.NodeWhile}},
			}},
		}},
	}

	result := CalculateMaxNestingDepth(functionNode)
	if result.MaxDepth != 0 {
		t.Fatalf("outer nesting depth = %d, want 0", result.MaxDepth)
	}
}

// Regression test for issue #728: a flat if/elif chain must not count each
// elif arm as one more nesting level. The AST builder chains elif arms through
// Orelse, so the arms are structurally nested even though the source is flat.
func TestCalculateMaxNestingDepth_ElifChainStaysFlat(t *testing.T) {
	source := `def dispatch(kind):
    if kind == "a":
        return 1
    elif kind == "b":
        return 2
    elif kind == "c":
        return 3
    elif kind == "d":
        return 4
    elif kind == "e":
        if kind:
            return 5
    else:
        return 6
    raise NotImplementedError
`

	p := parser.New()
	parseResult, err := p.Parse(context.Background(), []byte(source))
	if err != nil {
		t.Fatalf("Failed to parse source: %v", err)
	}

	var funcNode *parser.Node
	for _, stmt := range parseResult.AST.Body {
		if stmt.Type == parser.NodeFunctionDef && stmt.Name == "dispatch" {
			funcNode = stmt
		}
	}
	if funcNode == nil {
		t.Fatal("Function 'dispatch' not found in parsed AST")
	}

	result := CalculateMaxNestingDepth(funcNode)

	// The only real nesting is the if inside the last elif arm (depth 2).
	if result.MaxDepth != 2 {
		t.Errorf("Expected max depth 2 for flat elif chain with one nested if, got %d", result.MaxDepth)
	}
}

func TestCalculateMaxNestingDepth_MatchCase(t *testing.T) {
	source := `def flat_match(kind):
    match kind:
        case "a":
            return 1
        case "b" if kind:
            return 2
        case _:
            return 3


def nested_in_case(kind):
    match kind:
        case "a":
            return 1
        case "b":
            if kind:
                return 2
        case _:
            return 3
`

	p := parser.New()
	parseResult, err := p.Parse(context.Background(), []byte(source))
	if err != nil {
		t.Fatalf("Failed to parse source: %v", err)
	}

	want := map[string]struct {
		depth int
		line  int
	}{
		"flat_match":     {depth: 1, line: 2},
		"nested_in_case": {depth: 2, line: 16},
	}

	seen := 0
	for _, stmt := range parseResult.AST.Body {
		w, ok := want[stmt.Name]
		if stmt.Type != parser.NodeFunctionDef || !ok {
			continue
		}
		seen++

		result := CalculateMaxNestingDepth(stmt)
		if result.MaxDepth != w.depth {
			t.Errorf("%s: expected max depth %d, got %d", stmt.Name, w.depth, result.MaxDepth)
		}
		if result.DeepestNestingLine != w.line {
			t.Errorf("%s: expected deepest nesting line %d, got %d", stmt.Name, w.line, result.DeepestNestingLine)
		}
	}
	if seen != len(want) {
		t.Fatalf("Expected %d functions in parsed AST, found %d", len(want), seen)
	}
}

func TestIsNestingNode(t *testing.T) {
	tests := []struct {
		name     string
		nodeType parser.NodeType
		expected bool
	}{
		{"If statement", parser.NodeIf, true},
		{"For loop", parser.NodeFor, true},
		{"While loop", parser.NodeWhile, true},
		{"With statement", parser.NodeWith, true},
		{"Try statement", parser.NodeTry, true},
		{"Except handler", parser.NodeExceptHandler, false},
		{"Match statement", parser.NodeMatch, true},
		{"Match case", parser.NodeMatchCase, false},
		{"Lambda", parser.NodeLambda, true},
		{"List comprehension", parser.NodeListComp, true},
		{"Dict comprehension", parser.NodeDictComp, true},
		{"Nested function", parser.NodeFunctionDef, false},
		{"Nested class", parser.NodeClassDef, false},
		{"Async function", parser.NodeAsyncFunctionDef, false},
		{"Return statement", parser.NodeReturn, false},
		{"Pass statement", parser.NodePass, false},
		{"Assign statement", parser.NodeAssign, false},
		{"Else clause", parser.NodeElseClause, false},
		{"Elif clause", parser.NodeElifClause, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := &parser.Node{Type: tt.nodeType}
			result := isNestingNode(node)
			if result != tt.expected {
				t.Errorf("isNestingNode(%s) = %v, expected %v", tt.nodeType, result, tt.expected)
			}
		})
	}
}
