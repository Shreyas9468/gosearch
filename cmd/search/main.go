package main

import (
	"flag"
	"fmt"
	"log"

	"github.com/Shreyas9468/gosearch/internal/scorer"
	"github.com/Shreyas9468/gosearch/internal/search"
)

func main() {

	indexDir := flag.String(
		"index",
		"data/index/msmarco-250k",
		"Segmented index directory",
	)

	query := flag.String(
		"query",
		"manhattan project atomic bomb",
		"Search query",
	)

	k := flag.Int(
		"k",
		10,
		"Number of results",
	)

	flag.Parse()

	engine, err := search.OpenSegmentedEngine(
		*indexDir,
		scorer.DefaultBM25(),
	)

	if err != nil {
		log.Fatal(err)
	}
	defer engine.Close()

	results, err := engine.Search(*query, *k)

	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("\nQuery: %s\n\n", *query)

	for i, result := range results {

		fmt.Printf(
			"Rank: %d | Score: %.6f | PID: %s | Internal ID: %d\n",
			i+1,
			result.Score,
			result.ExternalID,
			result.DocID,
		)

		fmt.Printf("Passage: %s\n\n", result.Text)
	}

	if len(results) == 0 {
		fmt.Println("No matching passages found.")
	}
}
