package segment

import (
	"path/filepath"
	"testing"

	"github.com/Shreyas9468/gosearch/internal/index"
)

func TestWriteAndOpenSegment(t *testing.T) {

	idx := index.New()

	idx.AddDocument("100", "go go fast")
	idx.AddDocument("101", "go is simple")
	idx.AddDocument("102", "search is fast")

	dir := filepath.Join(
		t.TempDir(),
		"segment_000001",
	)

	// Write our index to disk.
	err := Write(dir, idx, 500)

	if err != nil {
		t.Fatal(err)
	}

	// Reopen the segment.
	seg, err := Open(dir)

	if err != nil {
		t.Fatal(err)
	}

	defer seg.Close()

	// ------------------------------------------
	// 1. Verify metadata.
	// ------------------------------------------

	if seg.Meta.BaseDocID != 500 {
		t.Fatalf(
			"expected base ID 500, got %d",
			seg.Meta.BaseDocID,
		)
	}

	if seg.Meta.NumDocs != 3 {
		t.Fatalf(
			"expected 3 documents, got %d",
			seg.Meta.NumDocs,
		)
	}

	// ------------------------------------------
	// 2. Verify posting-list retrieval.
	// ------------------------------------------

	postings, err := seg.PostingList("go")

	if err != nil {
		t.Fatal(err)
	}

	if len(postings) != 2 {
		t.Fatalf(
			"expected 2 postings, got %d",
			len(postings),
		)
	}

	if postings[0].DocID != 0 || postings[0].TF != 2 {
		t.Fatalf("incorrect first posting: %+v", postings[0])
	}

	if postings[1].DocID != 1 || postings[1].TF != 1 {
		t.Fatalf("incorrect second posting: %+v", postings[1])
	}

	// ------------------------------------------
	// 3. Verify unknown term.
	// ------------------------------------------

	missing, err := seg.PostingList("database")

	if err != nil {
		t.Fatal(err)
	}

	if len(missing) != 0 {
		t.Fatalf("expected no postings, got %+v", missing)
	}

	// ------------------------------------------
	// 4. Verify passage retrieval.
	// ------------------------------------------

	doc, err := seg.GetDocument(2)

	if err != nil {
		t.Fatal(err)
	}

	if doc.ID != 502 {
		t.Fatalf("expected global ID 502, got %d", doc.ID)
	}

	if doc.ExternalID != "102" {
		t.Fatalf("unexpected external ID: %s", doc.ExternalID)
	}

	if doc.Text != "search is fast" {
		t.Fatalf("unexpected text: %s", doc.Text)
	}

	// ------------------------------------------
	// 5. Verify document length.
	// ------------------------------------------

	docLen, err := seg.DocLength(0)

	if err != nil {
		t.Fatal(err)
	}

	if docLen != 3 {
		t.Fatalf("expected document length 3, got %d", docLen)
	}
}

func TestSegmentDoesNotOverwriteExisting(t *testing.T) {

	idx := index.New()
	idx.AddDocument("100", "go is fast")

	dir := filepath.Join(t.TempDir(), "segment")

	if err := Write(dir, idx, 0); err != nil {
		t.Fatal(err)
	}

	err := Write(dir, idx, 0)

	if err == nil {
		t.Fatal("expected error when segment already exists")
	}
}
