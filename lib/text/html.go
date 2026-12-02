package text

import "regexp"

// tagBody matches the rest of a tag up to its closing '>'. It skips quoted
// attribute values (which may contain '>') and spans newlines.
const tagBody = `(?:[^>"']|"[^"]*"|'[^']*')*`

var htmlLineSeparator = regexp.MustCompile(`</p>|<(?:br|hr)\b` + tagBody + `/>`)
var htmlTag = regexp.MustCompile(`</?[a-zA-Z][a-zA-Z0-9]*\b` + tagBody + `>`)

func FromHTML(html string) string {
	html = htmlLineSeparator.ReplaceAllString(html, "\n")
	html = htmlTag.ReplaceAllString(html, "")
	return html
}
