package corpus

import (
	"regexp"
	"strings"

	"github.com/unlicensedthought/llm-rewrite-cost-quality/internal/js"
)

var (
	chapterToken = regexp.MustCompile(`(?i)\bchapter\b`)
	asciiWord    = regexp.MustCompile(`[0-9A-Za-z_]+`)
	romanNumeral = regexp.MustCompile(`^M{0,4}(CM|CD|D?C{0,3})(XC|XL|L?X{0,3})(IX|IV|V?I{0,3})$`)
	numeralToken = regexp.MustCompile(`\b\d{1,3}[.)]?\b`)
	titleCase    = regexp.MustCompile(`^[A-Z][a-z'’-]+$`)
	lowerStart   = regexp.MustCompile(`^[a-z]`)
)

// IsNonProse rejects degenerate, non-narrative segments (table of contents, front matter,
// title fragments). It needs at least two independent signals, so a single chapter
// mention inside real prose is not flagged.
//
//	S1: chapter / roman-numeral / numeral token density
//	S2: near-absence of sentence-ending punctuation
//	S3: very few words per sentence
//	S4: mostly Title-Case fragments
func IsNonProse(text string) bool {
	t := js.Trim(text)
	length := js.Len(t)
	if length < 12 {
		return true
	}
	words := strings.FieldsFunc(t, js.IsSpace)
	n := float64(len(words))
	if n < 4 {
		return true
	}
	enders := strings.Count(t, ".") + strings.Count(t, "?") + strings.Count(t, "!")
	perSentence := n / float64(max(enders, 1))

	chapters := len(chapterToken.FindAllString(t, -1))
	romans := 0
	for _, w := range asciiWord.FindAllString(t, -1) {
		if romanNumeral.MatchString(w) {
			romans++
		}
	}
	numerals := len(numeralToken.FindAllString(t, -1))
	s1 := chapters >= 2 && float64(chapters+romans+numerals)/n >= 0.1
	s2 := (enders <= 1 && length >= 120) || enders == 0
	s3 := enders >= 2 && perSentence <= 4

	title, lower := 0, 0
	for _, w := range words {
		if titleCase.MatchString(w) {
			title++
		}
		if lowerStart.MatchString(w) {
			lower++
		}
	}
	s4 := n >= 6 && float64(title)/n >= 0.55 && float64(lower)/n <= 0.25

	signals := 0
	for _, s := range []bool{s1, s2, s3, s4} {
		if s {
			signals++
		}
	}
	return signals >= 2
}
