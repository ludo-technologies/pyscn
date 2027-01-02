package mcp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ludo-technologies/pyscn/app"
	"github.com/ludo-technologies/pyscn/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildAnalyzeUseCase_WiresCommunityAnalysis(t *testing.T) {
	fixtureRoot, err := filepath.Abs(filepath.Join("..", "testdata", "python", "mvc_app"))
	require.NoError(t, err)

	uc, err := buildAnalyzeUseCase(service.NewFileReader())
	require.NoError(t, err)

	response, err := uc.Execute(context.Background(), app.AnalyzeUseCaseConfig{
		SkipComplexity:  true,
		SkipDeadCode:    true,
		SkipClones:      true,
		SkipCBO:         true,
		SkipLCOM:        true,
		SkipSystem:      true,
		SkipCommunities: false,
	}, []string{fixtureRoot})
	require.NoError(t, err)
	require.NotNil(t, response)
	require.NotNil(t, response.Communities)
	assert.Greater(t, response.Communities.TotalCommunities, 0)
}

func TestBuildAnalyzeUseCase_CommunityRespectsConfig(t *testing.T) {
	fixtureRoot, err := filepath.Abs(filepath.Join("..", "testdata", "python", "community_bridge"))
	require.NoError(t, err)

	uc, err := buildAnalyzeUseCase(service.NewFileReader())
	require.NoError(t, err)

	t.Run("explicit_config_applied", func(t *testing.T) {
		cfgPath := filepath.Join(t.TempDir(), ".pyscn.toml")
		cfgContent := `[communities]
min_community_size = 2
report_bridge_modules = false
resolution = 1.5
`
		require.NoError(t, os.WriteFile(cfgPath, []byte(cfgContent), 0o644))

		response, err := uc.Execute(context.Background(), app.AnalyzeUseCaseConfig{
			SkipComplexity:  true,
			SkipDeadCode:    true,
			SkipClones:      true,
			SkipCBO:         true,
			SkipLCOM:        true,
			SkipSystem:      true,
			SkipCommunities: false,
			ConfigFile:      cfgPath,
		}, []string{fixtureRoot})
		require.NoError(t, err)
		require.NotNil(t, response)
		require.NotNil(t, response.Communities)

		assert.Greater(t, response.Communities.BridgeModuleCount, 0)
		assert.Empty(t, response.Communities.BridgeModules, "report_bridge_modules=false should omit bridge modules")

		cfgMap, ok := response.Communities.Config.(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, 2, cfgMap["min_community_size"])
		assert.Equal(t, false, cfgMap["report_bridge_modules"])
		assert.InDelta(t, 1.5, cfgMap["resolution"], 1e-9)
	})

	t.Run("default_without_config_preserves_existing_behavior", func(t *testing.T) {
		response, err := uc.Execute(context.Background(), app.AnalyzeUseCaseConfig{
			SkipComplexity:  true,
			SkipDeadCode:    true,
			SkipClones:      true,
			SkipCBO:         true,
			SkipLCOM:        true,
			SkipSystem:      true,
			SkipCommunities: false,
		}, []string{fixtureRoot})
		require.NoError(t, err)
		require.NotNil(t, response)
		require.NotNil(t, response.Communities)

		assert.Greater(t, response.Communities.BridgeModuleCount, 0)
		assert.NotEmpty(t, response.Communities.BridgeModules)
	})
}
