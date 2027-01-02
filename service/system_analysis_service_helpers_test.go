package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
	"github.com/ludo-technologies/pyscn/internal/analyzer"
	"github.com/ludo-technologies/pyscn/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildModuleLayerMap(t *testing.T) {
	service := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")

	graph.AddModule("app.services.billing", "/project/app/services/billing.py")
	graph.AddModule("app.api.routes", "/project/app/api/routes.py")
	graph.AddModule("app.utilities.helpers", "/project/app/utilities/helpers.py")

	rules := &domain.ArchitectureRules{
		Layers: []domain.Layer{
			{Name: "application", Packages: []string{"app.services", "service"}},
			{Name: "presentation", Packages: []string{"app.api", "api"}},
		},
	}

	moduleToLayer := service.buildModuleLayerMap(graph, rules)

	assert.Equal(t, "application", moduleToLayer["app.services.billing"])
	assert.Equal(t, "presentation", moduleToLayer["app.api.routes"])
	assert.Equal(t, "unknown", moduleToLayer["app.utilities.helpers"])
}

func TestEvaluateLayerEdge(t *testing.T) {
	service := NewSystemAnalysisService()

	t.Run("strict mode warns on unknown layers", func(t *testing.T) {
		rules := &domain.ArchitectureRules{
			StrictMode: true,
			Rules: []domain.LayerRule{
				{From: "application", Allow: []string{"domain"}},
			},
		}

		violation := service.evaluateLayerEdge(rules, "app.services.billing", "app.domain.model", "unknown", "domain")
		require.NotNil(t, violation)
		assert.Equal(t, domain.ViolationSeverityWarning, violation.Severity)
		assert.Equal(t, "strict_mode", violation.Rule)
	})

	t.Run("strict mode warns when rule missing", func(t *testing.T) {
		rules := &domain.ArchitectureRules{
			StrictMode: true,
			Rules: []domain.LayerRule{
				{From: "application", Allow: []string{"domain"}},
			},
		}

		violation := service.evaluateLayerEdge(rules, "app.presentation.view", "app.domain.model", "presentation", "domain")
		require.NotNil(t, violation)
		assert.Equal(t, "no_rule", violation.Rule)
	})

	t.Run("deny rule triggers violation", func(t *testing.T) {
		rules := &domain.ArchitectureRules{
			Rules: []domain.LayerRule{
				{From: "application", Allow: []string{"domain"}, Deny: []string{"infrastructure"}},
			},
		}

		violation := service.evaluateLayerEdge(rules, "app.services.billing", "app.infrastructure.db", "application", "infrastructure")
		require.NotNil(t, violation)
		assert.Equal(t, domain.ViolationSeverityError, violation.Severity)
		assert.Equal(t, "application !> infrastructure", violation.Rule)
	})

	t.Run("allow list violation when target missing", func(t *testing.T) {
		rules := &domain.ArchitectureRules{
			Rules: []domain.LayerRule{
				{From: "domain", Allow: []string{"domain"}},
			},
		}

		violation := service.evaluateLayerEdge(rules, "app.domain.model", "app.application.service", "domain", "application")
		require.NotNil(t, violation)
		assert.Equal(t, "domain -> {domain}", violation.Rule)
	})

	t.Run("non-strict mode with missing rule returns nil", func(t *testing.T) {
		rules := &domain.ArchitectureRules{
			Rules: []domain.LayerRule{
				{From: "application", Allow: []string{"domain"}},
			},
		}

		assert.Nil(t, service.evaluateLayerEdge(rules, "app.presentation.view", "app.domain.model", "presentation", "domain"))
	})

	t.Run("warn list emits warning, not error", func(t *testing.T) {
		rules := &domain.ArchitectureRules{
			Rules: []domain.LayerRule{
				{From: "view", Allow: []string{"view", "controller"}, Warn: []string{"model"}},
			},
		}

		violation := service.evaluateLayerEdge(rules, "app.view.profile", "app.model.user", "view", "model")
		require.NotNil(t, violation)
		assert.Equal(t, domain.ViolationSeverityWarning, violation.Severity)
		assert.Equal(t, "view ~> model", violation.Rule)
	})

	t.Run("warn target preferred over allow-list error", func(t *testing.T) {
		// "model" is in Warn but not Allow; it must warn rather than error.
		rules := &domain.ArchitectureRules{
			Rules: []domain.LayerRule{
				{From: "view", Allow: []string{"view", "controller"}, Warn: []string{"model"}},
			},
		}

		violation := service.evaluateLayerEdge(rules, "app.view.profile", "app.model.user", "view", "model")
		require.NotNil(t, violation)
		assert.Equal(t, domain.ViolationSeverityWarning, violation.Severity)
	})
}

func TestAutoDetectArchitecture(t *testing.T) {
	service := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")

	graph.AddModule("app.api.users.router", "/project/app/api/users/router.py")
	graph.AddModule("app.services.user_service", "/project/app/services/user_service.py")
	graph.AddModule("app.domain.user_model", "/project/app/domain/user_model.py")
	graph.AddModule("app.infrastructure.db.client", "/project/app/infrastructure/db/client.py")

	rules := service.autoDetectArchitecture(graph)
	require.NotNil(t, rules)
	assert.False(t, rules.StrictMode)
	require.Greater(t, len(rules.Rules), 0)

	layerPackages := make(map[string][]string)
	for _, layer := range rules.Layers {
		layerPackages[layer.Name] = layer.Packages
	}

	require.Contains(t, layerPackages, "presentation")
	require.Contains(t, layerPackages, "application")
	require.Contains(t, layerPackages, "domain")
	require.Contains(t, layerPackages, "infrastructure")

	assert.Contains(t, layerPackages["presentation"], "app.api")
	assert.Contains(t, layerPackages["application"], "app.services")
	assert.Contains(t, layerPackages["domain"], "app.domain")
	assert.Contains(t, layerPackages["infrastructure"], "app.infrastructure.db")

	// Auto-detection should return nil when no layer patterns match
	graph = analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.misc.utilities", "/project/app/misc/utilities.py")

	assert.Nil(t, service.autoDetectArchitecture(graph))
}

func TestAutoDetectArchitecture_NoSpuriousViolationsForUnknownLayers(t *testing.T) {
	// Regression test for #659: auto-detection must set StrictMode=false
	// so that unknown-layer edges don't trigger spurious violations.
	service := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")

	graph.AddModule("app.api.v1", "/project/app/api/v1.py")
	graph.AddModule("app.services.user", "/project/app/services/user.py")
	graph.AddModule("lib.utils.helpers", "/project/lib/utils/helpers.py")
	graph.AddModule("scripts.tool", "/project/scripts/tool.py")

	rules := service.autoDetectArchitecture(graph)
	require.NotNil(t, rules)
	assert.False(t, rules.StrictMode,
		"StrictMode must be false when auto-detected without user config (#659)")
}

func TestEvaluateLayerEdge_AutoDetectDoesNotFlagUnknownLayers(t *testing.T) {
	service := NewSystemAnalysisService()

	rules := &domain.ArchitectureRules{
		StrictMode: false,
		Rules: []domain.LayerRule{
			{From: "presentation", Allow: []string{"application", "domain"}},
		},
	}

	assert.Nil(t, service.evaluateLayerEdge(rules,
		"lib.utils", "app.api", "unknown", "presentation"),
		"unknown→known edge must not flag with StrictMode=false")

	assert.Nil(t, service.evaluateLayerEdge(rules,
		"lib.utils", "scripts.tool", "unknown", "unknown"),
		"unknown→unknown edge must not flag with StrictMode=false")

	assert.Nil(t, service.evaluateLayerEdge(rules,
		"app.api", "lib.utils", "presentation", "unknown"),
		"known→unknown edge must not flag with StrictMode=false")
}

func TestAutoDetectArchitecture_FlatUnderscoreModules(t *testing.T) {
	service := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")

	graph.AddModule("user_service", "/project/user_service.py")
	graph.AddModule("user_repository", "/project/user_repository.py")
	graph.AddModule("api_v1", "/project/api_v1.py")

	rules := service.autoDetectArchitecture(graph)
	require.NotNil(t, rules)

	layerPackages := make(map[string][]string)
	for _, layer := range rules.Layers {
		layerPackages[layer.Name] = layer.Packages
	}

	require.Contains(t, layerPackages, "presentation")
	require.Contains(t, layerPackages, "application")
	require.Contains(t, layerPackages, "infrastructure")
	assert.Contains(t, layerPackages["presentation"], "api_v1")
	assert.Contains(t, layerPackages["application"], "user_service")
	assert.Contains(t, layerPackages["infrastructure"], "user_repository")
}

func TestAutoDetectArchitecture_KeywordModuleDoesNotLabelRootPackage(t *testing.T) {
	// Regression test for #847: an underscore-boundary match such as "make_ui"
	// must not widen the layer to the whole root package.
	service := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")

	graph.AddModule("pkg.engine.make_ui", "/project/pkg/engine/make_ui.py")
	graph.AddModule("pkg.engine.battle", "/project/pkg/engine/battle.py")

	rules := service.autoDetectArchitecture(graph)
	require.NotNil(t, rules)
	require.Len(t, rules.Layers, 1)
	assert.Equal(t, "presentation", rules.Layers[0].Name)
	assert.Equal(t, []string{"pkg.engine.make_ui"}, rules.Layers[0].Packages)

	moduleToLayer := service.buildModuleLayerMap(graph, rules)
	assert.Equal(t, "unknown", moduleToLayer["pkg.engine.battle"])
}

func TestAnalyzeArchitecture_AutoDetectNoFalseLayerViolation(t *testing.T) {
	// Regression test for #847: "core_loop" must not widen the domain layer to
	// "pkg" and turn an unrelated import into a layer error.
	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("pkg", "/project/pkg/__init__.py")
	graph.AddModule("pkg.game", "/project/pkg/game/__init__.py")
	graph.AddModule("pkg.api", "/project/pkg/api/__init__.py")
	graph.AddModule("pkg.game.core_loop", "/project/pkg/game/core_loop.py")
	graph.AddModule("pkg.api.server", "/project/pkg/api/server.py")
	graph.AddModule("pkg.game.launcher", "/project/pkg/game/launcher.py")
	graph.AddDependency("pkg.game.launcher", "pkg.api.server", analyzer.DependencyEdgeImport, nil)

	result, err := NewSystemAnalysisService().analyzeArchitectureGraph(context.Background(), graph, domain.SystemAnalysisRequest{})
	require.NoError(t, err)
	require.NotNil(t, result.LayerAnalysis)
	assert.Empty(t, result.LayerAnalysis.LayerViolations)
	assert.Equal(t, 1.0, result.ComplianceScore)
}

func TestEvaluateLayerRules_SetsImportLocation(t *testing.T) {
	service := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.domain.order", "/project/app/domain/order.py")
	graph.AddModule("app.api.server", "/project/app/api/server.py")
	graph.AddDependency("app.domain.order", "app.api.server", analyzer.DependencyEdgeFromImport, &analyzer.ImportInfo{Line: 12})

	rules := &domain.ArchitectureRules{
		Rules: []domain.LayerRule{
			{From: "domain", Deny: []string{"presentation"}},
		},
	}
	moduleToLayer := map[string]string{
		"app.domain.order": "domain",
		"app.api.server":   "presentation",
	}

	violations, _, _, _ := service.evaluateLayerRules(context.Background(), graph, moduleToLayer, rules)
	require.Len(t, violations, 1)
	assert.Equal(t, &domain.SourceLocation{
		FilePath:  "/project/app/domain/order.py",
		StartLine: 12,
		EndLine:   12,
	}, violations[0].Location)
}

func TestCalculateLayerMetrics_IgnoresUnknownLayer(t *testing.T) {
	service := NewSystemAnalysisService()
	layerCoupling := map[string]map[string]int{
		"presentation": {"presentation": 5},
		"unknown":      {"presentation": 3, "unknown": 1},
	}

	_, problematic, layersAnalyzed := service.calculateLayerMetrics(layerCoupling)
	assert.Empty(t, problematic)
	assert.Equal(t, 1, layersAnalyzed)
}

func TestDependencyMatrix(t *testing.T) {
	service := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")

	graph.AddModule("moduleA", "/project/moduleA.py")
	graph.AddModule("moduleB", "/project/moduleB.py")
	graph.AddModule("moduleC", "/project/moduleC.py")
	graph.AddModule("moduleD", "/project/moduleD.py")

	graph.AddDependency("moduleA", "moduleB", analyzer.DependencyEdgeImport, nil)
	graph.AddDependency("moduleB", "moduleC", analyzer.DependencyEdgeImport, nil)
	graph.AddDependency("moduleC", "moduleD", analyzer.DependencyEdgeImport, nil)
	graph.AddDependency("moduleA", "moduleD", analyzer.DependencyEdgeImport, nil)

	matrix := service.buildDependencyMatrix(graph)
	require.Contains(t, matrix, "moduleA")
	require.True(t, matrix["moduleA"]["moduleB"])
	require.True(t, matrix["moduleA"]["moduleD"])
	require.False(t, matrix["moduleB"]["moduleA"])
}

func TestConvertCouplingResults(t *testing.T) {
	service := NewSystemAnalysisService()

	assert.Nil(t, service.convertCouplingResults(nil))

	highCoupling := &analyzer.SystemMetrics{
		AverageFanIn:          0.5,
		AverageFanOut:         0.4,
		AverageInstability:    0.6,
		MainSequenceDeviation: 0.3,
		RefactoringPriority:   []string{"moduleA", "moduleB"},
	}

	result := service.convertCouplingResults(highCoupling)
	require.NotNil(t, result)
	assert.Equal(t, 0.9, result.AverageCoupling)
	assert.Equal(t, []string{"moduleA", "moduleB"}, result.HighlyCoupledModules)

	lowCoupling := &analyzer.SystemMetrics{
		AverageFanIn:        0.2,
		AverageFanOut:       0.2,
		RefactoringPriority: []string{"moduleA"},
	}

	result = service.convertCouplingResults(lowCoupling)
	require.NotNil(t, result)
	assert.Empty(t, result.HighlyCoupledModules)
}

func TestConvertCircularResults(t *testing.T) {
	service := NewSystemAnalysisService()

	circular := &analyzer.CircularDependencyResult{
		HasCircularDependencies: true,
		TotalCycles:             2,
		TotalModulesInCycles:    4,
		CircularDependencies: []*analyzer.CircularDependency{
			{
				Modules:     []string{"moduleA", "moduleB"},
				Description: "cycle between A and B",
				Severity:    analyzer.CycleSeverityLow,
				Size:        2,
			},
			{
				Modules:     []string{"moduleB", "moduleC", "moduleD"},
				Description: "three module cycle",
				Severity:    analyzer.CycleSeverityMedium,
				Size:        3,
			},
		},
	}

	result := service.convertCircularResults(circular)
	require.NotNil(t, result)
	assert.True(t, result.HasCircularDependencies)
	assert.Equal(t, 2, result.TotalCycles)
	assert.Equal(t, 4, result.TotalModulesInCycles)
	require.Len(t, result.CircularDependencies, 2)
	assert.Equal(t, []string{"moduleA", "moduleB"}, result.CircularDependencies[0].Modules)
	assert.NotEmpty(t, result.CycleBreakingSuggestions)
	require.Contains(t, result.CoreInfrastructure, "moduleB")
}

func TestConvertDependencyChains_SetsImportLocation(t *testing.T) {
	service := NewSystemAnalysisService()

	deps := service.convertDependencyChains([]analyzer.DependencyChain{
		{From: "pkg.a", To: "pkg.b", Path: []string{"pkg.a", "pkg.b"}, Length: 1, FilePath: "/project/pkg/a.py", Line: 4},
		{From: "pkg.a", To: "pkg.c", Path: []string{"pkg.a", "pkg.b", "pkg.c"}, Length: 2},
	})

	require.Len(t, deps, 2)
	assert.Equal(t, &domain.SourceLocation{
		FilePath:  "/project/pkg/a.py",
		StartLine: 4,
		EndLine:   4,
	}, deps[0].Location)
	assert.Nil(t, deps[1].Location)
}

func TestBuildSystemAnalysisSummaryAggregatesSystemResults(t *testing.T) {
	service := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")
	dependencies := &domain.DependencyAnalysisResult{
		TotalModules:      3,
		TotalDependencies: 2,
		ModuleMetrics: map[string]*domain.ModuleDependencyMetrics{
			"pkg.a": {
				Package:         "pkg",
				RiskLevel:       domain.RiskLevelHigh,
				Maintainability: 60,
				TechnicalDebt:   2.5,
			},
			"pkg.b": {
				Package:         "pkg",
				RiskLevel:       domain.RiskLevelLow,
				Maintainability: 80,
				TechnicalDebt:   1.5,
			},
			"other.c": {
				Package:         "other",
				RiskLevel:       domain.RiskLevelMedium,
				Maintainability: 70,
				TechnicalDebt:   2.5,
			},
		},
		CouplingAnalysis: &domain.CouplingAnalysis{
			AverageCoupling:       1.25,
			AverageInstability:    0.4,
			HighlyCoupledModules:  []string{"pkg.a", "pkg.b"},
			MainSequenceDeviation: 0.2,
		},
		CircularDependencies: &domain.CircularDependencyAnalysis{
			TotalModulesInCycles: 2,
			CircularDependencies: []domain.CircularDependency{
				{Severity: domain.CycleSeverityCritical},
				{Severity: domain.CycleSeverityLow},
			},
		},
	}
	architecture := &domain.ArchitectureAnalysisResult{
		ComplianceScore: 0.75,
		TotalViolations: 3,
		SeverityBreakdown: map[domain.ViolationSeverity]int{
			domain.ViolationSeverityCritical: 1,
			domain.ViolationSeverityError:    2,
		},
		Recommendations: []domain.ArchitectureRecommendation{
			{Type: domain.RecommendationTypeRefactor},
			{Type: domain.RecommendationTypeInterface},
		},
		RefactoringTargets: []string{"other.c", "pkg.a"},
	}

	summary := service.buildSystemAnalysisSummary(graph, dependencies, architecture)

	assert.Equal(t, 3, summary.TotalModules)
	assert.Equal(t, 2, summary.TotalPackages)
	assert.Equal(t, 2, summary.TotalDependencies)
	assert.Equal(t, "/project", summary.ProjectRoot)
	assert.Equal(t, 75.0, summary.ArchitectureScore)
	assert.Equal(t, 70.0, summary.MaintainabilityScore)
	assert.InDelta(t, 60.83, summary.ModularityScore, 0.01)
	assert.InDelta(t, 68.75, summary.OverallQualityScore, 0.01)
	assert.Equal(t, 6.5, summary.TechnicalDebtHours)
	assert.Equal(t, 1.25, summary.AverageCoupling)
	assert.Equal(t, 0.4, summary.AverageInstability)
	assert.Equal(t, 2, summary.CyclicDependencies)
	assert.Equal(t, 3, summary.ArchitectureViolations)
	assert.Equal(t, 1, summary.HighRiskModules)
	assert.Equal(t, 2, summary.CriticalIssues)
	assert.Equal(t, 3, summary.RefactoringCandidates)
	assert.Equal(t, 2, summary.ArchitectureImprovements)
}

func TestBuildSystemAnalysisSummaryCountsCriticalViolationsFromDetails(t *testing.T) {
	service := NewSystemAnalysisService()
	architecture := &domain.ArchitectureAnalysisResult{
		TotalViolations:   0,
		SeverityBreakdown: map[domain.ViolationSeverity]int{},
		Violations: []domain.ArchitectureViolation{
			{Severity: domain.ViolationSeverityCritical},
			{Severity: domain.ViolationSeverityError},
		},
	}

	summary := service.buildSystemAnalysisSummary(nil, nil, architecture)

	assert.Equal(t, 2, summary.ArchitectureViolations)
	assert.Equal(t, 1, summary.CriticalIssues)
}

func TestBuildSystemAnalysisSummaryKeepsCriticalIssuesConsistentWithBreakdownOnlyData(t *testing.T) {
	service := NewSystemAnalysisService()
	architecture := &domain.ArchitectureAnalysisResult{
		TotalViolations: 0,
		SeverityBreakdown: map[domain.ViolationSeverity]int{
			domain.ViolationSeverityCritical: 2,
		},
	}

	summary := service.buildSystemAnalysisSummary(nil, nil, architecture)

	assert.Equal(t, 2, summary.ArchitectureViolations)
	assert.Equal(t, 2, summary.CriticalIssues)
}

func TestBuildSystemAnalysisSummaryUsesArchitectureOnlyOverallScoreWithoutDependencyResult(t *testing.T) {
	service := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.main", "/project/app/main.py")
	architecture := &domain.ArchitectureAnalysisResult{
		ComplianceScore: 0.9,
	}

	summary := service.buildSystemAnalysisSummary(graph, nil, architecture)

	assert.Equal(t, 1, summary.TotalModules)
	assert.Equal(t, 90.0, summary.ArchitectureScore)
	assert.Equal(t, 90.0, summary.OverallQualityScore)
}

func TestGenerateArchitectureRecommendations(t *testing.T) {
	service := NewSystemAnalysisService()

	var violations []domain.ArchitectureViolation
	for i := 0; i < 11; i++ {
		violations = append(violations, domain.ArchitectureViolation{
			Module:   "app.services.billing",
			Severity: domain.ViolationSeverityError,
		})
	}
	violations = append(violations, domain.ArchitectureViolation{
		Module:   "app.services.payments",
		Severity: domain.ViolationSeverityError,
	})

	layerCohesion := map[string]float64{
		"application": 0.3,
	}
	problematicLayers := []string{"application"}

	recommendations := service.generateArchitectureRecommendations(violations, layerCohesion, problematicLayers, 0.5)
	require.Len(t, recommendations, 3)

	assert.Equal(t, domain.RecommendationTypeRestructure, recommendations[0].Type)
	assert.Equal(t, domain.RecommendationPriorityCritical, recommendations[0].Priority)

	assert.Equal(t, domain.RecommendationTypeRefactor, recommendations[1].Type)
	assert.Contains(t, recommendations[1].Modules, "app.services.billing")

	assert.Equal(t, domain.RecommendationTypeRestructure, recommendations[2].Type)
	assert.Contains(t, recommendations[2].Title, "application")
}

func TestIdentifyArchitectureRefactoringTargets(t *testing.T) {
	service := NewSystemAnalysisService()

	violations := []domain.ArchitectureViolation{
		{Module: "moduleA"},
		{Module: "moduleA"},
		{Module: "moduleB"},
		{Module: "moduleC"},
		{Module: "moduleC"},
		{Module: "moduleC"},
	}

	moduleToLayer := map[string]string{
		"moduleA": "application",
		"moduleB": "domain",
		"moduleC": "infrastructure",
	}

	targets := service.identifyArchitectureRefactoringTargets(violations, moduleToLayer)
	require.Equal(t, []string{"moduleC", "moduleA", "moduleB"}, targets)
}

func TestBuildModuleLayerMap_AmbiguousPackages(t *testing.T) {
	svc := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")

	graph.AddModule("domain.routers", "/project/domain/routers/__init__.py")
	graph.AddModule("routers.main", "/project/routers/main.py")
	graph.AddModule("app.services.billing", "/project/app/services/billing.py")

	rules := &domain.ArchitectureRules{
		Layers: []domain.Layer{
			{Name: "domain", Packages: []string{"domain"}},
			{Name: "presentation", Packages: []string{"routers"}},
			{Name: "application", Packages: []string{"app.services"}},
		},
	}

	moduleToLayer := svc.buildModuleLayerMap(graph, rules)

	assert.Equal(t, "domain", moduleToLayer["domain.routers"],
		"domain.routers should be classified as 'domain' (prefix match wins)")
	assert.Equal(t, "presentation", moduleToLayer["routers.main"],
		"routers.main should be classified as 'presentation'")
	assert.Equal(t, "application", moduleToLayer["app.services.billing"],
		"app.services.billing should be classified as 'application'")
}

func TestPyscnConfigToSystemAnalysisRequest_PropagatesLayers(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()

	cfg := &config.PyscnConfig{
		ArchitectureLayers: []config.LayerDefinition{
			{Name: "api", Packages: []string{"myapp.api"}, Description: "API layer"},
			{Name: "domain", Packages: []string{"myapp.domain"}, Description: "Domain layer"},
		},
		ArchitectureRules: []config.LayerRule{
			{From: "api", Allow: []string{"domain"}, Deny: []string{"infrastructure"}},
		},
	}

	request := loader.pyscnConfigToSystemAnalysisRequest(cfg)

	require.NotNil(t, request.ArchitectureRules, "ArchitectureRules should be set")
	require.Len(t, request.ArchitectureRules.Layers, 2, "should have 2 layers")

	assert.Equal(t, "api", request.ArchitectureRules.Layers[0].Name)
	assert.Equal(t, []string{"myapp.api"}, request.ArchitectureRules.Layers[0].Packages)
	assert.Equal(t, "API layer", request.ArchitectureRules.Layers[0].Description)

	assert.Equal(t, "domain", request.ArchitectureRules.Layers[1].Name)
	assert.Equal(t, []string{"myapp.domain"}, request.ArchitectureRules.Layers[1].Packages)

	require.Len(t, request.ArchitectureRules.Rules, 1, "should have 1 rule")
	assert.Equal(t, "api", request.ArchitectureRules.Rules[0].From)
	assert.Equal(t, []string{"domain"}, request.ArchitectureRules.Rules[0].Allow)
	assert.Equal(t, []string{"infrastructure"}, request.ArchitectureRules.Rules[0].Deny)
}

func TestSystemAnalysisConfigUsesModuleSurfaceByDefault(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()

	request := loader.pyscnConfigToSystemAnalysisRequest(config.DefaultPyscnConfig())

	assert.Equal(t, domain.DefaultPythonModuleIncludePatterns(), request.IncludePatterns)
}

func TestSystemAnalysisConfigHonorsExplicitAnalysisIncludes(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, ".pyscn.toml")
	if err := os.WriteFile(configPath, []byte(`
[analysis]
include_patterns = ["src/**/*.py"]
`), 0o644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	request, err := NewSystemAnalysisConfigurationLoader().LoadConfig(configPath)
	require.NoError(t, err)

	assert.Equal(t, []string{"src/**/*.py"}, request.IncludePatterns)
}

func TestSystemAnalysisConfigHonorsExplicitEmptyAnalysisIncludes(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, ".pyscn.toml")
	if err := os.WriteFile(configPath, []byte(`
[analysis]
include_patterns = []
`), 0o644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	request, err := NewSystemAnalysisConfigurationLoader().LoadConfig(configPath)
	require.NoError(t, err)

	assert.Empty(t, request.IncludePatterns)
}

func TestPyscnConfigToSystemAnalysisRequest_PropagatesResponsibilitySettings(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()
	validateCohesion := false
	validateResponsibility := true
	cfg := &config.PyscnConfig{
		ArchitectureValidateCohesion:                &validateCohesion,
		ArchitectureValidateResponsibility:          &validateResponsibility,
		ArchitectureMinCohesion:                     0.7,
		ArchitectureMaxResponsibilities:             2,
		ArchitectureCohesionViolationSeverity:       "error",
		ArchitectureResponsibilityViolationSeverity: "critical",
	}

	request := loader.pyscnConfigToSystemAnalysisRequest(cfg)

	require.NotNil(t, request.ValidateCohesion)
	require.NotNil(t, request.ValidateResponsibility)
	assert.False(t, *request.ValidateCohesion)
	assert.True(t, *request.ValidateResponsibility)
	assert.Equal(t, 0.7, request.MinCohesion)
	assert.Equal(t, 2, request.MaxResponsibilities)
	assert.Equal(t, domain.ViolationSeverityError, request.CohesionViolationSeverity)
	assert.Equal(t, domain.ViolationSeverityCritical, request.ResponsibilityViolationSeverity)
}

func TestPyscnConfigToSystemAnalysisRequest_PropagatesValidateLayers(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()

	t.Run("false", func(t *testing.T) {
		validateLayers := false
		request := loader.pyscnConfigToSystemAnalysisRequest(&config.PyscnConfig{
			ArchitectureValidateLayers: &validateLayers,
		})
		require.NotNil(t, request.ValidateArchitecture)
		assert.False(t, *request.ValidateArchitecture)
	})

	t.Run("true", func(t *testing.T) {
		validateLayers := true
		request := loader.pyscnConfigToSystemAnalysisRequest(&config.PyscnConfig{
			ArchitectureValidateLayers: &validateLayers,
		})
		require.NotNil(t, request.ValidateArchitecture)
		assert.True(t, *request.ValidateArchitecture)
	})

	t.Run("nil keeps default true", func(t *testing.T) {
		request := loader.pyscnConfigToSystemAnalysisRequest(&config.PyscnConfig{})
		require.NotNil(t, request.ValidateArchitecture)
		assert.True(t, *request.ValidateArchitecture)
	})
}

func TestPyscnConfigToSystemAnalysisRequest_PropagatesLayersWithStrictMode(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()
	strictMode := true

	cfg := &config.PyscnConfig{
		ArchitectureStrictMode: &strictMode,
		ArchitectureLayers: []config.LayerDefinition{
			{Name: "api", Packages: []string{"api"}},
		},
	}

	request := loader.pyscnConfigToSystemAnalysisRequest(cfg)

	require.NotNil(t, request.ArchitectureRules)
	assert.True(t, request.ArchitectureRules.StrictMode)
	require.Len(t, request.ArchitectureRules.Layers, 1)
	assert.Equal(t, "api", request.ArchitectureRules.Layers[0].Name)
}

func TestPyscnConfigToSystemAnalysisRequest_DefaultStrictModeIsNotExplicit(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()

	request := loader.pyscnConfigToSystemAnalysisRequest(config.DefaultPyscnConfig())

	assert.Nil(t, request.ArchitectureRules)
}

func TestPyscnConfigToSystemAnalysisRequest_LayersOnlyPreservesDefaultRules(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()

	cfg := &config.PyscnConfig{
		ArchitectureLayers: []config.LayerDefinition{
			{Name: "api", Packages: []string{"myapp.api"}},
			{Name: "domain", Packages: []string{"myapp.domain"}},
		},
	}

	request := loader.pyscnConfigToSystemAnalysisRequest(cfg)

	require.NotNil(t, request.ArchitectureRules, "ArchitectureRules should be set")
	require.Len(t, request.ArchitectureRules.Layers, 2, "should have user-provided layers")
	// Rules should be empty at this stage — auto-detection fills them at analysis time
	assert.Empty(t, request.ArchitectureRules.Rules, "rules should be empty in config; auto-detect fills them later")
}

func TestLoadDefaultRulesForLayers_FiltersToMatchingNames(t *testing.T) {
	svc := NewSystemAnalysisService()

	// Only "domain" matches a built-in rule name; "api" does not.
	layers := []domain.Layer{
		{Name: "domain", Packages: []string{"myapp.domain"}},
		{Name: "api", Packages: []string{"myapp.api"}},
	}

	rules := svc.loadDefaultRulesForLayers(layers)

	// Should only include rules whose From matches "domain" or "api".
	// "api" is not a built-in layer name, so it should be filtered out.
	for _, r := range rules {
		assert.True(t, r.From == "domain" || r.From == "api",
			"rule From=%q should match a user-defined layer name", r.From)
	}

	// "domain" is a built-in name, so we expect at least one rule for it
	hasDomainRule := false
	for _, r := range rules {
		if r.From == "domain" {
			hasDomainRule = true
			break
		}
	}
	assert.True(t, hasDomainRule, "should have default rules for 'domain' layer")
}

func TestLoadDefaultRulesForLayers_CustomNamesReturnEmpty(t *testing.T) {
	svc := NewSystemAnalysisService()

	// All custom names, none match built-in rule names
	layers := []domain.Layer{
		{Name: "my_service", Packages: []string{"svc"}},
		{Name: "my_api", Packages: []string{"api"}},
	}

	rules := svc.loadDefaultRulesForLayers(layers)
	assert.Empty(t, rules, "custom layer names should not match any built-in rules")
}

func TestPyscnConfigToSystemAnalysisRequest_RulesOnlyDoesNotBlockAutoDetect(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()

	cfg := &config.PyscnConfig{
		ArchitectureRules: []config.LayerRule{
			{From: "api", Allow: []string{"domain"}},
		},
	}

	request := loader.pyscnConfigToSystemAnalysisRequest(cfg)

	require.NotNil(t, request.ArchitectureRules, "ArchitectureRules should be set")
	require.Len(t, request.ArchitectureRules.Rules, 1, "should have user-provided rules")
	// Layers should be empty at this stage — auto-detection fills them at analysis time
	assert.Empty(t, request.ArchitectureRules.Layers, "layers should be empty in config; auto-detect fills them later")
}

func TestResolveArchitectureRules_DoesNotMutateOriginal(t *testing.T) {
	svc := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.api.users.router", "/project/app/api/users/router.py")
	graph.AddModule("app.services.user_service", "/project/app/services/user_service.py")
	graph.AddModule("app.domain.user_model", "/project/app/domain/user_model.py")

	original := &domain.ArchitectureRules{
		Layers: []domain.Layer{
			{Name: "domain", Packages: []string{"domain"}},
		},
	}
	origRulesLen := len(original.Rules)
	origLayersLen := len(original.Layers)

	resolved := svc.resolveArchitectureRules(graph, original)

	// resolved may have filled in rules, but original must be untouched
	assert.Equal(t, origRulesLen, len(original.Rules), "original Rules must not be mutated")
	assert.Equal(t, origLayersLen, len(original.Layers), "original Layers must not be mutated")
	assert.NotSame(t, original, resolved, "resolved should be a new object")
}

func TestResolveArchitectureRules_PreservesExplicitStrictModeDuringAutoDetection(t *testing.T) {
	svc := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.api.routes", "/project/app/api/routes.py")

	resolved := svc.resolveArchitectureRules(graph, &domain.ArchitectureRules{StrictMode: true})

	require.NotNil(t, resolved)
	assert.True(t, resolved.StrictMode)
	require.NotEmpty(t, resolved.Layers)
	require.NotEmpty(t, resolved.Rules)
}

func TestMergeLayerRules_UserOverridesDefaultForSameFrom(t *testing.T) {
	svc := NewSystemAnalysisService()

	base := []domain.LayerRule{
		{From: "domain", Allow: []string{"domain"}},
		{From: "application", Allow: []string{"domain", "infrastructure"}},
	}
	overrides := []domain.LayerRule{
		{From: "domain", Allow: []string{"domain", "application"}, Deny: []string{"infrastructure"}},
	}

	merged := svc.mergeLayerRules(base, overrides)

	// "domain" rule should come from overrides, "application" from base
	require.Len(t, merged, 2)

	rulesByFrom := make(map[string]domain.LayerRule)
	for _, r := range merged {
		rulesByFrom[r.From] = r
	}

	assert.Equal(t, []string{"domain", "application"}, rulesByFrom["domain"].Allow,
		"user override for 'domain' should replace base")
	assert.Equal(t, []string{"infrastructure"}, rulesByFrom["domain"].Deny,
		"user override for 'domain' should include Deny")
	assert.Equal(t, []string{"domain", "infrastructure"}, rulesByFrom["application"].Allow,
		"base rule for 'application' should be preserved")
}

// TestResolveArchitectureRules_StyleLayeredMatchesAutoDetect verifies that
// selecting style "layered" produces the same rules as the legacy auto-detection
// path (which loads the embedded default config). This guards backward
// compatibility for the default preset.
func TestResolveArchitectureRules_StyleLayeredMatchesAutoDetect(t *testing.T) {
	svc := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.api.users.router", "/project/app/api/users/router.py")
	graph.AddModule("app.services.user_service", "/project/app/services/user_service.py")
	graph.AddModule("app.domain.user_model", "/project/app/domain/user_model.py")
	graph.AddModule("app.repositories.user_repo", "/project/app/repositories/user_repo.py")

	styled := svc.resolveArchitectureRules(graph, &domain.ArchitectureRules{Style: "layered"})

	require.NotNil(t, styled)
	// The layered preset must define the four canonical layers and their rules.
	require.Len(t, styled.Rules, 4, "layered preset should define four layer rules")

	rulesByFrom := make(map[string]domain.LayerRule)
	for _, r := range styled.Rules {
		rulesByFrom[r.From] = r
	}
	assert.Equal(t, []string{"domain", "infrastructure"}, rulesByFrom["domain"].Allow,
		"layered preset preserves legacy domain->infrastructure allowance")
	assert.Equal(t, []string{"presentation", "application"}, rulesByFrom["domain"].Deny)
}

// TestResolveArchitectureRules_StyleWithUserRuleOverride verifies that explicit
// user rules win over the preset for matching From values, while the rest of the
// preset rules are preserved.
func TestResolveArchitectureRules_StyleWithUserRuleOverride(t *testing.T) {
	svc := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.domain.user_model", "/project/app/domain/user_model.py")

	original := &domain.ArchitectureRules{
		Style: "layered",
		Rules: []domain.LayerRule{
			{From: "domain", Allow: []string{"domain"}}, // stricter than preset
		},
	}

	resolved := svc.resolveArchitectureRules(graph, original)

	require.NotNil(t, resolved)
	rulesByFrom := make(map[string]domain.LayerRule)
	for _, r := range resolved.Rules {
		rulesByFrom[r.From] = r
	}
	assert.Equal(t, []string{"domain"}, rulesByFrom["domain"].Allow,
		"user rule for 'domain' should override the preset")
	assert.Contains(t, rulesByFrom, "presentation",
		"non-overridden preset rules should be preserved")

	// Original must not be mutated.
	require.Len(t, original.Rules, 1)
}

// TestResolveArchitectureRules_StyleWithCustomLayersFiltersPresetRules verifies
// that style presets do not inject rules for built-in layer names when the user
// provides custom layer names.
func TestResolveArchitectureRules_StyleWithCustomLayersFiltersPresetRules(t *testing.T) {
	svc := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.api.handler", "/project/app/api/handler.py")
	graph.AddModule("app.core.model", "/project/app/core/model.py")

	resolved := svc.resolveArchitectureRules(graph, &domain.ArchitectureRules{
		Style: "layered",
		Layers: []domain.Layer{
			{Name: "api", Packages: []string{"api"}},
			{Name: "core", Packages: []string{"core"}},
		},
	})

	require.NotNil(t, resolved)
	assert.Empty(t, resolved.Rules, "custom layer names should not receive unmatched layered preset rules")
}

func TestResolveArchitectureRules_StyleWithBuiltinLayerSubsetFiltersPresetRules(t *testing.T) {
	svc := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.domain.user_model", "/project/app/domain/user_model.py")

	resolved := svc.resolveArchitectureRules(graph, &domain.ArchitectureRules{
		Style: "layered",
		Layers: []domain.Layer{
			{Name: "domain", Packages: []string{"domain"}},
		},
	})

	require.NotNil(t, resolved)
	require.Len(t, resolved.Rules, 1)
	assert.Equal(t, "domain", resolved.Rules[0].From)
	assert.Equal(t, []string{"domain", "infrastructure"}, resolved.Rules[0].Allow)
}

// TestResolveArchitectureRules_UnknownStyleFallsBackToAutoDetect verifies that an
// unrecognized style with no explicit config falls back to auto-detection rather
// than disabling architecture validation.
func TestResolveArchitectureRules_UnknownStyleFallsBackToAutoDetect(t *testing.T) {
	svc := NewSystemAnalysisService()
	graph := analyzer.NewDependencyGraph("/project")
	graph.AddModule("app.domain.user_model", "/project/app/domain/user_model.py")

	resolved := svc.resolveArchitectureRules(graph, &domain.ArchitectureRules{Style: "bogus"})

	require.NotNil(t, resolved)
	assert.NotEmpty(t, resolved.Rules, "unknown style should fall back to auto-detected rules")
}
