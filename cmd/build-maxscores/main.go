package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/Shreyas9468/gosearch/internal/segment"
)

func main() {
	indexDir := flag.String(
		"index",
		"",
		"V2 segmented index directory",
	)
	flag.Parse()

	if *indexDir == "" {
		log.Fatal("-index is required")
	}

	// Read the index manifest.
	data, err := os.ReadFile(
		filepath.Join(*indexDir, "manifest.json"),
	)
	if err != nil {
		log.Fatal(err)
	}

	var manifest segment.Manifest

	if err := json.Unmarshal(data, &manifest); err != nil {
		log.Fatal(err)
	}

	if manifest.NumDocs == 0 || len(manifest.Segments) == 0 {
		log.Fatal("invalid or empty index")
	}

	// Global maximum contribution per term.
	maxScores := make(map[string]float32)

	// Process segments sequentially.
	for i, info := range manifest.Segments {
		if info.Name == "" || filepath.Base(info.Name) != info.Name {
			log.Fatalf("invalid segment name: %q", info.Name)
		}

		path := filepath.Join(*indexDir, info.Name)

		fmt.Printf(
			"Processing segment %d/%d: %s\n",
			i+1,
			len(manifest.Segments),
			info.Name,
		)

		if err := collectMaxScores(path, maxScores); err != nil {
			log.Fatalf("segment %s: %v", info.Name, err)
		}
	}

	// Write the global upper bounds.
	output := filepath.Join(*indexDir, "max_scores.bin")

	if err := segment.WriteMaxScores(output, maxScores); err != nil {
		log.Fatal(err)
	}

	fmt.Println("--------------------------------")
	fmt.Printf("Segments processed: %d\n", len(manifest.Segments))
	fmt.Printf("Unique terms:       %d\n", len(maxScores))
	fmt.Printf("Output:             %s\n", output)
}

func collectMaxScores(
	path string,
	global map[string]float32,
) (err error) {
	reader, err := segment.Open(path)
	if err != nil {
		return err
	}

	defer func() {
		if closeErr := reader.Close(); err == nil {
			err = closeErr
		}
	}()

	if reader.Meta.Version != 2 {
		return fmt.Errorf(
			"expected V2 segment, got version %d",
			reader.Meta.Version,
		)
	}

	for _, term := range reader.Terms() {
		localMax, err := reader.MaxScore(term)
		if err != nil {
			return fmt.Errorf("term %q: %w", term, err)
		}

		if localMax > global[term] {
			global[term] = localMax
		}
	}

	return nil
}
