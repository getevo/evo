package settings

import (
	"math/rand"
	"strings"
	"testing"
)

// normalizeKeyRegexRef is the original regex-based implementation, kept as the reference.
func normalizeKeyRegexRef(arg string) string {
	return normalizeKeyRegex.ReplaceAllString(strings.ToUpper(arg), "_")
}

func TestNormalizeKeyMatchesRegex(t *testing.T) {
	inputs := []string{
		"", "a", "database.host", "HTTP-Port", "already_UPPER_9", "a..b--c",
		"ı", "ſ", "ß", "straße.key", "日本語", "emoji😀key", "é", "café",
		"\xff", "\xc3", "a\xc3b", "\xe6\x97", "tab\there", "sp ace", "ǅ", "ﬀ",
		"İstanbul", "kK", "Ω.ω", "\x00", "a/b\\c:d",
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		b := make([]byte, r.Intn(16))
		for j := range b {
			b[j] = byte(r.Intn(256))
		}
		inputs = append(inputs, string(b))
		rs := make([]rune, r.Intn(8))
		for j := range rs {
			rs[j] = rune(r.Intn(0x2000))
		}
		inputs = append(inputs, string(rs))
	}
	for _, in := range inputs {
		if got, want := normalizeKey(in), normalizeKeyRegexRef(in); got != want {
			t.Fatalf("normalizeKey(%q) = %q, want %q", in, got, want)
		}
	}
}

var benchKeys = []string{"database.host", "HTTP_PORT", "app.cache.redis-url", "straße.key"}

func BenchmarkNormalizeKey(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for _, k := range benchKeys {
			_ = normalizeKey(k)
		}
	}
}
