package parser

import (
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// The tree-sitter Python grammar still accepts a number of legacy Python 2
// constructs, so a file using them parses into a clean tree with no ERROR or
// MISSING node. Relying on tree-sitter alone therefore lets a file CPython
// refuses to compile be analyzed as if it were valid, and reported as healthy.
//
// pyscn has no target Python version, so these checks only reject constructs
// that every Python 3 release rejects. Anything a current release accepts is
// left alone, because flagging valid code as broken is the worse failure. In
// particular `except A, B:` is deliberately NOT rejected: PEP 758 made the
// unparenthesized exception list valid in Python 3.14, and only the `as` form
// (`except A, B as e:`) remains a syntax error everywhere.

// invalidInPython3 reports why every Python 3 release rejects the construct at
// tsNode, or an empty string when the node is accepted.
func invalidInPython3(tsNode *sitter.Node, source []byte) string {
	switch tsNode.Type() {
	case "print_statement":
		// `print >>f, x` is the Python 2 redirect form, but Python 3 still
		// parses it as `print >> f` followed by a tuple, so it stays valid.
		if firstChildOfType(tsNode, "chevron") != nil {
			return ""
		}
		return "the print statement (Python 3 requires print(...))"
	case "exec_statement":
		return "the exec statement (Python 3 requires exec(...))"
	case "<>":
		return "the <> operator (Python 3 requires !=)"
	case "except_clause", "except_group_clause":
		// An unparenthesized exception list is allowed since PEP 758, but never
		// together with `as`, which the grammar nests as an as_pattern.
		if firstChildOfType(tsNode, ",") != nil && firstChildOfType(tsNode, "as_pattern") != nil {
			return "an unparenthesized exception list bound with `as` (multiple exception types must be parenthesized when using `as`)"
		}
		return invalidExceptHeader(tsNode)
	case "raise_statement":
		// `raise E, v` / `raise E, v, tb`. A valid Python 3 raise carries a
		// single expression, optionally followed by `from`.
		if firstChildOfType(tsNode, "expression_list") != nil {
			return "raise with a comma-separated argument list (Python 3 requires raise Exc(msg))"
		}
	case "string":
		if start := tsNode.Child(0); start != nil && start.Content(source) == "`" {
			return "backtick repr (Python 3 requires repr(...))"
		}
	case "tuple_pattern":
		// `def f((a, b))` / `lambda (x, y): ...`, removed by PEP 3113. The same
		// node is legal as a for target, an assignment target or a nested
		// pattern, so only a parameter position is a syntax error.
		if isParameterPosition(tsNode.Parent()) {
			return "tuple parameter unpacking (removed in Python 3 by PEP 3113)"
		}
	case "integer":
		return invalidPython3Integer(tsNode.Content(source))
	case "ERROR":
		if isLazyKeyword(tsNode, source) {
			return invalidLazyImport(tsNode)
		}
	}
	return ""
}

// invalidPython3Integer reports why Python 3 rejects the integer literal text,
// or an empty string when the literal is accepted.
func invalidPython3Integer(text string) string {
	if strings.HasSuffix(text, "L") || strings.HasSuffix(text, "l") {
		return "an L-suffixed long literal (Python 3 has a single int type)"
	}
	if isLegacyOctal(text) {
		return "a bare leading-zero octal literal (Python 3 requires the 0o prefix)"
	}
	return ""
}

// isLegacyOctal reports whether text is a Python 2 octal literal such as 0777.
// Python 3 tolerates a leading zero only when every remaining digit is also zero
// (0, 00, 0_0); any other value needs the explicit 0o prefix.
func isLegacyOctal(text string) bool {
	if !strings.HasPrefix(text, "0") {
		return false
	}
	for _, r := range text[1:] {
		switch {
		case r == '0' || r == '_':
			continue
		case r >= '1' && r <= '9':
			return true
		default:
			// 0x/0b/0o prefixes and the j complex suffix are valid Python 3.
			return false
		}
	}
	return false
}

// isBracketlessExceptListError reports whether the ERROR node is part of a
// well-formed unparenthesized exception list with three or more types, such as
// `except A, B, C:`. The tree-sitter grammar only knows the two-item Python 2
// form, so it wraps the extra types (and any trailing comma) in ERROR nodes.
// PEP 758 made the list valid, so the node is accepted when the whole except
// header still reads as expressions separated by commas.
func isBracketlessExceptListError(errNode *sitter.Node) bool {
	parent := errNode.Parent()
	return parent != nil && (parent.Type() == "except_clause" || parent.Type() == "except_group_clause") && invalidExceptHeader(parent) == ""
}

// invalidExceptHeader reports why the header of the except_clause is not a
// valid Python 3 exception list, or an empty string when it is. Only clauses
// the grammar could not parse cleanly are checked; a clean clause is trusted.
// The tokens between `except` and `:` (with ERROR nodes flattened) must form
// `expr (',' expr)* [',']` with no `as`, mirroring PEP 758's grammar.
func invalidExceptHeader(clause *sitter.Node) string {
	if firstChildOfType(clause, "ERROR") == nil {
		return ""
	}
	if firstChildOfType(clause, "as_pattern") != nil {
		return "an unparenthesized exception list bound with `as` (multiple exception types must be parenthesized when using `as`)"
	}
	const malformed = "a malformed exception list"
	wantExpr := true
	count := 0
	for _, tok := range exceptHeaderTokens(clause) {
		isComma := tok.Type() == ","
		if isComma == wantExpr {
			return malformed
		}
		if !isComma {
			if !tok.IsNamed() || tok.IsError() || tok.IsMissing() {
				return malformed
			}
			count++
		}
		wantExpr = isComma
	}
	if count == 0 {
		return malformed
	}
	return ""
}

// exceptHeaderTokens returns the nodes between `except` and `:` of the clause,
// with the children of ERROR nodes spliced in place of the node itself.
func exceptHeaderTokens(clause *sitter.Node) []*sitter.Node {
	var tokens []*sitter.Node
	childCount := int(clause.ChildCount())
	for i := 0; i < childCount; i++ {
		child := clause.Child(i)
		switch child.Type() {
		case "except", "except*":
			continue
		case ":":
			return tokens
		case "ERROR":
			errChildCount := int(child.ChildCount())
			for j := 0; j < errChildCount; j++ {
				tokens = append(tokens, child.Child(j))
			}
		default:
			tokens = append(tokens, child)
		}
	}
	return tokens
}

// isLazyKeyword reports whether the ERROR node is the soft keyword of a PEP 810
// lazy import (`lazy import a`, `lazy from a import b`). The tree-sitter grammar
// does not know the keyword, so it parses the import normally and leaves `lazy`
// in an ERROR node directly in front of it.
func isLazyKeyword(tsNode *sitter.Node, source []byte) bool {
	return tsNode.IsError() && tsNode.ChildCount() == 1 &&
		tsNode.Child(0).Type() == "identifier" && tsNode.Content(source) == "lazy" &&
		importAfterLazy(tsNode) != nil
}

// importAfterLazy returns the import statement directly after the ERROR node, or
// nil when something else follows. In front of the first statement of a block,
// the grammar places the ERROR node before the block instead of inside it.
func importAfterLazy(errNode *sitter.Node) *sitter.Node {
	next := errNode.NextSibling()
	for next != nil && next.Type() == "line_continuation" {
		next = next.NextSibling()
	}
	if next != nil && next.Type() == "block" {
		next = next.Child(0)
	}
	if next == nil {
		return nil
	}
	switch next.Type() {
	case "import_statement", "import_from_statement", "future_import_statement":
		return next
	}
	return nil
}

// lazyKeywordBefore returns the `lazy` keyword node of the import statement, or
// nil when the import is eager. It is the inverse of importAfterLazy.
func lazyKeywordBefore(importNode *sitter.Node, source []byte) *sitter.Node {
	prev := importNode.PrevSibling()
	if parent := importNode.Parent(); prev == nil && parent != nil && parent.Type() == "block" {
		prev = parent.PrevSibling()
	}
	for prev != nil && prev.Type() == "line_continuation" {
		prev = prev.PrevSibling()
	}
	if prev != nil && isLazyKeyword(prev, source) {
		return prev
	}
	return nil
}

// invalidLazyImport reports why Python rejects the lazy import introduced by the
// keyword node, or an empty string when it is accepted. PEP 810 allows the
// keyword only at module level, outside try statements.
func invalidLazyImport(keyword *sitter.Node) string {
	importNode := importAfterLazy(keyword)
	if importNode.Type() == "future_import_statement" {
		return "a lazy __future__ import"
	}
	if firstChildOfType(importNode, "wildcard_import") != nil {
		return "a lazy wildcard import"
	}
	for parent := keyword.Parent(); parent != nil; parent = parent.Parent() {
		switch parent.Type() {
		case "function_definition":
			return "a lazy import inside a function"
		case "class_definition":
			return "a lazy import inside a class"
		case "try_statement":
			return "a lazy import inside a try statement"
		}
	}
	return ""
}

// isParameterPosition reports whether tsNode is a function or lambda parameter
// list. A defaulted parameter (`def f((a, b)=(1, 2))`) nests the pattern one
// level deeper, and default_parameter only ever occurs inside such a list.
func isParameterPosition(tsNode *sitter.Node) bool {
	if tsNode == nil {
		return false
	}
	switch tsNode.Type() {
	case "parameters", "lambda_parameters", "default_parameter":
		return true
	}
	return false
}

// firstChildOfType returns the first direct child of tsNode with the given type,
// or nil when there is none.
func firstChildOfType(tsNode *sitter.Node, childType string) *sitter.Node {
	childCount := int(tsNode.ChildCount())
	for i := 0; i < childCount; i++ {
		if child := tsNode.Child(i); child != nil && child.Type() == childType {
			return child
		}
	}
	return nil
}
