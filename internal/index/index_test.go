package index

import "testing"

func TestAddDocument(t *testing.T) {
	idx := New()

	idx.AddDocument("p1", "go go fast")
	idx.AddDocument("p2", "go is simple")
	idx.AddDocument("p3", "search is fast")

	// Test total documents.
	if idx.NumDocs != 3 {
		t.Fatalf("expected 3 docs, got %d", idx.NumDocs)
	}

	// Test total document length.
	if idx.TotalDocLen != 9 {
		t.Fatalf("expected total length 9, got %d",
			idx.TotalDocLen)
	}

	// Test average document length.
	if idx.AvgDocLen != 3 {
		t.Fatalf("expected average length 3, got %f",
			idx.AvgDocLen)
	}

	// Test term frequency.
	goPostings := idx.Postings["go"]

	if len(goPostings) != 2 {
		t.Fatalf("expected 2 go postings, got %d",
			len(goPostings))
	}

	if goPostings[0].TF != 2 {
		t.Fatalf("expected TF 2, got %d",
			goPostings[0].TF)
	}

	// Test document frequency.
	if idx.DocFreq["go"] != 2 {
		t.Fatalf("expected DF 2, got %d",
			idx.DocFreq["go"])
	}

	// Test document IDs.
	if goPostings[0].DocID != 0 ||
		goPostings[1].DocID != 1 {
		t.Fatalf("unexpected posting list: %+v",
			goPostings)
	}
}
