package search

import (
	"container/heap"
	"fmt"
	"math"
	"sort"

	"github.com/Shreyas9468/gosearch/internal/segment"
	"github.com/Shreyas9468/gosearch/internal/tokenizer"
)

// MaxScoreStats tracks work performed by the MaxScore algorithm.
type MaxScoreStats struct {
	CandidatesEvaluated uint64
	PostingsScored      uint64
	PostingsSkipped     uint64
}

type globalPosting struct {
	DocID   uint32
	LocalID uint32
	Score   float32
	Reader  *segment.Reader
}

// globalScoredCursor presents the postings for one term across
// multiple segments as one globally ordered posting list.
type globalScoredCursor struct {
	readers      []*segment.Reader
	cursors      []*segment.ScoredPostingCursor
	segmentIndex int
	current      globalPosting
	valid        bool
}

func newGlobalScoredCursor(
	term string,
	readers []*segment.Reader,
) (*globalScoredCursor, error) {
	c := &globalScoredCursor{
		readers: readers,
		cursors: make([]*segment.ScoredPostingCursor, 0, len(readers)),
	}

	for _, reader := range readers {
		cursor, err := reader.NewScoredPostingCursor(term)
		if err != nil {
			return nil, err
		}

		c.cursors = append(c.cursors, cursor)
	}

	if err := c.seek(); err != nil {
		return nil, err
	}

	return c, nil
}

// seek finds the next available posting in segment order.
func (c *globalScoredCursor) seek() error {
	for c.segmentIndex < len(c.readers) {
		reader := c.readers[c.segmentIndex]
		cursor := c.cursors[c.segmentIndex]

		posting, ok, err := cursor.Current()
		if err != nil {
			return err
		}

		if !ok {
			c.segmentIndex++
			continue
		}

		globalID := reader.Meta.BaseDocID + uint64(posting.DocID)

		if globalID > math.MaxUint32 {
			return fmt.Errorf("global document ID overflow")
		}

		c.current = globalPosting{
			DocID:   uint32(globalID),
			LocalID: posting.DocID,
			Score:   posting.Score,
			Reader:  reader,
		}

		c.valid = true
		return nil
	}

	c.valid = false
	return nil
}

func (c *globalScoredCursor) Current() (globalPosting, bool) {
	if c == nil || !c.valid {
		return globalPosting{}, false
	}

	return c.current, true
}

func (c *globalScoredCursor) Next() error {
	if c == nil || !c.valid {
		return nil
	}

	c.cursors[c.segmentIndex].Next()
	c.valid = false

	return c.seek()
}

// Advance moves to the first global DocID >= target.
// It uses galloping search inside individual segments.
func (c *globalScoredCursor) Advance(
	target uint32,
) (uint64, error) {
	if c == nil || !c.valid {
		return 0, nil
	}

	if c.current.DocID >= target {
		return 0, nil
	}

	var skipped uint64

	for c.segmentIndex < len(c.readers) {
		reader := c.readers[c.segmentIndex]
		cursor := c.cursors[c.segmentIndex]

		base := reader.Meta.BaseDocID
		end := base + uint64(reader.Meta.NumDocs)

		// The entire remaining segment is before the target.
		if uint64(target) >= end {
			skipped += uint64(cursor.Remaining())

			c.segmentIndex++
			c.valid = false

			if err := c.seek(); err != nil {
				return skipped, err
			}

			continue
		}

		var localTarget uint32

		if uint64(target) > base {
			localTarget = uint32(uint64(target) - base)
		}

		skipped += uint64(cursor.Advance(localTarget))

		c.valid = false

		if err := c.seek(); err != nil {
			return skipped, err
		}

		if !c.valid {
			return skipped, nil
		}

		// The next segment may also start before the target.
		if c.current.DocID < target {
			continue
		}

		return skipped, nil
	}

	return skipped, nil
}

func (c *globalScoredCursor) Remaining() uint64 {
	if c == nil {
		return 0
	}

	var remaining uint64

	for i := c.segmentIndex; i < len(c.cursors); i++ {
		remaining += uint64(c.cursors[i].Remaining())
	}

	return remaining
}

type maxScoreTerm struct {
	upperBound float64
	cursor     *globalScoredCursor
}

// SearchMaxScore executes top-K retrieval using MaxScore.
//
// Search() remains the exhaustive V2 baseline.
func (e *SegmentedEngine) SearchMaxScore(
	query string,
	k int,
) ([]Result, MaxScoreStats, error) {
	var stats MaxScoreStats

	if e == nil || k <= 0 || e.manifest.NumDocs == 0 {
		return nil, stats, nil
	}

	if len(e.readers) == 0 || e.readers[0].Meta.Version != 2 {
		return nil, stats, fmt.Errorf("MaxScore requires a V2 index")
	}

	if e.maxScores == nil {
		return nil, stats, fmt.Errorf(
			"max_scores.bin is missing; build global term upper bounds first",
		)
	}

	// 1. Tokenize and deduplicate query terms.
	tokens := tokenizer.Tokenize(query)

	seen := make(map[string]struct{}, len(tokens))

	queryTerms := make([]*maxScoreTerm, 0, len(tokens))

	for _, term := range tokens {
		if _, exists := seen[term]; exists {
			continue
		}
		seen[term] = struct{}{}

		upperBound, exists := e.maxScores[term]
		if !exists || upperBound <= 0 {
			continue
		}

		cursor, err := newGlobalScoredCursor(term, e.readers)
		if err != nil {
			return nil, stats, err
		}

		_, ok := cursor.Current()
		if !ok {
			continue
		}

		queryTerms = append(queryTerms, &maxScoreTerm{
			upperBound: float64(upperBound),
			cursor:     cursor,
		})
	}

	if len(queryTerms) == 0 {
		return nil, stats, nil
	}

	// 2. Sort terms by increasing upper bound.
	// The original queryTerms order is preserved for score accumulation.
	orderedTerms := append([]*maxScoreTerm(nil), queryTerms...)

	sort.SliceStable(orderedTerms, func(i, j int) bool {
		return orderedTerms[i].upperBound < orderedTerms[j].upperBound
	})

	// 3. Run MaxScore.
	top := &candidateHeap{}

	for {
		pivot := 0

		// Until the heap is full, every term is essential.
		if top.Len() == k {
			pivot = -1

			threshold := (*top)[0].Score
			var upperSum float64

			// Accumulate from the smallest upper bound upward.
			for i := 0; i < len(orderedTerms); i++ {
				upperSum = math.Nextafter(
					upperSum+orderedTerms[i].upperBound,
					math.Inf(1),
				)

				if upperSum >= threshold {
					pivot = i
					break
				}
			}

			// Even all query terms together cannot reach Top-K.
			if pivot == -1 {
				for _, term := range queryTerms {
					stats.PostingsSkipped += term.cursor.Remaining()
				}
				break
			}
		}

		// 4. Find the smallest current DocID among
		// the essential posting lists.
		var candidate globalPosting
		found := false

		for i := pivot; i < len(orderedTerms); i++ {
			posting, ok := orderedTerms[i].cursor.Current()
			if !ok {
				continue
			}

			if !found || posting.DocID < candidate.DocID {
				candidate = posting
				found = true
			}
		}

		if !found {
			break
		}

		stats.CandidatesEvaluated++

		// 5. Score this candidate using the original query
		// term order. This preserves V2's float64 accumulation order.
		var totalScore float64

		for _, term := range queryTerms {
			posting, ok := term.cursor.Current()

			if !ok {
				continue
			}

			if posting.DocID < candidate.DocID {
				skipped, err := term.cursor.Advance(candidate.DocID)
				if err != nil {
					return nil, stats, err
				}

				stats.PostingsSkipped += skipped

				posting, ok = term.cursor.Current()
			}

			if !ok || posting.DocID != candidate.DocID {
				continue
			}

			totalScore += float64(posting.Score)
			stats.PostingsScored++

			if err := term.cursor.Next(); err != nil {
				return nil, stats, err
			}
		}

		scored := scoredCandidate{
			GlobalID: candidate.DocID,
			LocalID:  candidate.LocalID,
			Score:    totalScore,
			Reader:   candidate.Reader,
		}

		// 6. Maintain the Top-K min-heap.
		if top.Len() < k {
			heap.Push(top, scored)
		} else if betterCandidate(scored, (*top)[0]) {
			heap.Pop(top)
			heap.Push(top, scored)
		}
	}

	// 7. Sort selected results by descending score.
	selected := append([]scoredCandidate(nil), (*top)...)

	sort.Slice(selected, func(i, j int) bool {
		return betterCandidate(selected[i], selected[j])
	})

	// 8. Retrieve the actual passages for Top-K documents.
	results := make([]Result, 0, len(selected))

	for _, candidate := range selected {
		doc, err := candidate.Reader.GetDocument(candidate.LocalID)
		if err != nil {
			return nil, stats, err
		}

		if doc.ID != candidate.GlobalID {
			return nil, stats, fmt.Errorf(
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

	return results, stats, nil
}
