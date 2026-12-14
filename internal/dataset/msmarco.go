package dataset

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

type Passage struct {
	PID  string
	Text string
}

type Query struct {
	QID  string
	Text string
}

type Qrels map[string]map[string]struct{}

// Creates a scanner with sufficient buffer for long passages.
func newScanner(r io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(r)

	scanner.Buffer(
		make([]byte, 64*1024),
		4*1024*1024,
	)

	return scanner
}

// Streams passages from collection.tsv.
// maxRecords <= 0 means read everything.
func ReadPassages(
	path string,
	maxRecords int,
	visit func(Passage) error,
) (int, error) {

	if visit == nil {
		return 0, fmt.Errorf("nil passage visitor")
	}

	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	scanner := newScanner(file)
	count := 0
	lineNumber := 0

	for scanner.Scan() {
		lineNumber++

		line := strings.TrimSuffix(scanner.Text(), "\r")

		if line == "" {
			continue
		}

		// Separate only at the first tab.
		pid, text, ok := strings.Cut(line, "\t")

		if !ok || pid == "" {
			return count, fmt.Errorf(
				"invalid passage at line %d",
				lineNumber,
			)
		}

		passage := Passage{
			PID:  pid,
			Text: text,
		}

		if err := visit(passage); err != nil {
			return count, err
		}

		count++

		if maxRecords > 0 && count >= maxRecords {
			break
		}
	}

	if err := scanner.Err(); err != nil {
		return count, err
	}

	return count, nil
}

// Reads queries from queries.dev.tsv.
func ReadQueries(
	path string,
	maxRecords int,
) ([]Query, error) {

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := newScanner(file)
	queries := make([]Query, 0)

	lineNumber := 0

	for scanner.Scan() {
		lineNumber++

		line := strings.TrimSuffix(scanner.Text(), "\r")

		if line == "" {
			continue
		}

		qid, text, ok := strings.Cut(line, "\t")

		if !ok || qid == "" {
			return nil, fmt.Errorf(
				"invalid query at line %d",
				lineNumber,
			)
		}

		queries = append(queries, Query{
			QID:  qid,
			Text: text,
		})

		if maxRecords > 0 && len(queries) >= maxRecords {
			break
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return queries, nil
}

// Reads relevance judgments from qrels.dev.tsv.
func ReadQrels(path string) (Qrels, error) {

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := newScanner(file)
	qrels := make(Qrels)

	lineNumber := 0

	for scanner.Scan() {
		lineNumber++

		fields := strings.Fields(scanner.Text())

		if len(fields) < 4 {
			return nil, fmt.Errorf(
				"invalid qrels at line %d",
				lineNumber,
			)
		}

		qid := fields[0]
		pid := fields[2]

		relevance, err := strconv.Atoi(fields[3])
		if err != nil {
			return nil, fmt.Errorf(
				"invalid relevance grade at line %d: %w",
				lineNumber,
				err,
			)
		}

		// Only positive relevance judgments count as relevant.
		if relevance <= 0 {
			continue
		}

		if qrels[qid] == nil {
			qrels[qid] = make(map[string]struct{})
		}

		qrels[qid][pid] = struct{}{}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return qrels, nil
}
