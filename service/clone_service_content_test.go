package service

import (
	"context"
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
	"github.com/ludo-technologies/pyscn/internal/analyzer"
	"github.com/ludo-technologies/pyscn/internal/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCloneService_convertClonePairsToDomain_Content(t *testing.T) {
	service := NewCloneService()
	pairs := []*analyzer.ClonePair{
		{
			Fragment1: &analyzer.CodeFragment{
				Location:  &analyzer.CodeLocation{FilePath: "a.py", StartLine: 1, EndLine: 2},
				Content:   "def a():\n    return 1",
				Size:      4,
				LineCount: 2,
			},
			Fragment2: &analyzer.CodeFragment{
				Location:  &analyzer.CodeLocation{FilePath: "b.py", StartLine: 3, EndLine: 4},
				Content:   "def b():\n    return 1",
				Size:      4,
				LineCount: 2,
			},
			Similarity: 0.95,
			CloneType:  analyzer.Type1Clone,
		},
	}

	withContent := service.convertClonePairsToDomain(pairs, true, nil)
	require.Len(t, withContent, 1)
	assert.Equal(t, "def a():\n    return 1", withContent[0].Clone1.Content)
	assert.Equal(t, "def b():\n    return 1", withContent[0].Clone2.Content)

	withoutContent := service.convertClonePairsToDomain(pairs, false, nil)
	require.Len(t, withoutContent, 1)
	assert.Empty(t, withoutContent[0].Clone1.Content)
	assert.Empty(t, withoutContent[0].Clone2.Content)
}

func TestCloneService_convertCloneGroupsToDomain_Content(t *testing.T) {
	service := NewCloneService()
	groups := []*analyzer.CloneGroup{
		{
			ID:         1,
			CloneType:  analyzer.Type2Clone,
			Similarity: 0.91,
			Size:       2,
			Fragments: []*analyzer.CodeFragment{
				{
					Location:  &analyzer.CodeLocation{FilePath: "a.py", StartLine: 1, EndLine: 2},
					Content:   "value = 1\nprint(value)",
					Size:      3,
					LineCount: 2,
				},
				{
					Location:  &analyzer.CodeLocation{FilePath: "b.py", StartLine: 5, EndLine: 6},
					Content:   "count = 1\nprint(count)",
					Size:      3,
					LineCount: 2,
				},
			},
		},
	}

	withContent := service.convertCloneGroupsToDomain(groups, true, nil)
	require.Len(t, withContent, 1)
	require.Len(t, withContent[0].Clones, 2)
	assert.Equal(t, "value = 1\nprint(value)", withContent[0].Clones[0].Content)
	assert.Equal(t, "count = 1\nprint(count)", withContent[0].Clones[1].Content)

	withoutContent := service.convertCloneGroupsToDomain(groups, false, nil)
	require.Len(t, withoutContent, 1)
	require.Len(t, withoutContent[0].Clones, 2)
	assert.Empty(t, withoutContent[0].Clones[0].Content)
	assert.Empty(t, withoutContent[0].Clones[1].Content)
}

// Regression for #488 (fragment id/type were always 0) plus the #503 review:
// a group fragment must surface its response-wide id (the same id it carries in
// top-level clones[]) instead of a per-group counter, so ids stay unique across
// the response and link back to clones[].
func TestCloneService_convertCloneGroupsToDomain_FragmentIDAndType(t *testing.T) {
	service := NewCloneService()
	frag0 := &analyzer.CodeFragment{
		Location:  &analyzer.CodeLocation{FilePath: "a.py", StartLine: 1, EndLine: 2},
		Content:   "value = 1\nprint(value)",
		Size:      3,
		LineCount: 2,
	}
	frag1 := &analyzer.CodeFragment{
		Location:  &analyzer.CodeLocation{FilePath: "b.py", StartLine: 5, EndLine: 6},
		Content:   "count = 1\nprint(count)",
		Size:      3,
		LineCount: 2,
	}
	groups := []*analyzer.CloneGroup{
		{
			ID:         1,
			CloneType:  analyzer.Type2Clone,
			Similarity: 0.91,
			Size:       2,
			Fragments:  []*analyzer.CodeFragment{frag0, frag1},
		},
	}

	// Non-sequential, response-wide ids (as if these were clones #3 and #7 in
	// the top-level clones[]). The group must surface these exact ids, not a
	// per-group 1,2 reset.
	fragmentIDs := map[*analyzer.CodeFragment]int{frag0: 3, frag1: 7}

	result := service.convertCloneGroupsToDomain(groups, false, fragmentIDs)
	require.Len(t, result, 1)
	require.Len(t, result[0].Clones, 2)

	// Fragment ids match their response-wide ids (link to top-level clones[]),
	// not a per-group reset.
	assert.Equal(t, 3, result[0].Clones[0].ID)
	assert.Equal(t, 7, result[0].Clones[1].ID)

	// Each fragment inherits the group's clone type instead of the zero value.
	for _, clone := range result[0].Clones {
		assert.Equal(t, domain.Type2Clone, clone.Type, "fragment type should match the group clone type")
	}
}

// Regression for #488: the fragment hash must be forwarded to both pair-level
// and group-level clone output instead of being dropped.
func TestCloneService_convertClonesToDomain_Hash(t *testing.T) {
	service := NewCloneService()
	frag0 := &analyzer.CodeFragment{
		Location:  &analyzer.CodeLocation{FilePath: "a.py", StartLine: 1, EndLine: 2},
		Hash:      "00000000aaaaaaaa",
		Size:      3,
		LineCount: 2,
	}
	frag1 := &analyzer.CodeFragment{
		Location:  &analyzer.CodeLocation{FilePath: "b.py", StartLine: 5, EndLine: 6},
		Hash:      "00000000bbbbbbbb",
		Size:      3,
		LineCount: 2,
	}

	pairs := service.convertClonePairsToDomain([]*analyzer.ClonePair{
		{Fragment1: frag0, Fragment2: frag1, Similarity: 1.0, CloneType: analyzer.Type1Clone},
	}, false, nil)
	require.Len(t, pairs, 1)
	assert.Equal(t, "00000000aaaaaaaa", pairs[0].Clone1.Hash)
	assert.Equal(t, "00000000bbbbbbbb", pairs[0].Clone2.Hash)

	groups := service.convertCloneGroupsToDomain([]*analyzer.CloneGroup{
		{ID: 1, CloneType: analyzer.Type1Clone, Similarity: 1.0, Size: 2, Fragments: []*analyzer.CodeFragment{frag0, frag1}},
	}, false, nil)
	require.Len(t, groups, 1)
	require.Len(t, groups[0].Clones, 2)
	assert.Equal(t, "00000000aaaaaaaa", groups[0].Clones[0].Hash)
	assert.Equal(t, "00000000bbbbbbbb", groups[0].Clones[1].Hash)
}

func TestCloneService_FilterClonesToReferencedFragments(t *testing.T) {
	service := NewCloneService()
	frag0 := &analyzer.CodeFragment{Location: &analyzer.CodeLocation{FilePath: "a.py", StartLine: 1, EndLine: 2}}
	frag1 := &analyzer.CodeFragment{Location: &analyzer.CodeLocation{FilePath: "b.py", StartLine: 5, EndLine: 6}}
	frag2 := &analyzer.CodeFragment{Location: &analyzer.CodeLocation{FilePath: "c.py", StartLine: 9, EndLine: 10}}

	clones, fragmentIDs := service.convertFragmentsToDomainClones([]*analyzer.CodeFragment{frag0, frag1, frag2}, false)
	pairs := service.convertClonePairsToDomain([]*analyzer.ClonePair{
		{Fragment1: frag0, Fragment2: frag2, Similarity: 0.95, CloneType: analyzer.Type2Clone},
	}, false, fragmentIDs)

	filtered := filterClonesToReferencedFragments(clones, pairs, nil)
	require.Len(t, filtered, 2)
	assert.Equal(t, []int{1, 3}, []int{filtered[0].ID, filtered[1].ID})
	assert.Equal(t, 1, pairs[0].Clone1.ID)
	assert.Equal(t, 3, pairs[0].Clone2.ID)
	assert.Equal(t, domain.Type2Clone, pairs[0].Clone1.Type)
	assert.Equal(t, domain.Type2Clone, pairs[0].Clone2.Type)
}

func TestCloneService_ReportsFragmentComplexity(t *testing.T) {
	service := NewCloneService()
	src := []byte("def a(x):\n    if x:\n        return 1\n    return 2\n\n\ndef b(x):\n    if x:\n        return 1\n    return 2\n")
	parsed, err := parser.New().Parse(context.Background(), src)
	require.NoError(t, err)

	cfg := analyzer.DefaultCloneDetectorConfig()
	cfg.MinLines = 1
	cfg.MinNodes = 1
	fragments := analyzer.NewCloneDetector(cfg).ExtractFragmentsWithSource([]*parser.Node{parsed.AST}, "a.py", src)
	var funcs []*analyzer.CodeFragment
	for _, fragment := range fragments {
		if fragment.ASTNode.Type == parser.NodeFunctionDef {
			funcs = append(funcs, fragment)
		}
	}
	require.Len(t, funcs, 2)

	result := &analyzer.CloneDetectionResult{
		Pairs:  []*analyzer.ClonePair{{Fragment1: funcs[0], Fragment2: funcs[1], Similarity: 1.0, CloneType: analyzer.Type2Clone}},
		Groups: []*analyzer.CloneGroup{{ID: 1, CloneType: analyzer.Type2Clone, Similarity: 1.0, Size: 2, Fragments: funcs}},
	}
	measureCloneComplexity(result)

	clones, fragmentIDs := service.convertFragmentsToDomainClones(funcs, false)
	pairs := service.convertClonePairsToDomain(result.Pairs, false, fragmentIDs)
	groups := service.convertCloneGroupsToDomain(result.Groups, false, fragmentIDs)

	require.Len(t, pairs, 1)
	require.Len(t, groups, 1)
	for _, clone := range []*domain.Clone{clones[0], clones[1], pairs[0].Clone1, pairs[0].Clone2, groups[0].Clones[0], groups[0].Clones[1]} {
		assert.Equal(t, 2, clone.Complexity)
	}
}

func TestCloneService_ClonesListHonorsShowContent(t *testing.T) {
	service := NewCloneService()
	fragments := []*analyzer.CodeFragment{{
		Location: &analyzer.CodeLocation{FilePath: "a.py", StartLine: 1, EndLine: 2},
		Content:  "def a():\n    return 1",
	}}

	hidden, _ := service.convertFragmentsToDomainClones(fragments, false)
	require.Len(t, hidden, 1)
	assert.Empty(t, hidden[0].Content)

	shown, _ := service.convertFragmentsToDomainClones(fragments, true)
	require.Len(t, shown, 1)
	assert.Equal(t, fragments[0].Content, shown[0].Content)
}
