package validation_test

import (
	"testing"

	"github.com/getevo/evo/v2/lib/validation"
)

type valueCase struct {
	value   interface{}
	wantErr bool
}

func runValueCases(t *testing.T, rule string, cases []valueCase) {
	t.Helper()
	for _, c := range cases {
		err := validation.Value(c.value, rule)
		if c.wantErr && err == nil {
			t.Errorf("%s: %q: expected error, got nil", rule, c.value)
		}
		if !c.wantErr && err != nil {
			t.Errorf("%s: %q: unexpected error: %v", rule, c.value, err)
		}
	}
}

func TestFixedValidators(t *testing.T) {
	tests := map[string][]valueCase{
		"no_html": {
			{"plain text", false},
			{"<b>bold</b>", true},
			{"hello <br/>", true},
		},
		"safe_html": {
			{"plain text", false},
			{"<b>bold</b> <p>ok</p>", false},
			{"<script>alert(1)</script>", true},
			{`<img src=x onerror=alert(1)>`, true},
			{`<a href="javascript:alert(1)">x</a>`, true},
		},
		"len<=50": {
			{"short", false},
			{"0123456789012345678901234567890123456789", false},
			{"012345678901234567890123456789012345678901234567890123456789", true},
		},
		"len>=40": {
			{"0123456789012345678901234567890123456789", false},
			{"short", true},
		},
		"len==32": {
			{"01234567890123456789012345678901", false},
			{"0123456789", true},
		},
		"ipv6": {
			{"::1", false},
			{"2001:db8::ff00:42:8329", false},
			{"::ffff:192.0.2.1", false},
			{"192.168.1.1", true},
			{"not-an-ip", true},
		},
		"ip": {
			{"192.168.1.1", false},
			{"::1", true},
			{"::ffff:192.0.2.1", true},
			{"999.1.1.1", true},
		},
		"domain": {
			{"example.com", false},
			{"sub.example.co.uk", false},
			{"Example.COM", false},
			{"xn--bcher-kva.example", false},
			{"foo bar.com!!", true},
			{"http://example.com/path", true},
			{"localhost", true},
			{"-bad.com", true},
		},
		">10": {
			{"11", false},
			{15, false},
			{"10", true},
			{"abc", true},
			{"NaN", true},
		},
		"<10": {
			{"5", false},
			{"-3.5", false},
			{"abc", true},
			{"12", true},
		},
		"date": {
			{"2024-01-15", false},
			{"2024-01-15T10:00:00Z", false},
			{"0000-00-00", false},
			{"0000-00-00 00:00:00", false},
			{"0", true},
			{"00", true},
			{"not a date", true},
		},
		"before_now": {
			{"2000-01-01", false},
			{"0", true},
		},
		"after_now": {
			{"2999-01-01", false},
			{"0", true},
		},
		"rgb_color": {
			{"rgb(0,0,0)", false},
			{"rgb(255, 128, 0)", false},
			{"rgb(10,20)", true},
			{"rgb(1,2,3,4)", true},
			{"rgb(256,0,0)", true},
			{"rgb(01,2,3)", true},
			{"rgb(1, 02, 3)", true},
			{"rgb(1,,3)", true},
		},
		"rgba_color": {
			{"rgba(255,0,0,0.5)", false},
			{"rgba(255, 0, 0, 1)", false},
			{"rgba(0,0,0,0)", false},
			{"rgba(0,0,0,.25)", false},
			{"rgba(0,0,0,50%)", false},
			{"rgba(0,0,0)", true},
			{"rgba(0,0,0,1.5)", true},
			{"rgba(0,0,0,-0.1)", true},
			{"rgba(256,0,0,1)", true},
			{"rgba(0,0,0,abc)", true},
		},
		"isbn13": {
			{"9780306406157", false},
			{"978-0-306-40615-7", false},
			{"9780306406158", true},
			{"123", true},
		},
		"isbn10": {
			{"0306406152", false},
			{"0-306-40615-2", false},
			{"0306406153", true},
		},
		"isbn": {
			{"0306406152", false},
			{"9780306406157", false},
			{"9780306406158", true},
		},
		"email": {
			{"test@example.com", false},
			{"a@example.com", false},
			{"john.doe+newsletter@example.com", false},
			{"o'brien@example.ie", false},
			{"user@x.io", false},
			{"user@mail.b.example.com", false},
			{"USER@EXAMPLE.COM", false},
			{"plainaddress", true},
			{"@example.com", true},
			{"user@", true},
			{"user@localhost", true},
			{"user@example", true},
			{"user name@example.com", true},
			{"John <john@example.com>", true},
			{"user@-example.com", true},
			{"user@example..com", true},
		},
		"hex": {
			{"ff", false},
			{"DEADBEEF", false},
			{"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", false},
			{"-ff", true},
			{"+ff", true},
			{"xyz", true},
		},
		"uuid": {
			{"123e4567-e89b-12d3-a456-426614174000", false},
			{"123E4567-E89B-12D3-A456-426614174000", false},
			{"123e4567e89b12d3a456426614174000", true},
			{"123e4567-e89b-12d3-a456-42661417400g", true},
		},
		"cron": {
			{"* * * * *", false},
			{"*/5 * * * *", false},
			{"0 9-17 * * 1-5", false},
			{"0,15,30,45 * * * *", false},
			{"0 0 1 JAN MON", false},
			{"0 0 * * 7", false},
			{"0 0 1-31/2 * *", false},
			{"@daily", false},
			{"* * * *", true},
			{"60 * * * *", true},
			{"* 24 * * *", true},
			{"*/0 * * * *", true},
			{"5-1 * * * *", true},
			{"a b c d e", true},
			{"@sometimes", true},
		},
		"eth_address": {
			{"0x52908400098527886E0F7030069857D2E4169EE7", false},
			{"0xZZ908400098527886E0F7030069857D2E4169EE7", true},
		},
		"slug": {
			{"my-slug_1", false},
			{"abc\n!!!", true},
		},
		"latitude": {
			{"45.5", false},
			{"NaN", true},
		},
		"longitude": {
			{"-120", false},
			{"NaN", true},
		},
	}
	for rule, cases := range tests {
		t.Run(rule, func(t *testing.T) {
			runValueCases(t, rule, cases)
		})
	}
}

func TestUniqueItemsNonComparable(t *testing.T) {
	runValueCases(t, "unique_items", []valueCase{
		{[][]int{{1}, {2}}, false},
		{[][]int{{1}, {1}}, true},
		{[]interface{}{[]int{1}, 1, "a"}, false},
	})
}

type EmbeddedBase struct {
	Code string `validation:"len<=3"`
}

type EmbeddedPtrBase struct {
	Note string `validation:"len<=3"`
}

type WithEmbedded struct {
	EmbeddedBase
	*EmbeddedPtrBase
	Name string `validation:"required"`
}

func TestStructEmbeddedFields(t *testing.T) {
	ok := &WithEmbedded{EmbeddedBase: EmbeddedBase{Code: "abc"}, Name: "x"}
	if errs := validation.Struct(ok); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}

	bad := &WithEmbedded{EmbeddedBase: EmbeddedBase{Code: "abcdef"}, EmbeddedPtrBase: &EmbeddedPtrBase{Note: "toolong"}, Name: "x"}
	if errs := validation.Struct(bad); len(errs) != 2 {
		t.Fatalf("expected 2 errors, got %v", errs)
	}

	if errs := validation.StructNonZeroFields(bad); len(errs) != 2 {
		t.Fatalf("expected 2 errors from StructNonZeroFields, got %v", errs)
	}
}
