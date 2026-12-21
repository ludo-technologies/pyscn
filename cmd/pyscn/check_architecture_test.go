package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
