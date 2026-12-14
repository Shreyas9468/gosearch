package segment

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/Shreyas9468/gosearch/internal/dataset"
)

func TestBuilderCreatesMultipleSegments(t *testing.T) {

	dir := filepath.Join(t.TempDir(), "index")

	builder, err := NewBuilder(dir, 2)
	if err != nil {
		t.Fatal(err)
	}

	passages := []dataset.Passage{
		{PID: "p1", Text: "go go fast"},
		{PID: "p2", Text: "go is simple"},
		{PID: "p3", Text: "search is fast"},
		{PID: "p4", Text: "python is powerful"},
		{PID: "p5", Text: "database systems"},
	}

	for _, p := range passages {
		if err := builder.Add(p); err != nil {
			t.Fatal(err)
		}
	}

	if err := builder.Close(); err != nil {
		t.Fatal(err)
	}

	stats := builder.Stats()

	if stats.NumDocs != 5 {
		t.Fatalf("expected 5 docs, got %d", stats.NumDocs)
	}

	if len(stats.Segments) != 3 {
		t.Fatalf(
			"expected 3 segments, got %d",
			len(stats.Segments),
		)
	}

	expectedBases := []uint64{0, 2, 4}
	expectedCounts := []uint32{2, 2, 1}

	for i, info := range stats.Segments {

		if info.BaseDocID != expectedBases[i] {
			t.Fatalf(
				"segment %d: expected base ID %d, got %d",
				i,
				expectedBases[i],
				info.BaseDocID,
			)
		}

		if info.NumDocs != expectedCounts[i] {
			t.Fatalf(
				"segment %d: expected %d docs, got %d",
				i,
				expectedCounts[i],
				info.NumDocs,
			)
		}

		seg, err := Open(filepath.Join(dir, info.Name))
		if err != nil {
			t.Fatal(err)
		}

		for localID := uint32(0); localID < seg.Meta.NumDocs; localID++ {

			doc, err := seg.GetDocument(localID)
			if err != nil {
				t.Fatal(err)
			}

			expectedID := uint32(info.BaseDocID) + localID

			if doc.ID != expectedID {
				seg.Close()
				t.Fatalf(
					"expected global ID %d, got %d",
					expectedID,
					doc.ID,
				)
			}

			expectedPID := fmt.Sprintf(
				"p%d",
				expectedID+1,
			)

			if doc.ExternalID != expectedPID {
				seg.Close()
				t.Fatalf(
					"expected PID %s, got %s",
					expectedPID,
					doc.ExternalID,
				)
			}
		}

		if err := seg.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBuilderRejectsNonEmptyDirectory(t *testing.T) {

	dir := t.TempDir()

	builder, err := NewBuilder(dir, 2)
	if err != nil {
		t.Fatal(err)
	}

	if err := builder.Close(); err != nil {
		t.Fatal(err)
	}

	_, err = NewBuilder(dir, 2)

	if err == nil {
		t.Fatal("expected error for non-empty directory")
	}
}

func TestBuilderRejectsAddAfterClose(t *testing.T) {

	dir := filepath.Join(t.TempDir(), "index")

	builder, err := NewBuilder(dir, 2)
	if err != nil {
		t.Fatal(err)
	}

	if err := builder.Close(); err != nil {
		t.Fatal(err)
	}

	err = builder.Add(dataset.Passage{
		PID:  "p1",
		Text: "go is fast",
	})

	if err == nil {
		t.Fatal("expected error when adding to closed builder")
	}
}
