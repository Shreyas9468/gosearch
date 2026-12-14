package search

import (
	"container/heap"
	"sort"

	"github.com/Shreyas9468/gosearch/internal/index"
	"github.com/Shreyas9468/gosearch/internal/scorer"
	"github.com/Shreyas9468/gosearch/internal/tokenizer"
)

type Candidate struct {
	DocID        uint32
	MatchedTerms []string
}

type Result struct {
	DocID      uint32
	ExternalID string
	Text       string
	Score      float64
}

type resultHeap []Result

func (h resultHeap) Len() int {
	return len(h)
}

func (h resultHeap) Less(i, j int) bool {
	if h[i].Score == h[j].Score {
		return h[i].DocID > h[j].DocID
	}

	return h[i].Score < h[j].Score
}

func (h resultHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *resultHeap) Push(x any) {
	*h = append(*h, x.(Result))
}

func (h *resultHeap) Pop() any {
	old := *h
	n := len(old)

	item := old[n-1]
	*h = old[:n-1]

	return item
}
func isBetter(a, b Result) bool {
	if a.Score != b.Score {
		return a.Score > b.Score
	}

	return a.DocID < b.DocID
}

func Search(
	idx *index.Index,
	bm25 scorer.BM25,
	query string,
	k int,
) []Result {

	if idx == nil || k <= 0 {
		return nil
	}

	candidates := Retrieve(idx, query)

	top := &resultHeap{}

	for _, candidate := range candidates {

		if int(candidate.DocID) >= len(idx.Documents) {
			continue
		}

		score := bm25.ScoreDocument(
			idx,
			candidate.DocID,
			candidate.MatchedTerms,
		)

		doc := idx.Documents[candidate.DocID]

		result := Result{
			DocID:      candidate.DocID,
			ExternalID: doc.ExternalID,
			Text:       doc.Text,
			Score:      score,
		}

		if top.Len() < k {
			heap.Push(top, result)
			continue
		}

		// Replace the worst result if this one is better.
		if isBetter(result, (*top)[0]) {
			heap.Pop(top)
			heap.Push(top, result)
		}
	}

	results := make([]Result, top.Len())
	copy(results, *top)

	// Return results in descending score order.
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].DocID < results[j].DocID
		}

		return results[i].Score > results[j].Score
	})

	return results
}

func Retrieve(idx *index.Index, query string) []Candidate {

	// 1. Tokenize query.
	terms := tokenizer.Tokenize(query)

	// 2. Deduplicate query terms.
	uniqueTerms := make([]string, 0, len(terms))
	seen := make(map[string]bool)

	for _, term := range terms {
		if !seen[term] {
			seen[term] = true
			uniqueTerms = append(uniqueTerms, term)
		}
	}

	// 3. Collect matching terms for each document.
	matches := make(map[uint32][]string)

	for _, term := range uniqueTerms {

		// Look up the posting list.
		postings := idx.Postings[term]

		for _, posting := range postings {
			matches[posting.DocID] = append(
				matches[posting.DocID],
				term,
			)
		}
	}

	// 4. Extract candidate document IDs.
	docIDs := make([]uint32, 0, len(matches))

	for docID := range matches {
		docIDs = append(docIDs, docID)
	}

	// Ensure deterministic output.
	sort.Slice(docIDs, func(i, j int) bool {
		return docIDs[i] < docIDs[j]
	})

	// 5. Build candidate results.
	candidates := make([]Candidate, 0, len(docIDs))

	for _, docID := range docIDs {
		candidates = append(candidates, Candidate{
			DocID:        docID,
			MatchedTerms: matches[docID],
		})
	}

	return candidates
}
