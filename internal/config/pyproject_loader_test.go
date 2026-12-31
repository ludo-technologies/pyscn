package config

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadComplexityFromPyprojectToml(t *testing.T) {
	// Create temporary directory
	tempDir := t.TempDir()

	// Create pyproject.toml with complexity settings
	configContent := `[tool.pyscn.complexity]
	enabled = false
	report_unchanged = false
	low_threshold = 4
	medium_threshold = 6
	max_complexity = 10
	min_complexity = 2
`
	configPath := filepath.Join(tempDir, "pyproject.toml")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	// Load config
	config, err := LoadPyprojectConfig(tempDir)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Verify complexity settings were loaded
	if config.ComplexityEnabled == nil || *config.ComplexityEnabled {
		t.Errorf("Expected enabled false, got %v", config.ComplexityEnabled)
	}
	if config.ComplexityReportUnchanged == nil || *config.ComplexityReportUnchanged {
		t.Errorf("Expected report_unchanged false, got %v", config.ComplexityReportUnchanged)
	}
	if config.ComplexityLowThreshold != 4 {
		t.Errorf("Expected low_threshold 4, got %d", config.ComplexityLowThreshold)
	}
	if config.ComplexityMediumThreshold != 6 {
		t.Errorf("Expected medium_threshold 6, got %d", config.ComplexityMediumThreshold)
	}
	if config.ComplexityMaxComplexity != 10 {
		t.Errorf("Expected max_complexity 10, got %d", config.ComplexityMaxComplexity)
	}
	if config.ComplexityMinComplexity != 2 {
		t.Errorf("Expected min_complexity 2, got %d", config.ComplexityMinComplexity)
	}
}

func TestLoadComplexityAndClonesFromPyprojectToml(t *testing.T) {
	// Create temporary directory
	tempDir := t.TempDir()

	// Create pyproject.toml with both complexity and clones settings
	configContent := `[tool.pyscn.complexity]
low_threshold = 3
medium_threshold = 5

[tool.pyscn.clones]
min_lines = 10
min_nodes = 20
`
	configPath := filepath.Join(tempDir, "pyproject.toml")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	// Load config
	config, err := LoadPyprojectConfig(tempDir)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Verify complexity settings were loaded
	if config.ComplexityLowThreshold != 3 {
		t.Errorf("Expected low_threshold 3, got %d", config.ComplexityLowThreshold)
	}
	if config.ComplexityMediumThreshold != 5 {
		t.Errorf("Expected medium_threshold 5, got %d", config.ComplexityMediumThreshold)
	}

	// Verify clones settings were also loaded
	if config.Analysis.MinLines != 10 {
		t.Errorf("Expected min_lines 10, got %d", config.Analysis.MinLines)
	}
	if config.Analysis.MinNodes != 20 {
		t.Errorf("Expected min_nodes 20, got %d", config.Analysis.MinNodes)
	}
}

// An explicit lsh_similarity_threshold = 0 disables the feature Jaccard floor,
// so it must not fall back to the default like an unset key does.
func TestLoadLSHSimilarityThresholdFromPyprojectToml(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    float64
	}{
		{"unset", "[tool.pyscn.clones]\nmin_lines = 10\n", 0.50},
		{"explicit zero", "[tool.pyscn.clones]\nlsh_similarity_threshold = 0.0\n", 0},
		{"explicit value", "[tool.pyscn.clones]\nlsh_similarity_threshold = 0.7\n", 0.7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tempDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(tempDir, "pyproject.toml"), []byte(tt.content), 0644); err != nil {
				t.Fatalf("Failed to write config file: %v", err)
			}
			config, err := LoadPyprojectConfig(tempDir)
			if err != nil {
				t.Fatalf("Failed to load config: %v", err)
			}
			if config.LSH.SimilarityThreshold != tt.want {
				t.Errorf("Expected lsh_similarity_threshold %v, got %v", tt.want, config.LSH.SimilarityThreshold)
			}
		})
	}
}

func TestLoadArchitectureLayersAndRulesFromPyprojectToml(t *testing.T) {
	tempDir := t.TempDir()

	configContent := `[tool.pyscn.architecture]
enabled = true

[[tool.pyscn.architecture.layers]]
name = "api"
description = "API layer"
packages = ["myapp.api"]

[[tool.pyscn.architecture.layers]]
name = "domain"
description = "Domain layer"
packages = ["myapp.domain"]

[[tool.pyscn.architecture.rules]]
from = "api"
allow = ["domain"]
deny = ["infrastructure"]
`
	configPath := filepath.Join(tempDir, "pyproject.toml")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	config, err := LoadPyprojectConfig(tempDir)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	if len(config.ArchitectureLayers) != 2 {
		t.Fatalf("Expected 2 layers, got %d", len(config.ArchitectureLayers))
	}
	if config.ArchitectureLayers[0].Name != "api" {
		t.Errorf("Expected layer[0].Name 'api', got %q", config.ArchitectureLayers[0].Name)
	}
	if config.ArchitectureLayers[1].Name != "domain" {
		t.Errorf("Expected layer[1].Name 'domain', got %q", config.ArchitectureLayers[1].Name)
	}
	if len(config.ArchitectureLayers[0].Packages) != 1 || config.ArchitectureLayers[0].Packages[0] != "myapp.api" {
		t.Errorf("Expected layer[0].Packages ['myapp.api'], got %v", config.ArchitectureLayers[0].Packages)
	}

	if len(config.ArchitectureRules) != 1 {
		t.Fatalf("Expected 1 rule, got %d", len(config.ArchitectureRules))
	}
	if config.ArchitectureRules[0].From != "api" {
		t.Errorf("Expected rule[0].From 'api', got %q", config.ArchitectureRules[0].From)
	}
	if len(config.ArchitectureRules[0].Allow) != 1 || config.ArchitectureRules[0].Allow[0] != "domain" {
		t.Errorf("Expected rule[0].Allow ['domain'], got %v", config.ArchitectureRules[0].Allow)
	}
	if len(config.ArchitectureRules[0].Deny) != 1 || config.ArchitectureRules[0].Deny[0] != "infrastructure" {
		t.Errorf("Expected rule[0].Deny ['infrastructure'], got %v", config.ArchitectureRules[0].Deny)
	}
}

func TestPyprojectTomlPriority(t *testing.T) {
	// Create temporary directory
	tempDir := t.TempDir()

	// Create both .pyscn.toml and pyproject.toml
	// .pyscn.toml should have priority
	pyscnContent := `[complexity]
low_threshold = 5
`
	pyprojectContent := `[tool.pyscn.complexity]
low_threshold = 10
`

	pyscnPath := filepath.Join(tempDir, ".pyscn.toml")
	if err := os.WriteFile(pyscnPath, []byte(pyscnContent), 0644); err != nil {
		t.Fatalf("Failed to write .pyscn.toml: %v", err)
	}

	pyprojectPath := filepath.Join(tempDir, "pyproject.toml")
	if err := os.WriteFile(pyprojectPath, []byte(pyprojectContent), 0644); err != nil {
		t.Fatalf("Failed to write pyproject.toml: %v", err)
	}

	// Load config using TOML loader (which checks .pyscn.toml first)
	loader := NewTomlConfigLoader()
	config, err := loader.LoadConfig(tempDir)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Verify .pyscn.toml was used (priority)
	if config.ComplexityLowThreshold != 5 {
		t.Errorf("Expected .pyscn.toml value 5, got %d (pyproject.toml should be ignored)", config.ComplexityLowThreshold)
	}
}

func TestLoadDIFromPyprojectToml(t *testing.T) {
	tempDir := t.TempDir()

	configContent := `[tool.pyscn.di]
enabled = true
min_severity = "error"
constructor_param_threshold = 8
`
	configPath := filepath.Join(tempDir, "pyproject.toml")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	config, err := LoadPyprojectConfig(tempDir)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	if config.DIEnabled == nil || !*config.DIEnabled {
		t.Errorf("Expected di.enabled true, got %v", config.DIEnabled)
	}
	if config.DIMinSeverity != "error" {
		t.Errorf("Expected di.min_severity error, got %s", config.DIMinSeverity)
	}
	if config.DIConstructorParamThreshold != 8 {
		t.Errorf("Expected di.constructor_param_threshold 8, got %d", config.DIConstructorParamThreshold)
	}
}

func TestLoadMockDataFromPyprojectToml(t *testing.T) {
	tempDir := t.TempDir()

	configContent := `[tool.pyscn.mock_data]
enabled = true
min_severity = "error"
sort_by = "location"
ignore_tests = false
keywords = ["dummy", "stub"]
domains = ["example.test"]
ignore_patterns = ["fixtures/*.py"]
`
	configPath := filepath.Join(tempDir, "pyproject.toml")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	var warnBuf bytes.Buffer
	originalWriter := configWarningWriter
	configWarningWriter = &warnBuf
	defer func() { configWarningWriter = originalWriter }()

	config, err := LoadPyprojectConfig(tempDir)
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	if warnBuf.Len() != 0 {
		t.Errorf("Expected no unknown key warnings, got %q", warnBuf.String())
	}
	if config.MockDataEnabled == nil || !*config.MockDataEnabled {
		t.Errorf("Expected mock_data.enabled true, got %v", config.MockDataEnabled)
	}
	if config.MockDataMinSeverity != "error" {
		t.Errorf("Expected mock_data.min_severity error, got %q", config.MockDataMinSeverity)
	}
	if config.MockDataSortBy != "location" {
		t.Errorf("Expected mock_data.sort_by location, got %q", config.MockDataSortBy)
	}
	if config.MockDataIgnoreTests == nil || *config.MockDataIgnoreTests {
		t.Errorf("Expected mock_data.ignore_tests false, got %v", config.MockDataIgnoreTests)
	}
	if want := []string{"dummy", "stub"}; !reflect.DeepEqual(config.MockDataKeywords, want) {
		t.Errorf("Expected mock_data.keywords %v, got %v", want, config.MockDataKeywords)
	}
	if want := []string{"example.test"}; !reflect.DeepEqual(config.MockDataDomains, want) {
		t.Errorf("Expected mock_data.domains %v, got %v", want, config.MockDataDomains)
	}
	if want := []string{"fixtures/*.py"}; !reflect.DeepEqual(config.MockDataIgnorePatterns, want) {
		t.Errorf("Expected mock_data.ignore_patterns %v, got %v", want, config.MockDataIgnorePatterns)
	}
}
