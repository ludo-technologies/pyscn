package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const (
	// pyscnTomlFileName is the dedicated config file discovered during search.
	pyscnTomlFileName = ".pyscn.toml"
	// pyprojectTomlFileName may carry config in its [tool.pyscn] section.
	pyprojectTomlFileName = "pyproject.toml"
	// gitEntryName marks a repository root and bounds the upward config search.
	gitEntryName = ".git"
)

// PyscnTomlConfig represents the structure of .pyscn.toml
type PyscnTomlConfig struct {
	// ProjectRoot is resolved relative to the directory containing the config file.
	ProjectRoot    string                   `toml:"project_root"`
	Complexity     ComplexityTomlConfig     `toml:"complexity"`      // [complexity] section
	DeadCode       DeadCodeTomlConfig       `toml:"dead_code"`       // [dead_code] section
	Output         OutputTomlConfig         `toml:"output"`          // [output] section
	Analysis       AnalysisTomlConfig       `toml:"analysis"`        // [analysis] section
	Cbo            CboTomlConfig            `toml:"cbo"`             // [cbo] section
	Lcom           LcomTomlConfig           `toml:"lcom"`            // [lcom] section
	Architecture   ArchitectureTomlConfig   `toml:"architecture"`    // [architecture] section
	SystemAnalysis SystemAnalysisTomlConfig `toml:"system_analysis"` // [system_analysis] section
	Dependencies   DependenciesTomlConfig   `toml:"dependencies"`    // [dependencies] section
	Communities    CommunitiesTomlConfig    `toml:"communities"`     // [communities] section
	Clones         ClonesConfig             `toml:"clones"`          // [clones] section - unified flat structure
	MockData       MockDataTomlConfig       `toml:"mock_data"`       // [mock_data] section
	DI             DITomlConfig             `toml:"di"`              // [di] section
}

// ComplexityTomlConfig represents the [complexity] section
type ComplexityTomlConfig struct {
	Enabled                      *bool `toml:"enabled"`                        // pointer to detect unset
	ReportUnchanged              *bool `toml:"report_unchanged"`               // pointer to detect unset
	LowThreshold                 *int  `toml:"low_threshold"`                  // pointer to detect unset
	MediumThreshold              *int  `toml:"medium_threshold"`               // pointer to detect unset
	CognitiveComplexityThreshold *int  `toml:"cognitive_complexity_threshold"` // pointer to detect unset
	NestingDepthThreshold        *int  `toml:"nesting_depth_threshold"`        // pointer to detect unset

	FunctionSLOCWarnThreshold     *int `toml:"function_sloc_warn_threshold"`     // pointer to detect unset
	FunctionSLOCCriticalThreshold *int `toml:"function_sloc_critical_threshold"` // pointer to detect unset

	MaxComplexity *int `toml:"max_complexity"` // pointer to detect unset
	MinComplexity *int `toml:"min_complexity"` // pointer to detect unset
}

// DeadCodeTomlConfig represents the [dead_code] section
type DeadCodeTomlConfig struct {
	Enabled                   *bool    `toml:"enabled"`
	MinSeverity               string   `toml:"min_severity"`
	ShowContext               *bool    `toml:"show_context"`
	ContextLines              *int     `toml:"context_lines"`
	SortBy                    string   `toml:"sort_by"`
	DetectAfterReturn         *bool    `toml:"detect_after_return"`
	DetectAfterBreak          *bool    `toml:"detect_after_break"`
	DetectAfterContinue       *bool    `toml:"detect_after_continue"`
	DetectAfterRaise          *bool    `toml:"detect_after_raise"`
	DetectUnreachableBranches *bool    `toml:"detect_unreachable_branches"`
	IgnorePatterns            []string `toml:"ignore_patterns"`
}

// OutputTomlConfig represents the [output] section
type OutputTomlConfig struct {
	Format        string `toml:"format"`
	ShowDetails   *bool  `toml:"show_details"`
	SortBy        string `toml:"sort_by"`
	MinComplexity *int   `toml:"min_complexity"`
	Directory     string `toml:"directory"`
}

// AnalysisTomlConfig represents the [analysis] section
type AnalysisTomlConfig struct {
	IncludePatterns []string `toml:"include_patterns"`
	ExcludePatterns []string `toml:"exclude_patterns"`
	Recursive       *bool    `toml:"recursive"`
	FollowSymlinks  *bool    `toml:"follow_symlinks"`

	includePatternsSet bool
}

func (c *AnalysisTomlConfig) hasIncludePatterns() bool {
	return c != nil && c.includePatternsSet
}

// CboTomlConfig represents the [cbo] section
type CboTomlConfig struct {
	Enabled               *bool    `toml:"enabled"`
	LowThreshold          *int     `toml:"low_threshold"`
	MediumThreshold       *int     `toml:"medium_threshold"`
	MinCbo                *int     `toml:"min_cbo"`
	MaxCbo                *int     `toml:"max_cbo"`
	ShowZeros             *bool    `toml:"show_zeros"`
	IncludeBuiltins       *bool    `toml:"include_builtins"`
	IncludeImports        *bool    `toml:"include_imports"`
	GroupNamespaceImports *bool    `toml:"group_namespace_imports"`
	IgnoreNames           []string `toml:"ignore_names"`
}

// LcomTomlConfig represents the [lcom] section
type LcomTomlConfig struct {
	LowThreshold    *int `toml:"low_threshold"`
	MediumThreshold *int `toml:"medium_threshold"`
}

// ArchitectureTomlConfig represents the [architecture] section
type ArchitectureTomlConfig struct {
	Enabled                         *bool                 `toml:"enabled"`
	ValidateLayers                  *bool                 `toml:"validate_layers"`
	ValidateCohesion                *bool                 `toml:"validate_cohesion"`
	ValidateResponsibility          *bool                 `toml:"validate_responsibility"`
	MinCohesion                     *float64              `toml:"min_cohesion"`
	MaxCoupling                     *int                  `toml:"max_coupling"`
	MaxResponsibilities             *int                  `toml:"max_responsibilities"`
	LayerViolationSeverity          string                `toml:"layer_violation_severity"`
	CohesionViolationSeverity       string                `toml:"cohesion_violation_severity"`
	ResponsibilityViolationSeverity string                `toml:"responsibility_violation_severity"`
	ShowAllViolations               *bool                 `toml:"show_all_violations"`
	GroupByType                     *bool                 `toml:"group_by_type"`
	IncludeSuggestions              *bool                 `toml:"include_suggestions"`
	MaxViolationsToShow             *int                  `toml:"max_violations_to_show"`
	CustomPatterns                  []string              `toml:"custom_patterns"`
	AllowedPatterns                 []string              `toml:"allowed_patterns"`
	ForbiddenPatterns               []string              `toml:"forbidden_patterns"`
	StrictMode                      *bool                 `toml:"strict_mode"`
	FailOnViolations                *bool                 `toml:"fail_on_violations"`
	NeutralPrefixes                 []string              `toml:"neutral_prefixes"`
	Style                           string                `toml:"style"`
	Layers                          []LayerDefinitionToml `toml:"layers"`
	Rules                           []LayerRuleToml       `toml:"rules"`
}

// LayerDefinitionToml represents a layer definition in TOML
type LayerDefinitionToml struct {
	Name        string   `toml:"name"`
	Description string   `toml:"description"`
	Packages    []string `toml:"packages"`
	IsAbstract  bool     `toml:"is_abstract"`
}

// LayerRuleToml represents a layer rule in TOML
type LayerRuleToml struct {
	From        string   `toml:"from"`
	Allow       []string `toml:"allow"`
	Deny        []string `toml:"deny"`
	Warn        []string `toml:"warn"`
	Description string   `toml:"description"`
}

// SystemAnalysisTomlConfig represents the [system_analysis] section
type SystemAnalysisTomlConfig struct {
	Enabled               *bool `toml:"enabled"`
	EnableDependencies    *bool `toml:"enable_dependencies"`
	EnableArchitecture    *bool `toml:"enable_architecture"`
	UseComplexityData     *bool `toml:"use_complexity_data"`
	UseClonesData         *bool `toml:"use_clones_data"`
	UseDeadCodeData       *bool `toml:"use_dead_code_data"`
	GenerateUnifiedReport *bool `toml:"generate_unified_report"`
}

// CommunitiesTomlConfig represents the [communities] section
type CommunitiesTomlConfig struct {
	Enabled             *bool    `toml:"enabled"`
	Algorithm           string   `toml:"algorithm"`
	Scope               string   `toml:"scope"`
	MinCommunitySize    *int     `toml:"min_community_size"`
	IncludeLazyEdges    *bool    `toml:"include_lazy_edges"`
	ReportBridgeModules *bool    `toml:"report_bridge_modules"`
	Resolution          *float64 `toml:"resolution"`
}

// DependenciesTomlConfig represents the [dependencies] section
type DependenciesTomlConfig struct {
	Enabled           *bool    `toml:"enabled"`
	IncludeStdLib     *bool    `toml:"include_stdlib"`
	IncludeThirdParty *bool    `toml:"include_third_party"`
	FollowRelative    *bool    `toml:"follow_relative"`
	DetectCycles      *bool    `toml:"detect_cycles"`
	CalculateMetrics  *bool    `toml:"calculate_metrics"`
	FindLongChains    *bool    `toml:"find_long_chains"`
	MinCoupling       *int     `toml:"min_coupling"`
	MaxCoupling       *int     `toml:"max_coupling"`
	MinInstability    *float64 `toml:"min_instability"`
	MaxDistance       *float64 `toml:"max_distance"`
	SortBy            string   `toml:"sort_by"`
	ShowMatrix        *bool    `toml:"show_matrix"`
	ShowMetrics       *bool    `toml:"show_metrics"`
	ShowChains        *bool    `toml:"show_chains"`
	GenerateDotGraph  *bool    `toml:"generate_dot_graph"`
	CycleReporting    string   `toml:"cycle_reporting"`
	MaxCyclesToShow   *int     `toml:"max_cycles_to_show"`
	ShowCyclePaths    *bool    `toml:"show_cycle_paths"`
}

// MockDataTomlConfig represents the [mock_data] section
type MockDataTomlConfig struct {
	Enabled        *bool    `toml:"enabled"`
	MinSeverity    string   `toml:"min_severity"`
	SortBy         string   `toml:"sort_by"`
	IgnoreTests    *bool    `toml:"ignore_tests"`
	Keywords       []string `toml:"keywords"`
	Domains        []string `toml:"domains"`
	IgnorePatterns []string `toml:"ignore_patterns"`
}

// DITomlConfig represents the [di] section
type DITomlConfig struct {
	Enabled                   *bool  `toml:"enabled"`
	MinSeverity               string `toml:"min_severity"`
	ConstructorParamThreshold *int   `toml:"constructor_param_threshold"`
}

// ClonesConfig represents the [clones] section (flat structure)
type ClonesConfig struct {
	// Analysis settings
	MinLines          int     `toml:"min_lines"`
	MinNodes          int     `toml:"min_nodes"`
	MaxEditDistance   float64 `toml:"max_edit_distance"`
	IgnoreLiterals    *bool   `toml:"ignore_literals"`    // pointer to detect unset
	IgnoreIdentifiers *bool   `toml:"ignore_identifiers"` // pointer to detect unset
	SkipDocstrings    *bool   `toml:"skip_docstrings"`    // pointer to detect unset
	CostModelType     string  `toml:"cost_model_type"`

	// Thresholds
	Type1Threshold      float64 `toml:"type1_threshold"`
	Type2Threshold      float64 `toml:"type2_threshold"`
	Type3Threshold      float64 `toml:"type3_threshold"`
	Type4Threshold      float64 `toml:"type4_threshold"`
	SimilarityThreshold float64 `toml:"similarity_threshold"`

	// Advanced analysis
	EnableDFA *bool `toml:"enable_dfa"` // Enable Data Flow Analysis for Type-4 detection

	// Filtering
	MinSimilarity     float64  `toml:"min_similarity"`
	MaxSimilarity     float64  `toml:"max_similarity"`
	EnabledCloneTypes []string `toml:"enabled_clone_types"`
	MaxResults        *int     `toml:"max_results"` // pointer so an explicit 0 means no limit

	// Grouping
	GroupingMode      string  `toml:"grouping_mode"`
	GroupingThreshold float64 `toml:"grouping_threshold"`
	KCoreK            int     `toml:"k_core_k"`

	// LSH (flat structure with lsh_ prefix)
	LSHEnabled             string   `toml:"lsh_enabled"`
	LSHAutoThreshold       int      `toml:"lsh_auto_threshold"`
	LSHSimilarityThreshold *float64 `toml:"lsh_similarity_threshold"` // pointer so an explicit 0 disables the floor
	LSHBands               int      `toml:"lsh_bands"`
	LSHRows                int      `toml:"lsh_rows"`
	LSHHashes              int      `toml:"lsh_hashes"`

	// Performance
	MaxGoroutines  int `toml:"max_goroutines"`
	TimeoutSeconds int `toml:"timeout_seconds"`

	// Input
	Paths           []string `toml:"paths"`
	Recursive       *bool    `toml:"recursive"` // pointer to detect unset
	IncludePatterns []string `toml:"include_patterns"`
	ExcludePatterns []string `toml:"exclude_patterns"`

	// Output
	Format      string `toml:"format"`
	ShowDetails *bool  `toml:"show_details"` // pointer to detect unset
	ShowContent *bool  `toml:"show_content"` // pointer to detect unset
	SortBy      string `toml:"sort_by"`
	GroupClones *bool  `toml:"group_clones"` // pointer to detect unset
}

// TomlConfigLoader handles TOML-only configuration loading
type TomlConfigLoader struct{}

// NewTomlConfigLoader creates a new TOML configuration loader
func NewTomlConfigLoader() *TomlConfigLoader {
	return &TomlConfigLoader{}
}

// LoadConfig loads configuration from TOML files with ruff-like priority:
// 1. .pyscn.toml (dedicated config file)
// 2. pyproject.toml (with [tool.pyscn] section)
// 3. defaults
//
// The path parameter can be either:
// - a direct file path (e.g. "/path/to/pyproject.toml")
// - a directory path (searches parent directories)
func (l *TomlConfigLoader) LoadConfig(path string) (*PyscnConfig, error) {
	// If an explicit config-like file path is provided and does not exist, fail fast.
	if path != "" {
		if info, err := os.Stat(path); err == nil {
			if !info.IsDir() {
				return l.loadFromFile(path)
			}
		} else if isLikelyConfigFilePath(path) {
			return nil, fmt.Errorf("config file not found: %s", path)
		}
	}

	startDir := path
	if startDir == "" {
		startDir = "."
	}

	// Try .pyscn.toml first (highest priority)
	if config, err := l.loadFromPyscnToml(startDir); err == nil {
		return config, nil
	}

	// Try pyproject.toml as fallback
	if config, err := l.loadFromPyprojectToml(startDir); err == nil {
		return config, nil
	}

	// Return defaults if no config found
	return DefaultPyscnConfig(), nil
}

func (l *TomlConfigLoader) loadFromFile(filePath string) (*PyscnConfig, error) {
	if filepath.Base(filePath) == pyprojectTomlFileName {
		return LoadPyprojectConfigFromFile(filePath)
	}

	// Read and parse TOML config file
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	var parsed PyscnTomlConfig
	if err := toml.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	warnUnknownTomlKeys(filePath, data, PyscnTomlConfig{})
	markTomlFieldPresence(data, &parsed.Analysis, "analysis", "include_patterns")

	defaults := DefaultPyscnConfig()
	l.mergePyscnTomlConfigs(defaults, &parsed)
	resolveConfigProjectRoot(defaults, filePath)
	return defaults, nil
}

// loadFromPyprojectToml loads config from pyproject.toml
func (l *TomlConfigLoader) loadFromPyprojectToml(startDir string) (*PyscnConfig, error) {
	_, err := l.findPyprojectToml(startDir)
	if err != nil {
		return nil, err
	}

	return LoadPyprojectConfig(startDir)
}

// loadFromPyscnToml loads config from .pyscn.toml (dedicated config file)
func (l *TomlConfigLoader) loadFromPyscnToml(startDir string) (*PyscnConfig, error) {
	configPath, err := l.findPyscnToml(startDir)
	if err != nil {
		return nil, err
	}

	// Read and parse .pyscn.toml
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	var config PyscnTomlConfig
	if err := toml.Unmarshal(data, &config); err != nil {
		return nil, err
	}
	warnUnknownTomlKeys(configPath, data, PyscnTomlConfig{})
	markTomlFieldPresence(data, &config.Analysis, "analysis", "include_patterns")

	// Merge with defaults
	defaults := DefaultPyscnConfig()
	l.mergePyscnTomlConfigs(defaults, &config)
	applyConfigProjectRoot(defaults, configPath)

	return defaults, nil
}

// findPyprojectToml walks up the directory tree to find pyproject.toml
func (l *TomlConfigLoader) findPyprojectToml(startDir string) (string, error) {
	return findPyprojectToml(startDir) // Reuse existing function
}

// findPyscnToml walks up the directory tree to find .pyscn.toml
func (l *TomlConfigLoader) findPyscnToml(startDir string) (string, error) {
	dir, err := normalizeSearchDir(startDir)
	if err != nil {
		return "", err
	}

	if configPath := findUpward(dir, matchPyscnToml); configPath != "" {
		return configPath, nil
	}

	return "", os.ErrNotExist
}

// ResolveConfigPath resolves the effective configuration file path once.
//   - If configPath is provided, it must exist; files are used directly and
//     directories are searched.
//   - If configPath is empty, targetPath (or cwd) is searched.
func (l *TomlConfigLoader) ResolveConfigPath(configPath string, targetPath string) (string, error) {
	if configPath != "" {
		info, err := os.Stat(configPath)
		if err != nil {
			return "", fmt.Errorf("config file not found: %s", configPath)
		}
		if !info.IsDir() {
			return configPath, nil
		}

		return l.FindConfigFileFromPath(configPath), nil
	}

	searchPath := targetPath
	if searchPath == "" {
		searchPath = "."
	}

	return l.FindConfigFileFromPath(searchPath), nil
}

// FindConfigFileFromPath discovers a config file from the given path.
// Priority:
// 1. .pyscn.toml
// 2. pyproject.toml containing [tool.pyscn]
func (l *TomlConfigLoader) FindConfigFileFromPath(startPath string) string {
	dir, err := normalizeSearchDir(startPath)
	if err != nil {
		return ""
	}

	// Dedicated file takes precedence across the entire search tree.
	if pyscnPath := findUpward(dir, matchPyscnToml); pyscnPath != "" {
		return pyscnPath
	}

	// Fallback to pyproject.toml if it has [tool.pyscn].
	return findUpward(dir, matchPyprojectToml)
}

// findUpward walks from dir toward the filesystem root and returns the first
// path accepted by match, or "" if none matches.
//
// The walk stops at the repository root containing dir (inclusive). Without
// that boundary a nested checkout - a target repository cloned inside another
// project's working tree, or a repository under a monorepo - would silently be
// scored against the ancestor project's configuration.
func findUpward(dir string, match func(dir string) (string, bool)) string {
	current := dir
	for {
		if path, ok := match(current); ok {
			return path
		}

		if isRepositoryRoot(current) {
			return ""
		}

		parent := filepath.Dir(current)
		if parent == current {
			// Reached root directory
			return ""
		}
		current = parent
	}
}

// isRepositoryRoot reports whether dir holds a .git entry: a directory for a
// regular clone, a file for a worktree or submodule.
func isRepositoryRoot(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, gitEntryName))
	return err == nil
}

func matchPyscnToml(dir string) (string, bool) {
	pyscnPath := filepath.Join(dir, pyscnTomlFileName)
	if _, err := os.Stat(pyscnPath); err != nil {
		return "", false
	}
	return pyscnPath, true
}

// matchPyprojectToml accepts pyproject.toml only when it configures pyscn.
func matchPyprojectToml(dir string) (string, bool) {
	pyprojectPath := filepath.Join(dir, pyprojectTomlFileName)
	if _, err := os.Stat(pyprojectPath); err != nil || !hasPyscnSection(pyprojectPath) {
		return "", false
	}
	return pyprojectPath, true
}

func isLikelyConfigFilePath(path string) bool {
	base := filepath.Base(path)
	if base == pyscnTomlFileName || base == pyprojectTomlFileName {
		return true
	}
	return strings.HasSuffix(base, ".toml")
}

func normalizeSearchDir(path string) (string, error) {
	if path == "" {
		path = "."
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}

	info, err := os.Stat(absPath)
	if err == nil && !info.IsDir() {
		return filepath.Dir(absPath), nil
	}

	return absPath, nil
}

// applyConfigProjectRoot resolves the configured project root against the
// directory containing the config file. A discovered config file without an
// explicit project_root uses its own directory as the project root.
func applyConfigProjectRoot(cfg *PyscnConfig, configPath string) {
	resolveConfigProjectRoot(cfg, configPath)
	if cfg == nil || cfg.ProjectRoot != "" {
		return
	}
	if configDir, err := filepath.Abs(filepath.Dir(configPath)); err == nil {
		cfg.ProjectRoot = configDir
	}
}

// resolveConfigProjectRoot resolves an explicit relative project_root against
// the directory containing the config file and leaves an unset project_root
// empty. An explicitly passed config file may live outside the analyzed tree
// (a shared config under /etc, say), so its directory says nothing about the
// project root; callers fall back to discovery from the analyzed paths.
func resolveConfigProjectRoot(cfg *PyscnConfig, configPath string) {
	if cfg == nil || configPath == "" || cfg.ProjectRoot == "" {
		return
	}
	if filepath.IsAbs(cfg.ProjectRoot) {
		cfg.ProjectRoot = filepath.Clean(cfg.ProjectRoot)
		return
	}
	configDir, err := filepath.Abs(filepath.Dir(configPath))
	if err != nil {
		return
	}
	cfg.ProjectRoot = filepath.Join(configDir, cfg.ProjectRoot)
}

// mergePyscnTomlConfigs merges .pyscn.toml config into defaults
// using pointer booleans to detect unset values
func (l *TomlConfigLoader) mergePyscnTomlConfigs(defaults *PyscnConfig, pyscnToml *PyscnTomlConfig) {
	if pyscnToml.ProjectRoot != "" {
		defaults.ProjectRoot = pyscnToml.ProjectRoot
	}

	// Merge from [complexity] section using shared merge logic
	mergeComplexitySection(defaults, &pyscnToml.Complexity)

	// Merge from [dead_code] section
	mergeDeadCodeSection(defaults, &pyscnToml.DeadCode)

	// Merge from [output] section
	mergeOutputSection(defaults, &pyscnToml.Output)

	// Merge from [analysis] section
	mergeAnalysisSection(defaults, &pyscnToml.Analysis)

	// Merge from [cbo] section
	mergeCboSection(defaults, &pyscnToml.Cbo)

	// Merge from [lcom] section
	mergeLcomSection(defaults, &pyscnToml.Lcom)

	// Merge from [architecture] section
	mergeArchitectureSection(defaults, &pyscnToml.Architecture)

	// Merge from [system_analysis] section
	mergeSystemAnalysisSection(defaults, &pyscnToml.SystemAnalysis)

	// Merge from [dependencies] section
	mergeDependenciesSection(defaults, &pyscnToml.Dependencies)

	// Merge from [communities] section
	mergeCommunitiesSection(defaults, &pyscnToml.Communities)

	// Merge from [clones] section (unified flat structure)
	mergeClonesSection(defaults, &pyscnToml.Clones)

	// Merge from [mock_data] section
	mergeMockDataSection(defaults, &pyscnToml.MockData)

	// Merge from [di] section
	mergeDISection(defaults, &pyscnToml.DI)
}

func markTomlFieldPresence(data []byte, analysis *AnalysisTomlConfig, path ...string) {
	if analysis != nil && tomlPathExists(data, path...) {
		analysis.includePatternsSet = true
	}
}

func tomlPathExists(data []byte, path ...string) bool {
	var raw map[string]interface{}
	if err := toml.Unmarshal(data, &raw); err != nil {
		return false
	}

	var current interface{} = raw
	for _, key := range path {
		values, ok := current.(map[string]interface{})
		if !ok {
			return false
		}
		current, ok = values[key]
		if !ok {
			return false
		}
	}
	return true
}

// mergeClonesSection is moved to pyproject_loader.go and is now shared
// between .pyscn.toml and pyproject.toml loaders

// GetSupportedConfigFiles returns the list of supported TOML config files
// in order of precedence
func (l *TomlConfigLoader) GetSupportedConfigFiles() []string {
	return []string{
		pyscnTomlFileName,     // dedicated config file (highest priority)
		pyprojectTomlFileName, // with [tool.pyscn] section
	}
}
