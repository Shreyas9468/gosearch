package dataset

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.tsv")

	err := os.WriteFile(path, []byte(content), 0644)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestReadPassages(t *testing.T) {
	path := writeTempFile(
		t,
		"0\tfirst passage\twith tab\n"+
			"1\tsecond passage\n"+
			"2\tthird passage\n",
	)

	var passages []Passage

	count, err := ReadPassages(
		path,
		2,
		func(p Passage) error {
			passages = append(passages, p)
			return nil
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if count != 2 {
		t.Fatalf("expected 2 passages, got %d", count)
	}

	if passages[0].PID != "0" {
		t.Fatalf("unexpected PID: %s", passages[0].PID)
	}

	if passages[0].Text != "first passage\twith tab" {
		t.Fatalf("text was not preserved: %q", passages[0].Text)
	}

	if passages[1].PID != "1" {
		t.Fatalf("unexpected second PID: %s", passages[1].PID)
	}
}

func TestReadQueries(t *testing.T) {
	path := writeTempFile(
		t,
		"10\twhat is go\n"+
			"11\twhat is search engine\n",
	)

	queries, err := ReadQueries(path, 0)

	if err != nil {
		t.Fatal(err)
	}

	if len(queries) != 2 {
		t.Fatalf("expected 2 queries, got %d", len(queries))
	}

	if queries[0].QID != "10" {
		t.Fatalf("unexpected query ID: %s", queries[0].QID)
	}

	if queries[0].Text != "what is go" {
		t.Fatalf("unexpected query: %s", queries[0].Text)
	}
}

func TestReadQrels(t *testing.T) {
	path := writeTempFile(
		t,
		"10 0 100 1\n"+
			"10 0 101 0\n"+
			"10 0 102 2\n"+
			"11 0 200 1\n",
	)

	qrels, err := ReadQrels(path)

	if err != nil {
		t.Fatal(err)
	}

	if len(qrels["10"]) != 2 {
		t.Fatalf(
			"expected 2 relevant passages, got %d",
			len(qrels["10"]),
		)
	}

	if _, ok := qrels["10"]["100"]; !ok {
		t.Fatal("passage 100 should be relevant")
	}

	if _, ok := qrels["10"]["101"]; ok {
		t.Fatal("passage 101 has zero relevance")
	}
}
