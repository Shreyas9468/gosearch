package segment

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/Shreyas9468/gosearch/internal/index"
)

// ScoreFunc calculates the precomputed contribution
// of one term to one document.
type ScoreFunc func(
	term string,
	posting index.Posting,
) (float32, error)

// WriteScored converts an existing V1 segment into V2.
//
// The term dictionary, documents, offsets and lengths
// remain unchanged. Only the posting values change.
func WriteScored(
	dir string,
	sourceDir string,
	source *Reader,
	scoreFn ScoreFunc,
) error {

	if source == nil {
		return fmt.Errorf("nil source reader")
	}

	if source.Meta.Version != 1 {
		return fmt.Errorf("source must be a V1 segment")
	}

	if scoreFn == nil {
		return fmt.Errorf("nil score function")
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}

	if _, err := os.Stat(absDir); err == nil {
		return fmt.Errorf("output segment already exists: %s", absDir)
	} else if !os.IsNotExist(err) {
		return err
	}

	parent := filepath.Dir(absDir)

	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp(
		parent,
		filepath.Base(absDir)+".tmp-*",
	)
	if err != nil {
		return err
	}

	published := false

	defer func() {
		if !published {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	// 1. Write new scored postings.
	if err := writeScoredPostings(
		filepath.Join(tmpDir, "postings.bin"),
		source,
		scoreFn,
	); err != nil {
		return err
	}

	// 2. Copy files whose formats have not changed.
	files := []string{
		"terms.bin",
		"docs.bin",
		"doc_offsets.bin",
		"doc_lengths.bin",
	}

	for _, name := range files {
		if err := copySegmentFile(
			filepath.Join(sourceDir, name),
			filepath.Join(tmpDir, name),
		); err != nil {
			return err
		}
	}

	// 3. Mark this segment as V2.
	meta := source.Meta
	meta.Version = 2

	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}

	if err := os.WriteFile(
		filepath.Join(tmpDir, "meta.json"),
		metaBytes,
		0644,
	); err != nil {
		return err
	}

	// 4. Publish only after all files are ready.
	if err := os.Rename(tmpDir, absDir); err != nil {
		return err
	}

	published = true
	return nil
}

func writeScoredPostings(
	path string,
	source *Reader,
	scoreFn ScoreFunc,
) (err error) {

	f, err := os.OpenFile(
		path,
		os.O_CREATE|os.O_EXCL|os.O_WRONLY,
		0644,
	)
	if err != nil {
		return err
	}

	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = closeErr
		}
	}()

	writer := bufio.NewWriterSize(f, 1<<20)

	var currentOffset uint64

	// Terms are sorted to preserve the original posting layout.
	for _, term := range source.Terms() {

		ref := source.terms[term]

		if ref.Offset != currentOffset {
			return fmt.Errorf(
				"unexpected posting offset for term %q",
				term,
			)
		}

		postings, err := source.PostingList(term)
		if err != nil {
			return err
		}

		if len(postings) != int(ref.Count) {
			return fmt.Errorf(
				"posting count mismatch for term %q",
				term,
			)
		}

		for _, posting := range postings {

			score, err := scoreFn(term, posting)
			if err != nil {
				return fmt.Errorf(
					"score term %q document %d: %w",
					term,
					posting.DocID,
					err,
				)
			}

			if math.IsNaN(float64(score)) ||
				math.IsInf(float64(score), 0) ||
				score < 0 {
				return fmt.Errorf(
					"invalid score for term %q document %d",
					term,
					posting.DocID,
				)
			}

			// First four bytes: DocID.
			if err := writeUint32(writer, posting.DocID); err != nil {
				return err
			}

			// Next four bytes: float32 score bits.
			if err := writeUint32(
				writer,
				math.Float32bits(score),
			); err != nil {
				return err
			}

			currentOffset += 8
		}
	}

	if err := writer.Flush(); err != nil {
		return err
	}

	return f.Sync()
}

func copySegmentFile(src, dst string) error {

	input, err := os.Open(src)
	if err != nil {
		return err
	}
	defer input.Close()

	output, err := os.OpenFile(
		dst,
		os.O_CREATE|os.O_EXCL|os.O_WRONLY,
		0644,
	)
	if err != nil {
		return err
	}

	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	if err := output.Sync(); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}
