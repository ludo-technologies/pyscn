package analyzer

import (
	"context"
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
	"github.com/ludo-technologies/pyscn/internal/parser"
)

func TestConstructorAnalyzer(t *testing.T) {
	tests := []struct {
		name          string
		code          string
		threshold     int
		wantFindings  int
		wantClassName string
	}{
		{
			name: "under threshold",
			code: `
class Service:
    def __init__(self, repo, logger, config):
        self.repo = repo
        self.logger = logger
        self.config = config
`,
			threshold:    5,
			wantFindings: 0,
		},
		{
			name: "at threshold",
			code: `
class Service:
    def __init__(self, a, b, c, d, e):
        pass
`,
			threshold:    5,
			wantFindings: 0,
		},
		{
			name: "over threshold",
			code: `
class Service:
    def __init__(self, a, b, c, d, e, f):
        pass
`,
			threshold:     5,
			wantFindings:  1,
			wantClassName: "Service",
		},
		{
			name: "way over threshold",
			code: `
class BadService:
    def __init__(self, a, b, c, d, e, f, g, h, i):
        pass
`,
			threshold:     5,
			wantFindings:  1,
			wantClassName: "BadService",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := parser.New()
			result, err := p.Parse(context.Background(), []byte(tt.code))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			analyzer := NewConstructorAnalyzer(tt.threshold)
			findings := analyzer.Analyze(result.AST, "test.py")

			if len(findings) != tt.wantFindings {
				t.Errorf("got %d findings, want %d", len(findings), tt.wantFindings)
			}

			if tt.wantClassName != "" && len(findings) > 0 {
				if findings[0].ClassName != tt.wantClassName {
					t.Errorf("got class name %q, want %q", findings[0].ClassName, tt.wantClassName)
				}
			}
		})
	}
}

func TestConstructorAnalyzer_ArgsKwargs(t *testing.T) {
	tests := []struct {
		name         string
		code         string
		threshold    int
		wantFindings int
	}{
		{
			name: "args only should not count as over-injection",
			code: `
class Service:
    def __init__(self, *args):
        self.args = args
`,
			threshold:    5,
			wantFindings: 0,
		},
		{
			name: "kwargs only should not count as over-injection",
			code: `
class Service:
    def __init__(self, **kwargs):
        self.kwargs = kwargs
`,
			threshold:    5,
			wantFindings: 0,
		},
		{
			name: "mixed params with args/kwargs under threshold",
			code: `
class Service:
    def __init__(self, a, b, *args, **kwargs):
        pass
`,
			threshold:    5,
			wantFindings: 0,
		},
		{
			name: "many params with args/kwargs over threshold",
			code: `
class Service:
    def __init__(self, a, b, c, d, e, f, *args, **kwargs):
        pass
`,
			threshold:    5,
			wantFindings: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := parser.New()
			result, err := p.Parse(context.Background(), []byte(tt.code))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			analyzer := NewConstructorAnalyzer(tt.threshold)
			findings := analyzer.Analyze(result.AST, "test.py")

			if len(findings) != tt.wantFindings {
				t.Errorf("got %d findings, want %d", len(findings), tt.wantFindings)
			}
		})
	}
}

func TestConstructorAnalyzer_NestedClasses(t *testing.T) {
	code := `
class Outer:
    def __init__(self, a, b, c):
        pass

    class Inner:
        def __init__(self, x, y, z, w, v, u):
            pass
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	analyzer := NewConstructorAnalyzer(5)
	findings := analyzer.Analyze(result.AST, "test.py")

	// Should find over-injection in Inner class only
	if len(findings) != 1 {
		t.Errorf("got %d findings, want 1", len(findings))
	}

	if len(findings) > 0 && findings[0].ClassName != "Inner" {
		t.Errorf("got class name %q, want %q", findings[0].ClassName, "Inner")
	}
}

func TestHiddenDependencyDetector_GlobalStatement(t *testing.T) {
	code := `
_config = {}

class Service:
    def do_something(self):
        global _config
        return _config
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewHiddenDependencyDetector()
	findings := detector.Analyze(result.AST, "test.py")

	// Should find global statement usage
	globalFindings := filterBySubtype(findings, string(domain.HiddenDepGlobal))
	if len(globalFindings) == 0 {
		t.Error("expected to find global statement usage")
	}
}

func TestHiddenDependencyDetector_Singleton(t *testing.T) {
	code := `
class Singleton:
    _instance = None

    def __new__(cls):
        if cls._instance is None:
            cls._instance = super().__new__(cls)
        return cls._instance
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewHiddenDependencyDetector()
	findings := detector.Analyze(result.AST, "test.py")

	// Should find singleton pattern
	singletonFindings := filterBySubtype(findings, string(domain.HiddenDepSingleton))
	if len(singletonFindings) == 0 {
		t.Error("expected to find singleton pattern")
	}
}

func TestHiddenDependencyDetector_SingletonMethodAttributeAccess(t *testing.T) {
	tests := []struct {
		name     string
		code     string
		expected bool
	}{
		{
			name: "cls._instance without class-level declaration",
			code: `
class Singleton:
    def __new__(cls):
        if not hasattr(cls, "_instance"):
            cls._instance = super().__new__(cls)
        return cls._instance
`,
			expected: true,
		},
		{
			name: "ClassName._instance without class-level declaration",
			code: `
class Registry:
    @classmethod
    def get_instance(cls):
        if not hasattr(Registry, "_instance"):
            Registry._instance = Registry()
        return Registry._instance
`,
			expected: true,
		},
		{
			name: "cls.__instance without class-level declaration",
			code: `
class PrivateSingleton:
    def __new__(cls):
        if not hasattr(cls, "__instance"):
            cls.__instance = super().__new__(cls)
        return cls.__instance
`,
			expected: true,
		},
		{
			name: "regular class without _instance attribute",
			code: `
class Regular:
    @classmethod
    def create(cls):
        return cls._default
`,
			expected: false,
		},
		{
			name: "self._instance is not a class-level singleton",
			code: `
class Wrapper:
    def get(self):
        return self._instance
`,
			expected: false,
		},
		{
			name: "other._instance is not a class-level singleton",
			code: `
class Consumer:
    def fetch(self, other):
        return other._instance
`,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := parser.New()
			result, err := p.Parse(context.Background(), []byte(tt.code))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			detector := NewHiddenDependencyDetector()
			findings := detector.Analyze(result.AST, "test.py")

			singletonFindings := filterBySubtype(findings, string(domain.HiddenDepSingleton))
			got := len(singletonFindings) > 0
			if got != tt.expected {
				t.Errorf("singleton detected = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestHiddenDependencyDetector_SingletonNestedClassDoesNotFlagOuter(t *testing.T) {
	code := `
class Outer:
    def make_helper(self):
        class InnerSingleton:
            @classmethod
            def get_instance(cls):
                if not hasattr(cls, "_instance"):
                    cls._instance = cls()
                return cls._instance
        return InnerSingleton
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewHiddenDependencyDetector()
	findings := filterBySubtype(detector.Analyze(result.AST, "test.py"), string(domain.HiddenDepSingleton))

	if len(findings) != 1 {
		t.Fatalf("expected 1 singleton finding (InnerSingleton only), got %d", len(findings))
	}
	if findings[0].ClassName != "InnerSingleton" {
		t.Errorf("expected singleton finding for InnerSingleton, got %q", findings[0].ClassName)
	}
}

func TestHiddenDependencyDetector_AnnotatedSingleton(t *testing.T) {
	tests := []struct {
		name     string
		code     string
		expected bool
	}{
		{
			name: "annotated _instance with default value",
			code: `
class Singleton:
    _instance: Optional["Singleton"] = None
`,
			expected: true,
		},
		{
			name: "annotated __instance with default value",
			code: `
class PrivateSingleton:
    __instance: Optional["PrivateSingleton"] = None
`,
			expected: true,
		},
		{
			name: "bare annotated _instance without default value",
			code: `
class LazySingleton:
    _instance: Optional["LazySingleton"]
`,
			expected: true,
		},
		{
			name: "annotated unrelated class attribute is not a singleton",
			code: `
class Regular:
    _default: Optional[str] = None
`,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := parser.New()
			result, err := p.Parse(context.Background(), []byte(tt.code))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			detector := NewHiddenDependencyDetector()
			findings := filterBySubtype(detector.Analyze(result.AST, "test.py"), string(domain.HiddenDepSingleton))

			got := len(findings) > 0
			if got != tt.expected {
				t.Errorf("singleton detected = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestHiddenDependencyDetector_ModuleVariableAccess(t *testing.T) {
	code := `
_settings = {}
settings = {}
MAX_RETRIES = 3

class Service:
    def use_private_state(self):
        return _settings

    def use_public_state(self):
        return settings

    def use_constant(self):
        return MAX_RETRIES
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewHiddenDependencyDetector()
	findings := filterBySubtype(detector.Analyze(result.AST, "test.py"), string(domain.HiddenDepModuleVariable))

	if len(findings) != 2 {
		t.Fatalf("expected 2 module variable findings, got %d", len(findings))
	}

	foundVars := make(map[string]bool)
	for _, finding := range findings {
		varName, _ := finding.Details["variable_name"].(string)
		foundVars[varName] = true
	}

	if !foundVars["_settings"] {
		t.Error("expected private module variable access to be detected")
	}
	if !foundVars["settings"] {
		t.Error("expected public module variable access to be detected")
	}
	if foundVars["MAX_RETRIES"] {
		t.Error("did not expect uppercase constant access to be detected")
	}
}

func TestHiddenDependencyDetector_MethodLocalImportDoesNotCountAsModuleVariable(t *testing.T) {
	code := `
settings = {}

class Service:
    def load(self):
        import settings
        return settings.load()
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewHiddenDependencyDetector()
	findings := filterBySubtype(detector.Analyze(result.AST, "test.py"), string(domain.HiddenDepModuleVariable))

	if len(findings) != 0 {
		t.Fatalf("expected no hidden dependency findings for method-local import, got %d", len(findings))
	}
}

func TestHiddenDependencyDetector_AnnotatedLocalShadowsModuleVariable(t *testing.T) {
	tests := []struct {
		name         string
		code         string
		wantFindings int
	}{
		{
			name: "annotated local variable with value shadows module variable",
			code: `
config = {}

class Service:
    def load(self):
        config: dict = {}
        return config
`,
			wantFindings: 0,
		},
		{
			name: "bare annotated local variable shadows module variable",
			code: `
config = {}

class Service:
    def load(self):
        config: dict
        return config
`,
			wantFindings: 0,
		},
		{
			name: "annotated self attribute does not shadow module variable read",
			code: `
config = {}

class Service:
    def load(self):
        self.config: dict = config
        return self.config
`,
			wantFindings: 1,
		},
		{
			name: "annotated local referencing module variable on RHS still reports access",
			code: `
config = {}

class Service:
    def load(self):
        local_copy: dict = config
        return local_copy
`,
			wantFindings: 1,
		},
		{
			name: "annotated module variable accessed in method is still detected",
			code: `
state: dict = {}

class Service:
    def load(self):
        return state
`,
			wantFindings: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := parser.New()
			result, err := p.Parse(context.Background(), []byte(tt.code))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			detector := NewHiddenDependencyDetector()
			findings := filterBySubtype(detector.Analyze(result.AST, "test.py"), string(domain.HiddenDepModuleVariable))

			if len(findings) != tt.wantFindings {
				t.Errorf("got %d module_variable findings, want %d", len(findings), tt.wantFindings)
			}
		})
	}
}

func TestConcreteDependencyDetector_TypeHint(t *testing.T) {
	code := `
class MySQLRepo:
    pass

class Service:
    def __init__(self, repo: MySQLRepo):
        self.repo = repo
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewConcreteDependencyDetector()
	findings := detector.Analyze(result.AST, "test.py")

	// Should find concrete type hint
	typeHintFindings := filterBySubtype(findings, string(domain.ConcreteDepTypeHint))
	if len(typeHintFindings) == 0 {
		t.Error("expected to find concrete type hint")
	}
}

func TestConcreteDependencyDetector_TypeHintIncludesParameterNameAndLocation(t *testing.T) {
	code := `
class Repo:
    pass

class Service:
    def __init__(self, repo: Repo):
        self.repo = repo
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewConcreteDependencyDetector()
	findings := filterBySubtype(detector.Analyze(result.AST, "test.py"), string(domain.ConcreteDepTypeHint))

	if len(findings) != 1 {
		t.Fatalf("expected 1 type hint finding, got %d", len(findings))
	}

	if findings[0].Details["parameter_name"] != "repo" {
		t.Fatalf("expected parameter name repo, got %v", findings[0].Details["parameter_name"])
	}

	if findings[0].Location.StartLine <= 0 {
		t.Fatalf("expected positive start line, got %d", findings[0].Location.StartLine)
	}
}

func TestConcreteDependencyDetector_GenericAbstractTypeHint(t *testing.T) {
	code := `
class Service:
    def __init__(self, repo: Optional[AbstractRepo], logger: ILogger | None):
        self.repo = repo
        self.logger = logger
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewConcreteDependencyDetector()
	findings := filterBySubtype(detector.Analyze(result.AST, "test.py"), string(domain.ConcreteDepTypeHint))

	if len(findings) > 0 {
		t.Fatalf("unexpected findings for abstract generic types: %d", len(findings))
	}
}

func TestConcreteDependencyDetector_DirectInstantiation(t *testing.T) {
	code := `
class Logger:
    pass

class Service:
    def __init__(self):
        self.logger = Logger()
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewConcreteDependencyDetector()
	findings := detector.Analyze(result.AST, "test.py")

	// Should find direct instantiation
	instantiationFindings := filterBySubtype(findings, string(domain.ConcreteDepInstantiation))
	if len(instantiationFindings) == 0 {
		t.Error("expected to find direct instantiation")
	}
}

func TestConcreteDependencyDetector_AnnotatedDirectInstantiation(t *testing.T) {
	tests := []struct {
		name      string
		code      string
		wantCount int
		wantClass string
	}{
		{
			name: "annotated self attribute instantiation in __init__",
			code: `
class PostgresClient:
    pass

class Service:
    def __init__(self):
        self.db: PostgresClient = PostgresClient()
`,
			wantCount: 1,
			wantClass: "PostgresClient",
		},
		{
			name: "annotated local variable instantiation in __init__",
			code: `
class PostgresClient:
    pass

class Service:
    def __init__(self):
        db: PostgresClient = PostgresClient()
        self.db = db
`,
			wantCount: 1,
			wantClass: "PostgresClient",
		},
		{
			name: "abstract annotation with concrete instantiation in __init__",
			code: `
class PostgresRepo:
    pass

class Service:
    def __init__(self):
        self.repo: AbstractRepo = PostgresRepo()
`,
			wantCount: 1,
			wantClass: "PostgresRepo",
		},
		{
			name: "annotated instantiation inside else branch",
			code: `
class PostgresRepo:
    pass

class Service:
    def __init__(self, use_injected):
        if use_injected:
            self.repo = None
        else:
            self.repo: PostgresRepo = PostgresRepo()
`,
			wantCount: 1,
			wantClass: "PostgresRepo",
		},
		{
			name: "bare attribute annotation without value produces no finding",
			code: `
class Service:
    def __init__(self):
        self.db: PostgresClient
`,
			wantCount: 0,
		},
		{
			name: "annotated assignment to None produces no finding",
			code: `
class Service:
    def __init__(self):
        self.db: Optional[PostgresClient] = None
`,
			wantCount: 0,
		},
		{
			name: "annotated abstract and builtin instantiations produce no finding",
			code: `
class Service:
    def __init__(self):
        self.repo: AbstractRepo = AbstractRepo()
        self.items: list[str] = list()
`,
			wantCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := parser.New()
			result, err := p.Parse(context.Background(), []byte(tt.code))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			detector := NewConcreteDependencyDetector()
			findings := filterBySubtype(detector.Analyze(result.AST, "test.py"), string(domain.ConcreteDepInstantiation))

			if len(findings) != tt.wantCount {
				t.Fatalf("got %d instantiation findings, want %d", len(findings), tt.wantCount)
			}
			if tt.wantClass != "" && findings[0].Details["instantiated_class"] != tt.wantClass {
				t.Errorf("instantiated_class = %v, want %q", findings[0].Details["instantiated_class"], tt.wantClass)
			}
		})
	}
}

func TestConcreteDependencyDetector_AbstractTypeHint(t *testing.T) {
	code := `
class Service:
    def __init__(self, repo: AbstractRepo, logger: ILogger):
        self.repo = repo
        self.logger = logger
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewConcreteDependencyDetector()
	findings := detector.Analyze(result.AST, "test.py")

	// Should NOT find concrete type hints (Abstract prefix, I prefix)
	typeHintFindings := filterBySubtype(findings, string(domain.ConcreteDepTypeHint))
	if len(typeHintFindings) > 0 {
		t.Errorf("unexpected findings for abstract types: %d", len(typeHintFindings))
	}
}

func TestServiceLocatorDetector(t *testing.T) {
	tests := []struct {
		name         string
		code         string
		wantFindings int
	}{
		{
			name: "container.get should not be detected (false positive prevention)",
			code: `
class Service:
    def __init__(self):
        self.logger = container.get("logger")
`,
			wantFindings: 0, // .get() is too generic, excluded to avoid dict.get() false positives
		},
		{
			name: "resolve function",
			code: `
class Service:
    def process(self):
        return resolve("executor")
`,
			wantFindings: 1,
		},
		{
			name: "get_service function",
			code: `
class Service:
    def __init__(self):
        self.config = get_service("config")
`,
			wantFindings: 1,
		},
		{
			name: "no service locator",
			code: `
class Service:
    def __init__(self, logger, config):
        self.logger = logger
        self.config = config
`,
			wantFindings: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := parser.New()
			result, err := p.Parse(context.Background(), []byte(tt.code))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			detector := NewServiceLocatorDetector()
			findings := detector.Analyze(result.AST, "test.py")

			if len(findings) != tt.wantFindings {
				t.Errorf("got %d findings, want %d", len(findings), tt.wantFindings)
			}
		})
	}
}

func TestServiceLocatorDetector_DetectsElseBranchCalls(t *testing.T) {
	code := `
class Service:
    def __init__(self, use_resolver):
        if use_resolver:
            self.dep = None
        else:
            self.dep = resolve("dep")
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewServiceLocatorDetector()
	findings := detector.Analyze(result.AST, "test.py")

	if len(findings) != 1 {
		t.Fatalf("expected 1 finding from else branch, got %d", len(findings))
	}
}

func TestServiceLocatorDetector_DetectsNestedCalls(t *testing.T) {
	code := `
class Service:
    def __init__(self):
        self.executor = wrap(resolve("executor"))
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewServiceLocatorDetector()
	findings := detector.Analyze(result.AST, "test.py")

	if len(findings) != 1 {
		t.Fatalf("expected 1 nested service locator finding, got %d", len(findings))
	}
}

func TestServiceLocatorDetector_DoesNotFlagOrdinaryResolveMethod(t *testing.T) {
	code := `
class Promise:
    def resolve(self):
        return None

class Service:
    def run(self, promise):
        return promise.resolve()
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewServiceLocatorDetector()
	findings := detector.Analyze(result.AST, "test.py")

	if len(findings) != 0 {
		t.Fatalf("expected 0 findings for ordinary resolve method, got %d", len(findings))
	}
}

func TestServiceLocatorDetector_DetectsContainerResolveMethod(t *testing.T) {
	code := `
class Service:
    def run(self):
        return self.container.resolve("executor")
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewServiceLocatorDetector()
	findings := detector.Analyze(result.AST, "test.py")

	if len(findings) != 1 {
		t.Fatalf("expected 1 finding for container resolve method, got %d", len(findings))
	}
}

func TestConcreteDependencyDetector_DetectsElseBranchInstantiation(t *testing.T) {
	code := `
class Repo:
    pass

class Service:
    def __init__(self, use_injected):
        if use_injected:
            self.repo = None
        else:
            self.repo = Repo()
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	detector := NewConcreteDependencyDetector()
	findings := detector.Analyze(result.AST, "test.py")

	instantiationFindings := filterBySubtype(findings, string(domain.ConcreteDepInstantiation))
	if len(instantiationFindings) != 1 {
		t.Fatalf("expected 1 instantiation finding from else branch, got %d", len(instantiationFindings))
	}
}

func TestDIAntipatternDetector_Integration(t *testing.T) {
	code := `
	_global_config = {}

class BadService:
    _instance = None

    def __init__(self, a, b, c, d, e, f, repo: ConcreteRepo):
        global _global_config
        self.logger = resolve("logger")
        self.helper = Helper()
`
	p := parser.New()
	result, err := p.Parse(context.Background(), []byte(code))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	options := &DIAntipatternOptions{
		ConstructorParamThreshold: 5,
		MinSeverity:               domain.DIAntipatternSeverityInfo,
	}

	detector := NewDIAntipatternDetector(options)
	findings, err := detector.Analyze(result.AST, "test.py")
	if err != nil {
		t.Fatalf("Analyze error: %v", err)
	}

	// Should find multiple anti-patterns
	if len(findings) < 3 {
		t.Errorf("expected at least 3 findings, got %d", len(findings))
	}

	// Verify we found different types
	types := make(map[domain.DIAntipatternType]bool)
	for _, f := range findings {
		types[f.Type] = true
	}

	if !types[domain.DIAntipatternConstructorOverInjection] {
		t.Error("expected to find constructor over-injection")
	}
}

func TestSortFindings(t *testing.T) {
	findings := []domain.DIAntipatternFinding{
		{
			Type:     domain.DIAntipatternConstructorOverInjection,
			Severity: domain.DIAntipatternSeverityWarning,
			Location: domain.SourceLocation{FilePath: "b.py", StartLine: 10},
		},
		{
			Type:     domain.DIAntipatternHiddenDependency,
			Severity: domain.DIAntipatternSeverityError,
			Location: domain.SourceLocation{FilePath: "a.py", StartLine: 5},
		},
		{
			Type:     domain.DIAntipatternConcreteDependency,
			Severity: domain.DIAntipatternSeverityInfo,
			Location: domain.SourceLocation{FilePath: "a.py", StartLine: 15},
		},
	}

	// Sort by severity (descending)
	sorted := SortFindings(findings, domain.SortBySeverity)

	if sorted[0].Severity != domain.DIAntipatternSeverityError {
		t.Error("expected error severity first")
	}
	if sorted[1].Severity != domain.DIAntipatternSeverityWarning {
		t.Error("expected warning severity second")
	}
	if sorted[2].Severity != domain.DIAntipatternSeverityInfo {
		t.Error("expected info severity last")
	}
}

func TestGenerateSummary(t *testing.T) {
	findings := []domain.DIAntipatternFinding{
		{
			Type:      domain.DIAntipatternConstructorOverInjection,
			Severity:  domain.DIAntipatternSeverityWarning,
			ClassName: "Service1",
		},
		{
			Type:      domain.DIAntipatternHiddenDependency,
			Severity:  domain.DIAntipatternSeverityError,
			ClassName: "Service1",
		},
		{
			Type:      domain.DIAntipatternServiceLocator,
			Severity:  domain.DIAntipatternSeverityWarning,
			ClassName: "Service2",
		},
	}

	summary := GenerateSummary(findings, 5)

	if summary.TotalFindings != 3 {
		t.Errorf("expected 3 total findings, got %d", summary.TotalFindings)
	}

	if summary.FilesAnalyzed != 5 {
		t.Errorf("expected 5 files analyzed, got %d", summary.FilesAnalyzed)
	}

	if summary.AffectedClasses != 2 {
		t.Errorf("expected 2 affected classes, got %d", summary.AffectedClasses)
	}

	if summary.ByType[domain.DIAntipatternConstructorOverInjection] != 1 {
		t.Error("expected 1 constructor over-injection finding")
	}

	if summary.BySeverity[domain.DIAntipatternSeverityWarning] != 2 {
		t.Error("expected 2 warning severity findings")
	}
}

// Helper function to filter findings by subtype
func filterBySubtype(findings []domain.DIAntipatternFinding, subtype string) []domain.DIAntipatternFinding {
	var filtered []domain.DIAntipatternFinding
	for _, f := range findings {
		if f.Subtype == subtype {
			filtered = append(filtered, f)
		}
	}
	return filtered
}
