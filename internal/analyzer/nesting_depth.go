package analyzer

import (
	"github.com/ludo-technologies/pyscn/internal/parser"
)

// NestingDepthResult holds maximum nesting depth and metadata for an execution scope.
type NestingDepthResult struct {
	// Maximum nesting depth found in the function
	MaxDepth int

	// Historical function/method metadata fields.
	FunctionName string
	StartLine    int
	EndLine      int

	// Location of deepest nesting (line number)
	DeepestNestingLine int
}

// CalculateMaxNestingDepth traverses one owned execution scope and tracks depth
// through its nested control structures.
func CalculateMaxNestingDepth(scopeNode *parser.Node) *NestingDepthResult {
	if scopeNode == nil {
		return &NestingDepthResult{
			MaxDepth: 0,
		}
	}

	result := &NestingDepthResult{
		FunctionName: scopeNode.Name,
		StartLine:    scopeNode.Location.StartLine,
		EndLine:      scopeNode.Location.EndLine,
		MaxDepth:     0,
	}

	// Traverse the body directly so the owning scope is not counted as nesting.
	for _, stmt := range scopeNode.Body {
		traverseForNesting(stmt, 0, result)
	}

	return result
}

// traverseForNesting recursively traverses the AST to find maximum nesting depth
func traverseForNesting(node *parser.Node, currentDepth int, result *NestingDepthResult) {
	if node == nil {
		return
	}
	if node.Type == parser.NodeFunctionDef || node.Type == parser.NodeAsyncFunctionDef || node.Type == parser.NodeClassDef {
		return
	}
	if node.Type == parser.NodeElifClause {
		// An elif clause sits at its enclosing if's depth, so its condition is
		// evaluated at currentDepth while its body and trailing else sit one
		// level deeper, matching the parent if.
		traverseForNesting(node.Test, currentDepth, result)
		for _, bodyNode := range node.Body {
			traverseForNesting(bodyNode, currentDepth+1, result)
		}
		for _, elseNode := range node.Orelse {
			if elseNode != nil && elseNode.Type == parser.NodeElifClause {
				traverseForNesting(elseNode, currentDepth, result)
			} else {
				traverseForNesting(elseNode, currentDepth+1, result)
			}
		}
		return
	}

	// Check if current node increases nesting level
	newDepth := currentDepth
	if isNestingNode(node) {
		newDepth = currentDepth + 1

		// Update max depth if this is deeper
		if newDepth > result.MaxDepth {
			result.MaxDepth = newDepth
			result.DeepestNestingLine = node.Location.StartLine
		}
	}

	for _, child := range parser.OrderedChildren(node, nil) {
		childDepth := newDepth
		if isHeaderChild(node, child) {
			childDepth = currentDepth
		}
		traverseForNesting(child, childDepth, result)
	}
}

// isHeaderChild reports whether child belongs to node's header (evaluated at
// currentDepth before entering node's body) or is a chained elif arm at the
// same nesting level as its parent if.
func isHeaderChild(node, child *parser.Node) bool {
	if child == node.Test || child == node.Iter {
		return true
	}
	if (node.Type == parser.NodeWith || node.Type == parser.NodeAsyncWith) && child.Type == parser.NodeWithItem {
		return true
	}
	return node.Type == parser.NodeIf && child.Type == parser.NodeElifClause
}

// isNestingNode determines if a node type increases nesting depth
func isNestingNode(node *parser.Node) bool {
	if node == nil {
		return false
	}

	switch node.Type {
	case parser.NodeIf, parser.NodeFor, parser.NodeAsyncFor, parser.NodeWhile, parser.NodeWith, parser.NodeAsyncWith, parser.NodeTry, parser.NodeMatch,
		parser.NodeLambda, parser.NodeListComp, parser.NodeSetComp, parser.NodeDictComp, parser.NodeGeneratorExp:
		// These nodes increase nesting depth
		return true
	case parser.NodeElifClause, parser.NodeElseClause:
		// elif/else arms don't add nesting; they're at the same level as the
		// parent if. The AST builder chains elif arms through Orelse, so
		// counting them would inflate depth by one per arm (issue #728).
		return false
	case parser.NodeExceptHandler:
		// An except handler is an arm of its try, at the same level as the
		// try, else and finally bodies. Counting it would put handler code
		// one level deeper than its siblings (issue #891).
		return false
	case parser.NodeMatchCase:
		// A case clause is an arm of its match statement, at the same level
		// as the match itself. Counting it would inflate every match by one
		// extra nesting level.
		return false
	default:
		return false
	}
}

// isComprehensionNode checks if a node is a comprehension type
func isComprehensionNode(node *parser.Node) bool {
	if node == nil {
		return false
	}

	switch node.Type {
	case parser.NodeListComp, parser.NodeSetComp, parser.NodeDictComp, parser.NodeGeneratorExp:
		return true
	default:
		return false
	}
}
