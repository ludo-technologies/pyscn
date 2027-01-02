package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
)

func TestMockDataServiceAnalyzeSnapshotHonorsCancellationWithoutParsedFiles(t *testing.T) {
	brokenPath := filepath.Join(t.TempDir(), "broken.py")
	if err := os.WriteFile(brokenPath, []byte("def broken(:\n"), 0o644); err != nil {
		t.Fatalf("write broken source: %v", err)
	}
	snapshot := BuildProjectSnapshot(context.Background(), []string{brokenPath})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := NewMockDataService().AnalyzeSnapshot(ctx, snapshot, *domain.DefaultMockDataRequest())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestMockDataServiceUsesRequestDetectorConfig(t *testing.T) {
	tempDir := t.TempDir()
	sourcePath := filepath.Join(tempDir, "data.py")
	if err := os.WriteFile(sourcePath, []byte("productionfixture = 42\n"), 0o644); err != nil {
		t.Fatalf("failed to write source file: %v", err)
	}

	req := *domain.DefaultMockDataRequest()
	req.Paths = []string{sourcePath}
	req.Keywords = []string{"productionfixture"}

	response, err := NewMockDataService().Analyze(context.Background(), req)
	if err != nil {
		t.Fatalf("Analyze returned an error: %v", err)
	}
	if len(response.Files) != 1 || len(response.Files[0].Findings) == 0 {
		t.Fatalf("expected a finding from the request keyword, got: %#v", response.Files)
	}
}

func TestMockDataServiceUsesRequestDomains(t *testing.T) {
	tempDir := t.TempDir()
	sourcePath := filepath.Join(tempDir, "data.py")
	if err := os.WriteFile(sourcePath, []byte("endpoint = \"corp.internal\"\n"), 0o644); err != nil {
		t.Fatalf("failed to write source file: %v", err)
	}

	req := *domain.DefaultMockDataRequest()
	req.Paths = []string{sourcePath}
	req.Keywords = []string{"not-present"}
	req.Domains = []string{"corp.internal"}

	response, err := NewMockDataService().Analyze(context.Background(), req)
	if err != nil {
		t.Fatalf("Analyze returned an error: %v", err)
	}
	if len(response.Files) != 1 || len(response.Files[0].Findings) == 0 {
		t.Fatalf("expected a finding from the request domain, got: %#v", response.Files)
	}
}

func TestMockDataServiceWithConfigKeepsConstructorDetector(t *testing.T) {
	tempDir := t.TempDir()
	sourcePath := filepath.Join(tempDir, "data.py")
	if err := os.WriteFile(sourcePath, []byte("constructiononly = 42\n"), 0o644); err != nil {
		t.Fatalf("failed to write source file: %v", err)
	}

	req := *domain.DefaultMockDataRequest()
	req.Paths = []string{sourcePath}

	response, err := NewMockDataServiceWithConfig([]string{"constructiononly"}, nil).Analyze(context.Background(), req)
	if err != nil {
		t.Fatalf("Analyze returned an error: %v", err)
	}
	if len(response.Files) != 1 || len(response.Files[0].Findings) == 0 {
		t.Fatalf("expected constructor-provided detector config to remain authoritative, got: %#v", response.Files)
	}
}

func TestMockDataServiceUsesIgnorePatterns(t *testing.T) {
	tempDir := t.TempDir()
	sourcePath := filepath.Join(tempDir, "ignored.py")
	if err := os.WriteFile(sourcePath, []byte("email = \"test@example.com\"\n"), 0o644); err != nil {
		t.Fatalf("failed to write source file: %v", err)
	}

	req := *domain.DefaultMockDataRequest()
	req.Paths = []string{sourcePath}
	req.IgnorePatterns = []string{`ignored\.py$`}

	response, err := NewMockDataService().Analyze(context.Background(), req)
	if err != nil {
		t.Fatalf("Analyze returned an error: %v", err)
	}
	if response.Summary.TotalFiles != 0 || len(response.Files) != 0 {
		t.Fatalf("expected ignored file to be skipped, got summary=%#v files=%#v", response.Summary, response.Files)
	}
}

func TestMockDataServiceRejectsInvalidIgnorePattern(t *testing.T) {
	req := *domain.DefaultMockDataRequest()
	req.Paths = []string{"data.py"}
	req.IgnorePatterns = []string{"["}

	if _, err := NewMockDataService().Analyze(context.Background(), req); err == nil {
		t.Fatal("expected invalid ignore pattern to return an error")
	}
}

func TestMockDataServiceReportsParseDiagnostics(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "broken.py")
	if err := os.WriteFile(sourcePath, []byte("def broken(:\n"), 0o644); err != nil {
		t.Fatalf("write broken source: %v", err)
	}
	req := *domain.DefaultMockDataRequest()
	req.Paths = []string{sourcePath}
	req.IgnoreTests = domain.BoolPtr(false)

	response, err := NewMockDataService().Analyze(context.Background(), req)
	if err != nil {
		t.Fatalf("analyze broken source: %v", err)
	}
	if len(response.Diagnostics) != 1 || response.Diagnostics[0].Code != domain.DiagnosticCodeParse {
		t.Fatalf("expected typed parse diagnostic, got %+v", response.Diagnostics)
	}
	if len(response.Failures) != 0 {
		t.Fatalf("parse diagnostics must not be execution failures: %+v", response.Failures)
	}
}

func TestMockDataServiceAnalyzeSnapshotDoesNotReadSourceFiles(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "data.py")
	if err := os.WriteFile(sourcePath, []byte("email = \"test@example.com\"\n"), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	snapshot := BuildProjectSnapshot(context.Background(), []string{sourcePath})
	if err := os.Remove(sourcePath); err != nil {
		t.Fatalf("remove captured source: %v", err)
	}
	req := *domain.DefaultMockDataRequest()
	req.IgnoreTests = domain.BoolPtr(false)

	response, err := NewMockDataService().AnalyzeSnapshot(context.Background(), snapshot, req)
	if err != nil {
		t.Fatalf("analyze snapshot: %v", err)
	}
	if response.Summary.TotalFiles != 1 || response.Summary.TotalFindings == 0 {
		t.Fatalf("expected captured source findings, got %+v", response.Summary)
	}
}

func TestMockDataServiceAnalyzeSnapshotHonorsFileSelection(t *testing.T) {
	projectRoot := t.TempDir()
	includedPath := filepath.Join(projectRoot, "included.py")
	excludedPath := filepath.Join(projectRoot, "migrations", "excluded.py")
	if err := os.MkdirAll(filepath.Dir(excludedPath), 0o755); err != nil {
		t.Fatalf("create migrations directory: %v", err)
	}
	for _, path := range []string{includedPath, excludedPath} {
		if err := os.WriteFile(path, []byte("email = \"test@example.com\"\n"), 0o644); err != nil {
			t.Fatalf("write source %s: %v", path, err)
		}
	}
	snapshot := BuildProjectSnapshotWithOptions(context.Background(), []string{includedPath, excludedPath}, ProjectSnapshotOptions{ProjectRoot: projectRoot})
	req := *domain.DefaultMockDataRequest()
	req.IgnoreTests = domain.BoolPtr(false)
	req.IncludePatterns = []string{"included.py", "**/migrations/**"}
	req.ExcludePatterns = []string{"**/migrations/**"}

	response, err := NewMockDataService().AnalyzeSnapshot(context.Background(), snapshot, req)
	if err != nil {
		t.Fatalf("analyze snapshot: %v", err)
	}
	if response.Summary.TotalFiles != 1 || len(response.Files) != 1 || response.Files[0].FilePath != includedPath {
		t.Fatalf("expected only the selected implementation file, got summary=%+v files=%+v", response.Summary, response.Files)
	}
}

// writeProjectUnderTestDirectory writes source to app.py and tests/helper.py
// of a project checked out under a directory named "test".
func writeProjectUnderTestDirectory(t *testing.T, source string) (appPath, testPath string) {
	t.Helper()
	projectRoot := filepath.Join(t.TempDir(), "test", "myproject")
	appPath = filepath.Join(projectRoot, "app.py")
	testPath = filepath.Join(projectRoot, "tests", "helper.py")
	if err := os.MkdirAll(filepath.Dir(testPath), 0o755); err != nil {
		t.Fatalf("create tests directory: %v", err)
	}
	for path, content := range map[string]string{
		filepath.Join(projectRoot, "pyproject.toml"): "",
		appPath:  source,
		testPath: source,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	return appPath, testPath
}

func TestMockDataServiceIgnoresTestDirectoriesAboveProjectRoot(t *testing.T) {
	ctx := context.Background()
	appPath, testPath := writeProjectUnderTestDirectory(t, "email = \"test@example.com\"\n")
	req := *domain.DefaultMockDataRequest()
	req.Paths = []string{appPath, testPath}
	service := NewMockDataService()

	tests := []struct {
		name    string
		analyze func() ([]domain.FileMockData, error)
	}{
		{"Analyze", func() ([]domain.FileMockData, error) {
			response, err := service.Analyze(ctx, req)
			if err != nil {
				return nil, err
			}
			return response.Files, nil
		}},
		{"AnalyzeSnapshot", func() ([]domain.FileMockData, error) {
			response, err := service.AnalyzeSnapshot(ctx, BuildProjectSnapshot(ctx, req.Paths), req)
			if err != nil {
				return nil, err
			}
			return response.Files, nil
		}},
		{"AnalyzeFile", func() ([]domain.FileMockData, error) {
			var files []domain.FileMockData
			for _, path := range req.Paths {
				file, err := service.AnalyzeFile(ctx, path, req)
				if err != nil {
					return nil, err
				}
				if file.HasFindings() {
					files = append(files, *file)
				}
			}
			return files, nil
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files, err := tt.analyze()
			if err != nil {
				t.Fatalf("analyze project: %v", err)
			}
			if len(files) != 1 || files[0].FilePath != appPath {
				t.Fatalf("expected findings only in app.py, got %+v", files)
			}
		})
	}
}
