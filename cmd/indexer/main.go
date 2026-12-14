package main

import (
	"flag"
	"fmt"
	"log"
	"runtime"
	"time"

	"github.com/Shreyas9468/gosearch/internal/dataset"
	"github.com/Shreyas9468/gosearch/internal/index"
)

func main() {

	collection := flag.String(
		"collection",
		"data/raw/msmarco/collection.tsv",
		"Path to collection.tsv",
	)

	limit := flag.Int(
		"limit",
		25000,
		"Number of passages to index",
	)

	flag.Parse()

	if *limit <= 0 {
		log.Fatal("limit must be positive for this in-memory experiment")
	}

	idx := index.New()

	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	start := time.Now()

	count, err := dataset.ReadPassages(
		*collection,
		*limit,
		func(p dataset.Passage) error {

			idx.AddDocument(p.PID, p.Text)

			return nil
		},
	)

	elapsed := time.Since(start)

	if err != nil {
		log.Fatal(err)
	}

	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	throughput := float64(count) / elapsed.Seconds()

	fmt.Println()
	fmt.Println("========== GoSearch Indexing Report ==========")

	fmt.Printf("Documents indexed:       %d\n", count)
	fmt.Printf("Vocabulary size:         %d\n", len(idx.Postings))
	fmt.Printf("Total tokens:            %d\n", idx.TotalDocLen)
	fmt.Printf("Average document length: %.2f\n", idx.AvgDocLen)

	fmt.Printf("Indexing time:           %s\n", elapsed)
	fmt.Printf("Throughput:              %.2f docs/sec\n", throughput)

	fmt.Printf(
		"Current heap allocation: %.2f MB\n",
		float64(after.HeapAlloc)/1024/1024,
	)

	fmt.Printf(
		"Total allocated:         %.2f MB\n",
		float64(after.TotalAlloc-before.TotalAlloc)/1024/1024,
	)

	fmt.Println("==============================================")
}
