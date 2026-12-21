package main

import (
	"testing"

	"github.com/ludo-technologies/pyscn/domain"
	"github.com/spf13/cobra"
)

func TestCountCloneIssuesCountsPairsLeftOutOfTheList(t *testing.T) {
	c := &CheckCommand{quiet: true}
	response := &domain.CloneResponse{
		ClonePairs: []*domain.ClonePair{{}},
		Statistics: &domain.CloneStatistics{TotalClonePairs: 4},
	}

	if got := c.countCloneIssues(&cobra.Command{}, response); got != 4 {
		t.Errorf("countCloneIssues = %d, want 4", got)
	}
}
