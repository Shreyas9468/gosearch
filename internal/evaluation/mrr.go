package evaluation

import "github.com/Shreyas9468/gosearch/internal/dataset"

type Run map[string][]string

func MRRAt10(qrels dataset.Qrels, run Run) float64 {
	return MRRAtK(qrels, run, 10)
}

func MRRAtK(
	qrels dataset.Qrels,
	run Run,
	k int,
) float64 {

	if len(qrels) == 0 || k <= 0 {
		return 0
	}

	totalRR := 0.0

	for qid, relevantPassages := range qrels {

		candidates := run[qid]

		limit := len(candidates)
		if limit > k {
			limit = k
		}

		for rank := 0; rank < limit; rank++ {

			pid := candidates[rank]

			if _, relevant := relevantPassages[pid]; relevant {

				totalRR += 1.0 / float64(rank+1)

				// Only the first relevant result matters.
				break
			}
		}
	}

	return totalRR / float64(len(qrels))
}
