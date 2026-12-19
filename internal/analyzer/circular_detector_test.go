package analyzer

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCircularDependencyDetectorReportsImportLocations(t *testing.T) {
	graph := dependencyGraphWithModules("pkg.a", "pkg.b")
	graph.AddDependency("pkg.a", "pkg.b", DependencyEdgeImport, &ImportInfo{Line: 3})
	graph.AddDependency("pkg.b", "pkg.a", DependencyEdgeImport, &ImportInfo{Line: 7})

	result := NewCircularDependencyDetector(graph).DetectCircularDependencies()

	require.Len(t, result.CircularDependencies, 1)
	assert.Equal(t, map[string]string{
		"pkg.a -> pkg.b": "/project/pkg.a.py:3",
		"pkg.b -> pkg.a": "/project/pkg.b.py:7",
	}, chainLocations(result.CircularDependencies[0]))
}

// A lazy import followed by a module-level import of the same module makes a
// load-time edge, so the cycle must point at the module-level import.
func TestCircularDependencyDetectorReportsModuleLevelImportOfPromotedEdge(t *testing.T) {
	graph := dependencyGraphWithModules("a", "b")
	graph.AddDependency("a", "b", DependencyEdgeImport, &ImportInfo{Line: 1})
	graph.AddDependency("b", "a", DependencyEdgeImport, &ImportInfo{Line: 4, IsLazy: true})
	graph.AddDependency("b", "a", DependencyEdgeImport, &ImportInfo{Line: 9})

	result := NewCircularDependencyDetector(graph).DetectCircularDependencies()

	require.Len(t, result.CircularDependencies, 1)
	assert.Equal(t, map[string]string{
		"a -> b": "/project/a.py:1",
		"b -> a": "/project/b.py:9",
	}, chainLocations(result.CircularDependencies[0]))
}

func chainLocations(cycle *CircularDependency) map[string]string {
	locations := make(map[string]string, len(cycle.Dependencies))
	for _, chain := range cycle.Dependencies {
		locations[chain.From+" -> "+chain.To] = fmt.Sprintf("%s:%d", chain.FilePath, chain.Line)
	}
	return locations
}
