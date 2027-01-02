package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
)

// TestSystemAnalysisConfigurationLoader_MergeConfigOverrideEqualsDefault verifies
// that an override value which happens to equal the domain default (here the
// text output format) still takes precedence over the base config. Previously a
// `!= domain.OutputFormatText` guard silently dropped such overrides.
func TestSystemAnalysisConfigurationLoader_MergeConfigOverrideEqualsDefault(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()

	base := loader.LoadDefaultConfig("")
	base.OutputFormat = domain.OutputFormatJSON

	override := &domain.SystemAnalysisRequest{
		OutputFormat: domain.OutputFormatText,
	}

	merged := loader.MergeConfig(base, override)

	if merged.OutputFormat != domain.OutputFormatText {
		t.Errorf("expected output format %q to override base, got %q", domain.OutputFormatText, merged.OutputFormat)
	}
}

func TestSystemAnalysisConfigurationLoaderLoadsConfiguredProjectRoot(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, ".pyscn.toml")
	if err := os.WriteFile(configPath, []byte("project_root = \"src\"\n"), 0o644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	request, err := NewSystemAnalysisConfigurationLoader().LoadConfig(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	want := filepath.Join(root, "src")
	if request.ProjectRoot != want {
		t.Fatalf("expected project root %q, got %q", want, request.ProjectRoot)
	}
}

// TestSystemAnalysisConfigurationLoader_MergeConfigZeroValueKeepsBase verifies
// that a zero-valued override ("no CLI flags set") preserves all base values.
func TestSystemAnalysisConfigurationLoader_MergeConfigZeroValueKeepsBase(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()

	base := loader.LoadDefaultConfig("")
	base.OutputFormat = domain.OutputFormatJSON
	base.MinCohesion = 0.9
	base.MaxResponsibilities = 7
	base.IncludeStdLib = domain.BoolPtr(true)

	override := &domain.SystemAnalysisRequest{}

	merged := loader.MergeConfig(base, override)

	if merged.OutputFormat != domain.OutputFormatJSON {
		t.Errorf("expected output format %q preserved, got %q", domain.OutputFormatJSON, merged.OutputFormat)
	}
	if merged.MinCohesion != 0.9 {
		t.Errorf("expected min cohesion 0.9 preserved, got %f", merged.MinCohesion)
	}
	if merged.MaxResponsibilities != 7 {
		t.Errorf("expected max responsibilities 7 preserved, got %d", merged.MaxResponsibilities)
	}
	if !domain.BoolValue(merged.IncludeStdLib, false) {
		t.Errorf("expected include_stdlib true preserved, got %v", merged.IncludeStdLib)
	}
}

func TestSystemAnalysisConfigurationLoader_MergesExplicitProjectRoot(t *testing.T) {
	loader := NewSystemAnalysisConfigurationLoader()
	base := loader.LoadDefaultConfig("")
	base.ProjectRoot = "inferred"

	merged := loader.MergeConfig(base, &domain.SystemAnalysisRequest{ProjectRoot: "explicit"})
	if merged.ProjectRoot != "explicit" {
		t.Fatalf("expected explicit project root to override base, got %q", merged.ProjectRoot)
	}
}

func TestSystemAnalysisConfigurationLoader_ValidateLayers(t *testing.T) {
	tests := []struct {
		name     string
		fileName string
		content  string
		want     bool
	}{
		{
			name:     "pyscn toml validate_layers false",
			fileName: ".pyscn.toml",
			content:  "[architecture]\nvalidate_layers = false\n",
			want:     false,
		},
		{
			name:     "pyscn toml validate_layers true",
			fileName: ".pyscn.toml",
			content:  "[architecture]\nvalidate_layers = true\n",
			want:     true,
		},
		{
			name:     "pyscn toml validate_layers omitted defaults true",
			fileName: ".pyscn.toml",
			content:  "[architecture]\nmin_cohesion = 0.6\n",
			want:     true,
		},
		{
			name:     "pyproject toml validate_layers false",
			fileName: "pyproject.toml",
			content:  "[tool.pyscn.architecture]\nvalidate_layers = false\n",
			want:     false,
		},
		{
			name:     "pyproject toml validate_layers true",
			fileName: "pyproject.toml",
			content:  "[tool.pyscn.architecture]\nvalidate_layers = true\n",
			want:     true,
		},
		{
			name:     "pyproject toml validate_layers omitted defaults true",
			fileName: "pyproject.toml",
			content:  "[tool.pyscn.architecture]\nmin_cohesion = 0.6\n",
			want:     true,
		},
	}

	loader := NewSystemAnalysisConfigurationLoader()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), tt.fileName)
			if err := os.WriteFile(configPath, []byte(tt.content), 0o644); err != nil {
				t.Fatalf("failed to write %s: %v", tt.fileName, err)
			}

			req, err := loader.LoadConfig(configPath)
			if err != nil {
				t.Fatalf("LoadConfig(%s) failed: %v", tt.fileName, err)
			}
			if req.ValidateArchitecture == nil {
				t.Fatalf("ValidateArchitecture should not be nil")
			}
			if *req.ValidateArchitecture != tt.want {
				t.Fatalf("ValidateArchitecture = %v, want %v", *req.ValidateArchitecture, tt.want)
			}

			merged := loader.MergeConfig(req, &domain.SystemAnalysisRequest{})
			if merged.ValidateArchitecture == nil || *merged.ValidateArchitecture != tt.want {
				t.Fatalf("MergeConfig with zero override did not preserve ValidateArchitecture=%v, got %v", tt.want, merged.ValidateArchitecture)
			}
		})
	}
}
