package text

import "testing"

func TestFromHTMLEdgeCases(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"greedy br keeps text between", "a<br/>b<br/>c", "a\nb\nc"},
		{"greedy hr keeps text between", "a<hr/>b<hr />c", "a\nb\nc"},
		{"gt inside quoted attribute", `<a title="x>y">t</a>`, "t"},
		{"gt inside single quoted attribute", `<a title='x>y'>t</a>`, "t"},
		{"multiline tag", "<a\nhref=\"x\">t</a>", "t"},
		{"plain less-than kept", "a < b and c > d", "a < b and c > d"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FromHTML(c.in); got != c.want {
				t.Errorf("FromHTML(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestParseWildCardEdgeCases(t *testing.T) {
	cases := []struct {
		name, input, expr string
		want              []string
	}{
		{"metachar dot is literal", "fileXjpg", "file*.jpg", []string{""}},
		{"metachar dot matches dot", "file1.jpg", "file*.jpg", []string{"1"}},
		{"paren does not panic", "a(b", "a(*", []string{"b"}},
		{"anchored at start", "xhello-world", "hello-*", []string{""}},
		{"anchored at end", "hello-world.bak", "hello-*.txt", []string{""}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ParseWildCard(c.input, c.expr)
			if len(got) != len(c.want) {
				t.Fatalf("ParseWildCard(%q, %q) = %q, want %q", c.input, c.expr, got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("ParseWildCard(%q, %q) = %q, want %q", c.input, c.expr, got, c.want)
				}
			}
		})
	}
}
