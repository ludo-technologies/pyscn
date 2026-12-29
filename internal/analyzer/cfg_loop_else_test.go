package analyzer

import (
	"context"
	"strings"
	"testing"

	"github.com/ludo-technologies/pyscn/internal/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildLoopElseCFGs(t *testing.T, code string) ControlFlowGraphs {
	t.Helper()
	parseResult, err := parser.New().Parse(context.Background(), []byte(code))
	require.NoError(t, err)
	cfgs, err := NewCFGBuilder().BuildAll(parseResult.AST)
	require.NoError(t, err)
	return cfgs
}

// The else clause of a loop used to be dropped from the CFG, so its decisions
// were not counted and the functions defined in it were not reported.
func TestLoopElseIsPartOfTheCFG(t *testing.T) {
	for _, header := range []string{
		"def f(xs, a, b):\n    for x in xs:",
		"def f(xs, a, b):\n    while xs:",
		"async def f(xs, a, b):\n    async for x in xs:",
	} {
		t.Run(header, func(t *testing.T) {
			cfgs := buildLoopElseCFGs(t, header+`
        print(xs)
    else:
        if a:
            print(a)
        if b:
            print(b)
        def nested():
            pass
`)
			cfg, ok := findCFG(cfgs, "f")
			require.True(t, ok, "expected CFG for f")
			assert.Equal(t, 4, CalculateComplexity(cfg).Complexity, "the loop, both ifs and the base of 1")

			_, ok = findCFG(cfgs, "f.nested")
			assert.True(t, ok, "expected CFG for the function defined in the else clause")
		})
	}
}

func TestDeadCodeAroundLoopElse(t *testing.T) {
	cases := []struct {
		name string
		code string
		want string
	}{
		{
			name: "after return in for else",
			code: `def f(xs):
    for x in xs:
        print(x)
    else:
        return 1
        print("dead")
`,
			want: "6-6",
		},
		{
			name: "after return in while else",
			code: `def f(xs):
    while xs:
        xs.pop()
    else:
        return 1
        print("dead")
`,
			want: "6-6",
		},
		{
			name: "break skips a returning else",
			code: `def f(xs):
    for x in xs:
        if x:
            break
    else:
        return None
    return x
`,
		},
		{
			name: "break skips a returning else inside try/finally",
			code: `def f(xs):
    try:
        for x in xs:
            if x:
                break
        else:
            return None
        return x
    finally:
        print("done")
`,
		},
		{
			name: "break through a finally in the loop and inside try/finally",
			code: `def f(xs):
    try:
        while xs:
            try:
                if xs.pop():
                    break
            finally:
                print("popped")
        else:
            return None
        return xs
    finally:
        print("done")
`,
		},
		{
			name: "break in else leaves the enclosing loop",
			code: `def f(rows):
    for row in rows:
        for cell in row:
            if cell:
                return cell
        else:
            break
        print("dead")
`,
			want: "8-8",
		},
		{
			name: "continue in else resumes the enclosing loop",
			code: `def f(rows):
    for row in rows:
        while row:
            if row.pop():
                return row
        else:
            continue
        print("dead")
`,
			want: "8-8",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, ok := findCFG(buildLoopElseCFGs(t, tc.code), "f")
			require.True(t, ok, "expected CFG for f")
			assert.Equal(t, tc.want, findingRanges(DetectInFunction(cfg).Findings))
		})
	}
}

// The finally of a try around the loop runs when the try is left, not on every
// break or continue of the loop.
func TestBreakAndContinueStayInsideSurroundingTry(t *testing.T) {
	cfg, ok := findCFG(buildLoopElseCFGs(t, `def f(xs):
    try:
        for x in xs:
            if x:
                continue
            break
    finally:
        print("done")
`), "f")
	require.True(t, ok, "expected CFG for f")

	targets := map[EdgeType]string{}
	for _, block := range cfg.Blocks {
		if strings.Contains(block.Label, LabelFinallyBlock) {
			continue
		}
		for _, edge := range block.Successors {
			targets[edge.Type] = edge.To.Label
		}
	}
	assert.Contains(t, targets[EdgeContinue], LabelLoopHeader)
	assert.Contains(t, targets[EdgeBreak], LabelLoopExit)
}
