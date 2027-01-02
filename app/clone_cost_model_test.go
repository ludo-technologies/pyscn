package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
	svc "github.com/ludo-technologies/pyscn/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const costModelFixturePython = `def compute_price(rows, scale):
    a1 = rows[0] + 1
    a2 = rows[1] + 2
    a3 = rows[2] + 3
    a4 = rows[3] + 4
    a5 = rows[4] + 5
    a6 = rows[5] + 6
    total = (a1 + a2 + a3 + a4 + a5 + a6) * scale
    return total


def compute_stock(items, factor):
    a1 = items[0] + 1
    a2 = items[1] + 2
    a3 = items[2] + 3
    a4 = items[3] + 4
    a5 = items[4] + 50
    a6 = items[5] + 60
    result = (a1 + a2 + a3 + a4 + a5 + a6) * factor
    return result
`

func writeCostModelFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	pyFile := filepath.Join(dir, "clones.py")
	require.NoError(t, os.WriteFile(pyFile, []byte(costModelFixturePython), 0o644))
	return dir, pyFile
}

func runCloneUseCaseWithConfig(t *testing.T, pyFile, configPath string) (*domain.CloneResponse, error) {
	t.Helper()
	uc := NewCloneUseCase(
		svc.NewCloneService(),
		svc.NewFileReader(),
		svc.NewCloneOutputFormatter(),
		svc.NewCloneConfigurationLoader(),
	)
	return uc.ExecuteAndReturn(context.Background(), domain.CloneRequest{
		Paths:      []string{pyFile},
		ConfigPath: configPath,
	})
}

func runSnapshotCloneWithConfig(t *testing.T, pyFile, configPath string) (*domain.CloneResponse, error) {
	t.Helper()
	snapshot := svc.BuildProjectSnapshot(context.Background(), []string{pyFile})
	uc := NewSnapshotCloneUseCase(
		svc.NewCloneService(),
		svc.NewFileReader(),
		svc.NewCloneOutputFormatter(),
		svc.NewCloneConfigurationLoader(),
	)
	return uc.analyzeSnapshotRequest(context.Background(), snapshot, domain.CloneRequest{
		Paths:      []string{pyFile},
		ConfigPath: configPath,
	})
}

func TestCloneUseCase_CostModelTypeFromConfig(t *testing.T) {
	configFiles := []struct {
		name     string
		filename string
		header   string
	}{
		{name: "pyscn_toml", filename: ".pyscn.toml", header: "[clones]\n"},
		{name: "pyproject_toml", filename: "pyproject.toml", header: "[tool.pyscn.clones]\n"},
	}

	runners := []struct {
		name string
		run  func(t *testing.T, pyFile, configPath string) (*domain.CloneResponse, error)
	}{
		{name: "execute", run: runCloneUseCaseWithConfig},
		{name: "snapshot", run: runSnapshotCloneWithConfig},
	}

	for _, cfgFile := range configFiles {
		t.Run(cfgFile.name, func(t *testing.T) {
			for _, runner := range runners {
				t.Run(runner.name, func(t *testing.T) {
					dir, pyFile := writeCostModelFixture(t)

					runModel := func(model string) *domain.ClonePair {
						t.Helper()
						cfgDir := filepath.Join(dir, runner.name+"-"+model)
						require.NoError(t, os.MkdirAll(cfgDir, 0o755))
						cfgPath := filepath.Join(cfgDir, cfgFile.filename)
						content := cfgFile.header
						if model != "unset" {
							content += "cost_model_type = \"" + model + "\"\n"
						}
						require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o644))

						resp, err := runner.run(t, pyFile, cfgPath)
						require.NoError(t, err)
						require.Len(t, resp.ClonePairs, 1, "expected one clone pair for model %s", model)
						return resp.ClonePairs[0]
					}

					unsetPair := runModel("unset")
					pythonPair := runModel("python")
					defaultPair := runModel("default")
					weightedPair := runModel("weighted")

					assert.Equal(t, pythonPair.Distance, unsetPair.Distance, "omitted cost_model_type should match python")
					assert.Equal(t, pythonPair.Similarity, unsetPair.Similarity, "omitted cost_model_type should match python")

					assert.Greater(t, defaultPair.Distance, pythonPair.Distance, "default cost model should assign higher rename distance than python")
					assert.Less(t, defaultPair.Similarity, pythonPair.Similarity, "default cost model should yield lower similarity than python")

					assert.Less(t, weightedPair.Distance, pythonPair.Distance, "weighted cost model should scale rename distance below python")
					assert.Greater(t, weightedPair.Similarity, pythonPair.Similarity, "weighted cost model should yield higher similarity than python")
					assert.InDelta(t, pythonPair.Distance*0.8, weightedPair.Distance, 1e-9, "pure-rename weighted distance should be 0.8x python distance")
				})
			}
		})
	}

	t.Run("rejects_invalid_cost_model_type", func(t *testing.T) {
		dir, pyFile := writeCostModelFixture(t)
		cfgPath := filepath.Join(dir, ".pyscn.toml")
		require.NoError(t, os.WriteFile(cfgPath, []byte("[clones]\ncost_model_type = \"invalid\"\n"), 0o644))

		_, err := runCloneUseCaseWithConfig(t, pyFile, cfgPath)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cost_model_type")
	})
}
