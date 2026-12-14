package scorer

import (
	"math"
	"sort"

	"github.com/Shreyas9468/gosearch/internal/index"
)

type BM25 struct {
	K1 float64
	B  float64
}

func DefaultBM25() BM25 {
	return BM25{
		K1: 1.2,
		B:  0.75,
	}
}

// ScoreTerm calculates the BM25 contribution of one term.
func (bm BM25) ScoreTerm(
	tf uint64,
	df uint64,
	numDocs uint64,
	docLen float64,
	avgDocLen float64,
) float64 {

	if tf == 0 ||
		df == 0 ||
		numDocs == 0 ||
		df > numDocs ||
		docLen < 0 ||
		avgDocLen <= 0 {
		return 0
	}

	totalDocs := float64(numDocs)
	documentFrequency := float64(df)
	termFrequency := float64(tf)

	idf := math.Log(
		1 + (totalDocs-documentFrequency+0.5)/
			(documentFrequency+0.5),
	)

	lengthNorm := 1 - bm.B +
		bm.B*(docLen/avgDocLen)

	denominator := termFrequency +
		bm.K1*lengthNorm

	if denominator <= 0 {
		return 0
	}

	tfScore := termFrequency * (bm.K1 + 1) / denominator

	return idf * tfScore
}

func (bm BM25) ScoreDocument(
	idx *index.Index,
	docID uint32,
	queryTerms []string,
) float64 {

	if idx == nil ||
		idx.NumDocs == 0 ||
		idx.AvgDocLen == 0 ||
		int(docID) >= len(idx.DocLengths) {
		return 0
	}

	docLen := float64(idx.DocLengths[docID])

	score := 0.0

	for _, term := range queryTerms {

		df := idx.DocFreq[term]
		if df == 0 {
			continue
		}

		tf := findTF(idx.Postings[term], docID)

		score += bm.ScoreTerm(
			uint64(tf),
			uint64(df),
			uint64(idx.NumDocs),
			docLen,
			idx.AvgDocLen,
		)
	}

	return score
}

func findTF(
	postings []index.Posting,
	docID uint32,
) uint32 {

	i := sort.Search(len(postings), func(i int) bool {
		return postings[i].DocID >= docID
	})

	if i < len(postings) && postings[i].DocID == docID {
		return postings[i].TF
	}

	return 0
}
