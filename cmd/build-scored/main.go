package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/Shreyas9468/gosearch/internal/index"
	"github.com/Shreyas9468/gosearch/internal/scorer"
	"github.com/Shreyas9468/gosearch/internal/segment"
)

func main() {
	inRoot := flag.String("in", "", "V1 segmented index directory")
	outRoot := flag.String("out", "", "output V2 index directory")
	flag.Parse()
	if *inRoot == "" || *outRoot == "" {
		log.Fatal("-in and -out are required")
	}

	data, err := os.ReadFile(filepath.Join(*inRoot, "manifest.json"))
	if err != nil {
		log.Fatal(err)
	}
	var manifest segment.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		log.Fatal(err)
	}
	if manifest.NumDocs == 0 {
		log.Fatal("manifest has no documents")
	}
	avgDocLen := float64(manifest.TotalDocLen) / float64(manifest.NumDocs)
	bm25 := scorer.DefaultBM25()

	// Open all V1 segments once, to compute global document frequency.
	readers := make([]*segment.Reader, 0, len(manifest.Segments))
	defer func() {
		for _, r := range readers {
			r.Close()
		}
	}()
	globalDF := make(map[string]uint64)
	for _, info := range manifest.Segments {
		r, err := segment.Open(filepath.Join(*inRoot, info.Name))
		if err != nil {
			log.Fatal(err)
		}
		readers = append(readers, r)
		for _, term := range r.Terms() {
			globalDF[term] += r.DocFreq(term)
		}
	}

	if err := os.MkdirAll(*outRoot, 0755); err != nil {
		log.Fatal(err)
	}

	for i, info := range manifest.Segments {
		source := readers[i]
		scoreFn := func(term string, posting index.Posting) (float32, error) {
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

		err := segment.WriteScored(
			filepath.Join(*outRoot, info.Name),
			filepath.Join(*inRoot, info.Name),
			source,
			scoreFn,
		)
		if err != nil {
			log.Fatalf("segment %s: %v", info.Name, err)
		}
		fmt.Println("wrote", info.Name)
	}

	// Copy the manifest so the output directory is a complete index.
	if err := os.WriteFile(
		filepath.Join(*outRoot, "manifest.json"),
		data,
		0644,
	); err != nil {
		log.Fatal(err)
	}
}
