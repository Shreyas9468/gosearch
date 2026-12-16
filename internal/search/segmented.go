package search

import (
	"container/heap"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/Shreyas9468/gosearch/internal/scorer"
	"github.com/Shreyas9468/gosearch/internal/segment"
	"github.com/Shreyas9468/gosearch/internal/tokenizer"
)

type SegmentedEngine struct {
	manifest  segment.Manifest
	readers   []*segment.Reader
	maxScores map[string]float32
	bm25      scorer.BM25
	avgDocLen float64
}

type scoredCandidate struct {
	GlobalID uint32
	LocalID  uint32
	Score    float64
	Reader   *segment.Reader
}

type candidateHeap []scoredCandidate

func (h candidateHeap) Len() int {
	return len(h)
}

func (h candidateHeap) Less(i, j int) bool {
	if h[i].Score == h[j].Score {
		return h[i].GlobalID > h[j].GlobalID
	}

	return h[i].Score < h[j].Score
}

func (h candidateHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *candidateHeap) Push(x any) {
	*h = append(*h, x.(scoredCandidate))
}

func (h *candidateHeap) Pop() any {
	old := *h
	n := len(old)

	item := old[n-1]

	*h = old[:n-1]

	return item
}

func betterCandidate(a, b scoredCandidate) bool {
	if a.Score != b.Score {
		return a.Score > b.Score
	}

	return a.GlobalID < b.GlobalID
}

// OpenSegmentedEngine loads the manifest and opens every segment.
func OpenSegmentedEngine(
	root string,
	bm25 scorer.BM25,
) (*SegmentedEngine, error) {

	manifestPath := filepath.Join(root, "manifest.json")

	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}

	var manifest segment.Manifest

	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}

	if manifest.Version != 1 {
		return nil, fmt.Errorf("unsupported manifest version")
	}
	maxScoresPath := filepath.Join(root, "max_scores.bin")

	maxScores, err := segment.ReadMaxScores(maxScoresPath)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("load max scores: %w", err)
	}

	engine := &SegmentedEngine{
		manifest:  manifest,
		bm25:      bm25,
		maxScores: maxScores,
	}
	var expectedBase uint64
	var totalDocLen uint64

	// Open all segments and validate their global ID ranges.
	for _, info := range manifest.Segments {

		if info.Name == "" || filepath.Base(info.Name) != info.Name {
			engine.Close()
			return nil, fmt.Errorf("invalid segment name")
		}

		if info.BaseDocID != expectedBase || info.NumDocs == 0 {
			engine.Close()
			return nil, fmt.Errorf("invalid segment document range")
		}

		reader, err := segment.Open(
			filepath.Join(root, info.Name),
		)

		if err != nil {
			engine.Close()
			return nil, err
		}

		if reader.Meta.BaseDocID != info.BaseDocID ||
			reader.Meta.NumDocs != info.NumDocs ||
			reader.Meta.TotalDocLen != info.TotalDocLen {
			reader.Close()
			engine.Close()
			return nil, fmt.Errorf(
				"segment metadata mismatch: %s",
				info.Name,
			)
		}

		if expectedBase > math.MaxUint32 ||
			uint64(info.NumDocs-1) > math.MaxUint32-expectedBase {
			reader.Close()
			engine.Close()
			return nil, fmt.Errorf("global document ID overflow")
		}
		if len(engine.readers) > 0 &&
			reader.Meta.Version != engine.readers[0].Meta.Version {
			reader.Close()
			engine.Close()
			return nil, fmt.Errorf("mixed segment versions are not supported")
		}
		engine.readers = append(engine.readers, reader)

		expectedBase += uint64(info.NumDocs)
		totalDocLen += info.TotalDocLen
	}

	if expectedBase != manifest.NumDocs ||
		totalDocLen != manifest.TotalDocLen {
		engine.Close()
		return nil, fmt.Errorf("manifest statistics mismatch")
	}

	if manifest.NumDocs > 0 {
		engine.avgDocLen = float64(manifest.TotalDocLen) /
			float64(manifest.NumDocs)
	}

	return engine, nil
}

// Search searches across every segment and returns global Top-K results.
func (e *SegmentedEngine) Search(
	query string,
	k int,
) ([]Result, error) {

	if e == nil || k <= 0 || e.manifest.NumDocs == 0 {
		return nil, nil
	}

	// 1. Tokenize query.
	tokens := tokenizer.Tokenize(query)

	// 2. Deduplicate query terms.
	terms := make([]string, 0, len(tokens))
	seen := make(map[string]struct{})

	for _, term := range tokens {
		if _, exists := seen[term]; exists {
			continue
		}

		seen[term] = struct{}{}
		terms = append(terms, term)
	}

	if len(terms) == 0 {
		return nil, nil
	}

	// 3. Calculate GLOBAL DF only for V1.
	// V2 already contains precomputed BM25 contributions.
	isV2 := len(e.readers) > 0 &&
		e.readers[0].Meta.Version == 2

	globalDF := make(map[string]uint64, len(terms))

	if !isV2 {
		for _, term := range terms {
			for _, reader := range e.readers {
				globalDF[term] += reader.DocFreq(term)
			}

			if globalDF[term] > e.manifest.NumDocs {
				return nil, fmt.Errorf(
					"invalid global DF for term %q",
					term,
				)
			}
		}
	}

	// 4. Accumulate BM25 contributions per global document.
	candidates := make(map[uint32]*scoredCandidate)

	for _, term := range terms {

		df := globalDF[term]

		if !isV2 && df == 0 {
			continue
		}

		for _, reader := range e.readers {

			// V2: scores were precomputed at build time.
			if reader.Meta.Version == 2 {

				scored, err := reader.ScoredPostingList(term)
				if err != nil {
					return nil, err
				}

				for _, p := range scored {

					globalID64 := reader.Meta.BaseDocID +
						uint64(p.DocID)

					if globalID64 > math.MaxUint32 {
						return nil, fmt.Errorf("global ID overflow")
					}

					globalID := uint32(globalID64)

					candidate, exists := candidates[globalID]
					if !exists {
						candidate = &scoredCandidate{
							GlobalID: globalID,
							LocalID:  p.DocID,
							Reader:   reader,
						}
						candidates[globalID] = candidate
					}

					candidate.Score += float64(p.Score)
				}

				continue
			}

			// V1: compute BM25 at query time (unchanged).
			postings, err := reader.PostingList(term)
			if err != nil {
				return nil, err
			}

			for _, posting := range postings {

				docLen, err := reader.DocLength(posting.DocID)
				if err != nil {
					return nil, err
				}

				globalID64 := reader.Meta.BaseDocID +
					uint64(posting.DocID)

				if globalID64 > math.MaxUint32 {
					return nil, fmt.Errorf("global ID overflow")
				}

				globalID := uint32(globalID64)

				candidate, exists := candidates[globalID]
				if !exists {
					candidate = &scoredCandidate{
						GlobalID: globalID,
						LocalID:  posting.DocID,
						Reader:   reader,
					}
					candidates[globalID] = candidate
				}

				candidate.Score += e.bm25.ScoreTerm(
					uint64(posting.TF),
					df,
					e.manifest.NumDocs,
					float64(docLen),
					e.avgDocLen,
				)
			}
		}
	}

	// 5. Keep only the best K candidates.
	top := &candidateHeap{}

	for _, candidate := range candidates {

		if top.Len() < k {
			heap.Push(top, *candidate)
			continue
		}

		if betterCandidate(*candidate, (*top)[0]) {
			heap.Pop(top)
			heap.Push(top, *candidate)
		}
	}

	// 6. Sort the selected results by descending score.
	selected := append([]scoredCandidate(nil), (*top)...)

	sort.Slice(selected, func(i, j int) bool {
		return betterCandidate(selected[i], selected[j])
	})

	// 7. Retrieve actual passages only for the Top-K documents.
	results := make([]Result, 0, len(selected))

	for _, candidate := range selected {

		doc, err := candidate.Reader.GetDocument(
			candidate.LocalID,
		)

		if err != nil {
			return nil, err
		}

		if doc.ID != candidate.GlobalID {
			return nil, fmt.Errorf(
				"global document ID mismatch",
			)
		}

		results = append(results, Result{
			DocID:      candidate.GlobalID,
			ExternalID: doc.ExternalID,
			Text:       doc.Text,
			Score:      candidate.Score,
		})
	}

	return results, nil
}

func (e *SegmentedEngine) Close() error {
	if e == nil {
		return nil
	}

	var firstErr error

	for _, reader := range e.readers {
		if err := reader.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	e.readers = nil

	return firstErr
}
