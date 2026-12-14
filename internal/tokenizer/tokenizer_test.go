package tokenizer

import "testing"

func TestTokenize(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "lowercase and punctuation",
			input: "The QUICK, brown fox!",
			want:  []string{"the", "quick", "brown", "fox"},
		},
		{
			name:  "preserve numbers",
			input: "bm25 uses k1=1.2 and b=0.75",
			want:  []string{"bm25", "uses", "k1", "1", "2", "and", "b", "0", "75"},
		},
		{
			name:  "split hyphens and apostrophes",
			input: "What's a search-engine?",
			want:  []string{"what", "s", "a", "search", "engine"},
		},
		{
			name:  "repeated spaces",
			input: "search    engine",
			want:  []string{"search", "engine"},
		},
		{
			name:  "empty input",
			input: "",
			want:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Tokenize(tt.input)

			if len(got) != len(tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}

			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf(
						"expected %v, got %v",
						tt.want,
						got,
					)
				}
			}
		})
	}
}
