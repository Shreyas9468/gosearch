package search

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/Shreyas9468/gosearch/internal/dataset"
	"github.com/Shreyas9468/gosearch/internal/index"
	"github.com/Shreyas9468/gosearch/internal/scorer"
	"github.com/Shreyas9468/gosearch/internal/segment"
)

func TestSearchMaxScoreMatchesExhaustive(t *testing.T) {
	engine := buildV2TestEngine(t)
	defer engine.Close()

	queries := []string{
		"distributed database",
		"search engine",
		"common retrieval",
		"rare term",
		"indexing ranking",
		"storage missing",
		"database database search",
	}

	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			exhaustive, err := engine.Search(query, 3)
			if err != nil {
				t.Fatal(err)
			}

			maxScore, stats, err := engine.SearchMaxScore(query, 3)
			if err != nil {
				t.Fatal(err)
			}

			if len(exhaustive) != len(maxScore) {
				t.Fatalf(
					"result count differs: exhaustive=%d maxscore=%d",
					len(exhaustive),
					len(maxScore),
				)
			}

			for i := range exhaustive {
				if exhaustive[i].DocID != maxScore[i].DocID {
					t.Errorf(
						"rank %d: exhaustive DocID=%d, maxscore DocID=%d",
						i+1,
						exhaustive[i].DocID,
						maxScore[i].DocID,
					)
				}

				if exhaustive[i].ExternalID != maxScore[i].ExternalID {
					t.Errorf(
						"rank %d: external IDs differ",
						i+1,
					)
				}

				if math.Abs(
					exhaustive[i].Score-maxScore[i].Score,
				) > 1e-9 {
					t.Errorf(
						"rank %d: scores differ: %f != %f",
						i+1,
						exhaustive[i].Score,
						maxScore[i].Score,
					)
				}
			}

			t.Logf(
				"query=%q candidates=%d scored=%d skipped=%d",
				query,
				stats.CandidatesEvaluated,
				stats.PostingsScored,
				stats.PostingsSkipped,
			)
		})
	}
}

func buildV2TestEngine(t *testing.T) *SegmentedEngine {
	t.Helper()

	root := t.TempDir()
	v1Root := filepath.Join(root, "v1")
	v2Root := filepath.Join(root, "v2")

	builder, err := segment.NewBuilder(v1Root, 2)
	if err != nil {
		t.Fatal(err)
	}

	passages := []dataset.Passage{
		{PID: "p1", Text: "distributed database indexing search"},
		{PID: "p2", Text: "database indexing and storage"},
		{PID: "p3", Text: "distributed search engine"},
		{PID: "p4", Text: "search engine ranking"},
		{PID: "p5", Text: "database retrieval engine"},
		{PID: "p6", Text: "indexing retrieval ranking"},
		{PID: "p7", Text: "rare term unique"},
		{PID: "p8", Text: "common common retrieval"},
	}

	for _, passage := range passages {
		if err := builder.Add(passage); err != nil {
			t.Fatal(err)
		}
	}

	if err := builder.Close(); err != nil {
		t.Fatal(err)
	}

	manifestData, err := os.ReadFile(
		filepath.Join(v1Root, "manifest.json"),
	)
	if err != nil {
		t.Fatal(err)
	}

	var manifest segment.Manifest

	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(v2Root, 0755); err != nil {
		t.Fatal(err)
	}

	bm25 := scorer.DefaultBM25()

	// First pass: collect global document frequencies.
	readers := make([]*segment.Reader, 0, len(manifest.Segments))
	globalDF := make(map[string]uint64)

	for _, info := range manifest.Segments {
		reader, err := segment.Open(
			filepath.Join(v1Root, info.Name),
		)
		if err != nil {
			t.Fatal(err)
		}

		readers = append(readers, reader)

		for _, term := range reader.Terms() {
			globalDF[term] += reader.DocFreq(term)
		}
	}

	defer func() {
		for _, reader := range readers {
			_ = reader.Close()
		}
	}()

	avgDocLen := float64(manifest.TotalDocLen) /
		float64(manifest.NumDocs)

	// Second pass: convert V1 segments into V2.
	for i, info := range manifest.Segments {
		source := readers[i]

		scoreFn := func(
			term string,
			posting index.Posting,
		) (float32, error) {
			docLen, err := source.DocLength(posting.DocID)
			if err != nil {
				return 0, err
			}

			score := bm25.ScoreTerm(
				uint64(posting.TF),
				globalDF[term],
				uint64(manifest.NumDocs),
				float64(docLen),
				avgDocLen,
			)

			return float32(score), nil
		}

		if err := segment.WriteScored(
			filepath.Join(v2Root, info.Name),
			filepath.Join(v1Root, info.Name),
			source,
			scoreFn,
		); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(
		filepath.Join(v2Root, "manifest.json"),
		manifestData,
		0644,
	); err != nil {
		t.Fatal(err)
	}

	// Third pass: calculate global term upper bounds.
	maxScores := make(map[string]float32)

	for _, info := range manifest.Segments {
		reader, err := segment.Open(
			filepath.Join(v2Root, info.Name),
		)
		if err != nil {
			t.Fatal(err)
		}

		for _, term := range reader.Terms() {
			localMax, err := reader.MaxScore(term)
			if err != nil {
				reader.Close()
				t.Fatal(err)
			}

			if localMax > maxScores[term] {
				maxScores[term] = localMax
			}
		}

		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
	}

	if err := segment.WriteMaxScores(
		filepath.Join(v2Root, "max_scores.bin"),
		maxScores,
	); err != nil {
		t.Fatal(err)
	}

	engine, err := OpenSegmentedEngine(
		v2Root,
		bm25,
	)
	if err != nil {
		t.Fatal(err)
	}

	return engine
}
