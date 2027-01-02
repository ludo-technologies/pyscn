package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ludo-technologies/pyscn/domain"
	"github.com/ludo-technologies/pyscn/internal/analyzer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnalyzeDependencies_CompletesBranchingGraphBeforeDeadline(t *testing.T) {
	const moduleCount = 44

	dir := t.TempDir()
	paths := make([]string, 0, moduleCount+1)
	initPath := filepath.Join(dir, "__init__.py")
	require.NoError(t, os.WriteFile(initPath, nil, 0o644))
	paths = append(paths, initPath)

	for index := 0; index < moduleCount; index++ {
		var source strings.Builder
		if index+1 < moduleCount {
			fmt.Fprintf(&source, "from . import m%d\n", index+1)
		}
		if index+2 < moduleCount {
			fmt.Fprintf(&source, "from . import m%d\n", index+2)
		}
		fmt.Fprintf(&source, "def f%d(): return %d\n", index, index)

		path := filepath.Join(dir, fmt.Sprintf("m%d.py", index))
		require.NoError(t, os.WriteFile(path, []byte(source.String()), 0o644))
		paths = append(paths, path)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	response, err := NewSystemAnalysisService().AnalyzeDependencies(ctx, domain.SystemAnalysisRequest{
		Paths:             paths,
		IncludeThirdParty: domain.BoolPtr(false),
	})
	require.NoError(t, err)
	require.NoError(t, ctx.Err(), "branching dependency analysis exceeded its deadline")
	assert.Equal(t, moduleCount-1, response.MaxDepth)
	require.NotEmpty(t, response.LongestChains)
	assert.Equal(t, moduleCount, response.LongestChains[0].Length)
}

func TestSystemAnalysisService_AnalyzeGraphDoesNotReadSourceFiles(t *testing.T) {
	graph := analyzer.NewDependencyGraph(t.TempDir())
	graph.AddModule("package.source", filepath.Join(graph.ProjectRoot, "missing", "source.py"))
	graph.AddModule("package.target", filepath.Join(graph.ProjectRoot, "missing", "target.py"))
	graph.AddDependency("package.source", "package.target", analyzer.DependencyEdgeImport, nil)

	response, err := NewSystemAnalysisService().AnalyzeGraph(context.Background(), &ProjectModuleGraph{graph: graph}, domain.SystemAnalysisRequest{
		AnalyzeDependencies: domain.BoolPtr(true),
		AnalyzeArchitecture: domain.BoolPtr(false),
	})
	require.NoError(t, err)
	require.NotNil(t, response.DependencyAnalysis)
	assert.Equal(t, 1, response.DependencyAnalysis.TotalDependencies)
}

func TestAnalyzeDependenciesReportsMainSequenceMetricsFromPythonProject(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"domain/core.py": `
class Entity:
    pass
`,
		"app/consumer.py": `
import domain.core
`,
		"app/other_consumer.py": `
import domain.core
`,
		"unused/contracts.py": `
from abc import ABC
import infra.db
import infra.cache

class Port(ABC):
    pass

class Gateway(ABC):
    pass
`,
		"infra/db.py": `
class Database:
    pass
`,
		"infra/cache.py": `
class Cache:
    pass
`,
		"balanced/client.py": `
import balanced.service
`,
		"balanced/service.py": `
from abc import ABC
import balanced.dep

class Port(ABC):
    pass

class Service:
    pass
`,
		"balanced/dep.py": `
class Dependency:
    pass
`,
	}

	var paths []string
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("failed to create directory for %s: %v", name, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("failed to write %s: %v", name, err)
		}
		paths = append(paths, path)
	}

	service := NewSystemAnalysisService()
	response, err := service.AnalyzeDependencies(context.Background(), domain.SystemAnalysisRequest{
		Paths:             paths,
		IncludeThirdParty: domain.BoolPtr(false),
	})
	require.NoError(t, err)
	require.NotNil(t, response.CouplingAnalysis)

	domainCore := moduleWithSuffix(t, response.ModuleMetrics, "domain.core")
	unusedContracts := moduleWithSuffix(t, response.ModuleMetrics, "unused.contracts")
	balancedService := moduleWithSuffix(t, response.ModuleMetrics, "balanced.service")

	assert.Contains(t, response.CouplingAnalysis.ZoneOfPain, domainCore)
	assert.Contains(t, response.CouplingAnalysis.ZoneOfUselessness, unusedContracts)
	assert.Contains(t, response.CouplingAnalysis.MainSequence, balancedService)

	assert.Equal(t, 2, response.ModuleMetrics[unusedContracts].ClassCount)
	assert.Equal(t, 2, response.ModuleMetrics[unusedContracts].AbstractClassCount)
	assert.InDelta(t, 1.0, response.ModuleMetrics[unusedContracts].Abstractness, 0.01)

	assert.Equal(t, 2, response.ModuleMetrics[balancedService].ClassCount)
	assert.Equal(t, 1, response.ModuleMetrics[balancedService].AbstractClassCount)
	assert.InDelta(t, 0.5, response.ModuleMetrics[balancedService].Abstractness, 0.01)
	assert.InDelta(t, 0.0, response.ModuleMetrics[balancedService].Distance, 0.01)
}

func TestSystemAnalysisReportsImportResolutionDiagnosticsAndRootWarnings(t *testing.T) {
	dir := t.TempDir()
	consumer := filepath.Join(dir, "pkg", "consumer.py")
	provider := filepath.Join(dir, "pkg", "provider.py")
	require.NoError(t, os.MkdirAll(filepath.Dir(consumer), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[project]\nname = \"root-diagnostics\"\n"), 0o644))
	require.NoError(t, os.WriteFile(consumer, []byte("from . import provider\nimport pkg.missing\n"), 0o644))
	require.NoError(t, os.WriteFile(provider, []byte("value = 1\n"), 0o644))

	service := NewSystemAnalysisService()
	response, err := service.Analyze(context.Background(), domain.SystemAnalysisRequest{
		Paths:             []string{consumer, provider},
		IncludeThirdParty: domain.BoolPtr(false),
	})
	require.NoError(t, err)
	require.NotNil(t, response.DependencyAnalysis)
	assert.Equal(t, 1, response.DependencyAnalysis.ResolvedImports)
	assert.Equal(t, 1, response.DependencyAnalysis.UnresolvedImports)
	assert.Equal(t, 1, response.Summary.ResolvedImports)
	assert.Equal(t, 1, response.Summary.UnresolvedImports)
	assert.Contains(t, strings.Join(response.Warnings, "\n"), "unresolved")
	assert.Contains(t, strings.Join(response.Warnings, "\n"), "project root")

	response, err = service.Analyze(context.Background(), domain.SystemAnalysisRequest{
		Paths:             []string{consumer, provider},
		ProjectRoot:       dir,
		IncludeThirdParty: domain.BoolPtr(false),
	})
	require.NoError(t, err)
	assert.NotContains(t, strings.Join(response.Warnings, "\n"), "inferred project root")
}

func TestSystemAnalysisRootWarningComparesAgainstWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	require.NoError(t, os.MkdirAll(srcDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte("[tool.pyscn]\n"), 0o644))
	consumer := filepath.Join(srcDir, "consumer.py")
	provider := filepath.Join(srcDir, "provider.py")
	require.NoError(t, os.WriteFile(consumer, []byte("from . import provider\n"), 0o644))
	require.NoError(t, os.WriteFile(provider, []byte("value = 1\n"), 0o644))

	t.Chdir(root)
	response, err := NewSystemAnalysisService().Analyze(context.Background(), domain.SystemAnalysisRequest{
		Paths:             []string{filepath.Join("src", "consumer.py"), filepath.Join("src", "provider.py")},
		IncludeThirdParty: domain.BoolPtr(false),
	})
	require.NoError(t, err)
	assert.NotContains(t, strings.Join(response.Warnings, "\n"), "inferred project root")
}

func TestAnalyzeBuildsEquivalentDependencyAndArchitectureResults(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"domain/core.py": `
class Entity:
    pass
`,
		"app/service.py": `
import domain.core
`,
		"infra/repo.py": `
import domain.core
`,
	}

	var paths []string
	for name, content := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
		paths = append(paths, path)
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[project]\nname = \"summary-test\"\n"), 0o644))

	rules := &domain.ArchitectureRules{
		Layers: []domain.Layer{
			{Name: "app", Packages: []string{"app"}},
			{Name: "domain", Packages: []string{"domain"}},
			{Name: "infra", Packages: []string{"infra"}},
		},
		Rules: []domain.LayerRule{
			{From: "infra", Deny: []string{"domain"}},
		},
	}
	req := domain.SystemAnalysisRequest{
		Paths:                  paths,
		AnalyzeDependencies:    domain.BoolPtr(true),
		AnalyzeArchitecture:    domain.BoolPtr(true),
		IncludeThirdParty:      domain.BoolPtr(false),
		ArchitectureRules:      rules,
		ValidateCohesion:       domain.BoolPtr(false),
		ValidateResponsibility: domain.BoolPtr(false),
	}

	service := NewSystemAnalysisService()
	combined, err := service.Analyze(context.Background(), req)
	require.NoError(t, err)
	separateDependencies, err := service.AnalyzeDependencies(context.Background(), req)
	require.NoError(t, err)
	separateArchitecture, err := service.AnalyzeArchitecture(context.Background(), req)
	require.NoError(t, err)

	require.NotNil(t, combined.DependencyAnalysis)
	require.NotNil(t, combined.ArchitectureAnalysis)
	assert.Equal(t, separateDependencies.TotalModules, combined.DependencyAnalysis.TotalModules)
	assert.Equal(t, separateDependencies.TotalDependencies, combined.DependencyAnalysis.TotalDependencies)
	assert.Equal(t, separateDependencies.MaxDepth, combined.DependencyAnalysis.MaxDepth)
	assert.Equal(t, separateArchitecture.TotalViolations, combined.ArchitectureAnalysis.TotalViolations)
	assert.Equal(t, separateArchitecture.ComplianceScore, combined.ArchitectureAnalysis.ComplianceScore)
	assert.Equal(t, combined.DependencyAnalysis.TotalModules, combined.Summary.TotalModules)
	assert.Equal(t, combined.DependencyAnalysis.TotalDependencies, combined.Summary.TotalDependencies)
	assert.Equal(t, 3, combined.Summary.TotalPackages)
	assert.Equal(t, dir, combined.Summary.ProjectRoot)
	assert.Equal(t, combined.ArchitectureAnalysis.TotalViolations, combined.Summary.ArchitectureViolations)
	assert.InDelta(t, combined.ArchitectureAnalysis.ComplianceScore*100, combined.Summary.ArchitectureScore, 0.01)
	assert.InDelta(t, combined.DependencyAnalysis.CouplingAnalysis.AverageCoupling, combined.Summary.AverageCoupling, 0.01)
	assert.InDelta(t, combined.DependencyAnalysis.CouplingAnalysis.AverageInstability, combined.Summary.AverageInstability, 0.01)
	assert.Greater(t, combined.Summary.OverallQualityScore, 0.0)
	assert.Greater(t, combined.Summary.MaintainabilityScore, 0.0)
	assert.Greater(t, combined.Summary.ModularityScore, 0.0)

	dependencyOnlyReq := req
	dependencyOnlyReq.AnalyzeArchitecture = domain.BoolPtr(false)
	dependencyOnly, err := service.Analyze(context.Background(), dependencyOnlyReq)
	require.NoError(t, err)
	require.NotNil(t, dependencyOnly.DependencyAnalysis)
	assert.Nil(t, dependencyOnly.ArchitectureAnalysis)
	assert.Equal(t, separateDependencies.TotalModules, dependencyOnly.DependencyAnalysis.TotalModules)

	architectureOnlyReq := req
	architectureOnlyReq.AnalyzeDependencies = domain.BoolPtr(false)
	architectureOnly, err := service.Analyze(context.Background(), architectureOnlyReq)
	require.NoError(t, err)
	assert.Nil(t, architectureOnly.DependencyAnalysis)
	require.NotNil(t, architectureOnly.ArchitectureAnalysis)
	assert.Equal(t, separateArchitecture.TotalViolations, architectureOnly.ArchitectureAnalysis.TotalViolations)
	assert.Equal(t, separateArchitecture.ComplianceScore, architectureOnly.ArchitectureAnalysis.ComplianceScore)
}

func TestSystemAnalysisHonorsCanceledContextBeforeGraphBuild(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	service := NewSystemAnalysisService()
	response, err := service.Analyze(ctx, domain.SystemAnalysisRequest{
		Paths:               []string{"missing.py"},
		AnalyzeDependencies: domain.BoolPtr(true),
		AnalyzeArchitecture: domain.BoolPtr(true),
	})
	require.Error(t, err)
	assert.Nil(t, response)
	assert.Contains(t, err.Error(), "module graph cancelled")
}

func TestAnalyzeArchitectureGraphBuildErrorUsesModuleGraphWording(t *testing.T) {
	service := NewSystemAnalysisService()
	_, err := service.AnalyzeArchitecture(context.Background(), domain.SystemAnalysisRequest{
		Paths: []string{"missing.txt"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to build module graph")
	assert.NotContains(t, err.Error(), "dependencies")
}

func TestAnalyzeArchitectureDoesNotReportStdlibShadowImport(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"pyproject.toml":      "[project]\nname = \"stdlib-shadow-repro\"\n",
		"src/mypkg/time.py":   `"""Project-local time picker module."""`,
		"src/mypkg/widget.py": "import time\n",
		"utils/serve.py":      "import time\nprint(time.time())\n",
	}

	var paths []string
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("failed to create directory for %s: %v", name, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("failed to write %s: %v", name, err)
		}
		if strings.HasSuffix(name, ".py") {
			paths = append(paths, path)
		}
	}

	service := NewSystemAnalysisService()
	response, err := service.AnalyzeArchitecture(context.Background(), domain.SystemAnalysisRequest{
		Paths:             paths,
		IncludeThirdParty: domain.BoolPtr(false),
		ArchitectureRules: &domain.ArchitectureRules{
			Layers: []domain.Layer{
				{Name: "tools", Packages: []string{"utils"}},
			},
			StrictMode: true,
		},
	})
	require.NoError(t, err)
	assert.Empty(t, response.Violations)
}

func moduleWithSuffix(t *testing.T, modules map[string]*domain.ModuleDependencyMetrics, suffix string) string {
	t.Helper()
	for module := range modules {
		if strings.HasSuffix(module, suffix) {
			return module
		}
	}
	t.Fatalf("expected module ending with %q in %v", suffix, modules)
	return ""
}

func TestExtractModuleMetrics(t *testing.T) {
	tests := []struct {
		name     string
		setup    func() (*SystemAnalysisServiceImpl, *analyzer.DependencyGraph)
		validate func(t *testing.T, result map[string]*domain.ModuleDependencyMetrics)
	}{
		{
			name: "extract_metrics_with_node_details",
			setup: func() (*SystemAnalysisServiceImpl, *analyzer.DependencyGraph) {
				service := &SystemAnalysisServiceImpl{}
				graph := analyzer.NewDependencyGraph("/test/project")

				// Add a module with full details
				module := graph.AddModule("test.module", "/test/project/test/module.py")
				module.Package = "test"
				module.LineCount = 150
				module.FunctionCount = 10
				module.ClassCount = 3
				module.AbstractClassCount = 1
				module.PublicNames = []string{"TestClass", "test_function", "CONSTANT"}

				// Add dependencies
				graph.AddModule("test.other", "/test/project/test/other.py")
				graph.AddDependency("test.module", "test.other", analyzer.DependencyEdgeImport, nil)

				return service, graph
			},
			validate: func(t *testing.T, result map[string]*domain.ModuleDependencyMetrics) {
				require.Contains(t, result, "test.module")
				metrics := result["test.module"]

				// Basic information
				assert.Equal(t, "test.module", metrics.ModuleName)
				assert.Equal(t, "/test/project/test/module.py", metrics.FilePath)
				assert.Equal(t, "test", metrics.Package)
				assert.False(t, metrics.IsPackage)

				// Size metrics from node
				assert.Equal(t, 150, metrics.LinesOfCode)
				assert.Equal(t, 10, metrics.FunctionCount)
				assert.Equal(t, 3, metrics.ClassCount)
				assert.Equal(t, 1, metrics.AbstractClassCount)
				assert.Equal(t, []string{"TestClass", "test_function", "CONSTANT"}, metrics.PublicInterface)

				// Dependencies
				assert.Contains(t, metrics.DirectDependencies, "test.other")
			},
		},
		{
			name: "extract_metrics_for_package_init",
			setup: func() (*SystemAnalysisServiceImpl, *analyzer.DependencyGraph) {
				service := &SystemAnalysisServiceImpl{}
				graph := analyzer.NewDependencyGraph("/test/project")

				// Add a package __init__.py
				module := graph.AddModule("mypackage", "/test/project/mypackage/__init__.py")
				module.Package = "mypackage"
				module.IsPackage = true
				module.LineCount = 50
				module.FunctionCount = 2
				module.ClassCount = 0
				module.PublicNames = []string{"initialize", "VERSION"}

				return service, graph
			},
			validate: func(t *testing.T, result map[string]*domain.ModuleDependencyMetrics) {
				require.Contains(t, result, "mypackage")
				metrics := result["mypackage"]

				assert.True(t, metrics.IsPackage)
				assert.Equal(t, "mypackage", metrics.Package)
				assert.Equal(t, 50, metrics.LinesOfCode)
				assert.Equal(t, 2, metrics.FunctionCount)
				assert.Equal(t, 0, metrics.ClassCount)
				assert.Equal(t, []string{"initialize", "VERSION"}, metrics.PublicInterface)
			},
		},
		{
			name: "extract_metrics_with_analyzer_metrics",
			setup: func() (*SystemAnalysisServiceImpl, *analyzer.DependencyGraph) {
				service := &SystemAnalysisServiceImpl{}
				graph := analyzer.NewDependencyGraph("/test/project")

				// Add module with both node data and analyzer metrics
				module := graph.AddModule("analyzed.module", "/test/project/analyzed/module.py")
				module.Package = "analyzed"
				module.LineCount = 200
				module.FunctionCount = 15
				module.ClassCount = 5
				module.AbstractClassCount = 2
				module.PublicNames = []string{"AnalyzedClass", "process", "validate"}
				module.InDegree = 3
				module.OutDegree = 2

				// Add analyzer metrics
				graph.ModuleMetrics = make(map[string]*analyzer.ModuleMetrics)
				graph.ModuleMetrics["analyzed.module"] = &analyzer.ModuleMetrics{
					AfferentCoupling:     3,
					EfferentCoupling:     2,
					Instability:          0.4,
					Abstractness:         0.3,
					Distance:             0.5, // Medium risk threshold
					LinesOfCode:          200,
					AbstractClassCount:   2,
					PublicInterface:      3,
					CyclomaticComplexity: 10,
				}

				return service, graph
			},
			validate: func(t *testing.T, result map[string]*domain.ModuleDependencyMetrics) {
				require.Contains(t, result, "analyzed.module")
				metrics := result["analyzed.module"]

				// Node data should still be populated
				assert.Equal(t, "analyzed", metrics.Package)
				assert.Equal(t, 200, metrics.LinesOfCode)
				assert.Equal(t, 15, metrics.FunctionCount)
				assert.Equal(t, 5, metrics.ClassCount)
				assert.Equal(t, 2, metrics.AbstractClassCount)
				assert.Equal(t, []string{"AnalyzedClass", "process", "validate"}, metrics.PublicInterface)

				// Analyzer metrics should be used
				assert.Equal(t, 3, metrics.AfferentCoupling)
				assert.Equal(t, 2, metrics.EfferentCoupling)
				assert.InDelta(t, 0.4, metrics.Instability, 0.01)
				assert.InDelta(t, 0.3, metrics.Abstractness, 0.01)
				assert.InDelta(t, 0.5, metrics.Distance, 0.01)
				assert.Equal(t, domain.RiskLevelMedium, metrics.RiskLevel) // Distance=0.5 triggers medium risk
			},
		},
		{
			name: "extract_metrics_with_high_risk",
			setup: func() (*SystemAnalysisServiceImpl, *analyzer.DependencyGraph) {
				service := &SystemAnalysisServiceImpl{}
				graph := analyzer.NewDependencyGraph("/test/project")

				module := graph.AddModule("risky.module", "/test/project/risky/module.py")
				module.Package = "risky"
				module.LineCount = 500
				module.FunctionCount = 30
				module.ClassCount = 10
				module.PublicNames = []string{}

				// Add high-risk analyzer metrics
				graph.ModuleMetrics = make(map[string]*analyzer.ModuleMetrics)
				graph.ModuleMetrics["risky.module"] = &analyzer.ModuleMetrics{
					AfferentCoupling: 3,
					Distance:         0.8, // High distance from main sequence
				}

				return service, graph
			},
			validate: func(t *testing.T, result map[string]*domain.ModuleDependencyMetrics) {
				require.Contains(t, result, "risky.module")
				metrics := result["risky.module"]

				assert.Equal(t, domain.RiskLevelHigh, metrics.RiskLevel)
				assert.Equal(t, 500, metrics.LinesOfCode)
				assert.Empty(t, metrics.PublicInterface)
			},
		},
		{
			name: "extract_metrics_fallback_without_analyzer_metrics",
			setup: func() (*SystemAnalysisServiceImpl, *analyzer.DependencyGraph) {
				service := &SystemAnalysisServiceImpl{}
				graph := analyzer.NewDependencyGraph("/test/project")

				module := graph.AddModule("simple.module", "/test/project/simple/module.py")
				module.Package = "simple"
				module.LineCount = 100
				module.FunctionCount = 5
				module.ClassCount = 2
				module.PublicNames = []string{"SimpleClass"}
				module.InDegree = 2
				module.OutDegree = 3

				// No analyzer metrics

				return service, graph
			},
			validate: func(t *testing.T, result map[string]*domain.ModuleDependencyMetrics) {
				require.Contains(t, result, "simple.module")
				metrics := result["simple.module"]

				// Node data should be populated
				assert.Equal(t, "simple", metrics.Package)
				assert.Equal(t, 100, metrics.LinesOfCode)
				assert.Equal(t, 5, metrics.FunctionCount)
				assert.Equal(t, 2, metrics.ClassCount)
				assert.Equal(t, []string{"SimpleClass"}, metrics.PublicInterface)

				// Fallback metrics from node degrees
				assert.Equal(t, 2, metrics.AfferentCoupling)
				assert.Equal(t, 3, metrics.EfferentCoupling)
				assert.InDelta(t, 0.6, metrics.Instability, 0.01) // 3 / (2 + 3)
				assert.Equal(t, domain.RiskLevelLow, metrics.RiskLevel)
			},
		},
		{
			name: "extract_metrics_empty_module",
			setup: func() (*SystemAnalysisServiceImpl, *analyzer.DependencyGraph) {
				service := &SystemAnalysisServiceImpl{}
				graph := analyzer.NewDependencyGraph("/test/project")

				// Add an empty module
				module := graph.AddModule("empty.module", "/test/project/empty/module.py")
				module.Package = "empty"
				// All counts remain at zero
				// PublicNames remains empty

				return service, graph
			},
			validate: func(t *testing.T, result map[string]*domain.ModuleDependencyMetrics) {
				require.Contains(t, result, "empty.module")
				metrics := result["empty.module"]

				assert.Equal(t, "empty", metrics.Package)
				assert.Equal(t, 0, metrics.LinesOfCode)
				assert.Equal(t, 0, metrics.FunctionCount)
				assert.Equal(t, 0, metrics.ClassCount)
				assert.Empty(t, metrics.PublicInterface)
				assert.Equal(t, 0, metrics.AfferentCoupling)
				assert.Equal(t, 0, metrics.EfferentCoupling)
				assert.Equal(t, 0.0, metrics.Instability)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, graph := tt.setup()
			result := service.extractModuleMetrics(graph)
			tt.validate(t, result)
		})
	}
}

func TestExtractModuleMetrics_MultipleModules(t *testing.T) {
	service := &SystemAnalysisServiceImpl{}
	graph := analyzer.NewDependencyGraph("/test/project")

	// Create a small dependency network
	moduleA := graph.AddModule("package.moduleA", "/test/project/package/moduleA.py")
	moduleA.Package = "package"
	moduleA.LineCount = 100
	moduleA.FunctionCount = 5
	moduleA.ClassCount = 2
	moduleA.PublicNames = []string{"ClassA", "funcA"}

	moduleB := graph.AddModule("package.moduleB", "/test/project/package/moduleB.py")
	moduleB.Package = "package"
	moduleB.LineCount = 150
	moduleB.FunctionCount = 8
	moduleB.ClassCount = 3
	moduleB.PublicNames = []string{"ClassB", "funcB", "helperB"}

	moduleC := graph.AddModule("package.moduleC", "/test/project/package/moduleC.py")
	moduleC.Package = "package"
	moduleC.LineCount = 75
	moduleC.FunctionCount = 3
	moduleC.ClassCount = 1
	moduleC.PublicNames = []string{"ClassC"}

	// Add dependencies: A -> B, B -> C, C -> A (cycle)
	graph.AddDependency("package.moduleA", "package.moduleB", analyzer.DependencyEdgeImport, nil)
	graph.AddDependency("package.moduleB", "package.moduleC", analyzer.DependencyEdgeImport, nil)
	graph.AddDependency("package.moduleC", "package.moduleA", analyzer.DependencyEdgeImport, nil)

	result := service.extractModuleMetrics(graph)

	// Verify all modules are present
	assert.Len(t, result, 3)
	assert.Contains(t, result, "package.moduleA")
	assert.Contains(t, result, "package.moduleB")
	assert.Contains(t, result, "package.moduleC")

	// Verify each module has correct data
	metricsA := result["package.moduleA"]
	assert.Equal(t, "package", metricsA.Package)
	assert.Equal(t, 100, metricsA.LinesOfCode)
	assert.Equal(t, 5, metricsA.FunctionCount)
	assert.Equal(t, 2, metricsA.ClassCount)
	assert.Equal(t, []string{"ClassA", "funcA"}, metricsA.PublicInterface)

	metricsB := result["package.moduleB"]
	assert.Equal(t, "package", metricsB.Package)
	assert.Equal(t, 150, metricsB.LinesOfCode)
	assert.Equal(t, 8, metricsB.FunctionCount)
	assert.Equal(t, 3, metricsB.ClassCount)
	assert.Equal(t, []string{"ClassB", "funcB", "helperB"}, metricsB.PublicInterface)

	metricsC := result["package.moduleC"]
	assert.Equal(t, "package", metricsC.Package)
	assert.Equal(t, 75, metricsC.LinesOfCode)
	assert.Equal(t, 3, metricsC.FunctionCount)
	assert.Equal(t, 1, metricsC.ClassCount)
	assert.Equal(t, []string{"ClassC"}, metricsC.PublicInterface)
}

func TestIsTestModule(t *testing.T) {
	service := &SystemAnalysisServiceImpl{}

	testCases := []struct {
		module   string
		expected bool
	}{
		// Test modules - should return true
		{"tests.test_model", true},
		{"test_model", true},
		{"model_test", true},
		{"tests", true},
		{"test", true},
		{"app.testing.fixtures", true},
		{"conftest", true},
		{"app.tests.unit.test_service", true},
		{"test.unit.test_controller", true},
		{"tests.integration.test_api", true},
		{"app.test_user", true},
		{"api_test", true},

		// Non-test modules - should return false
		{"app.domain.models", false},
		{"app.models.user_model", false},
		{"app.services.user_service", false},
		{"app.controllers.api", false},
		{"domain.entities", false},
		{"infrastructure.repository", false},
		{"contest", false},              // Not a test - "conftest" is special, but "contest" is not
		{"app.contestant.model", false}, // Contains "test" but not a test module
	}

	for _, tc := range testCases {
		t.Run(tc.module, func(t *testing.T) {
			result := service.isTestModule(tc.module)
			assert.Equal(t, tc.expected, result, "isTestModule(%q) = %v, expected %v", tc.module, result, tc.expected)
		})
	}
}

func TestFindLayerForModule_WithDefaultPatterns(t *testing.T) {
	service := &SystemAnalysisServiceImpl{}

	// Standard layer definitions matching the default config
	layers := []domain.Layer{
		{Name: "domain", Packages: []string{"models", "model", "entities", "entity", "domain", "schemas", "schema"}},
		{Name: "application", Packages: []string{"services", "service", "use_cases", "usecase"}},
		{Name: "infrastructure", Packages: []string{"repositories", "repository", "db", "database"}},
		{Name: "presentation", Packages: []string{"controllers", "controller", "api", "views", "router"}},
	}
	compiled := service.compileLayerPatterns(layers)

	testCases := []struct {
		module   string
		expected string
	}{
		// Issue #354: last-segment heuristic misclassifications
		{"domain.service", "domain"},
		{"domain.repository", "domain"},
		{"service.models", "application"},
		{"app.domain.user_service", "domain"},

		// Issue #355: tie-breaker should prefer earlier match position, not longer pattern
		{"app.domain_service", "domain"},                                // underscore-boundary: "domain" at pos 4 beats "service" at pos 11
		{"app.model_repository", "domain"},                              // underscore-boundary: "model" at pos 4 beats "repository" at pos 10
		{"app.controller_service", "presentation"},                      // underscore-boundary: "controller" at pos 4 beats "service" at pos 15
		{"app.domain.service", "domain"},                                // dot-separated suffix: "domain" at pos 4 beats "service" at pos 11
		{"pkg.entity.repository", "domain"},                             // dot-separated suffix: "entity" at pos 4 beats "repository" at pos 11
		{"app.controller.service.usercontrollerhelper", "presentation"}, // substring regression: segment "controller" wins over substring in later segment

		// Valid domain modules
		{"app.domain.models", "domain"},
		{"app.models.user_model", "domain"},
		{"domain.entities", "domain"},
		{"app.schemas.user_schema", "domain"},

		// Valid application modules
		{"app.services.user_service", "application"},
		{"app.use_cases.create_user", "application"},

		// Valid infrastructure modules
		{"app.repositories.user_repository", "infrastructure"},
		{"infrastructure.db", "infrastructure"},

		// Valid presentation modules
		{"app.api.v1.router", "presentation"},
		{"app.controllers.user_controller", "presentation"},

		// No match
		{"utils.helpers", ""},
	}

	for _, tc := range testCases {
		t.Run(tc.module, func(t *testing.T) {
			result := service.findLayerForModule(tc.module, compiled)
			assert.Equal(t, tc.expected, result, "findLayerForModule(%q) = %q, expected %q", tc.module, result, tc.expected)
		})
	}
}

func TestAutoDetectArchitecture_ExcludesTestModules(t *testing.T) {
	service := &SystemAnalysisServiceImpl{}

	testModules := []string{
		"tests.test_model",
		"tests.test_entity",
		"tests.test_schema",
		"test.unit.test_service",
		"app.testing.fixtures",
		"conftest",
		"tests.integration.test_api",
		"test_controller",
		"repository_test",
	}

	for _, module := range testModules {
		t.Run(module, func(t *testing.T) {
			assert.True(t, service.isTestModule(module), "isTestModule(%q) should be true", module)
		})
	}
}

func TestBuildModuleLayerMap_ExcludesTestModules(t *testing.T) {
	svc := NewSystemAnalysisService()

	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.services.user_service", "/project/app/services/user_service.py")
	graph.AddModule("tests.test_service", "/project/tests/test_service.py")
	graph.AddModule("test_controller", "/project/test_controller.py")

	rules := &domain.ArchitectureRules{
		Layers: []domain.Layer{
			{Name: "application", Packages: []string{"services", "service"}},
			{Name: "presentation", Packages: []string{"controller"}},
		},
	}

	result := svc.buildModuleLayerMap(graph, rules)

	assert.Equal(t, "application", result["app.services.user_service"])
	assert.Equal(t, "unknown", result["tests.test_service"],
		"test module tests.test_service should not be classified as a layer")
	assert.Equal(t, "unknown", result["test_controller"],
		"test module test_controller should not be classified as a layer")
}

func TestFindLayerForModule_CaseInsensitive(t *testing.T) {
	service := &SystemAnalysisServiceImpl{}

	layers := []domain.Layer{
		{Name: "domain", Packages: []string{"models", "domain"}},
		{Name: "application", Packages: []string{"services", "service"}},
		{Name: "presentation", Packages: []string{"api", "controller"}},
	}
	compiled := service.compileLayerPatterns(layers)

	testCases := []struct {
		module   string
		expected string
	}{
		{"API.v1", "presentation"},
		{"app.Services.billing", "application"},
		{"User_Service", "application"},
		{"Domain.Models", "domain"},
		{"APP.DOMAIN.user", "domain"},
	}

	for _, tc := range testCases {
		t.Run(tc.module, func(t *testing.T) {
			result := service.findLayerForModule(tc.module, compiled)
			assert.Equal(t, tc.expected, result, "findLayerForModule(%q) should be case-insensitive", tc.module)
		})
	}
}

func TestAnalyzeArchitectureRespectsValidateArchitecture(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte("[project]\nname = \"validate-layers-test\"\n"), 0o644))

	files := map[string]string{
		"app/__init__.py":           "",
		"app/domain/__init__.py":    "",
		"app/domain/order.py":       "from app.api.server import serve\n\ndef make_order():\n    return serve()\n",
		"app/api/__init__.py":       "",
		"app/api/server.py":         "def serve():\n    return 1\n",
		"app/orders/__init__.py":    "",
		"app/orders/intake.py":      "from app.billing.invoice import bill\n",
		"app/orders/worker.py":      "from app.reporting.export import export_report\n",
		"app/orders/admin.py":       "from app.auth.policy import check\n",
		"app/billing/__init__.py":   "",
		"app/billing/invoice.py":    "def bill():\n    return 1\n",
		"app/reporting/__init__.py": "",
		"app/reporting/export.py":   "def export_report():\n    return 1\n",
		"app/auth/__init__.py":      "",
		"app/auth/policy.py":        "def check():\n    return True\n",
	}

	var paths []string
	for name, content := range files {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
		paths = append(paths, path)
	}

	explicitRules := &domain.ArchitectureRules{
		Layers: []domain.Layer{
			{Name: "domain", Packages: []string{"domain"}},
			{Name: "presentation", Packages: []string{"api"}},
		},
		Rules: []domain.LayerRule{
			{From: "domain", Deny: []string{"presentation"}},
		},
	}

	svc := NewSystemAnalysisService()

	t.Run("disabled with explicit rules skips layers and preserves cohesion and responsibility", func(t *testing.T) {
		result, err := svc.AnalyzeArchitecture(context.Background(), domain.SystemAnalysisRequest{
			Paths:                  paths,
			ProjectRoot:            root,
			IncludeStdLib:          domain.BoolPtr(false),
			IncludeThirdParty:      domain.BoolPtr(false),
			FollowRelative:         domain.BoolPtr(true),
			ValidateArchitecture:   domain.BoolPtr(false),
			ValidateCohesion:       domain.BoolPtr(true),
			ValidateResponsibility: domain.BoolPtr(true),
			ArchitectureRules:      explicitRules,
		})
		require.NoError(t, err)
		require.NotNil(t, result.LayerAnalysis)
		assert.Zero(t, result.LayerAnalysis.LayersAnalyzed)
		assert.Empty(t, result.LayerAnalysis.LayerViolations)
		for _, v := range result.Violations {
			assert.NotEqual(t, domain.ViolationTypeLayer, v.Type, "unexpected layer violation: %+v", v)
		}
		require.NotNil(t, result.CohesionAnalysis)
		require.NotNil(t, result.ResponsibilityAnalysis)
		assert.Contains(t, result.CohesionAnalysis.LowCohesionPackages, "app.orders")

		var hasCohesionViolation bool
		for _, v := range result.Violations {
			if v.Type == domain.ViolationTypeCohesion && v.Module == "app.orders" {
				hasCohesionViolation = true
			}
		}
		assert.True(t, hasCohesionViolation, "expected package cohesion violation for app.orders")
		assert.Greater(t, result.TotalRules, 0)
		expectedCompliance := 1.0 - float64(result.WeightedViolations)/float64(result.TotalRules)
		if expectedCompliance < 0 {
			expectedCompliance = 0
		}
		assert.InDelta(t, expectedCompliance, result.ComplianceScore, 1e-9)
	})

	t.Run("disabled with auto-detected layers skips layer validation", func(t *testing.T) {
		result, err := svc.AnalyzeArchitecture(context.Background(), domain.SystemAnalysisRequest{
			Paths:                paths,
			ProjectRoot:          root,
			IncludeStdLib:        domain.BoolPtr(false),
			IncludeThirdParty:    domain.BoolPtr(false),
			FollowRelative:       domain.BoolPtr(true),
			ValidateArchitecture: domain.BoolPtr(false),
		})
		require.NoError(t, err)
		require.NotNil(t, result.LayerAnalysis)
		assert.Zero(t, result.LayerAnalysis.LayersAnalyzed)
		assert.Empty(t, result.LayerAnalysis.LayerViolations)
		for _, v := range result.Violations {
			assert.NotEqual(t, domain.ViolationTypeLayer, v.Type, "unexpected layer violation: %+v", v)
		}
		require.NotNil(t, result.CohesionAnalysis)
		require.NotNil(t, result.ResponsibilityAnalysis)
	})

	t.Run("all architecture checks disabled returns empty result", func(t *testing.T) {
		result, err := svc.AnalyzeArchitecture(context.Background(), domain.SystemAnalysisRequest{
			Paths:                  paths,
			ProjectRoot:            root,
			IncludeStdLib:          domain.BoolPtr(false),
			IncludeThirdParty:      domain.BoolPtr(false),
			FollowRelative:         domain.BoolPtr(true),
			ValidateArchitecture:   domain.BoolPtr(false),
			ValidateCohesion:       domain.BoolPtr(false),
			ValidateResponsibility: domain.BoolPtr(false),
			ArchitectureRules:      explicitRules,
		})
		require.NoError(t, err)
		assert.Equal(t, 1.0, result.ComplianceScore)
		assert.Zero(t, result.TotalViolations)
		assert.Zero(t, result.TotalRules)
		require.NotNil(t, result.LayerAnalysis)
		assert.Zero(t, result.LayerAnalysis.LayersAnalyzed)
		assert.Empty(t, result.LayerAnalysis.LayerViolations)
		assert.Empty(t, result.Violations)
		assert.Nil(t, result.CohesionAnalysis)
		assert.Nil(t, result.ResponsibilityAnalysis)
	})

	for _, tc := range []struct {
		name                 string
		validateArchitecture *bool
		rules                *domain.ArchitectureRules
	}{
		{name: "nil defaults to enabled with explicit rules", validateArchitecture: nil, rules: explicitRules},
		{name: "true enabled with explicit rules", validateArchitecture: domain.BoolPtr(true), rules: explicitRules},
		{name: "nil defaults to enabled with auto-detected layers", validateArchitecture: nil, rules: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := svc.AnalyzeArchitecture(context.Background(), domain.SystemAnalysisRequest{
				Paths:                paths,
				ProjectRoot:          root,
				IncludeStdLib:        domain.BoolPtr(false),
				IncludeThirdParty:    domain.BoolPtr(false),
				FollowRelative:       domain.BoolPtr(true),
				ValidateArchitecture: tc.validateArchitecture,
				ArchitectureRules:    tc.rules,
			})
			require.NoError(t, err)
			require.NotNil(t, result.LayerAnalysis)
			assert.Greater(t, result.LayerAnalysis.LayersAnalyzed, 0)
			assert.NotEmpty(t, result.LayerAnalysis.LayerViolations)
		})
	}
}
