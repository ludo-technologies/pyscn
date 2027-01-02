package analyzer

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ludo-technologies/pyscn/internal/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCBOAnalyzer(t *testing.T) {
	tests := []struct {
		name     string
		options  *CBOOptions
		expected *CBOOptions
	}{
		{
			name:    "nil options should use defaults",
			options: nil,
			expected: &CBOOptions{
				IncludeBuiltins:   false,
				IncludeImports:    true,
				PublicClassesOnly: false,
				LowThreshold:      3, // Updated to industry standard
				MediumThreshold:   7, // Updated to industry standard
			},
		},
		{
			name: "custom options should be preserved",
			options: &CBOOptions{
				IncludeBuiltins: true,
				IncludeImports:  false,
				LowThreshold:    3,
				MediumThreshold: 8,
			},
			expected: &CBOOptions{
				IncludeBuiltins: true,
				IncludeImports:  false,
				LowThreshold:    3,
				MediumThreshold: 8,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analyzer := NewCBOAnalyzer(tt.options)
			assert.NotNil(t, analyzer)
			assert.Equal(t, tt.expected.IncludeBuiltins, analyzer.options.IncludeBuiltins)
			assert.Equal(t, tt.expected.IncludeImports, analyzer.options.IncludeImports)
			assert.Equal(t, tt.expected.LowThreshold, analyzer.options.LowThreshold)
			assert.Equal(t, tt.expected.MediumThreshold, analyzer.options.MediumThreshold)
		})
	}
}

func TestCBOAnalyzer_AnalyzeClasses(t *testing.T) {
	tests := []struct {
		name          string
		pythonCode    string
		options       *CBOOptions
		expectedCount int
		expectedCBO   map[string]int    // className -> expected CBO count
		expectedRisk  map[string]string // className -> risk level
	}{
		{
			name: "simple class with no dependencies",
			pythonCode: `
class SimpleClass:
    def __init__(self):
        self.value = 42
    
    def get_value(self):
        return self.value
`,
			expectedCount: 1,
			expectedCBO:   map[string]int{"SimpleClass": 0},
			expectedRisk:  map[string]string{"SimpleClass": "low"},
		},
		{
			name: "class with inheritance",
			pythonCode: `
class BaseClass:
    pass

class DerivedClass(BaseClass):
    def __init__(self):
        super().__init__()
`,
			expectedCount: 2,
			expectedCBO:   map[string]int{"BaseClass": 0, "DerivedClass": 0},
			expectedRisk:  map[string]string{"BaseClass": "low", "DerivedClass": "low"},
		},
		{
			name: "class with multiple inheritance",
			pythonCode: `
class MixinA:
    pass

class MixinB:
    pass

class MultipleInheritance(MixinA, MixinB):
    pass
`,
			expectedCount: 3,
			expectedCBO:   map[string]int{"MixinA": 0, "MixinB": 0, "MultipleInheritance": 0},
			expectedRisk:  map[string]string{"MixinA": "low", "MixinB": "low", "MultipleInheritance": "low"},
		},
		{
			name: "class with type annotations",
			pythonCode: `
from typing import List, Dict

class User:
    pass

class UserManager:
    def __init__(self):
        self.users: List[User] = []
        self.metadata: Dict[str, str] = {}
    
    def add_user(self, user: User) -> None:
        self.users.append(user)
`,
			expectedCount: 2,
			expectedCBO:   map[string]int{"User": 0, "UserManager": 0},
			expectedRisk:  map[string]string{"User": "low", "UserManager": "low"},
		},
		{
			name: "class with object instantiation",
			pythonCode: `
class Logger:
    def log(self, message):
        print(message)

class Service:
    def __init__(self):
        self.logger = Logger()
    
    def do_work(self):
        self.logger.log("Working...")
`,
			expectedCount: 2,
			expectedCBO:   map[string]int{"Logger": 0, "Service": 0},
			expectedRisk:  map[string]string{"Logger": "low", "Service": "low"},
		},
		{
			name: "same-file peer class is not a dependency (issue #637)",
			pythonCode: `
class Helper:
    def do(self) -> str:
        return "done"

class Main:
    def __init__(self, h: Helper) -> None:
        self.h = h
    def execute(self) -> str:
        return self.h.do()
`,
			expectedCount: 2,
			expectedCBO:   map[string]int{"Helper": 0, "Main": 0},
			expectedRisk:  map[string]string{"Helper": "low", "Main": "low"},
		},
		{
			name: "imported class still counts alongside same-file peers (issue #637)",
			pythonCode: `
from models import Widget

class Helper:
    def do(self) -> str:
        return "done"

class Main:
    def __init__(self, h: Helper) -> None:
        self.h = h
        self.w = Widget()
`,
			expectedCount: 2,
			expectedCBO:   map[string]int{"Helper": 0, "Main": 1},
			expectedRisk:  map[string]string{"Helper": "low", "Main": "low"},
		},
		{
			name: "high coupling class",
			// Dependencies must be imports: same-file peers no longer contribute
			// to CBO (see #637), so risk-threshold coverage needs external edges.
			pythonCode: `
from pkg_a import A
from pkg_b import B
from pkg_c import C
from pkg_d import D
from pkg_e import E
from pkg_f import F

class HighlyCoupled(A):
    def __init__(self):
        self.b = B()
        self.c = C()
        self.d = D()
        self.e = E()
        self.f = F()
`,
			options: &CBOOptions{
				LowThreshold:    2,
				MediumThreshold: 5,
				IncludeImports:  true,
			},
			expectedCount: 1,
			expectedCBO:   map[string]int{"HighlyCoupled": 6}, // A..F via import
			expectedRisk:  map[string]string{"HighlyCoupled": "high"},
		},
		{
			name: "class with union type annotations (Python 3.10+)",
			pythonCode: `
class Context:
    pass

class Parameter:
    pass

class Command:
    def __init__(self, ctx: Context | None = None):
        self.ctx = ctx

    def get_param(self, name: str) -> Parameter | None:
        return None

    def process(self, ctx: Context, param: Parameter | None) -> str | int:
        return 0
`,
			expectedCount: 3,
			expectedCBO:   map[string]int{"Context": 0, "Parameter": 0, "Command": 0},
			expectedRisk:  map[string]string{"Context": "low", "Parameter": "low", "Command": "low"},
		},
		{
			name: "class with nested union types",
			pythonCode: `
class User:
    pass

class Admin:
    pass

class Guest:
    pass

class AccessControl:
    def get_user(self) -> User | Admin | Guest | None:
        return None

    def check_access(self, user: User | Admin) -> bool:
        return True
`,
			expectedCount: 4,
			expectedCBO:   map[string]int{"User": 0, "Admin": 0, "Guest": 0, "AccessControl": 0},
			expectedRisk:  map[string]string{"User": "low", "Admin": "low", "Guest": "low", "AccessControl": "low"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Parse the Python code
			ast, err := parseCode(tt.pythonCode)
			require.NoError(t, err, "Failed to parse Python code")

			// Create analyzer with options
			options := tt.options
			if options == nil {
				options = DefaultCBOOptions()
			}
			analyzer := NewCBOAnalyzer(options)

			// Analyze classes
			results, err := analyzer.AnalyzeClasses(ast, "test.py")
			require.NoError(t, err, "CBO analysis failed")

			// Check number of classes found
			if tt.expectedCount > 0 {
				assert.Len(t, results, tt.expectedCount, "Unexpected number of classes found")
			}

			// Check CBO values for specific classes
			resultMap := make(map[string]*CBOResult)
			for _, result := range results {
				resultMap[result.ClassName] = result
			}

			for className, expectedCBO := range tt.expectedCBO {
				result, found := resultMap[className]
				require.True(t, found, "Class %s not found in results", className)
				assert.Equal(t, expectedCBO, result.CouplingCount, "Unexpected CBO for class %s", className)
			}

			// Check risk levels
			for className, expectedRisk := range tt.expectedRisk {
				result, found := resultMap[className]
				require.True(t, found, "Class %s not found in results", className)
				assert.Equal(t, expectedRisk, result.RiskLevel, "Unexpected risk level for class %s", className)
			}
		})
	}
}

func TestCBOAnalyzer_BuiltinTypes(t *testing.T) {
	pythonCode := `
class MyClass:
    def __init__(self):
        self.data: list = []
        self.count: int = 0
    
    def process(self, items: list) -> dict:
        result = dict()
        for item in items:
            result[str(item)] = len(item)
        return result
`

	tests := []struct {
		name              string
		includeBuiltins   bool
		expectedTypeHints int
	}{
		{
			name:              "exclude builtins",
			includeBuiltins:   false,
			expectedTypeHints: 0,
		},
		{
			name:              "include builtins",
			includeBuiltins:   true,
			expectedTypeHints: 3, // list, int, dict (str and len are functions, not types)
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parseCode(pythonCode)
			require.NoError(t, err)

			options := DefaultCBOOptions()
			options.IncludeBuiltins = tt.includeBuiltins

			analyzer := NewCBOAnalyzer(options)
			results, err := analyzer.AnalyzeClasses(ast, "test.py")
			require.NoError(t, err)

			require.Len(t, results, 1)
			assert.Equal(t, 0, results[0].CouplingCount, "annotation-only builtins never count as coupling")
			assert.Equal(t, tt.expectedTypeHints, results[0].TypeHintDependencies)
		})
	}
}

func TestCBOAnalyzer_CythonPrimitiveExclusion(t *testing.T) {
	pythonCode := `
import cython
import numpy as np

@cython.cclass
class MyClass:
    a: cython.int = 0
    b: cython.float = 0.0
    c: cython.long = 0
    d: cython.uint = 0
    e: cython.ulong = 0
    f: cython.ulonglong = 0
    g: cython.ushort = 0
    h: cython.double = 0.0
    data: np.ndarray

    def __init__(self):
        self.data = np.zeros(10)
`

	tests := []struct {
		name              string
		includeBuiltins   bool
		expectedTypeHints int
	}{
		{
			name:              "exclude Cython primitives by default",
			includeBuiltins:   false,
			expectedTypeHints: 1, // np.ndarray
		},
		{
			name:              "include Cython primitives when IncludeBuiltins",
			includeBuiltins:   true,
			expectedTypeHints: 9, // eight cython primitives + np.ndarray
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parseCode(pythonCode)
			require.NoError(t, err)

			options := DefaultCBOOptions()
			options.IncludeBuiltins = tt.includeBuiltins

			analyzer := NewCBOAnalyzer(options)
			results, err := analyzer.AnalyzeClasses(ast, "test.py")
			require.NoError(t, err)

			require.Len(t, results, 1)
			assert.Equal(t, 0, results[0].CouplingCount, "annotation-only references never count as coupling")
			assert.Empty(t, results[0].DependentClasses)
			assert.Equal(t, tt.expectedTypeHints, results[0].TypeHintDependencies)
		})
	}
}

func TestCBOAnalyzer_IgnoresImportedModuleConstants(t *testing.T) {
	pythonCode := `
import regex
import procs
from models import Document

class UsesModuleConstants:
    def search_content(self, path: Document, pattern: str) -> bool:
        return regex.compile(pattern, regex.DOTALL | regex.MULTILINE).search(path.read_text()) is not None

    def spawn(self) -> None:
        procs.run(["python", "--version"], stdout=procs.PIPE, stderr=procs.STDOUT)
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())
	results, err := analyzer.AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	assert.Equal(t, 0, results[0].CouplingCount)
	assert.Empty(t, results[0].DependentClasses)
	assert.Equal(t, 1, results[0].TypeHintDependencies, "Document is annotation-only")
}

func TestCBOAnalyzer_IgnoresMixedCaseModuleConstants(t *testing.T) {
	pythonCode := `
import pygame

class Handler:
    def on_key(self, event, keys):
        if keys[pygame.K_a]:
            return 1
        if event.key == pygame.K_ESCAPE:
            return 2
        return 0

    def area(self):
        return pygame.Rect
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())
	results, err := analyzer.AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	assert.Equal(t, []string{"pygame.Rect"}, results[0].DependentClasses, "K_a is a key code, Rect is a class")
}

func TestCBOAnalyzer_KeepsUppercaseConstructorDependencies(t *testing.T) {
	pythonCode := `
import httpx
import ulid

class BuildsAcronymClasses:
    def create(self) -> tuple[ulid.ULID, httpx.URL]:
        return ulid.ULID("01ARZ3NDEKTSV4RRFFQ69G5FAV"), httpx.URL("https://example.com")
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())
	results, err := analyzer.AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	assert.Equal(t, 2, results[0].CouplingCount)
	assert.Equal(t, []string{"httpx.URL", "ulid.ULID"}, results[0].DependentClasses)
}

func TestCBOAnalyzer_DependencyIdentityContract(t *testing.T) {
	pythonCode := `
from __future__ import annotations
from abc import ABC
from typing import Protocol, TypedDict

class Dependency:
    pass

class Payload(TypedDict):
    name: str

class Contract(Protocol):
    def handle(self, item: Dependency) -> Dependency:
        ...

class AbstractBase(ABC):
    pass

class Widget:
    other: Widget

    def adopt(self, owner: Widget) -> Widget:
        return Widget()

class Service:
    field: Dependency

    def set_one(self, item: Dependency) -> Dependency:
        return item

    def set_two(self, item: Dependency) -> Dependency:
        return item
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())
	results, err := analyzer.AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	payload := resultMap["Payload"]
	require.NotNil(t, payload)
	assert.Equal(t, 0, payload.CouplingCount)
	assert.Equal(t, 0, payload.InheritanceDependencies)
	assert.Equal(t, []string{"TypedDict"}, payload.BaseClasses)
	assert.Empty(t, payload.DependentClasses)

	contract := resultMap["Contract"]
	require.NotNil(t, contract)
	// Dependency is a same-file top-level peer (#637), so it is dropped
	// from every bucket including the type-hint breakdown.
	assert.Equal(t, 0, contract.CouplingCount)
	assert.Equal(t, 0, contract.TypeHintDependencies)
	assert.Empty(t, contract.DependentClasses)
	assert.Equal(t, []string{"Protocol"}, contract.BaseClasses)

	abstractBase := resultMap["AbstractBase"]
	require.NotNil(t, abstractBase)
	assert.Equal(t, 0, abstractBase.CouplingCount)
	assert.Equal(t, 0, abstractBase.InheritanceDependencies)
	assert.Equal(t, []string{"ABC"}, abstractBase.BaseClasses)
	assert.Empty(t, abstractBase.DependentClasses)

	widget := resultMap["Widget"]
	require.NotNil(t, widget)
	assert.Equal(t, 0, widget.CouplingCount)
	assert.Equal(t, 0, widget.TypeHintDependencies)
	assert.Equal(t, 0, widget.InstantiationDependencies)
	assert.Empty(t, widget.DependentClasses)

	service := resultMap["Service"]
	require.NotNil(t, service)
	assert.Equal(t, 0, service.CouplingCount)
	assert.Equal(t, 0, service.TypeHintDependencies)
	assert.Empty(t, service.DependentClasses)
}

func TestCBOAnalyzer_ImportedTypingNamesDoNotHideLocalClasses(t *testing.T) {
	firstFile := `
from typing import TypedDict

class Payload(TypedDict):
    name: str
`

	secondFile := `
class TypedDict:
    pass

class UsesLocal:
    payload: TypedDict
`

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())

	firstAST, err := parseCode(firstFile)
	require.NoError(t, err)

	firstResults, err := analyzer.AnalyzeClasses(firstAST, "first.py")
	require.NoError(t, err)
	require.Len(t, firstResults, 1)
	assert.Equal(t, "Payload", firstResults[0].ClassName)
	assert.Equal(t, 0, firstResults[0].CouplingCount)
	assert.Empty(t, firstResults[0].DependentClasses)

	secondAST, err := parseCode(secondFile)
	require.NoError(t, err)

	secondResults, err := analyzer.AnalyzeClasses(secondAST, "second.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range secondResults {
		resultMap[result.ClassName] = result
	}

	usesLocal := resultMap["UsesLocal"]
	require.NotNil(t, usesLocal)
	assert.Equal(t, 0, usesLocal.CouplingCount)
	assert.Equal(t, 0, usesLocal.TypeHintDependencies)
	assert.Empty(t, usesLocal.DependentClasses)
}

func TestCBOAnalyzer_MultiArgumentGenericTypeHints(t *testing.T) {
	pythonCode := `
class User:
    pass

class Account:
    pass

class Service:
    cache: dict[str, User]
    pair: tuple[User, Account]
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "service.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	service := resultMap["Service"]
	require.NotNil(t, service)
	assert.Equal(t, 0, service.CouplingCount)
	assert.Equal(t, 0, service.TypeHintDependencies)
	assert.Empty(t, service.DependentClasses)
}

func TestCBOAnalyzer_GenericInheritanceUsesBaseClassIdentity(t *testing.T) {
	pythonCode := `
class Base:
    pass

class User:
    pass

class Repo(Base[User]):
    pass
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "repo.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	repo := resultMap["Repo"]
	require.NotNil(t, repo)
	assert.Equal(t, []string{"Base"}, repo.BaseClasses)
	assert.Equal(t, 0, repo.CouplingCount)
	assert.Equal(t, 0, repo.InheritanceDependencies)
	assert.Empty(t, repo.DependentClasses)
}

func TestCBOAnalyzer_QualifiedTypeStructureDoesNotAddReceiverDependency(t *testing.T) {
	pythonCode := `
import contracts

class Service(contracts.Base):
    item: contracts.Item

    def build(self) -> contracts.Result:
        pass
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "service.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	service := results[0]
	assert.Equal(t, "Service", service.ClassName)
	assert.Equal(t, []string{"contracts.Base"}, service.BaseClasses)
	assert.Equal(t, []string{"contracts.Base"}, service.DependentClasses)
	assert.Equal(t, 2, service.TypeHintDependencies, "contracts.Item and contracts.Result")
	assert.NotContains(t, service.DependentClasses, "contracts")
}

func TestCBOAnalyzer_StandardLibraryAndIncludeImports(t *testing.T) {
	pythonCode := `
import weakref
import cProfile as prof
from collections import OrderedDict
from datetime import datetime, timedelta, timezone
from pathlib import Path as FilePath

import requests
from keys import Key


class Paseto:
    def __init__(self):
        self.objects = weakref.WeakValueDictionary()
        self.profile = prof.Profile()
        self.cache = OrderedDict()
        self.key = Key()
        self.session = requests.Session()
        self.home = FilePath("x")

    def issue(self, seconds):
        now = datetime.now(tz=timezone.utc)
        return now + timedelta(seconds=seconds)
`

	tests := []struct {
		name                     string
		includeImports           bool
		expectedDependentClasses []string
	}{
		{
			name:                     "standard library never counts",
			includeImports:           true,
			expectedDependentClasses: []string{"Key", "requests.Session"},
		},
		{
			name:                     "include_imports=false drops every imported class",
			includeImports:           false,
			expectedDependentClasses: []string{},
		},
	}

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options := DefaultCBOOptions()
			options.IncludeImports = tt.includeImports

			results, err := NewCBOAnalyzer(options).AnalyzeClasses(ast, "m.py")
			require.NoError(t, err)
			require.Len(t, results, 1)

			paseto := results[0]
			assert.Equal(t, "Paseto", paseto.ClassName)
			assert.Equal(t, tt.expectedDependentClasses, paseto.DependentClasses)
			assert.Equal(t, len(tt.expectedDependentClasses), paseto.CouplingCount)
			assert.Equal(t, len(tt.expectedDependentClasses), paseto.ImportDependencies)
		})
	}
}

func TestCBOAnalyzer_RelativeImportShadowingStdlibNameStillCounts(t *testing.T) {
	pythonCode := `
from .types import Widget
from . import queue
from .. import enum as kinds

class Consumer:
    def run(self):
        return Widget(), queue.Job(), kinds.Color()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "consumer.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	assert.Equal(t, []string{"Widget", "kinds", "queue"}, results[0].DependentClasses, "module-like bindings collapse to their namespace")
}

func TestCBOAnalyzer_QualifiedSameNameDependencyIsNotSelfReference(t *testing.T) {
	pythonCode := `
import models

class Widget:
    parent: models.Widget
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "widget.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	widget := results[0]
	assert.Equal(t, "Widget", widget.ClassName)
	assert.Equal(t, 1, widget.TypeHintDependencies, "models.Widget is a different class, not a self reference")
	assert.Equal(t, 0, widget.CouplingCount, "annotation-only")
}

func TestCBOAnalyzer_ImportedSameNameDependencyIsSelfReference(t *testing.T) {
	pythonCode := `
from pkg import Widget

class Widget:
    parent: Widget

    def clone(self) -> Widget:
        return Widget()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "widget.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	widget := results[0]
	assert.Equal(t, "Widget", widget.ClassName)
	assert.Equal(t, 0, widget.CouplingCount)
	assert.Equal(t, 0, widget.ImportDependencies)
	assert.Empty(t, widget.DependentClasses)
}

func TestCBOAnalyzer_TypeSystemImportRootExcludesTypingNames(t *testing.T) {
	pythonCode := `
import typing
from abc import ABCMeta
from typing_extensions import NotRequired

class Contract(ABCMeta):
    mapping: typing.MutableMapping
    task: typing.Awaitable
    coro: typing.Coroutine
    gen: typing.Generator
    annotated: typing.Annotated
    missing: NotRequired
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "contract.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	contract := results[0]
	assert.Equal(t, "Contract", contract.ClassName)
	assert.Equal(t, 0, contract.CouplingCount)
	assert.Equal(t, 0, contract.InheritanceDependencies)
	assert.Equal(t, 0, contract.TypeHintDependencies)
	assert.Equal(t, []string{"ABCMeta"}, contract.BaseClasses)
	assert.Empty(t, contract.DependentClasses)
}

func TestCBOAnalyzer_QualifiedProjectTypeSystemNameStillCounts(t *testing.T) {
	pythonCode := `
import models

class Service:
    contract: models.Protocol
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "service.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	service := results[0]
	assert.Equal(t, "Service", service.ClassName)
	assert.Equal(t, 1, service.TypeHintDependencies, "models.Protocol is a project class, not typing.Protocol")
	assert.Equal(t, 0, service.CouplingCount, "annotation-only")
}

func TestCBOAnalyzer_ExcludePatterns(t *testing.T) {
	pythonCode := `
class TestClass:
    pass

class _PrivateClass:
    pass

class MyTestHelper:
    pass

class NormalClass(_PrivateClass):
    def __init__(self):
        self.helper = MyTestHelper()
`

	tests := []struct {
		name              string
		excludePatterns   []string
		publicClassesOnly bool
		expectedClasses   []string
	}{
		{
			name:            "no exclusions",
			excludePatterns: []string{},
			expectedClasses: []string{"TestClass", "_PrivateClass", "MyTestHelper", "NormalClass"},
		},
		{
			name:            "exclude test classes",
			excludePatterns: []string{"Test*", "*Test*"},
			expectedClasses: []string{"_PrivateClass", "NormalClass"},
		},
		{
			name:              "public classes only",
			publicClassesOnly: true,
			expectedClasses:   []string{"TestClass", "MyTestHelper", "NormalClass"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parseCode(pythonCode)
			require.NoError(t, err)

			options := DefaultCBOOptions()
			options.ExcludePatterns = tt.excludePatterns
			options.PublicClassesOnly = tt.publicClassesOnly

			analyzer := NewCBOAnalyzer(options)
			results, err := analyzer.AnalyzeClasses(ast, "test.py")
			require.NoError(t, err)

			var actualClasses []string
			for _, result := range results {
				actualClasses = append(actualClasses, result.ClassName)
			}

			assert.ElementsMatch(t, tt.expectedClasses, actualClasses)
		})
	}
}

func TestCBOAnalyzer_RiskAssessment(t *testing.T) {
	tests := []struct {
		name            string
		cbo             int
		lowThreshold    int
		mediumThreshold int
		expectedRisk    string
	}{
		{"low risk", 3, 5, 10, "low"},
		{"low risk boundary", 5, 5, 10, "low"},
		{"medium risk", 7, 5, 10, "medium"},
		{"medium risk boundary", 10, 5, 10, "medium"},
		{"high risk", 15, 5, 10, "high"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options := &CBOOptions{
				LowThreshold:    tt.lowThreshold,
				MediumThreshold: tt.mediumThreshold,
			}
			analyzer := NewCBOAnalyzer(options)

			risk := analyzer.assessRiskLevel(tt.cbo)
			assert.Equal(t, tt.expectedRisk, risk)
		})
	}
}

func TestCBOAnalyzer_matchesPattern(t *testing.T) {
	analyzer := NewCBOAnalyzer(nil)

	tests := []struct {
		str     string
		pattern string
		matches bool
	}{
		{"TestClass", "Test*", true},
		{"MyTest", "*Test", true},
		{"TestHelper", "*Test*", true},
		{"NormalClass", "Test*", false},
		{"Helper", "*Test*", false},
		{"exact", "exact", true},
		{"different", "exact", false},
		{"anything", "*", true},
	}

	for _, tt := range tests {
		t.Run(tt.str+"_vs_"+tt.pattern, func(t *testing.T) {
			result := analyzer.matchesPattern(tt.str, tt.pattern)
			assert.Equal(t, tt.matches, result)
		})
	}
}

func TestCalculateCBO(t *testing.T) {
	pythonCode := `
class SimpleClass:
    pass

class DerivedClass(SimpleClass):
    def __init__(self):
        super().__init__()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := CalculateCBO(ast, "test.py")
	require.NoError(t, err)

	assert.Len(t, results, 2)

	// Find results by class name
	var simpleResult, derivedResult *CBOResult
	for _, result := range results {
		switch result.ClassName {
		case "SimpleClass":
			simpleResult = result
		case "DerivedClass":
			derivedResult = result
		}
	}

	require.NotNil(t, simpleResult)
	require.NotNil(t, derivedResult)

	assert.Equal(t, 0, simpleResult.CouplingCount)
	assert.Equal(t, 0, derivedResult.CouplingCount)
	assert.Empty(t, derivedResult.DependentClasses)
}

func TestCBOAnalyzer_UsesCanonicalASTChildren(t *testing.T) {
	pythonCode := `
class Logger:
    pass

class Service:
    def build(self, flag):
        if flag:
            return None
        else:
            return Logger()
`
	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := CalculateCBO(ast, "test.py")
	require.NoError(t, err)

	var serviceResult *CBOResult
	for _, result := range results {
		if result.ClassName == "Service" {
			serviceResult = result
			break
		}
	}

	require.NotNil(t, serviceResult)
	assert.Equal(t, 0, serviceResult.CouplingCount)
	assert.Equal(t, 0, serviceResult.InstantiationDependencies)
	assert.Empty(t, serviceResult.DependentClasses)
}

func TestCBOAnalyzer_IgnoreNames(t *testing.T) {
	const direct = `
from PySide6.QtCore import Property, QObject, Signal, Slot
from app.jobs import Runner

class ProgressModel(QObject):
    value_changed = Signal()

    def __init__(self):
        self.runner = Runner()

    @Slot(int)
    def set_value(self, value):
        pass

    value = Property(int, None, notify=value_changed)
`
	const namespace = `
from PySide6 import QtCore
from app.jobs import Runner

class ProgressModel(QtCore.QObject):
    value_changed = QtCore.Signal()

    def __init__(self):
        self.runner = Runner()
`
	const module = `
import libcst as cst
from app.jobs import Runner

class Collector:
    def collect(self):
        return Runner(cst.Name(), cst.Call())
`
	const alias = `
from PySide6.QtCore import QObject as Base
from app.jobs import Runner

class ProgressModel(Base):
    def __init__(self):
        self.runner = Runner()
`

	tests := []struct {
		name   string
		code   string
		ignore []string
		want   []string
	}{
		{"nothing is left out by default", direct, nil, []string{"Property", "QObject", "Runner", "Signal", "Slot"}},
		{"class names", direct, []string{"QObject", "Signal"}, []string{"Property", "Runner", "Slot"}},
		{"import path", direct, []string{"PySide6.QtCore.Signal"}, []string{"Property", "QObject", "Runner", "Slot"}},
		{"import path of another module", direct, []string{"PyQt6.QtCore.Signal"}, []string{"Property", "QObject", "Runner", "Signal", "Slot"}},
		{"wildcard over a package", direct, []string{"PySide6.*"}, []string{"Runner"}},
		{"wildcard over class names", direct, []string{"S*"}, []string{"Property", "QObject", "Runner"}},
		{"a name without a dot is not matched against the path", direct, []string{"PySide6*"}, []string{"Property", "QObject", "Runner", "Signal", "Slot"}},
		{"classes reached through their module", namespace, []string{"QObject"}, []string{"QtCore", "Runner"}},
		{"wildcard over classes reached through their module", namespace, []string{"PySide6.*"}, []string{"Runner"}},
		{"one member of a grouped module keeps its edge", module, []string{"libcst.Name"}, []string{"Runner", "cst"}},
		{"every member of a grouped module", module, []string{"libcst.*"}, []string{"Runner"}},
		{"a grouped module as the report shows it", module, []string{"cst"}, []string{"Runner"}},
		{"an aliased class by its own name", alias, []string{"QObject"}, []string{"Runner"}},
		{"an aliased class by its alias", alias, []string{"Base"}, []string{"Runner"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parseCode(tt.code)
			require.NoError(t, err)

			options := DefaultCBOOptions()
			options.IgnoreNames = tt.ignore

			results, err := NewCBOAnalyzer(options).AnalyzeClasses(ast, "model.py")
			require.NoError(t, err)
			require.Len(t, results, 1)

			assert.Equal(t, tt.want, results[0].DependentClasses)
			assert.Equal(t, len(tt.want), results[0].CouplingCount)
			assert.Equal(t, len(tt.want), results[0].ImportDependencies)
		})
	}
}

func TestCBOAnalyzer_NamespaceImportMembersAreGrouped(t *testing.T) {
	pythonCode := `
import libcst as cst
import libcst.matchers as m

class Foo:
    a = cst.Name
    b = cst.Call
    c = cst.Arg
    d = m.Comparison
    e = m.ComparisonTarget
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	t.Run("group namespace imports", func(t *testing.T) {
		options := DefaultCBOOptions()
		options.GroupNamespaceImports = true

		results, err := NewCBOAnalyzer(options).AnalyzeClasses(ast, "foo.py")
		require.NoError(t, err)
		require.Len(t, results, 1)

		foo := results[0]
		assert.Equal(t, 2, foo.CouplingCount, "cst.* and m.* should collapse to two edges")
		assert.Equal(t, []string{"cst", "m"}, foo.DependentClasses)
		assert.Equal(t, 2, foo.ImportDependencies)
	})

	t.Run("keep per-member edges when disabled", func(t *testing.T) {
		options := DefaultCBOOptions()
		options.GroupNamespaceImports = false

		results, err := NewCBOAnalyzer(options).AnalyzeClasses(ast, "foo.py")
		require.NoError(t, err)
		require.Len(t, results, 1)

		foo := results[0]
		assert.Equal(t, 5, foo.CouplingCount, "each alias.Member should be a separate edge")
		assert.Equal(t, []string{"cst.Arg", "cst.Call", "cst.Name", "m.Comparison", "m.ComparisonTarget"}, foo.DependentClasses)
	})
}

func TestCBOAnalyzer_NamespaceImportCallsAreGrouped(t *testing.T) {
	pythonCode := `
import libcst as cst

class Builder:
    def build(self):
        name = cst.Name()
        call = cst.Call()
        arg = cst.Arg()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	options := DefaultCBOOptions()
	options.GroupNamespaceImports = true

	results, err := NewCBOAnalyzer(options).AnalyzeClasses(ast, "builder.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	builder := results[0]
	assert.Equal(t, 1, builder.CouplingCount)
	assert.Equal(t, []string{"cst"}, builder.DependentClasses)
	assert.Equal(t, 1, builder.ImportDependencies)
}

func TestCBOAnalyzer_FromImportNamespaceMembersAreGrouped(t *testing.T) {
	// Regression test for #732: "from pkg import mod" binds a namespace exactly
	// like "import pkg.mod as mod", so its members must collapse to one edge.
	// A CapWords binding may be a class, so it keeps per-member identity.
	pythonCode := `
from pkgmod import serialization
from pkg import _enums as reflection
from models import Widget

class FromImportUser:
    def run(self):
        return serialization.Encoding.DER, serialization.PrivateFormat.X, serialization.NoEncryption()

class AliasedFromImportUser:
    def run(self, card):
        return card == reflection.Cardinality.One or card == reflection.Cardinality.Many

class ClassBindingUser:
    def build(self, inner: Widget.Inner):
        return Widget.create()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyze := func(t *testing.T, group bool) map[string]*CBOResult {
		options := DefaultCBOOptions()
		options.GroupNamespaceImports = group

		results, err := NewCBOAnalyzer(options).AnalyzeClasses(ast, "main.py")
		require.NoError(t, err)
		require.Len(t, results, 3)

		byName := make(map[string]*CBOResult, len(results))
		for _, result := range results {
			byName[result.ClassName] = result
		}
		return byName
	}

	t.Run("group namespace imports", func(t *testing.T) {
		byName := analyze(t, true)

		fromImport := byName["FromImportUser"]
		assert.Equal(t, []string{"serialization"}, fromImport.DependentClasses, "serialization.* should collapse to one edge")
		assert.Equal(t, 1, fromImport.CouplingCount)
		assert.Equal(t, 1, fromImport.ImportDependencies)

		aliased := byName["AliasedFromImportUser"]
		assert.Equal(t, []string{"reflection"}, aliased.DependentClasses)
		assert.Equal(t, 1, aliased.CouplingCount)

		classBinding := byName["ClassBindingUser"]
		assert.Equal(t, []string{"Widget"}, classBinding.DependentClasses)
		assert.Equal(t, 1, classBinding.CouplingCount)
		assert.Equal(t, 1, classBinding.TypeHintDependencies, "Widget.Inner keeps its own identity: a CapWords binding is not treated as a namespace")
	})

	t.Run("keep per-member edges when disabled", func(t *testing.T) {
		byName := analyze(t, false)

		fromImport := byName["FromImportUser"]
		assert.Equal(t, []string{"serialization.Encoding", "serialization.NoEncryption", "serialization.PrivateFormat"}, fromImport.DependentClasses)
		assert.Equal(t, 3, fromImport.CouplingCount)
	})
}

func TestCBOAnalyzer_NonAliasedModuleMembersAreNotGrouped(t *testing.T) {
	pythonCode := `
import arrow

class Scheduler:
    def now(self):
        return arrow.Arrow.now()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	options := DefaultCBOOptions()
	options.GroupNamespaceImports = true

	results, err := NewCBOAnalyzer(options).AnalyzeClasses(ast, "scheduler.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	scheduler := results[0]
	assert.Equal(t, []string{"arrow.Arrow"}, scheduler.DependentClasses)
	assert.Equal(t, 1, scheduler.CouplingCount)
}

func TestCBOAnalyzer_FunctionCallsAreNotClassDependencies(t *testing.T) {
	// Regression test for #494: imported function calls (os.getcwd, suppress,
	// escape) must not be counted as class dependencies.
	pythonCode := `
import os
from contextlib import suppress
from rich.markup import escape


class Widget:
    pass


class MyThing:
    def run(self):
        cwd = os.getcwd()
        path = os.path.realpath(cwd)
        with suppress(KeyError):
            x = escape("hi")
        return Widget()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "mything.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	myThing, found := resultMap["MyThing"]
	require.True(t, found, "MyThing not found in results")
	assert.Empty(t, myThing.DependentClasses)
	assert.Equal(t, 0, myThing.CouplingCount)
	assert.Equal(t, "low", myThing.RiskLevel)
}

func TestCBOAnalyzer_LowercaseLocalClassInstantiationStillCounts(t *testing.T) {
	// Locally defined classes are known to be classes regardless of naming.
	pythonCode := `
class widget_factory:
    pass

class Consumer:
    def build(self):
        return widget_factory()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "consumer.py")
	require.NoError(t, err)

	var consumer *CBOResult
	for _, result := range results {
		if result.ClassName == "Consumer" {
			consumer = result
			break
		}
	}

	require.NotNil(t, consumer)
	assert.Empty(t, consumer.DependentClasses)
	assert.Equal(t, 0, consumer.CouplingCount)
}

func TestCBOAnalyzer_CallHeuristicJudgesOriginalImportedName(t *testing.T) {
	// Aliases resolve to the original imported name before applying the
	// CapWords heuristic: a function aliased to CapWords stays excluded and a
	// class aliased to snake_case stays counted.
	pythonCode := `
from helpers import make_widget as WidgetFactory
from models import Widget as widget_cls

class Consumer:
    def build(self):
        a = WidgetFactory()
        return widget_cls()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "consumer.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	consumer := results[0]
	assert.Equal(t, []string{"widget_cls"}, consumer.DependentClasses)
	assert.Equal(t, 1, consumer.CouplingCount)
}

func TestCBOAnalyzer_ImportedClassMethodCallsCountClassCoupling(t *testing.T) {
	// Class-method/static-method calls on an imported class are real class
	// coupling: the dependency is recorded as the class part of the dotted
	// name, not the method and not nothing.
	pythonCode := `
from yarl import URL
import arrow

class Worker:
    def run(self):
        here = URL.build()
        now = arrow.Arrow.now()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "worker.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	worker := results[0]
	assert.Equal(t, "Worker", worker.ClassName)
	assert.Equal(t, []string{"URL", "arrow.Arrow"}, worker.DependentClasses)
	assert.Equal(t, 2, worker.CouplingCount)
}

func TestCBOAnalyzer_AliasedExceptCountsExceptionType(t *testing.T) {
	// Binding the exception with `as` must not change which class is caught.
	for _, clause := range []string{
		"except httpx.HTTPError:",
		"except httpx.HTTPError as exc:",
		"except (httpx.HTTPError, ValueError) as exc:",
		"except* httpx.HTTPError as exc:",
	} {
		t.Run(clause, func(t *testing.T) {
			ast, err := parseCode(`
import httpx

class Client:
    def fetch(self):
        try:
            self.send()
        ` + clause + `
            self.close()
`)
			require.NoError(t, err)

			results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "client.py")
			require.NoError(t, err)
			require.Len(t, results, 1)

			assert.Equal(t, []string{"httpx.HTTPError"}, results[0].DependentClasses)
			assert.Equal(t, 1, results[0].CouplingCount)
		})
	}
}

func TestCBOAnalyzer_ImportedEnumMembersCollapseToEnumClass(t *testing.T) {
	pythonCode := `
from rules import RuleGranularity, RuleMode, RuleRisk
from parameters import Parameter

class Rule:
    DEFAULT_MODE = RuleMode.BLOCKING
    FALLBACK_MODE = RuleMode.ALLOWED
    GRANULARITY = RuleGranularity.STACK
    RISK = RuleRisk.MEDIUM

class HardcodedRDSPasswordRule:
    CHECKS = (
        Parameter.NO_ECHO_NO_DEFAULT,
        Parameter.NO_ECHO_WITH_DEFAULT,
        Parameter.NO_ECHO_WITH_VALUE,
    )
    GRANULARITY = RuleGranularity.RESOURCE
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "rules.py")
	require.NoError(t, err)
	require.Len(t, results, 2)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	rule := resultMap["Rule"]
	require.NotNil(t, rule)
	assert.Equal(t, []string{"RuleGranularity", "RuleMode", "RuleRisk"}, rule.DependentClasses)
	assert.Equal(t, 3, rule.CouplingCount)

	hardcoded := resultMap["HardcodedRDSPasswordRule"]
	require.NotNil(t, hardcoded)
	assert.Equal(t, []string{"Parameter", "RuleGranularity"}, hardcoded.DependentClasses)
	assert.Equal(t, 2, hardcoded.CouplingCount)
}

func TestCBOAnalyzer_ModuleQualifiedEnumMembersCollapseToEnumClass(t *testing.T) {
	pythonCode := `
from pkg import _enums as reflection

class Foo:
    def bar(self, card):
        if card == reflection.Cardinality.One:
            return 1
        elif card == reflection.Cardinality.Many:
            return 2
        return 0
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	options := DefaultCBOOptions()
	options.GroupNamespaceImports = false
	results, err := NewCBOAnalyzer(options).AnalyzeClasses(ast, "main.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	foo := results[0]
	assert.Equal(t, "Foo", foo.ClassName)
	assert.Equal(t, []string{"reflection.Cardinality"}, foo.DependentClasses)
	assert.Equal(t, 1, foo.CouplingCount)
}

func TestCBOAnalyzer_ModuleQualifiedEnumFixPreservesOtherReferences(t *testing.T) {
	pythonCode := `
import models as model_types
import settings
from rules import DirectMode

class Consumer:
    DIRECT = DirectMode.BLOCKING
    TIMEOUT = settings.DEFAULT_TIMEOUT

    def build(self):
        first = model_types.Widget()
        second = model_types.Outer.Inner()
        return model_types.Widget.create(first, second)
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	options := DefaultCBOOptions()
	options.GroupNamespaceImports = false
	results, err := NewCBOAnalyzer(options).AnalyzeClasses(ast, "consumer.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	consumer := results[0]
	assert.Equal(t, "Consumer", consumer.ClassName)
	assert.Equal(t, []string{"DirectMode", "model_types.Outer", "model_types.Outer.Inner", "model_types.Widget"}, consumer.DependentClasses)
	assert.Equal(t, 4, consumer.CouplingCount)
}

func TestCBOAnalyzer_LocalClassMethodCallsCountClassCoupling(t *testing.T) {
	pythonCode := `
class Widget:
    @classmethod
    def create(cls):
        return cls()

class Consumer:
    def build(self):
        return Widget.create()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "consumer.py")
	require.NoError(t, err)

	var consumer *CBOResult
	for _, result := range results {
		if result.ClassName == "Consumer" {
			consumer = result
			break
		}
	}

	require.NotNil(t, consumer)
	assert.Empty(t, consumer.DependentClasses)
	assert.Equal(t, 0, consumer.CouplingCount)
}

func TestCBOAnalyzer_OwnClassMethodCallIsNotSelfCoupling(t *testing.T) {
	pythonCode := `
from models import Widget

class Widget:
    def clone(self):
        return Widget.create()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "widget.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	widget := results[0]
	assert.Equal(t, "Widget", widget.ClassName)
	assert.Empty(t, widget.DependentClasses)
	assert.Equal(t, 0, widget.CouplingCount)
}

// Helper function to parse Python code into AST
func TestCBOAnalyzer_LocalHelperClassNotCounted(t *testing.T) {
	// Regression test for https://github.com/ludo-technologies/pyscn/issues/547
	// A class defined inside the analyzed class's own method (including a
	// nested function) is internal implementation, not coupling. A genuine
	// external dependency must still be counted.
	pythonCode := `
class External:
    pass

class Outer:
    def parse(self):
        def grouper():
            class Helper:
                def __init__(self):
                    self.last = None
            return Helper()
        return grouper()

    def use_external(self) -> External:
        return External()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())
	results, err := analyzer.AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	outer := resultMap["Outer"]
	require.NotNil(t, outer)
	assert.NotContains(t, outer.DependentClasses, "Helper", "local helper class must not count as coupling")
	assert.NotContains(t, outer.DependentClasses, "External", "same-file top-level peer is not external coupling (see #637)")
	assert.Equal(t, 0, outer.CouplingCount)
}

func TestCBOAnalyzer_SameNameClassInDifferentScopeIsSameFilePeer(t *testing.T) {
	// Combined regression for #547 (scope-aware nested exclusion) and #637
	// (same-file top-level peers are not external coupling).
	// parse() uses a method-local Helper (internal via nested resolver).
	// build() resolves to the module-scope Helper, which is a same-file peer
	// and must also be excluded — including when collectClasses last-wins
	// the name to the nested definition.
	pythonCode := `
class Helper:
    pass

class Outer:
    def parse(self):
        class Helper:
            pass
        return Helper()

    def build(self):
        return Helper()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())
	results, err := analyzer.AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	outer := resultMap["Outer"]
	require.NotNil(t, outer)
	assert.NotContains(t, outer.DependentClasses, "Helper",
		"method-local and same-file top-level Helper must not count as external coupling")
	assert.Equal(t, 0, outer.CouplingCount)
}

func TestCBOAnalyzer_LocalClassShadowsImportedName(t *testing.T) {
	// A local top-level class rebinds a name that was also imported. The
	// peer is the local definition, so it must not inflate CBO (#637).
	pythonCode := `
from models import Helper

class Helper:
    pass

class Main:
    def use(self) -> Helper:
        return Helper()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	main := resultMap["Main"]
	require.NotNil(t, main)
	assert.NotContains(t, main.DependentClasses, "Helper")
	assert.Equal(t, 0, main.CouplingCount)
}

func TestCBOAnalyzer_LocalHelperNotCountedViaAnnotation(t *testing.T) {
	// Regression test for the second review on #547: a type annotation that
	// resolves to a method-local class must also be excluded, not just
	// instantiations and attribute access.
	pythonCode := `
class Outer:
    def parse(self):
        class Helper:
            pass
        item: Helper = Helper()
        return item
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())
	results, err := analyzer.AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	outer := resultMap["Outer"]
	require.NotNil(t, outer)
	assert.NotContains(t, outer.DependentClasses, "Helper", "local helper referenced in an annotation must not count")
	assert.Equal(t, 0, outer.TypeHintDependencies)
	assert.Equal(t, 0, outer.CouplingCount)
}

func TestCBOAnalyzer_ClassBodyNestedClassInSignatureAnnotationNotCounted(t *testing.T) {
	// Regression test for the third review on #547: a function *signature*
	// annotation is evaluated while the class body executes, so a class-body
	// nested class IS visible there and must be excluded. This differs from a
	// method *body* reference, which cannot see the class-body nested class
	// (covered by the complement test below).
	pythonCode := `
class Outer:
    class Helper:
        pass

    def make(self) -> Helper:
        return None

    def take(self, h: Helper) -> None:
        return None
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())
	results, err := analyzer.AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	outer := resultMap["Outer"]
	require.NotNil(t, outer)
	assert.NotContains(t, outer.DependentClasses, "Helper", "a class-body nested class in a signature annotation must not count as coupling")
	assert.Equal(t, 0, outer.TypeHintDependencies)
	assert.Equal(t, 0, outer.CouplingCount)
}

func TestCBOAnalyzer_ClassBodyNestedClassInMethodBodyStillCounts(t *testing.T) {
	// Complement / over-exclusion guard: Python class scope does not enclose its
	// methods, so a class-body nested class is NOT visible from a method body. A
	// reference to it there is genuine external coupling and must still count —
	// the asymmetry with the signature-annotation case above is the whole point.
	pythonCode := `
class Outer:
    class Helper:
        pass

    def make(self):
        return Helper()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())
	results, err := analyzer.AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	outer := resultMap["Outer"]
	require.NotNil(t, outer)
	assert.Contains(t, outer.DependentClasses, "Helper", "a method-body reference to a class-body nested class must still count as coupling")
	assert.Equal(t, 1, outer.CouplingCount)
}

func TestCBOAnalyzer_ClassBodyNestedClassInGenericSignatureAnnotationNotCounted(t *testing.T) {
	// The signature-annotation scope must survive the recursion through generic
	// and union annotations, not just a bare name: list[Helper], Helper | None,
	// and dict[str, Helper] all resolve to the class-body nested class and must
	// be excluded. Guards the sigScope-forwarding in extractTypeAnnotationDependencies.
	pythonCode := `
class Outer:
    class Helper:
        pass

    def a(self) -> list[Helper]:
        return []

    def b(self, x: Helper | None) -> None:
        return None

    def c(self) -> dict[str, Helper]:
        return {}
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())
	results, err := analyzer.AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	outer := resultMap["Outer"]
	require.NotNil(t, outer)
	assert.NotContains(t, outer.DependentClasses, "Helper", "a class-body nested class inside a generic/union signature annotation must not count")
	assert.Equal(t, 0, outer.CouplingCount)
}

func TestCBOAnalyzer_TypeHintsDoNotCountAsCoupling(t *testing.T) {
	// Regression test for #757: a type annotation is a declaration, not a
	// use. Annotation-only references are reported in the type-hint
	// breakdown but never contribute to CouplingCount or the risk level,
	// regardless of `from __future__ import annotations`.
	pythonCode := `
from upath import UPath
from pydantic import BaseModel, Field, FilePath

class MySettings(BaseModel):
    input_path: FilePath = Field(title="Input path")
    output_path: UPath = Field(title="Output path")
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	settings := results[0]
	assert.Equal(t, 2, settings.CouplingCount)
	assert.ElementsMatch(t, []string{"BaseModel", "Field"}, settings.DependentClasses)
	assert.Equal(t, 2, settings.TypeHintDependencies, "FilePath and UPath stay visible in the breakdown")
	assert.Equal(t, "low", settings.RiskLevel)
}

func TestCBOAnalyzer_TypeHintsStillCountRuntimeUsage(t *testing.T) {
	// A name that is actually used at runtime (instantiated, called, or
	// accessed) keeps counting even when it also appears in an annotation.
	pythonCode := `
import astroid

class Visitor:
    node: astroid.NodeNG

    def visit(self):
        return astroid.Call()
`

	astTree, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(astTree, "test.py")
	require.NoError(t, err)
	require.Len(t, results, 1)

	visitor := results[0]
	assert.Equal(t, []string{"astroid.Call"}, visitor.DependentClasses)
	assert.Equal(t, 1, visitor.CouplingCount)
	assert.Equal(t, 1, visitor.TypeHintDependencies)
}

func TestCBOAnalyzer_ImportedDependenciesKeepKindBreakdown(t *testing.T) {
	// A dependency reached through an imported name must be counted under its
	// actual usage kind (inheritance, type hint, instantiation, ...) as well
	// as in the imports bucket. Before #692 the import check returned early
	// and the kind was dropped, so the four kind counters were always zero
	// for cross-module coupling.
	pythonCode := `
from base import Base, Helper

class Child(Base):
    def __init__(self) -> None:
        self.helper = Helper()

    def make(self) -> Helper:
        return Helper()
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "test.py")
	require.NoError(t, err)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	child := resultMap["Child"]
	require.NotNil(t, child)
	assert.Equal(t, 2, child.CouplingCount)
	assert.ElementsMatch(t, []string{"Base", "Helper"}, child.DependentClasses)
	assert.Equal(t, 1, child.InheritanceDependencies, "Base is inherited")
	assert.Equal(t, 1, child.TypeHintDependencies, "Helper is a return annotation")
	assert.Equal(t, 1, child.InstantiationDependencies, "Helper is instantiated")
	// Both dependencies arrive via the import, so the imports bucket keeps
	// recording their provenance. Buckets overlap by design and do not sum
	// to CouplingCount.
	assert.Equal(t, 2, child.ImportDependencies)
}

func parseCode(code string) (*parser.Node, error) {
	p := parser.New()
	ctx := context.Background()

	// Remove leading/trailing whitespace and ensure proper indentation
	code = strings.TrimSpace(code)

	result, err := p.Parse(ctx, []byte(code))
	if err != nil {
		return nil, err
	}

	return result.AST, nil
}

// Benchmark tests
func BenchmarkCBOAnalysis(b *testing.B) {
	// Create a moderately complex class structure
	pythonCode := `
from typing import List, Dict, Optional

class BaseClass:
    def base_method(self):
        pass

class MixinA:
    def mixin_a_method(self):
        pass

class MixinB:
    def mixin_b_method(self):
        pass

class ComplexClass(BaseClass, MixinA, MixinB):
    def __init__(self):
        self.data: List[str] = []
        self.lookup: Dict[str, int] = {}
        self.cache: Optional[Dict] = None
        self.helper = HelperClass()
        self.processor = DataProcessor()
    
    def process(self, items: List[str]) -> Dict[str, int]:
        processor = DataProcessor()
        return processor.process(items)

class HelperClass:
    def help(self):
        return "helping"

class DataProcessor:
    def process(self, data: List) -> Dict:
        return {}
`

	ast, err := parseCode(pythonCode)
	if err != nil {
		b.Fatalf("Failed to parse code: %v", err)
	}

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := analyzer.AnalyzeClasses(ast, "benchmark.py")
		if err != nil {
			b.Fatalf("Analysis failed: %v", err)
		}
	}
}

func BenchmarkLargeClassHierarchy(b *testing.B) {
	// Generate a larger class hierarchy for performance testing
	var codeBuilder strings.Builder

	// Create base classes
	for i := 0; i < 20; i++ {
		codeBuilder.WriteString(fmt.Sprintf("class Base%d:\n    pass\n\n", i))
	}

	// Create derived classes with multiple dependencies
	for i := 0; i < 50; i++ {
		codeBuilder.WriteString(fmt.Sprintf(`class Derived%d(Base%d):
    def __init__(self):
        self.helper1 = Base%d()
        self.helper2 = Base%d()
        self.helper3 = Base%d()

`, i, i%20, (i+1)%20, (i+2)%20, (i+3)%20))
	}

	ast, err := parseCode(codeBuilder.String())
	if err != nil {
		b.Fatalf("Failed to parse large code: %v", err)
	}

	analyzer := NewCBOAnalyzer(DefaultCBOOptions())

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := analyzer.AnalyzeClasses(ast, "large.py")
		if err != nil {
			b.Fatalf("Analysis failed: %v", err)
		}
	}
}

func TestCBOAnalyzer_DottedClassReferenceAsCallArgument(t *testing.T) {
	pythonCode := `
import pkg.models

class Direct:
    def check(self, x):
        return isinstance(x, pkg.models.Frame)

class Wrapped:
    def check(self, x):
        return isinstance(x, (pkg.models.Frame,))

class Passed:
    def check(self, f):
        return f(pkg.models.Other)
`

	ast, err := parseCode(pythonCode)
	require.NoError(t, err)

	results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "user.py")
	require.NoError(t, err)
	require.Len(t, results, 3)

	resultMap := make(map[string]*CBOResult)
	for _, result := range results {
		resultMap[result.ClassName] = result
	}

	for className, want := range map[string]string{
		"Direct":  "pkg.models.Frame",
		"Wrapped": "pkg.models.Frame",
		"Passed":  "pkg.models.Other",
	} {
		result := resultMap[className]
		require.NotNil(t, result, "class %s not found", className)
		assert.Equal(t, []string{want}, result.DependentClasses, "unexpected dependencies for %s", className)
		assert.Equal(t, 1, result.CouplingCount, "unexpected CBO for %s", className)
	}
}

func TestCBOAnalyzer_IsAbstractClass(t *testing.T) {
	tests := []struct {
		name     string
		code     string
		expected map[string]bool
	}{
		{
			name: "bare abstractmethod decorator",
			code: `
from abc import ABC, abstractmethod

class Shape(ABC):
    def concrete(self):
        return 1

    @abstractmethod
    def area(self) -> float:
        ...
`,
			expected: map[string]bool{"Shape": true},
		},
		{
			name: "qualified abstractmethod decorators",
			code: `
import abc
import pkg.abc

class DottedAbstract(abc.ABC):
    @abc.abstractmethod
    def render(self):
        pass

class DeepDottedAbstract:
    @pkg.abc.abstractmethod
    def compute(self):
        pass
`,
			expected: map[string]bool{
				"DottedAbstract":     true,
				"DeepDottedAbstract": true,
			},
		},
		{
			name: "async abstract methods",
			code: `
import abc
from abc import abstractmethod

class AsyncBare:
    @abstractmethod
    async def fetch(self):
        pass

class AsyncQualified:
    @abc.abstractmethod
    async def send(self):
        pass
`,
			expected: map[string]bool{
				"AsyncBare":      true,
				"AsyncQualified": true,
			},
		},
		{
			name: "stacked property classmethod staticmethod decorators",
			code: `
from abc import ABC, abstractmethod

class StackedProperty(ABC):
    @property
    @abstractmethod
    def value(self):
        pass

class StackedClassmethod(ABC):
    @classmethod
    @abstractmethod
    def from_dict(cls, data):
        pass

class StackedStaticmethod(ABC):
    @staticmethod
    @abstractmethod
    def validate(x):
        pass
`,
			expected: map[string]bool{
				"StackedProperty":     true,
				"StackedClassmethod":  true,
				"StackedStaticmethod": true,
			},
		},
		{
			name: "called abstractmethod decorators",
			code: `
import abc
from abc import abstractmethod

class CalledBare:
    @abstractmethod()
    def run(self):
        pass

class CalledQualified:
    @abc.abstractmethod()
    def stop(self):
        pass
`,
			expected: map[string]bool{
				"CalledBare":      true,
				"CalledQualified": true,
			},
		},
		{
			name: "abstract method inside conditional block in class body",
			code: `
import sys
from abc import ABC, abstractmethod

class ConditionalAbstract(ABC):
    if sys.version_info >= (3, 11):
        @abstractmethod
        def run(self):
            pass
`,
			expected: map[string]bool{"ConditionalAbstract": true},
		},
		{
			name: "concrete classes and ABC without abstractmethod remain false",
			code: `
from abc import ABC, ABCMeta

class EmptyClass:
    pass

class ConcreteClass:
    def run(self):
        return 1

class ABCWithoutAbstractMethod(ABC):
    def run(self):
        return 1

class MetaWithoutAbstractMethod(metaclass=ABCMeta):
    pass
`,
			expected: map[string]bool{
				"EmptyClass":                false,
				"ConcreteClass":             false,
				"ABCWithoutAbstractMethod":  false,
				"MetaWithoutAbstractMethod": false,
			},
		},
		{
			name: "substring and argument decorators are not matched",
			code: `
class SimilarDecorators:
    @my_abstractmethod
    def one(self):
        pass

    @abstractmethod_wrapper
    def two(self):
        pass

    @other(abstractmethod)
    def three(self):
        pass

    @other(abc.abstractmethod)
    def four(self):
        pass
`,
			expected: map[string]bool{"SimilarDecorators": false},
		},
		{
			name: "nested abstract class does not mark enclosing concrete class",
			code: `
from abc import ABC, abstractmethod

class Outer:
    class Inner(ABC):
        @abstractmethod
        def work(self):
            pass

    def run(self):
        return 1
`,
			expected: map[string]bool{
				"Outer": false,
				"Inner": true,
			},
		},
		{
			name: "local abstract class or function in method does not mark outer class",
			code: `
from abc import ABC, abstractmethod

class OuterWithLocals:
    def build(self):
        class LocalAbstract(ABC):
            @abstractmethod
            def work(self):
                pass

        @abstractmethod
        def local_fn():
            pass

        return LocalAbstract, local_fn
`,
			expected: map[string]bool{
				"OuterWithLocals": false,
				"LocalAbstract":   true,
			},
		},
		{
			name: "abstractmethod on class itself does not mark class abstract",
			code: `
from abc import abstractmethod

@abstractmethod
class ClassDecoratedOnly:
    def run(self):
        pass
`,
			expected: map[string]bool{"ClassDecoratedOnly": false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parseCode(tt.code)
			require.NoError(t, err)

			results, err := NewCBOAnalyzer(DefaultCBOOptions()).AnalyzeClasses(ast, "test.py")
			require.NoError(t, err)

			resultMap := make(map[string]*CBOResult, len(results))
			for _, result := range results {
				resultMap[result.ClassName] = result
			}

			for className, want := range tt.expected {
				result, found := resultMap[className]
				require.True(t, found, "class %s not found in results", className)
				assert.Equal(t, want, result.IsAbstract, "unexpected IsAbstract for class %s", className)
			}
		})
	}

	t.Run("nil class node returns false", func(t *testing.T) {
		assert.False(t, NewCBOAnalyzer(DefaultCBOOptions()).isAbstractClass(nil))
	})
}
