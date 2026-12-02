package outcome

import (
	"mime"
	"strings"
	"testing"
)

func TestFilenameSafe(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"a.txt", "a.txt"},
		{`a"b.txt`, `a"b.txt`},
		{"a\r\nX-Evil: 1.txt", "aX-Evil: 1.txt"},
		{"résumé.pdf", "résumé.pdf"},
	}
	for _, tt := range tests {
		h := new(Response).Filename(tt.in).Headers["Content-Disposition"]
		if strings.ContainsAny(h, "\r\n") {
			t.Fatalf("%q: CR/LF in header %q", tt.in, h)
		}
		disp, params, err := mime.ParseMediaType(h)
		if err != nil || disp != "attachment" || params["filename"] != tt.want {
			t.Fatalf("%q: header %q parsed to %q %v %v", tt.in, h, disp, params, err)
		}
	}
}
