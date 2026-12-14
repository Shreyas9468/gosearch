package evaluation

import (
	"math"
	"testing"

	"github.com/Shreyas9468/gosearch/internal/dataset"
)

func TestMRRAt10(t *testing.T) {

	qrels := dataset.Qrels{
		"q1": {
			"p2": {},
		},
		"q2": {
			"p3": {},
		},
		"q3": {
			"p4": {},
		},
	}

	run := Run{
		"q1": {"p1", "p2"},
		"q2": {"p3"},
	}

	// q1 = 1/2
	// q2 = 1
	// q3 = 0
	//
	// MRR = (0.5 + 1 + 0) / 3
	//     = 0.5

	got := MRRAt10(qrels, run)

	if math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("expected 0.5, got %f", got)
	}
}

func TestMRRAt10Cutoff(t *testing.T) {

	qrels := dataset.Qrels{
		"q1": {
			"relevant": {},
		},
	}

	run := Run{
		"q1": {
			"p1", "p2", "p3", "p4", "p5",
			"p6", "p7", "p8", "p9", "p10",
			"relevant",
		},
	}

	got := MRRAt10(qrels, run)

	if got != 0 {
		t.Fatalf("expected 0, got %f", got)
	}
}
