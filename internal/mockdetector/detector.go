package mockdetector

import (
	"context"
	"fmt"
	"strings"

	"github.com/ludo-technologies/pyscn/domain"
	"github.com/ludo-technologies/pyscn/internal/parser"

	sitter "github.com/smacker/go-tree-sitter"
)

// Detector analyzes Python code for mock data patterns.
type Detector struct {
	parser     *parser.Parser
	heuristics *Heuristics
}

// NewDetector creates a new Detector instance.
func NewDetector(keywords, domains []string) *Detector {
	return &Detector{
		parser:     parser.New(),
		heuristics: NewHeuristics(keywords, domains),
	}
}

// DetectResult represents the result of detecting mock data in a file.
type DetectResult struct {
	FilePath string
	Findings []domain.MockDataFinding
}

// Detect analyzes Python source code for mock data patterns.
func (d *Detector) Detect(ctx context.Context, source []byte, filePath string) (*DetectResult, error) {
	result, err := d.parser.Parse(ctx, source)
	if err != nil {
		return nil, err
	}
	return d.DetectParsed(ctx, result.RootNode, source, filePath)
}

// DetectParsed analyzes source using a previously parsed tree.
func (d *Detector) DetectParsed(ctx context.Context, root *sitter.Node, source []byte, filePath string) (*DetectResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("mock detection cancelled: %w", err)
	}
	if root == nil {
		return nil, fmt.Errorf("parsed root is required")
	}
	findings := d.analyzeTree(root, source)

	return &DetectResult{
		FilePath: filePath,
		Findings: findings,
	}, nil
}

// analyzeTree walks the AST and collects mock data findings.
func (d *Detector) analyzeTree(root *sitter.Node, source []byte) []domain.MockDataFinding {
	var findings []domain.MockDataFinding

	// Walk all nodes in the tree
	_ = d.walkTree(root, func(node *sitter.Node) error {
		nodeType := node.Type()

		switch nodeType {
		case "string":
			finding := d.analyzeString(node, source)
			if finding != nil {
				findings = append(findings, *finding)
			}

		case "identifier":
			finding := d.analyzeIdentifier(node, source)
			if finding != nil {
				findings = append(findings, *finding)
			}

		case "comment":
			finding := d.analyzeComment(node, source)
			if finding != nil {
				findings = append(findings, *finding)
			}

		case "assignment":
			// Check for mock-related variable assignments
			finding := d.analyzeAssignment(node, source)
			if finding != nil {
				findings = append(findings, *finding)
			}
		}

		return nil
	})

	return deduplicateFindings(findings)
}

// deduplicateFindings removes duplicate findings for the same location,
// keeping only the one with the highest severity.
// This handles cases where the same code triggers multiple detection rules
// (e.g., assignment, identifier, and string detections for the same line).
func deduplicateFindings(findings []domain.MockDataFinding) []domain.MockDataFinding {
	if len(findings) == 0 {
		return findings
	}

	// Key: "line:column" -> Finding with highest severity
	seen := make(map[string]domain.MockDataFinding)
	order := make([]string, 0, len(findings)) // Preserve order

	for _, f := range findings {
		key := fmt.Sprintf("%d:%d", f.Location.StartLine, f.Location.StartColumn)
		if existing, ok := seen[key]; ok {
			// Keep the one with higher severity
			if f.Severity.Level() > existing.Severity.Level() {
				seen[key] = f
			}
		} else {
			seen[key] = f
			order = append(order, key)
		}
	}

	// Rebuild slice preserving original order
	result := make([]domain.MockDataFinding, 0, len(order))
	for _, key := range order {
		result = append(result, seen[key])
	}

	return result
}

// walkTree traverses the AST depth-first.
func (d *Detector) walkTree(node *sitter.Node, visitor func(*sitter.Node) error) error {
	if err := visitor(node); err != nil {
		return err
	}

	childCount := int(node.ChildCount())
	for i := 0; i < childCount; i++ {
		child := node.Child(i)
		if err := d.walkTree(child, visitor); err != nil {
			return err
		}
	}

	return nil
}

// analyzeString checks a string literal for mock data patterns.
func (d *Detector) analyzeString(node *sitter.Node, source []byte) *domain.MockDataFinding {
	content := node.Content(source)

	// Remove quotes from string content
	value := extractStringContent(content)
	if value == "" {
		return nil
	}

	matches := d.heuristics.CheckString(value)
	if len(matches) == 0 {
		return nil
	}

	// Return the highest severity match
	match := selectHighestSeverity(matches)

	return &domain.MockDataFinding{
		Location: domain.MockDataLocation{
			FilePath:    "",
			StartLine:   int(node.StartPoint().Row) + 1,
			EndLine:     int(node.EndPoint().Row) + 1,
			StartColumn: int(node.StartPoint().Column),
			EndColumn:   int(node.EndPoint().Column),
		},
		Value:       value,
		Type:        match.Type,
		Severity:    match.Severity,
		Description: match.Description,
		Rationale:   match.Rationale,
		Context:     content,
	}
}

// analyzeIdentifier checks an identifier for mock data patterns.
func (d *Detector) analyzeIdentifier(node *sitter.Node, source []byte) *domain.MockDataFinding {
	name := node.Content(source)

	matches := d.heuristics.CheckIdentifier(name)
	if len(matches) == 0 {
		return nil
	}

	match := matches[0]

	return &domain.MockDataFinding{
		Location: domain.MockDataLocation{
			FilePath:    "",
			StartLine:   int(node.StartPoint().Row) + 1,
			EndLine:     int(node.EndPoint().Row) + 1,
			StartColumn: int(node.StartPoint().Column),
			EndColumn:   int(node.EndPoint().Column),
		},
		Value:        name,
		Type:         match.Type,
		Severity:     match.Severity,
		Description:  match.Description,
		Rationale:    match.Rationale,
		VariableName: name,
	}
}

// analyzeComment checks a comment for placeholder markers.
func (d *Detector) analyzeComment(node *sitter.Node, source []byte) *domain.MockDataFinding {
	comment := node.Content(source)

	match := d.heuristics.CheckComment(comment)
	if match == nil {
		return nil
	}

	return &domain.MockDataFinding{
		Location: domain.MockDataLocation{
			FilePath:    "",
			StartLine:   int(node.StartPoint().Row) + 1,
			EndLine:     int(node.EndPoint().Row) + 1,
			StartColumn: int(node.StartPoint().Column),
			EndColumn:   int(node.EndPoint().Column),
		},
		Value:       comment,
		Type:        match.Type,
		Severity:    match.Severity,
		Description: match.Description,
		Rationale:   match.Rationale,
	}
}

// analyzeAssignment checks for mock-related variable assignments.
func (d *Detector) analyzeAssignment(node *sitter.Node, source []byte) *domain.MockDataFinding {
	// Check if this is an assignment with a mock-related name
	// and a string value that might contain mock data
	leftChild := node.ChildByFieldName("left")
	if leftChild == nil {
		return nil
	}

	// Get the variable name
	varName := leftChild.Content(source)

	// Check if the variable name suggests mock data
	identifierMatches := d.heuristics.CheckIdentifier(varName)
	if len(identifierMatches) == 0 {
		return nil
	}

	// Only flag assignments where both name and context suggest mock data
	rightChild := node.ChildByFieldName("right")
	if rightChild == nil {
		return nil
	}

	// Get the value being assigned
	value := rightChild.Content(source)

	// If the right side is a string, check it too
	if rightChild.Type() == "string" {
		stringContent := extractStringContent(value)
		stringMatches := d.heuristics.CheckString(stringContent)
		if len(stringMatches) > 0 {
			match := selectHighestSeverity(stringMatches)
			return &domain.MockDataFinding{
				Location: domain.MockDataLocation{
					FilePath:    "",
					StartLine:   int(node.StartPoint().Row) + 1,
					EndLine:     int(node.EndPoint().Row) + 1,
					StartColumn: int(node.StartPoint().Column),
					EndColumn:   int(node.EndPoint().Column),
				},
				Value:        value,
				Type:         match.Type,
				Severity:     match.Severity,
				Description:  "Mock data assignment detected",
				Rationale:    match.Rationale + " (assigned to mock variable: " + varName + ")",
				VariableName: varName,
			}
		}
	}

	return nil
}

// isValidStringPrefix reports whether prefix is a valid Python string or bytes literal prefix.
func isValidStringPrefix(prefix string) bool {
	switch strings.ToLower(prefix) {
	case "", "r", "u", "f", "b", "rf", "fr", "rb", "br":
		return true
	default:
		return false
	}
}

// extractStringContent removes Python string prefixes and quotes from a string literal.
func extractStringContent(s string) string {
	quoteIdx := strings.IndexAny(s, `"'`)
	if quoteIdx == -1 || !isValidStringPrefix(s[:quoteIdx]) {
		return s
	}

	quoted := s[quoteIdx:]
	if strings.HasPrefix(quoted, `"""`) || strings.HasPrefix(quoted, `'''`) {
		quote := quoted[:3]
		if len(quoted) >= 6 && strings.HasSuffix(quoted, quote) {
			return quoted[3 : len(quoted)-3]
		}
		return s
	}

	quote := quoted[0]
	if len(quoted) >= 2 && quoted[len(quoted)-1] == quote {
		return quoted[1 : len(quoted)-1]
	}

	return s
}

// selectHighestSeverity returns the match with the highest severity.
func selectHighestSeverity(matches []Match) Match {
	if len(matches) == 0 {
		return Match{}
	}

	highest := matches[0]
	for _, m := range matches[1:] {
		if m.Severity.Level() > highest.Severity.Level() {
			highest = m
		}
	}
	return highest
}
