package segment

import (
	"path/filepath"
	"testing"
)

func TestMaxScoresRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "max_scores.bin")

	want := map[string]float32{
		"database":    5.25,
		"distributed": 8.2,
		"indexing":    3.75,
	}

	if err := WriteMaxScores(path, want); err != nil {
		t.Fatal(err)
	}

	got, err := ReadMaxScores(path)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(want) {
		t.Fatalf("got %d scores, want %d", len(got), len(want))
	}

	for term, expected := range want {
		if got[term] != expected {
			t.Errorf(
				"%s: got %f, want %f",
				term,
				got[term],
				expected,
			)
		}
	}
}
