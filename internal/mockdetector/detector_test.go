package mockdetector

import (
	"context"
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
)

func TestDetector_Detect_MockStrings(t *testing.T) {
	detector := NewDetector(nil, nil)
	ctx := context.Background()

	tests := []struct {
		name       string
		source     string
		wantType   domain.MockDataType
		wantHit    bool
		wantMinLen int
	}{
		{
			name:       "mock email",
			source:     `email = "test@example.com"`,
			wantType:   domain.MockDataTypeDomain, // Domain check fires (example.com)
			wantHit:    true,
			wantMinLen: 1,
		},
		{
			name:       "test domain in URL",
			source:     `url = "http://localhost:8080/api"`,
			wantType:   domain.MockDataTypeDomain,
			wantHit:    true,
			wantMinLen: 1,
		},
		{
			name:       "placeholder phone",
			source:     `phone = "123-456-7890"`,
			wantType:   domain.MockDataTypePhone,
			wantHit:    true,
			wantMinLen: 1,
		},
		{
			name:       "low entropy UUID",
			source:     `uuid = "00000000-0000-0000-0000-000000000000"`,
			wantType:   domain.MockDataTypeUUID,
			wantHit:    true,
			wantMinLen: 1,
		},
		{
			name:       "test credential",
			source:     `password = "password123"`,
			wantType:   domain.MockDataTypeTestCredential,
			wantHit:    true,
			wantMinLen: 1,
		},
		{
			name:       "real data - should not match",
			source:     `email = "user@company.com"`,
			wantHit:    false,
			wantMinLen: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := detector.Detect(ctx, []byte(tt.source), "test.py")
			if err != nil {
				t.Fatalf("Detect() error = %v", err)
			}

			if tt.wantHit {
				if len(result.Findings) < tt.wantMinLen {
					t.Errorf("expected at least %d findings, got %d", tt.wantMinLen, len(result.Findings))
					return
				}

				found := false
				for _, f := range result.Findings {
					if f.Type == tt.wantType {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected finding of type %s, but not found in %v", tt.wantType, result.Findings)
				}
			} else {
				// For non-matches, we allow some findings but not the specific type
				for _, f := range result.Findings {
					if f.Type == tt.wantType {
						t.Errorf("unexpected finding of type %s", tt.wantType)
					}
				}
			}
		})
	}
}

func TestDetector_Detect_MockIdentifiers(t *testing.T) {
	detector := NewDetector(nil, nil)
	ctx := context.Background()

	tests := []struct {
		name    string
		source  string
		wantHit bool
	}{
		{
			name:    "mock variable",
			source:  `mock_user = get_user()`,
			wantHit: true,
		},
		{
			name:    "fake variable",
			source:  `fake_response = create_response()`,
			wantHit: true,
		},
		{
			name:    "dummy variable",
			source:  `dummy_data = {}`,
			wantHit: true,
		},
		{
			name:    "normal variable",
			source:  `user_count = len(users)`,
			wantHit: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := detector.Detect(ctx, []byte(tt.source), "test.py")
			if err != nil {
				t.Fatalf("Detect() error = %v", err)
			}

			found := false
			for _, f := range result.Findings {
				if f.Type == domain.MockDataTypeKeyword {
					found = true
					break
				}
			}

			if tt.wantHit && !found {
				t.Error("expected keyword match, but not found")
			}
			if !tt.wantHit && found {
				t.Error("unexpected keyword match")
			}
		})
	}
}

func TestDetector_Detect_Assignment(t *testing.T) {
	detector := NewDetector(nil, nil)
	ctx := context.Background()

	// Test that mock variable assignments with mock values get detected
	source := `mock_email = "test@example.com"`

	result, err := detector.Detect(ctx, []byte(source), "test.py")
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}

	if len(result.Findings) == 0 {
		t.Error("expected findings for mock assignment, got none")
	}

	// Check that we have an assignment-level finding
	foundAssignment := false
	for _, f := range result.Findings {
		if f.Description == "Mock data assignment detected" {
			foundAssignment = true
			break
		}
	}

	if !foundAssignment {
		t.Error("expected assignment-level finding")
	}
}

func TestExtractStringContent(t *testing.T) {
	// Note: extractStringContent expects input from tree-sitter parser,
	// which provides the raw string literal including quotes but
	// processes prefixes (r, f, b, etc.) separately.
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"double quoted", `"hello"`, "hello"},
		{"single quoted", `'hello'`, "hello"},
		{"triple double quoted", `"""hello"""`, "hello"},
		{"triple single quoted", `'''hello'''`, "hello"},
		{"f-string content", `f"hello"`, "hello"}, // f-prefix handled by tree-sitter
		{"no quotes", "hello", "hello"},
		{"empty string", `""`, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractStringContent(tt.input)
			if got != tt.want {
				t.Errorf("extractStringContent(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestSelectHighestSeverity(t *testing.T) {
	tests := []struct {
		name    string
		matches []Match
		want    domain.MockDataSeverity
	}{
		{
			name:    "empty matches",
			matches: []Match{},
			want:    "",
		},
		{
			name: "single match",
			matches: []Match{
				{Severity: domain.MockDataSeverityWarning},
			},
			want: domain.MockDataSeverityWarning,
		},
		{
			name: "multiple matches - error is highest",
			matches: []Match{
				{Severity: domain.MockDataSeverityInfo},
				{Severity: domain.MockDataSeverityError},
				{Severity: domain.MockDataSeverityWarning},
			},
			want: domain.MockDataSeverityError,
		},
		{
			name: "multiple matches - warning is highest",
			matches: []Match{
				{Severity: domain.MockDataSeverityInfo},
				{Severity: domain.MockDataSeverityWarning},
				{Severity: domain.MockDataSeverityInfo},
			},
			want: domain.MockDataSeverityWarning,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectHighestSeverity(tt.matches)
			if got.Severity != tt.want {
				t.Errorf("selectHighestSeverity() severity = %v, want %v", got.Severity, tt.want)
			}
		})
	}
}

func TestExtractStringContent_Prefixes(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"bytes double", `b"password123"`, "password123"},
		{"bytes upper single", `B'password123'`, "password123"},
		{"raw double", `r"password123"`, "password123"},
		{"raw upper single", `R'password123'`, "password123"},
		{"unicode double", `u"password123"`, "password123"},
		{"unicode upper single", `U'password123'`, "password123"},
		{"fstring single", `f'password123'`, "password123"},
		{"fstring upper double", `F"password123"`, "password123"},
		{"raw bytes rb", `rb"password123"`, "password123"},
		{"raw bytes rB", `rB'password123'`, "password123"},
		{"raw bytes Rb", `Rb"password123"`, "password123"},
		{"raw bytes RB", `RB'password123'`, "password123"},
		{"bytes raw br", `br"password123"`, "password123"},
		{"bytes raw bR", `bR'password123'`, "password123"},
		{"bytes raw Br", `Br"password123"`, "password123"},
		{"bytes raw BR", `BR'password123'`, "password123"},
		{"raw fstring rf", `rf"password123"`, "password123"},
		{"raw fstring rF", `rF'password123'`, "password123"},
		{"raw fstring Rf", `Rf"password123"`, "password123"},
		{"raw fstring RF", `RF'password123'`, "password123"},
		{"fstring raw fr", `fr"password123"`, "password123"},
		{"fstring raw fR", `fR'password123'`, "password123"},
		{"fstring raw Fr", `Fr"password123"`, "password123"},
		{"fstring raw FR", `FR'password123'`, "password123"},
		{"raw triple double", `r"""password123"""`, "password123"},
		{"bytes triple single", `b'''password123'''`, "password123"},
		{"raw bytes triple double", `rb"""password123"""`, "password123"},
		{"fstring raw triple single", `FR'''password123'''`, "password123"},
		{"empty bytes", `b""`, ""},
		{"empty raw", `r''`, ""},
		{"empty raw bytes triple", `rb""""""`, ""},
		{"empty input", "", ""},
		{"invalid prefix", `x"hello"`, `x"hello"`},
		{"invalid combo prefix", `bf"hello"`, `bf"hello"`},
		{"unclosed prefixed string", `r"hello`, `r"hello`},
		{"incomplete triple quotes", `"""`, `"""`},
		{"bare prefix", "rb", "rb"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractStringContent(tt.input)
			if got != tt.want {
				t.Errorf("extractStringContent(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestDetector_Detect_PrefixedStrings(t *testing.T) {
	detector := NewDetector(nil, nil)
	ctx := context.Background()

	tests := []struct {
		name     string
		source   string
		wantType domain.MockDataType
		wantHit  bool
	}{
		{"bytes credential", `secret = b"password123"`, domain.MockDataTypeTestCredential, true},
		{"raw credential", `secret = r'password123'`, domain.MockDataTypeTestCredential, true},
		{"unicode credential", `secret = u"secret123"`, domain.MockDataTypeTestCredential, true},
		{"rb credential", `secret = rb"password123"`, domain.MockDataTypeTestCredential, true},
		{"br credential", `secret = br'password123'`, domain.MockDataTypeTestCredential, true},
		{"rf credential", `secret = rf"password123"`, domain.MockDataTypeTestCredential, true},
		{"fr credential", `secret = fr'password123'`, domain.MockDataTypeTestCredential, true},
		{"triple quoted RB credential", `secret = RB"""password123"""`, domain.MockDataTypeTestCredential, true},
		{"bytes uuid", `uid = b"00000000-0000-0000-0000-000000000000"`, domain.MockDataTypeUUID, true},
		{"raw embedded uuid", `url = r"https://api.prod.io/00000000-0000-0000-0000-000000000000"`, domain.MockDataTypeUUID, true},
		{"bytes repetitive", `pad = b"aaaa"`, domain.MockDataTypeRepetitive, true},
		{"clean bytes literal", `value = b"xK9#mP2$vL8@nQ4"`, domain.MockDataTypeTestCredential, false},
		{"empty bytes literal", `value = b""`, domain.MockDataTypeTestCredential, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := detector.Detect(ctx, []byte(tt.source), "app.py")
			if err != nil {
				t.Fatalf("Detect() error = %v", err)
			}

			found := false
			for _, f := range result.Findings {
				if f.Type == tt.wantType {
					found = true
					break
				}
			}

			if tt.wantHit && !found {
				t.Errorf("expected finding of type %s for %q, got %v", tt.wantType, tt.source, result.Findings)
			}
			if !tt.wantHit && found {
				t.Errorf("did not expect finding of type %s for %q, got %v", tt.wantType, tt.source, result.Findings)
			}
		})
	}

	t.Run("mock assignment with bytes credential", func(t *testing.T) {
		result, err := detector.Detect(ctx, []byte(`mock_secret = b"password123"`), "app.py")
		if err != nil {
			t.Fatalf("Detect() error = %v", err)
		}
		foundAssignment := false
		for _, f := range result.Findings {
			if f.Description == "Mock data assignment detected" && f.Type == domain.MockDataTypeTestCredential {
				foundAssignment = true
				break
			}
		}
		if !foundAssignment {
			t.Errorf("expected assignment finding with credential type, got %v", result.Findings)
		}
	})
}

func TestDetector_Detect_CaseInsensitiveCustomConfig(t *testing.T) {
	detector := NewDetector([]string{"ACME"}, []string{"Example.COM"})
	ctx := context.Background()

	source := `acme_url = "https://api.example.com/v1"`
	result, err := detector.Detect(ctx, []byte(source), "app.py")
	if err != nil {
		t.Fatalf("Detect() error = %v", err)
	}

	var foundDomain, foundAssignment bool
	for _, f := range result.Findings {
		if f.Type == domain.MockDataTypeDomain {
			foundDomain = true
		}
		if f.Description == "Mock data assignment detected" && f.VariableName == "acme_url" {
			foundAssignment = true
		}
	}

	if !foundDomain {
		t.Errorf("expected domain finding for uppercase custom domain, got %v", result.Findings)
	}
	if !foundAssignment {
		t.Errorf("expected assignment finding for uppercase custom keyword, got %v", result.Findings)
	}
}
