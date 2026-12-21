package mcp

import (
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
)

func TestFormatClonesTotalsCountPairsLeftOutOfTheList(t *testing.T) {
	result := &domain.CloneResponse{
		ClonePairs: []*domain.ClonePair{{
			Clone1:     &domain.Clone{Location: &domain.CloneLocation{FilePath: "a.py", StartLine: 1, EndLine: 4}},
			Clone2:     &domain.Clone{Location: &domain.CloneLocation{FilePath: "b.py", StartLine: 1, EndLine: 4}},
			Similarity: 0.9,
		}},
		Statistics: &domain.CloneStatistics{TotalClonePairs: 4, TotalCloneGroups: 2},
	}

	summaries := map[string]interface{}{
		"summary":  formatClonesSummary(result, 0)["summary"],
		"detailed": formatClonesDetailed(result, 0)["summary"],
	}
	for mode, raw := range summaries {
		summary := raw.(map[string]interface{})
		if summary["total_clone_pairs"] != 4 || summary["total_clone_groups"] != 2 {
			t.Errorf("%s: totals = %v pairs, %v groups, want 4 and 2", mode, summary["total_clone_pairs"], summary["total_clone_groups"])
		}
	}
}
