package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/ludo-technologies/pyscn/app"
	"github.com/ludo-technologies/pyscn/domain"
	"github.com/ludo-technologies/pyscn/service"

	"github.com/spf13/cobra"
)

func (c *CheckCommand) runCoreAnalysis(
	cmd *cobra.Command,
	paths []string,
	skipComplexity bool,
	skipDeadCode bool,
	skipClones bool,
	skipDependencies bool,
	skipArchitecture bool,
) (*domain.AnalyzeResponse, *service.ProjectSnapshot, error) {
	useCase, err := buildAnalyzeUseCase(cmd, false)
	if err != nil {
		return nil, nil, fmt.Errorf("build analyzer: %w", err)
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	result, err := useCase.ExecuteProjectWithOverrides(ctx, app.AnalyzeUseCaseConfig{
		ConfigFile:              c.configFile,
		SkipComplexity:          skipComplexity,
		SkipDeadCode:            skipDeadCode,
		SkipClones:              skipClones,
		SkipCBO:                 true,
		SkipLCOM:                true,
		SkipSystem:              skipDependencies && skipArchitecture,
		SkipCommunities:         true,
		SkipCommunitiesExplicit: true,
		SelectAnalysesUsed:      true,
		MinSeverity:             domain.DeadCodeSeverityCritical,
	}, paths, app.AnalyzeRequestOverrides{
		ComplexityEnabled: domain.BoolPtr(!skipComplexity),
		DeadCodeEnabled:   domain.BoolPtr(!skipDeadCode),
		SystemEnabled:     domain.BoolPtr(!skipDependencies || !skipArchitecture),
		// The architecture gate also needs the dependency result: it maps a
		// violating module to its file.
		SystemAnalyzeDependencies: domain.BoolPtr(!skipDependencies || !skipArchitecture),
		SystemAnalyzeArchitecture: domain.BoolPtr(!skipArchitecture),
		ModuleGraph: &domain.ModuleGraphOptions{
			IncludeStdLib:     false,
			IncludeThirdParty: false,
			FollowRelative:    true,
		},
	})
	if result == nil {
		return nil, nil, err
	}
	return result.Response, result.Snapshot, err
}

func (c *CheckCommand) reportProjectDiagnostics(writer io.Writer, diagnostics []domain.AnalysisDiagnostic) error {
	if len(diagnostics) == 0 {
		return nil
	}

	blocking := make([]domain.AnalysisDiagnostic, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		waived := c.allowParseErrors && diagnostic.Code == domain.DiagnosticCodeParse
		if !c.quiet || !waived {
			fmt.Fprintf(writer, "%s: %s: %s\n", diagnostic.FilePath, diagnostic.Code, diagnostic.Message)
		}
		if !waived {
			blocking = append(blocking, diagnostic)
		}
	}
	if len(blocking) == 0 {
		return nil
	}
	if !c.allowParseErrors {
		return newAnalysisError(fmt.Errorf("%d file(s) could not be analyzed (use --allow-parse-errors to ignore parse errors)", len(blocking)))
	}
	return newAnalysisError(fmt.Errorf("%d file(s) could not be read", len(blocking)))
}

func (c *CheckCommand) countComplexityIssues(cmd *cobra.Command, response *domain.ComplexityResponse) (int, error) {
	if response == nil {
		return 0, nil
	}
	analyzedScopes, err := response.AnalyzedScopes()
	if err != nil {
		return 0, fmt.Errorf("invalid complexity analysis result: %w", err)
	}

	maxComplexity := c.maxComplexity
	if !cmd.Flags().Changed("max-complexity") && response.Request != nil && response.Request.MaxComplexity > 0 {
		maxComplexity = response.Request.MaxComplexity
	}
	slocThreshold := domain.DefaultFunctionSLOCCriticalThreshold
	if response.Request != nil && response.Request.FunctionSLOCCriticalThreshold > 0 {
		slocThreshold = response.Request.FunctionSLOCCriticalThreshold
	}

	issueCount := 0
	for _, function := range domain.SortComplexityScopes(analyzedScopes) {
		if function.Metrics.Complexity > maxComplexity {
			issueCount++
			if !c.quiet {
				fmt.Fprintf(cmd.ErrOrStderr(), "%s:%d:%d: %s is too complex (%d > %d)\n",
					function.FilePath, function.StartLine, function.StartColumn+1, function.ScopeLabel(), function.Metrics.Complexity, maxComplexity)
			}
		}
		if function.ExceedsSLOC(slocThreshold) {
			issueCount++
			if !c.quiet {
				fmt.Fprintf(cmd.ErrOrStderr(), "%s:%d:%d: %s is too long (%d SLOC > %d)\n",
					function.FilePath, function.StartLine, function.StartColumn+1, function.Name, function.Metrics.SLOC, slocThreshold)
			}
		}
	}
	return issueCount, nil
}

func (c *CheckCommand) countDeadCodeIssues(cmd *cobra.Command, response *domain.DeadCodeResponse) int {
	if response == nil {
		return 0
	}

	minSeverity := domain.DeadCodeSeverityCritical
	if response.Request != nil && response.Request.MinSeverity != "" {
		minSeverity = response.Request.MinSeverity
	}

	issueCount := 0
	for _, file := range response.Files {
		for _, function := range file.Functions {
			for _, finding := range function.Findings {
				if !finding.Severity.IsAtLeast(minSeverity) {
					continue
				}
				issueCount++
				if !c.quiet {
					fmt.Fprintf(cmd.ErrOrStderr(), "%s:%d:%d: %s (%s)\n",
						finding.Location.FilePath,
						finding.Location.StartLine,
						finding.Location.StartColumn+1,
						finding.Reason,
						finding.Severity)
				}
			}
		}
	}
	return issueCount
}

func (c *CheckCommand) countCloneIssues(cmd *cobra.Command, response *domain.CloneResponse) int {
	if response == nil {
		return 0
	}
	for _, pair := range response.ClonePairs {
		if !c.quiet {
			fmt.Fprintf(cmd.ErrOrStderr(), "%s:%d:%d: clone of %s:%d:%d (similarity: %.1f%%)\n",
				pair.Clone1.Location.FilePath,
				pair.Clone1.Location.StartLine,
				pair.Clone1.Location.StartCol+1,
				pair.Clone2.Location.FilePath,
				pair.Clone2.Location.StartLine,
				pair.Clone2.Location.StartCol+1,
				pair.Similarity*100)
		}
	}
	// max_results can shorten the list, so count from the statistics.
	if response.Statistics != nil {
		return response.Statistics.TotalClonePairs
	}
	return len(response.ClonePairs)
}

func (c *CheckCommand) countCircularDependencyIssues(cmd *cobra.Command, response *domain.SystemAnalysisResponse) int {
	if response == nil || response.DependencyAnalysis == nil || response.DependencyAnalysis.CircularDependencies == nil {
		return 0
	}

	result := response.DependencyAnalysis
	cycles := result.CircularDependencies
	if !cycles.HasCircularDependencies {
		return 0
	}
	for _, cycle := range cycles.CircularDependencies {
		if len(cycle.Modules) == 0 {
			continue
		}
		if !c.quiet {
			fmt.Fprintf(cmd.ErrOrStderr(), "%s:%d:1: circular dependency detected: %s\n",
				moduleFilePath(result, cycle.Modules[0]), cycleImportLine(cycle, cycle.Modules[0]),
				strings.Join(cycle.Modules, " -> "))
		}
	}
	return cycles.TotalCycles
}

// cycleImportLine returns the first line in module that imports another module
// of the cycle, or 1 when the cycle has no import location for module.
func cycleImportLine(cycle domain.CircularDependency, module string) int {
	line := 0
	for _, dep := range cycle.Dependencies {
		if dep.From != module || dep.Location == nil {
			continue
		}
		if line == 0 || dep.Location.StartLine < line {
			line = dep.Location.StartLine
		}
	}
	if line == 0 {
		return 1
	}
	return line
}

// moduleFilePath returns the file of a module, or the module name when the
// dependency result has no file for it (a package without __init__.py).
func moduleFilePath(result *domain.DependencyAnalysisResult, module string) string {
	if metric, ok := result.ModuleMetrics[module]; ok && metric != nil && metric.FilePath != "" {
		return metric.FilePath
	}
	return module
}

// countArchitectureIssues counts the architecture violations of severity error
// or higher. Layer violations count only when layersConfigured is true: layers
// guessed from directory names are a hint for the report, not a rule the
// project agreed to, so they must not fail a build.
func (c *CheckCommand) countArchitectureIssues(cmd *cobra.Command, response *domain.SystemAnalysisResponse, layersConfigured bool) int {
	if !layersConfigured && !c.quiet {
		fmt.Fprintln(cmd.ErrOrStderr(), "ℹ️  No [architecture] layers, rules or style configured; layer rules are not checked")
	}
	if response == nil || response.ArchitectureAnalysis == nil || response.DependencyAnalysis == nil {
		return 0
	}

	issueCount := 0
	for _, violation := range response.ArchitectureAnalysis.Violations {
		if violation.Severity != domain.ViolationSeverityError && violation.Severity != domain.ViolationSeverityCritical {
			continue
		}
		if violation.Type == domain.ViolationTypeLayer && !layersConfigured {
			continue
		}
		issueCount++
		if !c.quiet {
			filePath := moduleFilePath(response.DependencyAnalysis, violation.Module)
			line := 1
			if violation.Location != nil && violation.Location.FilePath != "" {
				filePath, line = violation.Location.FilePath, violation.Location.StartLine
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "%s:%d:1: %s violation: %s\n",
				filePath, line, violation.Type, architectureViolationDetail(violation))
		}
	}
	return issueCount
}

func architectureViolationDetail(violation domain.ArchitectureViolation) string {
	if violation.Target == "" {
		return violation.Description
	}
	return fmt.Sprintf("%s -> %s: %s", violation.Module, violation.Target, violation.Description)
}
