package scorer

import (
	"math"
	"testing"

	"github.com/Shreyas9468/gosearch/internal/index"
)

func TestBM25Scoring(t *testing.T) {

	idx := index.New()

	idx.AddDocument("p1", "go go fast")
	idx.AddDocument("p2", "go is simple")
	idx.AddDocument("p3", "search is fast")

	bm25 := DefaultBM25()

	query := []string{"go", "fast"}

	scoreD0 := bm25.ScoreDocument(idx, 0, query)
	scoreD1 := bm25.ScoreDocument(idx, 1, query)
	scoreD2 := bm25.ScoreDocument(idx, 2, query)

	// All documents have length 3.
	// DF(go) = 2, DF(fast) = 2, N = 3.

	idf := math.Log(1.6)

	// D0: TF(go) = 2, TF(fast) = 1.
	expectedD0 := idf * 2.375

	// D1: Only go occurs, with TF = 1.
	expectedD1 := idf

	// D2: Only fast occurs, with TF = 1.
	expectedD2 := idf

	assertClose(t, scoreD0, expectedD0)
	assertClose(t, scoreD1, expectedD1)
	assertClose(t, scoreD2, expectedD2)

	if scoreD0 <= scoreD1 || scoreD0 <= scoreD2 {
		t.Fatalf(
			"D0 should rank higher: D0=%f D1=%f D2=%f",
			scoreD0, scoreD1, scoreD2,
		)
	}
}

func TestDocumentLengthNormalization(t *testing.T) {

	idx := index.New()

	idx.AddDocument("short", "search")

	idx.AddDocument(
		"long",
		"search alpha beta gamma",
	)

	bm25 := DefaultBM25()

	shortScore := bm25.ScoreDocument(
		idx, 0, []string{"search"},
	)

	longScore := bm25.ScoreDocument(
		idx, 1, []string{"search"},
	)

	if shortScore <= longScore {
		t.Fatalf(
			"short document should score higher: short=%f long=%f",
			shortScore, longScore,
		)
	}
}

func assertClose(t *testing.T, got, want float64) {
	t.Helper()

	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("expected %.10f, got %.10f", want, got)
	}
}
