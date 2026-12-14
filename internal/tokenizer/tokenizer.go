package tokenizer

import (
	"strings"
	"unicode"
)

func Tokenize(input string) []string {
	input = strings.ToLower(input)

	tokens := strings.FieldsFunc(input, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) // delimeters are removed like , - example serach-engine -> search , engine
	})

	return tokens
}
