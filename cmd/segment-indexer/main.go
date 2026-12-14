package main

import (
	"flag"
	"fmt"
	"log"
	"runtime"
	"time"

	"github.com/Shreyas9468/gosearch/internal/dataset"
	"github.com/Shreyas9468/gosearch/internal/segment"
)

func main() {

	collection := flag.String(
		"collection",
		"data/raw/msmarco/collection.tsv",
		"MS MARCO collection path",
	)

	output := flag.String(
		"output",
		"data/index/msmarco-250k",
		"Segment output directory",
	)

	limit := flag.Int(
		"limit",
		250000,
		"Maximum passages; 0 means entire collection",
	)

	segmentSize := flag.Int(
		"segment-size",
		100000,
		"Documents per segment",
	)

	flag.Parse()

	if *limit < 0 {
		log.Fatal("limit cannot be negative")
	}

	builder, err := segment.NewBuilder(
		*output,
		*segmentSize,
	)

	if err != nil {
		log.Fatal(err)
	}

	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	start := time.Now()

	count, err := dataset.ReadPassages(
		*collection,
		*limit,
		func(p dataset.Passage) error {
			return builder.Add(p)
		},
	)

	if err != nil {
		log.Fatal(err)
	}

	if err := builder.Close(); err != nil {
		log.Fatal(err)
	}

	elapsed := time.Since(start)

	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	stats := builder.Stats()

	throughput := float64(count) / elapsed.Seconds()

	avgDocLen := 0.0
	if stats.NumDocs > 0 {
		avgDocLen = float64(stats.TotalDocLen) /
			float64(stats.NumDocs)
	}

	fmt.Println()
	fmt.Println("========== GoSearch Segmented Index Report ==========")

	fmt.Printf("Documents indexed:       %d\n", stats.NumDocs)
	fmt.Printf("Segments created:        %d\n", len(stats.Segments))
	fmt.Printf("Total tokens:            %d\n", stats.TotalDocLen)
	fmt.Printf("Average document length: %.2f\n", avgDocLen)

	fmt.Printf("Indexing time:           %s\n", elapsed)
	fmt.Printf("Throughput:              %.2f docs/sec\n", throughput)

	fmt.Printf(
		"Current heap:            %.2f MB\n",
		float64(after.HeapAlloc)/1024/1024,
	)

	fmt.Printf(
		"Total allocated:         %.2f MB\n",
		float64(after.TotalAlloc-before.TotalAlloc)/1024/1024,
	)

	fmt.Printf("Output:                  %s\n", *output)

	fmt.Println("=====================================================")
}
