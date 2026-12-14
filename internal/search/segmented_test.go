package search

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/Shreyas9468/gosearch/internal/dataset"
	"github.com/Shreyas9468/gosearch/internal/scorer"
	"github.com/Shreyas9468/gosearch/internal/segment"
)

func TestSegmentedSearchGlobalIDs(t *testing.T) {

	dir := filepath.Join(t.TempDir(), "index")

	builder, err := segment.NewBuilder(dir, 2)
	if err != nil {
		t.Fatal(err)
	}

	passages := []dataset.Passage{
		{PID: "p100", Text: "go go fast"},
		{PID: "p101", Text: "go is simple"},
		{PID: "p102", Text: "search is fast"},
		{PID: "p103", Text: "python is powerful"},
		{PID: "p104", Text: "go fast programming"},
	}

	for _, p := range passages {
		if err := builder.Add(p); err != nil {
			t.Fatal(err)
		}
	}

	if err := builder.Close(); err != nil {
		t.Fatal(err)
	}

	engine, err := OpenSegmentedEngine(
		dir,
		scorer.DefaultBM25(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	// The python passage is in segment 1, local ID 1.
	// Its global ID must be 3.
	results, err := engine.Search("python", 10)

	if err != nil {
		t.Fatal(err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	if results[0].DocID != 3 {
		t.Fatalf(
			"expected global ID 3, got %d",
			results[0].DocID,
		)
	}

	if results[0].ExternalID != "p103" {
		t.Fatalf(
			"expected external ID p103, got %s",
			results[0].ExternalID,
		)
	}

	// The first document should rank highest for "go fast".
	results, err = engine.Search("go fast", 2)

	if err != nil {
		t.Fatal(err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	if results[0].ExternalID != "p100" {
		t.Fatalf(
			"expected p100 first, got %s",
			results[0].ExternalID,
		)
	}
}

func TestSegmentedSearchUsesGlobalDF(t *testing.T) {

	dir := filepath.Join(t.TempDir(), "index")

	builder, err := segment.NewBuilder(dir, 2)
	if err != nil {
		t.Fatal(err)
	}

	passages := []dataset.Passage{
		{PID: "p1", Text: "alpha beta"},
		{PID: "p2", Text: "other x"},
		{PID: "p3", Text: "alpha beta"},
		{PID: "p4", Text: "other y"},
	}

	for _, p := range passages {
		if err := builder.Add(p); err != nil {
			t.Fatal(err)
		}
	}

	if err := builder.Close(); err != nil {
		t.Fatal(err)
	}

	engine, err := OpenSegmentedEngine(
		dir,
		scorer.DefaultBM25(),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	results, err := engine.Search("alpha", 10)

	if err != nil {
		t.Fatal(err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	if results[0].DocID != 0 || results[1].DocID != 2 {
		t.Fatalf("unexpected result ordering: %+v", results)
	}

	// Both documents have identical text lengths and TF.
	// Their scores must therefore be equal.
	if math.Abs(results[0].Score-results[1].Score) > 1e-9 {
		t.Fatalf(
			"scores should be equal across segments: %f != %f",
			results[0].Score,
			results[1].Score,
		)
	}
}
