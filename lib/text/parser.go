package text

import (
	"github.com/getevo/json"
	"regexp"
	"strings"
)

func ParseWildCard(input, expr string) []string {
	parts := strings.Split(expr, "*")
	i := len(parts) - 1
	for k := range parts {
		parts[k] = regexp.QuoteMeta(parts[k])
	}
	r := regexp.MustCompile("^" + strings.Join(parts, "(.+)") + "$")
	res := r.FindAllStringSubmatch(input, 1)
	if len(res) == 0 || len(res[0]) != i+1 {
		var empty []string
		for j := 0; j < i; j++ {
			empty = append(empty, "")
		}
		return empty
	}
	return res[0][1:]
}

func ToJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func SplitAny(s string, seps string) []string {
	splitter := func(r rune) bool {
		return strings.ContainsRune(seps, r)
	}
	return strings.FieldsFunc(s, splitter)
}
