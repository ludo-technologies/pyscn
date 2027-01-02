package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
	"github.com/ludo-technologies/pyscn/mcp"
	"github.com/ludo-technologies/pyscn/service"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type args struct {
	arguments interface{}
	setupFS   func(t *testing.T) string
}

func setupConfig(t *testing.T) string {
	t.Helper()
	configDir := t.TempDir()
	configFile := filepath.Join(configDir, "test-config")
	err := os.WriteFile(configFile, []byte(""), 0o644)
	require.NoError(t, err)
	return configFile
}

func setupTestFile(t *testing.T, filename string) string {
	t.Helper()
	tmp := t.TempDir()
	rootDir, err := os.Getwd()
	require.NoError(t, err)
	parentDir := filepath.Dir(rootDir)
	src := filepath.Join(parentDir, "testdata", "python", "simple", filename)
	dst := filepath.Join(tmp, filename)
	data, err := os.ReadFile(src)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(dst, data, 0o644))
	return dst
}

func setupNestedTestProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	require.NoError(t, os.Mkdir(nested, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "root.py"), []byte("def root():\n    return 1\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(nested, "child.py"), []byte("def child():\n    return 2\n"), 0o644))
	return root
}

func runToolTest(
	t *testing.T,
	setupFS func(t *testing.T) string,
	arguments interface{},
	handlerFunc func(*mcp.HandlerSet, context.Context, mcplib.CallToolRequest) (*mcplib.CallToolResult, error),
) *mcplib.CallToolResult {

	t.Helper()
	configFile := setupConfig(t)
	return runToolTestWithConfig(t, setupFS, arguments, configFile, handlerFunc)
}

func runToolTestWithConfig(
	t *testing.T,
	setupFS func(t *testing.T) string,
	arguments interface{},
	configFile string,
	handlerFunc func(*mcp.HandlerSet, context.Context, mcplib.CallToolRequest) (*mcplib.CallToolResult, error),
) *mcplib.CallToolResult {

	t.Helper()
	deps := mcp.NewTestDependencies(service.NewFileReader(), nil, configFile)
	h := mcp.NewHandlerSet(deps)

	var filePath string
	if setupFS != nil {
		filePath = setupFS(t)
	}

	if filePath != "" {
		if m, ok := arguments.(map[string]interface{}); ok {
			m["path"] = filePath
		}
	}

	req := mcplib.CallToolRequest{
		Params: mcplib.CallToolParams{
			Arguments: arguments,
		},
	}

	res, err := handlerFunc(h, context.Background(), req)
	require.NoError(t, err)

	return res
}

func setupCommunitiesDisabledConfig(t *testing.T) string {
	t.Helper()
	configDir := t.TempDir()
	configFile := filepath.Join(configDir, ".pyscn.toml")
	err := os.WriteFile(configFile, []byte("[communities]\nenabled = false\n"), 0o644)
	require.NoError(t, err)
	return configFile
}

func TestHandleAnalyzeCode(t *testing.T) {
	type want struct {
		isError      *bool
		expectPrefix string
		check        func(t *testing.T, res *mcplib.CallToolResult)
	}
	errTrue := true
	errFalse := false
	tests := map[string]struct {
		args args
		want want
	}{
		"invalid_arguments_format": {
			args: args{
				arguments: "not-a-map",
			},
			want: want{
				isError:      &errTrue,
				expectPrefix: "invalid arguments format",
			},
		},
		"path_missing": {
			args: args{
				arguments: map[string]interface{}{},
			},
			want: want{
				isError: &errTrue,
			},
		},
		"path_not_exist": {
			args: args{
				arguments: map[string]interface{}{
					"path": "/non/existing/path",
				},
			},
			want: want{
				isError:      &errTrue,
				expectPrefix: "path does not exist",
			},
		},
		"success": {
			args: args{
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
				arguments: map[string]interface{}{},
			},
			want: want{
				isError: nil,
				check: func(t *testing.T, res *mcplib.CallToolResult) {
					require.Greater(t, len(res.Content), 0)
					text := mcplib.GetTextFromContent(res.Content[0])
					require.NotEmpty(t, text)
					var result map[string]interface{}
					require.NoError(t, json.Unmarshal([]byte(text), &result))
					assert.Contains(t, result, "health_score")
					assert.Equal(t, []interface{}{}, result["diagnostics"])
					assert.Equal(t, []interface{}{}, result["failures"])
				},
			},
		},
		"success_full_output": {
			args: args{
				setupFS: func(t *testing.T) string { return setupTestFile(t, "classes.py") },
				arguments: map[string]interface{}{
					"output_mode": "full",
				},
			},
			want: want{
				isError: &errFalse,
				check: func(t *testing.T, res *mcplib.CallToolResult) {
					text := mcplib.GetTextFromContent(res.Content[0])
					require.NotEmpty(t, text)
				},
			},
		},
		"summary_reports_partial_coverage": {
			args: args{
				setupFS: func(t *testing.T) string {
					projectDir := t.TempDir()
					for index := range 20 {
						fileName := fmt.Sprintf("valid_%02d.py", index)
						require.NoError(t, os.WriteFile(filepath.Join(projectDir, fileName), []byte("VALUE = 1\n"), 0o644))
					}
					require.NoError(t, os.WriteFile(filepath.Join(projectDir, "broken.py"), []byte("def broken(:\n"), 0o644))
					return projectDir
				},
				arguments: map[string]interface{}{
					"analyses": []interface{}{"deadcode"},
				},
			},
			want: want{
				isError: &errTrue,
				check: func(t *testing.T, res *mcplib.CallToolResult) {
					text := mcplib.GetTextFromContent(res.Content[0])
					var result struct {
						Partial     bool                        `json:"partial"`
						IsHealthy   bool                        `json:"is_healthy"`
						Diagnostics []domain.AnalysisDiagnostic `json:"diagnostics"`
						Summary     struct {
							TotalFiles    int `json:"total_files"`
							AnalyzedFiles int `json:"analyzed_files"`
							SkippedFiles  int `json:"skipped_files"`
						} `json:"summary"`
					}
					require.NoError(t, json.Unmarshal([]byte(text), &result))
					assert.True(t, result.Partial)
					assert.False(t, result.IsHealthy)
					assert.Equal(t, 21, result.Summary.TotalFiles)
					assert.Equal(t, 20, result.Summary.AnalyzedFiles)
					assert.Equal(t, 1, result.Summary.SkippedFiles)
					require.Len(t, result.Diagnostics, 1)
					assert.Equal(t, domain.DiagnosticCodeParse, result.Diagnostics[0].Code)
				},
			},
		},
		"summary_preserves_all_parse_diagnostics": {
			args: args{
				setupFS: func(t *testing.T) string {
					projectDir := t.TempDir()
					require.NoError(t, os.WriteFile(filepath.Join(projectDir, "broken.py"), []byte("def broken(:\n"), 0o644))
					return projectDir
				},
				arguments: map[string]interface{}{
					"analyses": []interface{}{"deps"},
				},
			},
			want: want{
				isError: &errTrue,
				check: func(t *testing.T, res *mcplib.CallToolResult) {
					text := mcplib.GetTextFromContent(res.Content[0])
					var result struct {
						Partial     bool                        `json:"partial"`
						IsHealthy   bool                        `json:"is_healthy"`
						Diagnostics []domain.AnalysisDiagnostic `json:"diagnostics"`
						Failures    []domain.AnalysisFailure    `json:"failures"`
						Summary     struct {
							TotalFiles    int `json:"total_files"`
							AnalyzedFiles int `json:"analyzed_files"`
							SkippedFiles  int `json:"skipped_files"`
						} `json:"summary"`
					}
					require.NoError(t, json.Unmarshal([]byte(text), &result))
					assert.True(t, result.Partial)
					assert.False(t, result.IsHealthy)
					assert.Equal(t, 1, result.Summary.TotalFiles)
					assert.Zero(t, result.Summary.AnalyzedFiles)
					assert.Equal(t, 1, result.Summary.SkippedFiles)
					require.Len(t, result.Diagnostics, 1)
					assert.Equal(t, domain.DiagnosticCodeParse, result.Diagnostics[0].Code)
					assert.Empty(t, result.Failures)
				},
			},
		},
		"recursive_false_limits_directory_to_root": {
			args: args{
				setupFS: setupNestedTestProject,
				arguments: map[string]interface{}{
					"analyses":    []interface{}{"complexity"},
					"output_mode": "full",
					"recursive":   false,
				},
			},
			want: want{
				isError: &errFalse,
				check: func(t *testing.T, res *mcplib.CallToolResult) {
					text := mcplib.GetTextFromContent(res.Content[0])
					var result struct {
						Summary struct {
							TotalFiles int `json:"total_files"`
						} `json:"summary"`
					}
					require.NoError(t, json.Unmarshal([]byte(text), &result))
					assert.Equal(t, 1, result.Summary.TotalFiles)
				},
			},
		},
		"recursive_true_includes_nested_files": {
			args: args{
				setupFS: setupNestedTestProject,
				arguments: map[string]interface{}{
					"analyses":    []interface{}{"complexity"},
					"output_mode": "full",
					"recursive":   true,
				},
			},
			want: want{
				isError: &errFalse,
				check: func(t *testing.T, res *mcplib.CallToolResult) {
					text := mcplib.GetTextFromContent(res.Content[0])
					var result struct {
						Summary struct {
							TotalFiles int `json:"total_files"`
						} `json:"summary"`
					}
					require.NoError(t, json.Unmarshal([]byte(text), &result))
					assert.Equal(t, 2, result.Summary.TotalFiles)
				},
			},
		},
		"recursive_rejects_non_boolean": {
			args: args{
				setupFS: setupNestedTestProject,
				arguments: map[string]interface{}{
					"recursive": "false",
				},
			},
			want: want{
				isError:      &errTrue,
				expectPrefix: "recursive parameter must be a boolean",
			},
		},
		"communities_full_context_map": {
			args: args{
				setupFS: func(t *testing.T) string {
					rootDir, err := os.Getwd()
					require.NoError(t, err)
					return filepath.Join(filepath.Dir(rootDir), "testdata", "python", "community_bridge")
				},
				arguments: map[string]interface{}{
					"analyses":    []interface{}{"communities"},
					"output_mode": "full",
				},
			},
			want: want{
				isError: &errFalse,
				check: func(t *testing.T, res *mcplib.CallToolResult) {
					text := mcplib.GetTextFromContent(res.Content[0])
					var result map[string]interface{}
					require.NoError(t, json.Unmarshal([]byte(text), &result))

					community, ok := result["community_analysis"].(map[string]interface{})
					require.True(t, ok, "expected community_analysis in full output")

					contextMap, ok := community["community_context_map"].(map[string]interface{})
					require.True(t, ok, "expected community_context_map in community_analysis")
					assert.Equal(t, float64(1), contextMap["version"])
					bundles, ok := contextMap["bundles"].([]interface{})
					require.True(t, ok)
					assert.NotEmpty(t, bundles)
				},
			},
		},
		"analyses_complexity_only": {
			args: args{
				setupFS: func(t *testing.T) string { return setupTestFile(t, "classes.py") },
				arguments: map[string]interface{}{
					"analyses": []interface{}{"complexity"},
				},
			},
			want: want{
				isError: nil,
				check: func(t *testing.T, res *mcplib.CallToolResult) {
					text := mcplib.GetTextFromContent(res.Content[0])
					var result map[string]interface{}
					require.NoError(t, json.Unmarshal([]byte(text), &result))
					assert.Contains(t, result, "health_score")
				},
			},
		},
	}

	for name, tc := range tests {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := runToolTest(
				t,

				tc.args.setupFS,
				tc.args.arguments,
				(*mcp.HandlerSet).HandleAnalyzeCode,
			)

			if tc.want.isError != nil && *tc.want.isError != res.IsError {
				t.Fatalf("IsError = %v, want %v", res.IsError, *tc.want.isError)
			}
			if tc.want.expectPrefix != "" && len(res.Content) > 0 {
				text := mcplib.GetTextFromContent(res.Content[0])
				if !strings.HasPrefix(text, tc.want.expectPrefix) {
					t.Fatalf("error text %q does not start with %q", text, tc.want.expectPrefix)
				}
			}
			if tc.want.check != nil && len(res.Content) > 0 {
				tc.want.check(t, res)
			}
		})
	}
}

func TestHandleAnalyzeCodeSummaryIncludesClassHotspots(t *testing.T) {
	res := runToolTest(
		t,
		func(t *testing.T) string {
			t.Helper()
			path := filepath.Join(t.TempDir(), "config.py")
			var source strings.Builder
			source.WriteString("class Config:\n")
			for i := 0; i < 20; i++ {
				source.WriteString("    if enabled:\n        value = 1\n")
			}
			require.NoError(t, os.WriteFile(path, []byte(source.String()), 0o644))
			return path
		},
		map[string]interface{}{"analyses": []interface{}{"complexity"}},
		(*mcp.HandlerSet).HandleAnalyzeCode,
	)

	require.False(t, res.IsError)
	var output struct {
		Summary struct {
			TotalClassScopes              int `json:"total_class_scopes"`
			HighComplexityClassScopeCount int `json:"high_complexity_class_scope_count"`
		} `json:"summary"`
	}
	require.NoError(t, json.Unmarshal([]byte(mcplib.GetTextFromContent(res.Content[0])), &output))
	assert.Equal(t, 1, output.Summary.TotalClassScopes)
	assert.Equal(t, 1, output.Summary.HighComplexityClassScopeCount)
}

func TestHandleAnalyzeCode_RecursiveOmittedUsesProjectConfig(t *testing.T) {
	configDir := t.TempDir()
	configFile := filepath.Join(configDir, ".pyscn.toml")
	require.NoError(t, os.WriteFile(configFile, []byte("[analysis]\nrecursive = false\n"), 0o644))

	arguments := map[string]interface{}{
		"analyses":    []interface{}{"complexity"},
		"output_mode": "full",
	}
	res := runToolTestWithConfig(
		t,
		setupNestedTestProject,
		arguments,
		configFile,
		(*mcp.HandlerSet).HandleAnalyzeCode,
	)
	require.False(t, res.IsError)

	text := mcplib.GetTextFromContent(res.Content[0])
	var result struct {
		Summary struct {
			TotalFiles int `json:"total_files"`
		} `json:"summary"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &result))
	assert.Equal(t, 1, result.Summary.TotalFiles)
}

func TestHandleAnalyzeCode_RecursiveOverrideUpdatesFullResponse(t *testing.T) {
	configDir := t.TempDir()
	configFile := filepath.Join(configDir, ".pyscn.toml")
	require.NoError(t, os.WriteFile(configFile, []byte("[analysis]\nrecursive = false\n"), 0o644))

	arguments := map[string]interface{}{
		"analyses":    []interface{}{"complexity"},
		"output_mode": "full",
		"recursive":   true,
	}
	res := runToolTestWithConfig(
		t,
		setupNestedTestProject,
		arguments,
		configFile,
		(*mcp.HandlerSet).HandleAnalyzeCode,
	)
	require.False(t, res.IsError)

	text := mcplib.GetTextFromContent(res.Content[0])
	var result struct {
		Complexity struct {
			Request struct {
				Recursive bool `json:"recursive"`
			} `json:"request"`
		} `json:"complexity"`
		Summary struct {
			TotalFiles int `json:"total_files"`
		} `json:"summary"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &result))
	assert.Equal(t, 2, result.Summary.TotalFiles)
	assert.True(t, result.Complexity.Request.Recursive)
}

func TestHandleAnalyzeCodeExplicitCommunitiesOverrideDisabledConfig(t *testing.T) {
	t.Parallel()

	fixtureRoot := func(t *testing.T) string {
		rootDir, err := os.Getwd()
		require.NoError(t, err)
		return filepath.Join(filepath.Dir(rootDir), "testdata", "python", "community_bridge")
	}
	arguments := map[string]interface{}{
		"analyses":    []interface{}{"communities"},
		"output_mode": "full",
	}

	res := runToolTestWithConfig(
		t,
		fixtureRoot,
		arguments,
		setupCommunitiesDisabledConfig(t),
		(*mcp.HandlerSet).HandleAnalyzeCode,
	)

	require.False(t, res.IsError)
	require.Greater(t, len(res.Content), 0)
	text := mcplib.GetTextFromContent(res.Content[0])
	var result map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &result))
	require.Contains(t, result, "community_analysis")
}

func TestHandleCheckComplexity(t *testing.T) {

	errTrue := true

	tests := map[string]struct {
		args    args
		isError *bool
	}{
		"invalid_arguments": {
			args:    args{arguments: "not-a-map"},
			isError: &errTrue,
		},
		"path_missing": {
			args:    args{arguments: map[string]interface{}{}},
			isError: &errTrue,
		},
		"path_not_exist": {
			args: args{
				arguments: map[string]interface{}{
					"path": "/non/existing/file.py",
				},
			},
			isError: &errTrue,
		},
		"success_single_file": {
			args: args{
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
				arguments: map[string]interface{}{},
			},
		},
	}

	for name, tc := range tests {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := runToolTest(
				t,
				tc.args.setupFS,
				tc.args.arguments,
				(*mcp.HandlerSet).HandleCheckComplexity,
			)

			if tc.isError != nil {
				require.Equal(t, *tc.isError, res.IsError)
				return
			}

			require.False(t, res.IsError)
			require.NotEmpty(t, res.Content)

		})
	}
}

func TestHandleCheckComplexityReportsClassExecutionScope(t *testing.T) {
	setup := func(t *testing.T) string {
		t.Helper()
		var source strings.Builder
		source.WriteString("class Config:\n")
		for i := 0; i < 11; i++ {
			source.WriteString("    if enabled:\n        value = 1\n")
		}
		source.WriteString("\ndef resolve(value):\n")
		for i := 0; i < 10; i++ {
			source.WriteString("    if value:\n        value -= 1\n")
		}
		source.WriteString("    return value\n")
		path := filepath.Join(t.TempDir(), "config.py")
		require.NoError(t, os.WriteFile(path, []byte(source.String()), 0o644))
		return path
	}

	res := runToolTest(
		t,
		setup,
		map[string]interface{}{
			"max_complexity": float64(0),
			"min_complexity": float64(12),
			"max_results":    float64(1),
			"output_mode":    "summary",
		},
		(*mcp.HandlerSet).HandleCheckComplexity,
	)

	require.False(t, res.IsError)
	require.NotEmpty(t, res.Content)
	var result struct {
		Issues  []string `json:"issues"`
		Summary struct {
			TotalFunctions         int     `json:"total_functions"`
			TotalClassScopes       int     `json:"total_class_scopes"`
			TotalIssues            int     `json:"total_issues"`
			MaxComplexity          int     `json:"max_complexity"`
			MaxScopeComplexity     int     `json:"max_scope_complexity"`
			AverageComplexity      float64 `json:"average_complexity"`
			AverageScopeComplexity float64 `json:"average_scope_complexity"`
		} `json:"summary"`
	}
	require.NoError(t, json.Unmarshal([]byte(mcplib.GetTextFromContent(res.Content[0])), &result))
	require.Len(t, result.Issues, 1)
	assert.Contains(t, result.Issues[0], "class scope Config is too complex (12 > 10)")
	assert.Equal(t, 2, result.Summary.TotalFunctions)
	assert.Equal(t, 1, result.Summary.TotalClassScopes)
	assert.Equal(t, 1, result.Summary.TotalIssues)
	assert.Equal(t, 11, result.Summary.MaxComplexity)
	assert.Equal(t, 12, result.Summary.MaxScopeComplexity)
	assert.InDelta(t, 6, result.Summary.AverageComplexity, 1e-9)
	assert.InDelta(t, 8, result.Summary.AverageScopeComplexity, 1e-9)

	full := runToolTest(
		t,
		setup,
		map[string]interface{}{
			"max_complexity": float64(0),
			"min_complexity": float64(12),
			"output_mode":    "full",
		},
		(*mcp.HandlerSet).HandleCheckComplexity,
	)
	require.False(t, full.IsError)
	var fullResult struct {
		Functions   []domain.FunctionComplexity `json:"functions"`
		ClassScopes []domain.FunctionComplexity `json:"class_scopes"`
	}
	require.NoError(t, json.Unmarshal([]byte(mcplib.GetTextFromContent(full.Content[0])), &fullResult))
	visibleIssues := 0
	for _, scope := range append(fullResult.Functions, fullResult.ClassScopes...) {
		if scope.Metrics.Complexity > 10 {
			visibleIssues++
		}
	}
	assert.Equal(t, visibleIssues, result.Summary.TotalIssues)
}

func TestHandleCheckCoupling(t *testing.T) {
	errTrue := true

	tests := map[string]struct {
		args    args
		isError *bool
	}{
		"happy_path_summary": {
			args: args{
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
				arguments: map[string]interface{}{
					"output_mode": "summary",
				},
			},
		},
		"happy_path_full": {
			args: args{
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
				arguments: map[string]interface{}{
					"output_mode": "full",
				},
			},
		},
		"invalid_arguments": {
			args: args{
				arguments: "bad",
			},
			isError: &errTrue,
		},
		"path_missing": {
			args: args{
				arguments: map[string]interface{}{},
			},
			isError: &errTrue,
		},
		"path_not_exist": {
			args: args{
				arguments: map[string]interface{}{
					"path": "/non/existing/file.py",
				},
			},
			isError: &errTrue,
		},
	}

	for name, tc := range tests {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := runToolTest(
				t,
				tc.args.setupFS,
				tc.args.arguments,
				(*mcp.HandlerSet).HandleCheckCoupling,
			)

			if tc.isError != nil {
				require.Equal(t, *tc.isError, res.IsError)
				return
			}

			require.False(t, res.IsError)
			require.NotEmpty(t, res.Content)

			outText := mcplib.GetTextFromContent(res.Content[0])

			if argsMap, ok := tc.args.arguments.(map[string]interface{}); ok {
				if argsMap["output_mode"] == "summary" {
					var out map[string]interface{}
					require.NoError(t, json.Unmarshal([]byte(outText), &out))
					assert.Contains(t, out, "summary")
				}
			}
		})
	}

}
func TestHandleDetectClones(t *testing.T) {

	errTrue := true

	tests := map[string]struct {
		args    args
		isError *bool
	}{
		"invalid_arguments": {
			args:    args{arguments: "bad"},
			isError: &errTrue,
		},
		"path_missing": {
			args:    args{arguments: map[string]interface{}{}},
			isError: &errTrue,
		},
		"path_not_exist": {
			args: args{
				arguments: map[string]interface{}{
					"path": "/non/existing/file.py",
				},
			},
			isError: &errTrue,
		},
		"success_summary": {
			args: args{
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
				arguments: map[string]interface{}{},
			},
		},
		"success_detailed": {
			args: args{
				arguments: map[string]interface{}{
					"output_mode": "detailed",
				},
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
			},
		},
		"success_clone_only": {
			args: args{
				arguments: map[string]interface{}{
					"analyses": []interface{}{"clone"},
				},
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
			},
		},
	}

	for name, tc := range tests {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := runToolTest(
				t,
				tc.args.setupFS,
				tc.args.arguments,
				(*mcp.HandlerSet).HandleDetectClones,
			)

			if tc.isError != nil {
				require.Equal(t, *tc.isError, res.IsError)
				return
			}

			require.False(t, res.IsError)
			require.NotEmpty(t, res.Content)
		})
	}

}

func TestHandleFindDeadCode(t *testing.T) {

	errTrue := true

	tests := map[string]struct {
		args    args
		isError *bool
	}{
		"happy_path_warning": {
			args: args{
				arguments: map[string]interface{}{
					"min_severity": "warning",
				},
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
			},
		},
		"happy_path_info": {
			args: args{
				arguments: map[string]interface{}{
					"min_severity": "info",
				},
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
			},
		},
		"happy_path_critical": {
			args: args{
				arguments: map[string]interface{}{
					"min_severity": "critical",
				},
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
			},
		},
		"happy_path_default_severity": {
			args: args{
				setupFS: func(t *testing.T) string {
					return setupTestFile(t, "classes.py")
				},
				arguments: map[string]interface{}{},
			},
		},
		"invalid_arguments": {
			args: args{
				arguments: "bad",
			},
			isError: &errTrue,
		},
		"path_missing": {
			args: args{
				arguments: map[string]interface{}{},
			},
			isError: &errTrue,
		},
		"path_not_exist": {
			args: args{
				arguments: map[string]interface{}{
					"path": "/non/existing/file.py",
				},
			},
			isError: &errTrue,
		},
	}

	for name, tc := range tests {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := runToolTest(
				t,
				tc.args.setupFS,
				tc.args.arguments,
				(*mcp.HandlerSet).HandleFindDeadCode,
			)

			if tc.isError != nil {
				require.Equal(t, *tc.isError, res.IsError)
				return
			}

			require.False(t, res.IsError)
			require.NotEmpty(t, res.Content)

			text := mcplib.GetTextFromContent(res.Content[0])
			var out map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(text), &out))
			assert.Contains(t, out, "summary")
		})
	}
}

func TestHandleFindDeadCodeDetailedLabelsClassScope(t *testing.T) {
	res := runToolTest(
		t,
		func(t *testing.T) string {
			path := filepath.Join(t.TempDir(), "class_scope.py")
			source := `class Config:
    raise RuntimeError("stop")
    mode = "unreachable"

    def resolve(self):
        return self.mode
        print("unreachable")
`
			require.NoError(t, os.WriteFile(path, []byte(source), 0o644))
			return path
		},
		map[string]interface{}{
			"min_severity": "info",
			"output_mode":  "detailed",
		},
		(*mcp.HandlerSet).HandleFindDeadCode,
	)

	require.False(t, res.IsError)
	var output struct {
		Issues []struct {
			Function   string                   `json:"function"`
			ScopeKind  domain.AnalysisScopeKind `json:"scope_kind"`
			ScopeLabel string                   `json:"scope_label"`
		} `json:"issues"`
		Summary struct {
			TotalIssues int `json:"total_issues"`
		} `json:"summary"`
	}
	require.NoError(t, json.Unmarshal([]byte(mcplib.GetTextFromContent(res.Content[0])), &output))
	assert.Equal(t, 2, output.Summary.TotalIssues)

	var classIssue *struct {
		Function   string                   `json:"function"`
		ScopeKind  domain.AnalysisScopeKind `json:"scope_kind"`
		ScopeLabel string                   `json:"scope_label"`
	}
	for i := range output.Issues {
		if output.Issues[i].ScopeKind == domain.AnalysisScopeClass {
			classIssue = &output.Issues[i]
			break
		}
	}
	require.NotNil(t, classIssue)
	assert.Equal(t, "Config", classIssue.Function)
	assert.Equal(t, "class scope Config", classIssue.ScopeLabel)
}

func TestHandleGetHealthScore(t *testing.T) {
	errTrue := true

	tests := map[string]struct {
		args    args
		isError *bool
		check   func(t *testing.T, result map[string]interface{})
	}{
		"happy_path_single_file": {
			args: args{
				setupFS:   func(t *testing.T) string { return setupTestFile(t, "classes.py") },
				arguments: map[string]interface{}{},
			},
			check: func(t *testing.T, result map[string]interface{}) {
				assert.Equal(t, false, result["partial"])
				assert.Equal(t, []interface{}{}, result["diagnostics"])
				assert.Equal(t, []interface{}{}, result["failures"])
				categories, ok := result["category_scores"].(map[string]interface{})
				require.True(t, ok)
				assert.Contains(t, categories, "architecture_score")
				summary, ok := result["summary"].(map[string]interface{})
				require.True(t, ok)
				assert.Equal(t, float64(1), summary["total_files"])
				assert.Equal(t, float64(1), summary["analyzed_files"])
				assert.Equal(t, float64(0), summary["skipped_files"])
			},
		},
		"partial_result_preserves_diagnostics": {
			args: args{
				setupFS: func(t *testing.T) string {
					projectDir := t.TempDir()
					require.NoError(t, os.WriteFile(filepath.Join(projectDir, "broken.py"), []byte("def broken(:\n"), 0o644))
					return projectDir
				},
				arguments: map[string]interface{}{},
			},
			isError: &errTrue,
			check: func(t *testing.T, result map[string]interface{}) {
				assert.Equal(t, true, result["partial"])
				assert.Equal(t, false, result["is_healthy"])
				diagnostics, ok := result["diagnostics"].([]interface{})
				require.True(t, ok)
				require.Len(t, diagnostics, 1)
				failures, ok := result["failures"].([]interface{})
				require.True(t, ok)
				assert.Empty(t, failures)
			},
		},
		"invalid_arguments": {
			args:    args{arguments: "bad"},
			isError: &errTrue,
		},
		"path_missing": {
			args:    args{arguments: map[string]interface{}{}},
			isError: &errTrue,
		},
		"path_not_exist": {
			args: args{arguments: map[string]interface{}{
				"path": "/non/existing/file.py",
			}},
			isError: &errTrue,
		},
	}

	for name, tc := range tests {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			res := runToolTest(t, tc.args.setupFS, tc.args.arguments, (*mcp.HandlerSet).HandleGetHealthScore)
			if tc.isError != nil {
				require.Equal(t, *tc.isError, res.IsError)
			}
			if tc.check == nil {
				return
			}
			require.NotEmpty(t, res.Content)
			text := mcplib.GetTextFromContent(res.Content[0])
			var result map[string]interface{}
			require.NoError(t, json.Unmarshal([]byte(text), &result))
			tc.check(t, result)
		})
	}
}

func TestHandleGetHealthScoreExplainsClassScopePenalty(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), ".pyscn.toml")
	require.NoError(t, os.WriteFile(configFile, []byte("[complexity]\nreport_unchanged = true\n"), 0o644))
	res := runToolTestWithConfig(
		t,
		func(t *testing.T) string {
			t.Helper()
			path := filepath.Join(t.TempDir(), "config.py")
			var source strings.Builder
			source.WriteString("class Config:\n")
			for i := 0; i < 20; i++ {
				source.WriteString("    if enabled:\n        value = 1\n")
			}
			require.NoError(t, os.WriteFile(path, []byte(source.String()), 0o644))
			return path
		},
		map[string]interface{}{},
		configFile,
		(*mcp.HandlerSet).HandleGetHealthScore,
	)

	require.False(t, res.IsError)
	rawOutput := mcplib.GetTextFromContent(res.Content[0])
	var output struct {
		Summary struct {
			TotalClassScopes              int `json:"total_class_scopes"`
			MaxClassComplexity            int `json:"max_class_complexity"`
			HighComplexityClassScopeCount int `json:"high_complexity_class_scope_count"`
		} `json:"summary"`
	}
	require.NoError(t, json.Unmarshal([]byte(rawOutput), &output))
	assert.Equal(t, 1, output.Summary.TotalClassScopes, rawOutput)
	assert.Equal(t, 21, output.Summary.MaxClassComplexity)
	assert.Equal(t, 1, output.Summary.HighComplexityClassScopeCount)
}

func TestHandleCheckCoupling_RespectsConfig(t *testing.T) {
	t.Parallel()

	const couplingSource = `import pkg as ns
from external import Alpha, Beta, IgnoredDep


class Coupled(IgnoredDep, Exception):
    def __init__(self):
        self.items: list = []
        self.mapping: dict = {}

    def run(self):
        a = Alpha()
        b = Beta()
        c = ns.First()
        d = ns.Second()
        return a, b, c, d


class Isolated:
    def noop(self):
        return 1
`

	const nestedSource = `from external import Gamma, Delta


class NestedCoupled:
    def run(self):
        return Gamma(), Delta()
`

	writeProject := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "coupling.py"), []byte(couplingSource), 0o644))
		nested := filepath.Join(dir, "nested")
		require.NoError(t, os.Mkdir(nested, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(nested, "deep.py"), []byte(nestedSource), 0o644))
		return dir
	}

	callCoupling := func(t *testing.T, configPath, targetPath string, extraArgs map[string]interface{}) *mcplib.CallToolResult {
		t.Helper()
		deps := mcp.NewDependencies(nil, configPath)
		h := mcp.NewHandlerSet(deps)
		arguments := map[string]interface{}{
			"path":        targetPath,
			"output_mode": "full",
		}
		for k, v := range extraArgs {
			arguments[k] = v
		}
		res, err := h.HandleCheckCoupling(context.Background(), mcplib.CallToolRequest{
			Params: mcplib.CallToolParams{
				Arguments: arguments,
			},
		})
		require.NoError(t, err)
		return res
	}

	decodeFull := func(t *testing.T, res *mcplib.CallToolResult) domain.CBOResponse {
		t.Helper()
		require.False(t, res.IsError, "unexpected tool error: %v", res.Content)
		require.NotEmpty(t, res.Content)
		var out domain.CBOResponse
		require.NoError(t, json.Unmarshal([]byte(mcplib.GetTextFromContent(res.Content[0])), &out))
		return out
	}

	findClass := func(classes []domain.ClassCoupling, name string) *domain.ClassCoupling {
		for i := range classes {
			if classes[i].Name == name {
				return &classes[i]
			}
		}
		return nil
	}

	t.Run("explicit_pyscn_toml_cbo_settings", func(t *testing.T) {
		t.Parallel()
		dir := writeProject(t)
		cfgPath := filepath.Join(t.TempDir(), ".pyscn.toml")
		cfgContent := `[cbo]
ignore_names = ["IgnoredDep"]
low_threshold = 1
medium_threshold = 2
include_builtins = true
include_imports = true
group_namespace_imports = false
show_zeros = true
min_cbo = 0
max_cbo = 20
`
		require.NoError(t, os.WriteFile(cfgPath, []byte(cfgContent), 0o644))

		out := decodeFull(t, callCoupling(t, cfgPath, filepath.Join(dir, "coupling.py"), nil))

		coupled := findClass(out.Classes, "Coupled")
		require.NotNil(t, coupled)
		assert.NotContains(t, coupled.Metrics.DependentClasses, "IgnoredDep")
		assert.Contains(t, coupled.Metrics.DependentClasses, "ns.First")
		assert.Contains(t, coupled.Metrics.DependentClasses, "ns.Second")
		assert.Contains(t, coupled.Metrics.DependentClasses, "Exception")
		assert.Equal(t, 2, coupled.Metrics.TypeHintDependencies)
		assert.Equal(t, 5, coupled.Metrics.CouplingCount)
		assert.Equal(t, domain.RiskLevelHigh, coupled.RiskLevel)

		isolated := findClass(out.Classes, "Isolated")
		require.NotNil(t, isolated, "show_zeros=true should include CBO=0 classes")
		assert.Equal(t, 0, isolated.Metrics.CouplingCount)

		cfgMap, ok := out.Config.(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, float64(1), cfgMap["low_threshold"])
		assert.Equal(t, float64(2), cfgMap["medium_threshold"])
		assert.Equal(t, float64(20), cfgMap["max_cbo"])
		assert.Equal(t, true, cfgMap["show_zeros"])
		assert.Equal(t, true, cfgMap["include_builtins"])
		assert.Equal(t, false, cfgMap["group_namespace_imports"])

		summaryRes := callCoupling(t, cfgPath, filepath.Join(dir, "coupling.py"), map[string]interface{}{
			"output_mode": "summary",
			"min_cbo":     float64(4),
		})
		require.False(t, summaryRes.IsError)
		var summaryOut struct {
			Issues  []string `json:"issues"`
			Summary struct {
				HighCouplingClasses int `json:"high_coupling_classes"`
				TotalClasses        int `json:"total_classes"`
				MaxCBO              int `json:"max_cbo"`
			} `json:"summary"`
		}
		require.NoError(t, json.Unmarshal([]byte(mcplib.GetTextFromContent(summaryRes.Content[0])), &summaryOut))
		assert.Equal(t, 2, summaryOut.Summary.TotalClasses)
		assert.Equal(t, 5, summaryOut.Summary.MaxCBO)
		assert.Equal(t, 1, summaryOut.Summary.HighCouplingClasses)
		require.Len(t, summaryOut.Issues, 1)
		assert.Contains(t, summaryOut.Issues[0], "Coupled has high coupling (CBO=5)")
	})

	t.Run("include_imports_false_and_min_max_cbo_filters", func(t *testing.T) {
		t.Parallel()
		dir := writeProject(t)

		noImportsCfg := filepath.Join(t.TempDir(), ".pyscn.toml")
		require.NoError(t, os.WriteFile(noImportsCfg, []byte("[cbo]\ninclude_imports = false\nshow_zeros = true\n"), 0o644))
		noImportsOut := decodeFull(t, callCoupling(t, noImportsCfg, filepath.Join(dir, "coupling.py"), nil))
		coupledNoImports := findClass(noImportsOut.Classes, "Coupled")
		require.NotNil(t, coupledNoImports)
		assert.Equal(t, 0, coupledNoImports.Metrics.ImportDependencies)
		cfgMap, ok := noImportsOut.Config.(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, false, cfgMap["include_imports"])

		rangeCfg := filepath.Join(t.TempDir(), ".pyscn.toml")
		require.NoError(t, os.WriteFile(rangeCfg, []byte("[cbo]\nmin_cbo = 3\nmax_cbo = 3\n"), 0o644))
		rangeOut := decodeFull(t, callCoupling(t, rangeCfg, filepath.Join(dir, "coupling.py"), nil))
		assert.Empty(t, rangeOut.Classes, "Coupled (CBO=4) should be filtered out by max_cbo=3")
		assert.Equal(t, 2, rangeOut.Summary.TotalClasses)
	})

	t.Run("pyproject_toml_auto_discovery_and_analysis_recursive", func(t *testing.T) {
		t.Parallel()
		dir := writeProject(t)
		pyproject := `[project]
name = "sample"

[tool.pyscn.analysis]
recursive = false

[tool.pyscn.cbo]
ignore_names = ["IgnoredDep"]
low_threshold = 1
medium_threshold = 2
show_zeros = true
`
		require.NoError(t, os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte(pyproject), 0o644))

		out := decodeFull(t, callCoupling(t, "", dir, nil))

		assert.Nil(t, findClass(out.Classes, "NestedCoupled"), "recursive=false in pyproject.toml should skip nested/deep.py")
		coupled := findClass(out.Classes, "Coupled")
		require.NotNil(t, coupled)
		assert.Equal(t, 3, coupled.Metrics.CouplingCount)
		assert.Equal(t, domain.RiskLevelHigh, coupled.RiskLevel)
		assert.NotNil(t, findClass(out.Classes, "Isolated"))
	})

	t.Run("default_without_config_preserves_existing_behavior", func(t *testing.T) {
		t.Parallel()
		dir := writeProject(t)

		out := decodeFull(t, callCoupling(t, "", dir, nil))

		assert.NotNil(t, findClass(out.Classes, "NestedCoupled"), "default recursive=true should include nested/deep.py")
		coupled := findClass(out.Classes, "Coupled")
		require.NotNil(t, coupled)
		assert.Equal(t, 4, coupled.Metrics.CouplingCount)
		assert.Equal(t, domain.RiskLevelMedium, coupled.RiskLevel)
		assert.Nil(t, findClass(out.Classes, "Isolated"), "default show_zeros=false should hide CBO=0 classes")
	})

	t.Run("invalid_explicit_config_returns_error", func(t *testing.T) {
		t.Parallel()
		dir := writeProject(t)
		missingCfg := filepath.Join(t.TempDir(), "missing.pyscn.toml")

		res := callCoupling(t, missingCfg, filepath.Join(dir, "coupling.py"), nil)
		assert.True(t, res.IsError)
		require.NotEmpty(t, res.Content)
		assert.Contains(t, mcplib.GetTextFromContent(res.Content[0]), "coupling analysis failed")
	})
}
