package search

import (
	"testing"

	"github.com/Shreyas9468/gosearch/internal/index"
	"github.com/Shreyas9468/gosearch/internal/scorer"
)

func TestSearchTopK(t *testing.T) {
	idx := index.New()

	idx.AddDocument("p1", "go go fast")
	idx.AddDocument("p2", "go is simple")
	idx.AddDocument("p3", "search is fast")
	idx.AddDocument("p4", "python is powerful")

	results := Search(
		idx,
		scorer.DefaultBM25(),
		"go fast",
		2,
	)

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	// D0 should rank first.
	if results[0].DocID != 0 {
		t.Fatalf("expected D0 first, got D%d", results[0].DocID)
	}

	// D1 and D2 have equal scores.
	// Our tie-breaking rule prefers lower DocID.
	if results[1].DocID != 1 {
		t.Fatalf("expected D1 second, got D%d", results[1].DocID)
	}

	if results[0].Score <= results[1].Score {
		t.Fatal("results are not ranked correctly")
	}

	t.Logf("First result: %+v", results[0])
	t.Logf("Second result: %+v", results[1])
}

func TestSearchInvalidK(t *testing.T) {
	idx := index.New()
	idx.AddDocument("p1", "go is fast")

	results := Search(
		idx,
		scorer.DefaultBM25(),
		"go",
		0,
	)

	if len(results) != 0 {
		t.Fatalf("expected zero results, got %d", len(results))
	}
}
