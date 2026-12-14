package search

import (
	"reflect"
	"testing"

	"github.com/Shreyas9468/gosearch/internal/index"
)

func TestRetrieve(t *testing.T) {

	idx := index.New()

	idx.AddDocument("p1", "go go fast")
	idx.AddDocument("p2", "go is simple")
	idx.AddDocument("p3", "search is fast")
	idx.AddDocument("p4", "python is powerful")

	candidates := Retrieve(idx, "go fast")

	if len(candidates) != 3 {
		t.Fatalf(
			"expected 3 candidates, got %d",
			len(candidates),
		)
	}

	expected := []Candidate{
		{
			DocID:        0,
			MatchedTerms: []string{"go", "fast"},
		},
		{
			DocID:        1,
			MatchedTerms: []string{"go"},
		},
		{
			DocID:        2,
			MatchedTerms: []string{"fast"},
		},
	}

	if !reflect.DeepEqual(candidates, expected) {
		t.Fatalf(
			"expected %+v, got %+v",
			expected,
			candidates,
		)
	}
}

func TestRetrieveUnknownTerm(t *testing.T) {

	idx := index.New()

	idx.AddDocument("p1", "go is fast")

	candidates := Retrieve(idx, "database")

	if len(candidates) != 0 {
		t.Fatalf(
			"expected no candidates, got %+v",
			candidates,
		)
	}
}

func TestRetrieveDuplicateQueryTerms(t *testing.T) {

	idx := index.New()

	idx.AddDocument("p1", "go is fast")

	candidates := Retrieve(idx, "go go fast")

	if len(candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d",
			len(candidates))
	}

	expected := []string{"go", "fast"}

	if !reflect.DeepEqual(
		candidates[0].MatchedTerms,
		expected,
	) {
		t.Fatalf(
			"expected %v, got %v",
			expected,
			candidates[0].MatchedTerms,
		)
	}
}
