package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/Shreyas9468/gosearch/internal/dataset"
	"github.com/Shreyas9468/gosearch/internal/evaluation"
	"github.com/Shreyas9468/gosearch/internal/scorer"
	"github.com/Shreyas9468/gosearch/internal/search"
)

func main() {

	indexDir := flag.String(
		"index",
		"data/index/msmarco-250k",
		"Segmented index directory",
	)

	queriesPath := flag.String(
		"queries",
		"data/raw/msmarco/queries.dev.tsv",
		"MS MARCO dev queries",
	)

	qrelsPath := flag.String(
		"qrels",
		"data/raw/msmarco/qrels.dev.tsv",
		"MS MARCO dev qrels",
	)

	k := flag.Int(
		"k",
		10,
		"Number of search results",
	)

	queryLimit := flag.Int(
		"query-limit",
		100,
		"Number of judged queries; 0 means all",
	)

	runOutput := flag.String(
		"run-output",
		"data/runs/msmarco-dev.run",
		"Output TREC run file",
	)
	algorithm := flag.String(
		"algorithm",
		"exhaustive",
		"Search algorithm: exhaustive or maxscore",
	)

	flag.Parse()
	if *algorithm != "exhaustive" && *algorithm != "maxscore" {
		log.Fatal("algorithm must be exhaustive or maxscore")
	}

	if *k <= 0 || *queryLimit < 0 {
		log.Fatal("k must be positive and query-limit non-negative")
	}

	// 1. Load queries.
	queries, err := dataset.ReadQueries(*queriesPath, 0)
	if err != nil {
		log.Fatal(err)
	}

	// 2. Load relevance judgments.
	qrels, err := dataset.ReadQrels(*qrelsPath)
	if err != nil {
		log.Fatal(err)
	}

	// 3. Open segmented search engine.
	engine, err := search.OpenSegmentedEngine(
		*indexDir,
		scorer.DefaultBM25(),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer engine.Close()

	// 4. Prepare evaluation.
	run := evaluation.Run{}
	evaluatedQrels := dataset.Qrels{}

	var latencies []time.Duration
	var totalSearchTime time.Duration

	resultsFound := 0
	processed := 0

	var totalMaxScoreStats search.MaxScoreStats

	// Optional TREC run output.
	var outputFile *os.File
	var outputWriter *bufio.Writer

	if *runOutput != "" {

		if err := os.MkdirAll(
			filepath.Dir(*runOutput),
			0755,
		); err != nil {
			log.Fatal(err)
		}

		outputFile, err = os.Create(*runOutput)
		if err != nil {
			log.Fatal(err)
		}

		outputWriter = bufio.NewWriter(outputFile)
	}

	// 5. Search each judged query.
	for _, query := range queries {

		relevant, judged := qrels[query.QID]
		if !judged {
			continue
		}

		if *queryLimit > 0 && processed >= *queryLimit {
			break
		}

		start := time.Now()

		var results []search.Result
		var queryStats search.MaxScoreStats

		if *algorithm == "maxscore" {
			results, queryStats, err = engine.SearchMaxScore(
				query.Text,
				*k,
			)

			totalMaxScoreStats.CandidatesEvaluated +=
				queryStats.CandidatesEvaluated

			totalMaxScoreStats.PostingsScored +=
				queryStats.PostingsScored

			totalMaxScoreStats.PostingsSkipped +=
				queryStats.PostingsSkipped

		} else {
			results, err = engine.Search(query.Text, *k)
		}

		elapsed := time.Since(start)

		if err != nil {
			log.Fatalf(
				"query %s failed: %v",
				query.QID,
				err,
			)
		}

		processed++

		latencies = append(latencies, elapsed)
		totalSearchTime += elapsed

		evaluatedQrels[query.QID] = relevant

		if len(results) > 0 {
			resultsFound++
		}

		run[query.QID] = make([]string, 0, len(results))

		for rank, result := range results {

			pid := result.ExternalID

			run[query.QID] = append(
				run[query.QID],
				pid,
			)

			if outputWriter != nil {
				_, err := fmt.Fprintf(
					outputWriter,
					"%s Q0 %s %d %.8f gosearch-%s\n",
					query.QID,
					pid,
					rank+1,
					result.Score,
					*algorithm,
				)

				if err != nil {
					log.Fatal(err)
				}
			}
		}

		if processed%10 == 0 {
			fmt.Printf(
				"Evaluated %d queries...\n",
				processed,
			)
		}
	}

	// 6. Flush run output.
	if outputWriter != nil {

		if err := outputWriter.Flush(); err != nil {
			log.Fatal(err)
		}

		if err := outputFile.Close(); err != nil {
			log.Fatal(err)
		}
	}

	// 7. Calculate MRR.
	mrr := evaluation.MRRAtK(
		evaluatedQrels,
		run,
		*k,
	)

	// 8. Calculate latency statistics.
	sort.Slice(latencies, func(i, j int) bool {
		return latencies[i] < latencies[j]
	})

	meanLatency := time.Duration(0)

	if processed > 0 {
		meanLatency = totalSearchTime /
			time.Duration(processed)
	}

	qps := 0.0

	if totalSearchTime > 0 {
		qps = float64(processed) /
			totalSearchTime.Seconds()
	}

	fmt.Println()
	fmt.Println("========== GoSearch Evaluation Report ==========")

	fmt.Printf("Index:                  %s\n", *indexDir)
	fmt.Printf("Algorithm:              %s\n", *algorithm)

	if *algorithm == "maxscore" {
		fmt.Printf(
			"Candidates evaluated:   %d\n",
			totalMaxScoreStats.CandidatesEvaluated,
		)

		fmt.Printf(
			"Postings scored:        %d\n",
			totalMaxScoreStats.PostingsScored,
		)

		fmt.Printf(
			"Postings skipped:       %d\n",
			totalMaxScoreStats.PostingsSkipped,
		)
	}
	fmt.Printf("Queries in dev file:    %d\n", len(queries))
	fmt.Printf("Judged queries loaded:  %d\n", len(qrels))
	fmt.Printf("Queries evaluated:      %d\n", processed)
	fmt.Printf("Queries with results:   %d\n", resultsFound)

	fmt.Printf("MRR@%d:                  %.6f\n", *k, mrr)

	fmt.Printf("Mean latency:           %s\n", meanLatency)
	fmt.Printf("P50 latency:            %s\n", percentile(latencies, 0.50))
	fmt.Printf("P95 latency:            %s\n", percentile(latencies, 0.95))
	fmt.Printf("Search throughput:      %.2f queries/sec\n", qps)

	if *runOutput != "" {
		fmt.Printf("Run file:               %s\n", *runOutput)
	}

	fmt.Println("================================================")
	fmt.Println("NOTE: This is a partial-corpus diagnostic result.")
}

func percentile(
	values []time.Duration,
	p float64,
) time.Duration {

	if len(values) == 0 {
		return 0
	}

	i := int(math.Ceil(
		p*float64(len(values)),
	)) - 1

	if i < 0 {
		i = 0
	}

	if i >= len(values) {
		i = len(values) - 1
	}

	return values[i]
}
