package segment

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestScoredPostingCursorGallopingAdvance(t *testing.T) {
	docIDs := []uint32{
		2, 5, 9, 14, 21,
		35, 48, 60, 85, 110,
	}

	data := make([]byte, len(docIDs)*8)

	for i, id := range docIDs {
		offset := i * 8

		binary.LittleEndian.PutUint32(
			data[offset:offset+4],
			id,
		)

		binary.LittleEndian.PutUint32(
			data[offset+4:offset+8],
			math.Float32bits(float32(i+1)),
		)
	}

	tests := []struct {
		name     string
		startPos uint32
		target   uint32
		want     uint32
		wantOK   bool
	}{
		{"first posting", 0, 0, 2, true},
		{"exact match", 0, 21, 21, true},
		{"between postings", 0, 22, 35, true},
		{"large jump", 0, 85, 85, true},
		{"target beyond list", 0, 111, 0, false},
		{"do not move backwards", 4, 14, 21, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cursor := &ScoredPostingCursor{
				data:    data,
				count:   uint32(len(docIDs)),
				pos:     tc.startPos,
				numDocs: 200,
			}

			cursor.Advance(tc.target)

			posting, ok, err := cursor.Current()
			if err != nil {
				t.Fatal(err)
			}

			if ok != tc.wantOK {
				t.Fatalf(
					"got ok=%v, want %v",
					ok,
					tc.wantOK,
				)
			}

			if ok && posting.DocID != tc.want {
				t.Fatalf(
					"got DocID=%d, want %d",
					posting.DocID,
					tc.want,
				)
			}
		})
	}
}

func TestScoredPostingCursorNext(t *testing.T) {
	data := make([]byte, 16)

	binary.LittleEndian.PutUint32(data[0:4], 10)
	binary.LittleEndian.PutUint32(
		data[4:8],
		math.Float32bits(2.5),
	)

	binary.LittleEndian.PutUint32(data[8:12], 20)
	binary.LittleEndian.PutUint32(
		data[12:16],
		math.Float32bits(3.5),
	)

	cursor := &ScoredPostingCursor{
		data:    data,
		count:   2,
		numDocs: 100,
	}

	cursor.Next()

	posting, ok, err := cursor.Current()
	if err != nil {
		t.Fatal(err)
	}

	if !ok || posting.DocID != 20 {
		t.Fatalf("unexpected posting: %+v", posting)
	}

	cursor.Next()

	_, ok, err = cursor.Current()
	if err != nil {
		t.Fatal(err)
	}

	if ok {
		t.Fatal("expected exhausted cursor")
	}
}
