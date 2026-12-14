package index

import "github.com/Shreyas9468/gosearch/internal/tokenizer"

type Document struct {
	ID         uint32
	ExternalID string
	Text       string
}

type Posting struct {
	DocID uint32
	TF    uint32
}

type Index struct {
	// Term -> list of documents containing that term
	Postings map[string][]Posting

	// Term -> number of documents containing that term
	DocFreq map[string]uint32

	// Document ID -> number of tokens
	DocLengths []uint32

	// Document ID -> original document
	Documents []Document

	NumDocs     uint32
	TotalDocLen uint64
	AvgDocLen   float64
}

func New() *Index {
	return &Index{
		Postings: make(map[string][]Posting),
		DocFreq:  make(map[string]uint32),
	}
}

func (idx *Index) AddDocument(externalID string, text string) uint32 {

	// 1. Generate a unique internal document ID.
	docID := idx.NumDocs

	// 2. Tokenize the document.
	tokens := tokenizer.Tokenize(text)

	// 3. Calculate term frequency.
	termFreq := make(map[string]uint32)

	for _, token := range tokens {
		termFreq[token]++
	}

	// 4. Store the document.
	idx.Documents = append(idx.Documents, Document{
		ID:         docID,
		ExternalID: externalID,
		Text:       text,
	})

	// 5. Store document length.
	docLen := uint32(len(tokens))
	idx.DocLengths = append(idx.DocLengths, docLen)

	// 6. Update document-level statistics.
	idx.NumDocs++
	idx.TotalDocLen += uint64(docLen)

	idx.AvgDocLen = float64(idx.TotalDocLen) /
		float64(idx.NumDocs)

	// 7. Update inverted index.
	for term, tf := range termFreq {

		idx.Postings[term] = append(
			idx.Postings[term],
			Posting{
				DocID: docID,
				TF:    tf,
			},
		)

		// Increment once per document, not once per occurrence.
		idx.DocFreq[term]++
	}

	return docID
}
