package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
)

const layeredConfigHeader = `
[[architecture.layers]]
name = "domain"
packages = ["domain"]

[[architecture.layers]]
name = "presentation"
packages = ["api"]

[[architecture.rules]]
from = "domain"
`

// writeLayeredProject writes a project whose domain layer imports its
// presentation layer, with the given .pyscn.toml ("" writes no config), and
// returns its directory.
func writeLayeredProject(t *testing.T, config string) string {
	t.Helper()

	dir := t.TempDir()
	files := map[string]string{
		"app/__init__.py":        "",
		"app/domain/__init__.py": "",
		"app/domain/order.py":    "\"\"\"Orders.\"\"\"\n\nfrom app.api.server import serve\n",
		"app/api/__init__.py":    "",
		"app/api/server.py":      "def serve():\n    return 1\n",
	}
	if config != "" {
		files[".pyscn.toml"] = config
	}
	for name, source := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func runCheckForTest(t *testing.T, args ...string) (error, string) {
	t.Helper()

	cobraCmd := NewCheckCommand().CreateCobraCommand()
	var stderr bytes.Buffer
	cobraCmd.SetErr(&stderr)
	cobraCmd.SetArgs(args)
	err := cobraCmd.Execute()
	return err, stderr.String()
}

// A denied layer dependency must fail the gate, both when the config asks for
// it with fail_on_violations and when the command line selects arch (issue #902).
func TestCheckFailsOnLayerViolation(t *testing.T) {
	denyRule := layeredConfigHeader + "deny = [\"presentation\"]\n"
	tests := []struct {
		name   string
		config string
		args   []string
	}{
		{
			name:   "fail_on_violations enables the gate by default",
			config: "[architecture]\nfail_on_violations = true\n" + denyRule,
		},
		{
			name:   "select arch",
			config: denyRule,
			args:   []string{"--select", "arch"},
		},
		{
			name:   "select arch overrides architecture.enabled = false",
			config: "[architecture]\nenabled = false\n" + denyRule,
			args:   []string{"--select", "arch"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err, stderr := runCheckForTest(t, append(tt.args, writeLayeredProject(t, tt.config))...)
			if err == nil {
				t.Fatalf("expected the layer violation to fail the check: %s", stderr)
			}
			if got := exitCodeFor(err); got != exitCodeQualityIssues {
				t.Fatalf("expected quality exit code %d, got %d: %s", exitCodeQualityIssues, got, stderr)
			}
			want := filepath.Join("app", "domain", "order.py") + ":3:1: layer violation: app.domain.order -> app.api.server"
			if !strings.Contains(stderr, want) {
				t.Fatalf("expected %q in output, got: %s", want, stderr)
			}
		})
	}
}

func TestCheckPassesWithoutGatedLayerViolation(t *testing.T) {
	denyRule := layeredConfigHeader + "deny = [\"presentation\"]\n"
	tests := []struct {
		name     string
		config   string
		args     []string
		wantNote bool
	}{
		{
			name:   "arch is opt-in without fail_on_violations",
			config: denyRule,
		},
		{
			name:   "select without arch wins over fail_on_violations",
			config: "[architecture]\nfail_on_violations = true\n" + denyRule,
			args:   []string{"--select", "complexity"},
		},
		{
			name:   "warn rule is not an error",
			config: "[architecture]\nfail_on_violations = true\n" + layeredConfigHeader + "warn = [\"presentation\"]\n",
		},
		{
			// analyze reports this edge as an error from auto-detected layers.
			name:     "auto-detected layers do not gate",
			args:     []string{"--select", "arch"},
			wantNote: true,
		},
		{
			name:     "neutral_prefixes alone leave the layers auto-detected",
			config:   "[architecture]\nneutral_prefixes = [\"app.utils\"]\n",
			args:     []string{"--select", "arch"},
			wantNote: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err, stderr := runCheckForTest(t, append(tt.args, writeLayeredProject(t, tt.config))...)
			if err != nil {
				t.Fatalf("expected the check to pass, got %v: %s", err, stderr)
			}
			if strings.Contains(stderr, "layer violation") {
				t.Fatalf("expected no layer violation in output, got: %s", stderr)
			}
			if got := strings.Contains(stderr, "layer rules are not checked"); got != tt.wantNote {
				t.Fatalf("expected note presence %v, got: %s", tt.wantNote, stderr)
			}
		})
	}
}

const pyprojectLayeredDenyConfig = `
[tool.pyscn.architecture]
validate_layers = false
fail_on_violations = true

[[tool.pyscn.architecture.layers]]
name = "domain"
packages = ["domain"]

[[tool.pyscn.architecture.layers]]
name = "presentation"
packages = ["api"]

[[tool.pyscn.architecture.rules]]
from = "domain"
deny = ["presentation"]
`

func writeLayeredProjectWithConfigFile(t *testing.T, configName, config string, extraFiles map[string]string) string {
	t.Helper()

	dir := writeLayeredProject(t, "")
	if configName != "" && config != "" {
		if err := os.WriteFile(filepath.Join(dir, configName), []byte(config), 0o644); err != nil {
			t.Fatalf("write %s: %v", configName, err)
		}
	}
	for name, source := range extraFiles {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func TestCheckHonorsValidateLayersFalse(t *testing.T) {
	denyRule := layeredConfigHeader + "deny = [\"presentation\"]\n"

	tests := []struct {
		name       string
		configName string
		config     string
		args       []string
	}{
		{
			name:       "pyscn toml select arch",
			configName: ".pyscn.toml",
			config:     "[architecture]\nvalidate_layers = false\n" + denyRule,
			args:       []string{"--select", "arch"},
		},
		{
			name:       "pyscn toml fail_on_violations",
			configName: ".pyscn.toml",
			config:     "[architecture]\nvalidate_layers = false\nfail_on_violations = true\n" + denyRule,
		},
		{
			name:       "pyproject toml select arch",
			configName: "pyproject.toml",
			config:     pyprojectLayeredDenyConfig,
			args:       []string{"--select", "arch"},
		},
		{
			name:       "pyproject toml fail_on_violations",
			configName: "pyproject.toml",
			config:     pyprojectLayeredDenyConfig,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeLayeredProjectWithConfigFile(t, tt.configName, tt.config, nil)
			err, stderr := runCheckForTest(t, append(tt.args, dir)...)
			if err != nil {
				t.Fatalf("expected check to pass with validate_layers = false, got %v: %s", err, stderr)
			}
			if strings.Contains(stderr, "layer violation") {
				t.Fatalf("expected no layer violation in output, got: %s", stderr)
			}
		})
	}

	t.Run("cohesion error still fails check when validate_layers is false", func(t *testing.T) {
		config := "[architecture]\nvalidate_layers = false\ncohesion_violation_severity = \"error\"\n" + denyRule
		extra := map[string]string{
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
		dir := writeLayeredProjectWithConfigFile(t, ".pyscn.toml", config, extra)
		err, stderr := runCheckForTest(t, "--select", "arch", dir)
		if err == nil {
			t.Fatalf("expected cohesion error to fail check: %s", stderr)
		}
		if got := exitCodeFor(err); got != exitCodeQualityIssues {
			t.Fatalf("expected quality exit code %d, got %d: %s", exitCodeQualityIssues, got, stderr)
		}
		if strings.Contains(stderr, "layer violation") {
			t.Fatalf("expected no layer violation in output, got: %s", stderr)
		}
		if !strings.Contains(stderr, "cohesion violation") {
			t.Fatalf("expected cohesion violation in output, got: %s", stderr)
		}
	})
}

func TestAnalyzeHonorsValidateLayersFalse(t *testing.T) {
	denyRule := layeredConfigHeader + "deny = [\"presentation\"]\n"

	runAnalyze := func(t *testing.T, dir string) domain.AnalyzeResponse {
		t.Helper()
		var output bytes.Buffer
		cmd := NewAnalyzeCmd()
		cmd.SetOut(&output)
		cmd.SetErr(io.Discard)
		cmd.SetArgs([]string{"--json", "--output", "-", "--no-open", "--select", "deps", dir})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("analyze deps: %v", err)
		}
		var report domain.AnalyzeResponse
		if err := json.Unmarshal(output.Bytes(), &report); err != nil {
			t.Fatalf("decode JSON report: %v", err)
		}
		return report
	}

	for _, tt := range []struct {
		name               string
		configName         string
		config             string
		wantLayerViolation bool
	}{
		{
			name:               "pyscn toml validate_layers false",
			configName:         ".pyscn.toml",
			config:             "[architecture]\nvalidate_layers = false\n" + denyRule,
			wantLayerViolation: false,
		},
		{
			name:               "pyproject toml validate_layers false",
			configName:         "pyproject.toml",
			config:             pyprojectLayeredDenyConfig,
			wantLayerViolation: false,
		},
		{
			name:               "default validate_layers true reports layer violation",
			configName:         ".pyscn.toml",
			config:             denyRule,
			wantLayerViolation: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeLayeredProjectWithConfigFile(t, tt.configName, tt.config, nil)
			report := runAnalyze(t, dir)
			if report.System == nil || report.System.ArchitectureAnalysis == nil {
				t.Fatal("missing architecture analysis result")
			}
			arch := report.System.ArchitectureAnalysis
			if arch.LayerAnalysis == nil {
				t.Fatal("missing layer analysis result")
			}
			if tt.wantLayerViolation {
				if arch.LayerAnalysis.LayersAnalyzed == 0 || len(arch.LayerAnalysis.LayerViolations) == 0 {
					t.Fatalf("expected layer violations when validate_layers is enabled, got %+v", arch.LayerAnalysis)
				}
				return
			}
			if arch.LayerAnalysis.LayersAnalyzed != 0 {
				t.Fatalf("expected 0 layers analyzed, got %d", arch.LayerAnalysis.LayersAnalyzed)
			}
			if len(arch.LayerAnalysis.LayerViolations) != 0 {
				t.Fatalf("expected no layer violations, got %+v", arch.LayerAnalysis.LayerViolations)
			}
			for _, v := range arch.Violations {
				if v.Type == domain.ViolationTypeLayer {
					t.Fatalf("unexpected layer violation: %+v", v)
				}
			}
			if arch.CohesionAnalysis == nil || arch.ResponsibilityAnalysis == nil {
				t.Fatalf("expected cohesion and responsibility analyses to remain active: cohesion=%v responsibility=%v",
					arch.CohesionAnalysis != nil, arch.ResponsibilityAnalysis != nil)
			}
		})
	}
}
