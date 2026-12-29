package parser

import (
	"context"
	"strings"
	"testing"
)

// collectImports returns every import node of the AST in source order.
func collectImports(ast *Node) []*Node {
	var imports []*Node
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeImport || n.Type == NodeImportFrom {
			imports = append(imports, n)
		}
		return true
	})
	return imports
}

// PEP 810 lazy imports are valid at module level since Python 3.15. The keyword
// must reach the AST as a flag on the import and leave no node of its own.
func TestParseLazyImports(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		wantLazy []bool
	}{
		{"import", "lazy import math\n", []bool{true}},
		{"from import", "lazy from math import sqrt\n", []bool{true}},
		{"relative parenthesized", "lazy from ..pkg import (a as b,\n    c)\n", []bool{true}},
		{"mixed with eager", "import a\nlazy import b, c as d\nfrom e import f\n", []bool{false, true, false}},
		{"same line", "lazy import a; import b; lazy from c import d\n", []bool{true, false, true}},
		{"line continuation", "lazy \\\n    import a\n", []bool{true}},
		{"start of a block", "if x:\n    lazy import a\n    import b\nelse:\n    lazy from c import d\n", []bool{true, false, true}},
		{"after a comment in a block", "if x:\n    # note\n    lazy import a\n", []bool{true}},
		{"one-line block", "if x: lazy import a\n", []bool{true}},
		{"continuation in a block", "if x:\n    lazy \\\n        import a\n", []bool{true}},
		{"with block", "with x:\n    lazy import a\n", []bool{true}},
		{"match case", "match x:\n    case 1:\n        lazy import a\n", []bool{true}},
		{"lazy as a name", "lazy = 1\nlazy(2)\nlazy.x\nlazy\nimport a\nlazy\nfrom b import c\n", []bool{false, false}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := New().Parse(context.Background(), []byte(tt.source))
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			imports := collectImports(result.AST)
			if len(imports) != len(tt.wantLazy) {
				t.Fatalf("got %d imports, want %d", len(imports), len(tt.wantLazy))
			}
			for i, imp := range imports {
				if imp.IsLazy != tt.wantLazy[i] {
					t.Errorf("import %d: IsLazy = %t, want %t", i, imp.IsLazy, tt.wantLazy[i])
				}
			}
			result.AST.Walk(func(n *Node) bool {
				if n.Type == "ERROR" {
					t.Errorf("the lazy keyword left an ERROR node at %+v", n.Location)
				}
				return true
			})
		})
	}
}

func TestParseLazyImportLocationStartsAtKeyword(t *testing.T) {
	result, err := New().Parse(context.Background(), []byte("if x:\n    lazy import a\n"))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	loc := collectImports(result.AST)[0].Location
	if loc.StartLine != 2 || loc.StartCol != 4 {
		t.Errorf("import starts at %d:%d, want 2:4", loc.StartLine, loc.StartCol)
	}
}

// CPython 3.15 raises a SyntaxError for each of these.
func TestParseRejectsInvalidLazyImports(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		wantErr string
	}{
		{"function", "def f():\n    lazy import a\n", "inside a function"},
		{"async function", "async def f():\n    lazy import a\n", "inside a function"},
		{"class", "class A:\n    lazy import a\n", "inside a class"},
		{"nested in a class", "class A:\n    if x:\n        lazy import a\n", "inside a class"},
		{"try body", "try:\n    lazy import a\nexcept E:\n    pass\n", "inside a try statement"},
		{"except body", "try:\n    pass\nexcept E:\n    lazy import a\n", "inside a try statement"},
		{"finally body", "try:\n    pass\nfinally:\n    lazy import a\n", "inside a try statement"},
		{"wildcard", "lazy from a import *\n", "wildcard"},
		{"future", "lazy from __future__ import annotations\n", "__future__"},
		{"doubled keyword", "lazy lazy import a\n", "syntax errors"},
		{"other word", "eager import a\n", "syntax errors"},
		{"keyword before a non-import", "lazy x = 1\n", "syntax errors"},
		{"import as an expression", "x = lazy import a\n", "syntax errors"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New().Parse(context.Background(), []byte(tt.source))
			if err == nil {
				t.Fatal("expected Parse to reject the source")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}
