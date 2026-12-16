package segment

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
)

var maxScoresMagic = []byte("GOSMAX01")

// WriteMaxScores writes sorted term upper bounds to a binary file.
func WriteMaxScores(path string, scores map[string]float32) error {
	if uint64(len(scores)) > math.MaxUint32 {
		return fmt.Errorf("too many terms")
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}

	if _, err := os.Stat(absPath); err == nil {
		return fmt.Errorf("max scores file already exists")
	} else if !os.IsNotExist(err) {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(absPath), 0755); err != nil {
		return err
	}

	f, err := os.CreateTemp(
		filepath.Dir(absPath),
		"max-scores.tmp-*",
	)
	if err != nil {
		return err
	}

	tmpPath := f.Name()
	published := false

	defer func() {
		_ = f.Close()
		if !published {
			_ = os.Remove(tmpPath)
		}
	}()

	w := bufio.NewWriterSize(f, 64<<10)

	if err := writeBytes(w, maxScoresMagic); err != nil {
		return err
	}

	if err := writeUint32(w, uint32(len(scores))); err != nil {
		return err
	}

	terms := make([]string, 0, len(scores))
	for term := range scores {
		terms = append(terms, term)
	}
	sort.Strings(terms)

	for _, term := range terms {
		score := scores[term]

		if term == "" || len(term) > 1<<20 {
			return fmt.Errorf("invalid term")
		}

		if math.IsNaN(float64(score)) ||
			math.IsInf(float64(score), 0) ||
			score < 0 {
			return fmt.Errorf("invalid upper bound for %q", term)
		}

		if err := writeUint32(w, uint32(len(term))); err != nil {
			return err
		}

		if err := writeBytes(w, []byte(term)); err != nil {
			return err
		}

		if err := writeUint32(
			w,
			math.Float32bits(score),
		); err != nil {
			return err
		}
	}

	if err := w.Flush(); err != nil {
		return err
	}

	if err := f.Sync(); err != nil {
		return err
	}

	if err := f.Close(); err != nil {
		return err
	}

	if _, err := os.Stat(absPath); err == nil {
		return fmt.Errorf("max scores file already exists")
	} else if !os.IsNotExist(err) {
		return err
	}

	if err := os.Rename(tmpPath, absPath); err != nil {
		return err
	}

	published = true
	return nil
}

// ReadMaxScores loads and validates the binary upper-bound file.
func ReadMaxScores(path string) (map[string]float32, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var magic [8]byte

	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return nil, err
	}

	if string(magic[:]) != string(maxScoresMagic) {
		return nil, fmt.Errorf("invalid max scores file magic")
	}

	count, err := readUint32(f)
	if err != nil {
		return nil, err
	}

	if count > 10_000_000 {
		return nil, fmt.Errorf("unreasonable max scores term count")
	}

	scores := make(map[string]float32, count)
	previous := ""

	for i := uint32(0); i < count; i++ {
		termLen, err := readUint32(f)
		if err != nil {
			return nil, err
		}

		if termLen == 0 || termLen > 1<<20 {
			return nil, fmt.Errorf("invalid term length")
		}

		termBytes := make([]byte, int(termLen))

		if _, err := io.ReadFull(f, termBytes); err != nil {
			return nil, err
		}

		term := string(termBytes)

		if i > 0 && term <= previous {
			return nil, fmt.Errorf("terms are not strictly sorted")
		}

		bits, err := readUint32(f)
		if err != nil {
			return nil, err
		}

		score := math.Float32frombits(bits)

		if math.IsNaN(float64(score)) ||
			math.IsInf(float64(score), 0) ||
			score < 0 {
			return nil, fmt.Errorf("invalid upper bound for %q", term)
		}

		scores[term] = score
		previous = term
	}

	var extra [1]byte
	n, err := f.Read(extra[:])

	if n != 0 {
		return nil, fmt.Errorf("unexpected trailing bytes")
	}

	if err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("unexpected trailing data")
	}

	return scores, nil
}
