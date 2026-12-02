package version

import "testing"

func TestParseStabilityNoPanic(t *testing.T) {
	cases := map[string]string{
		"":               "stable",
		"foo":            "stable",
		"2010-01-02":     "stable",
		"1.0.0.0":        "stable",
		"1.0.0.0-beta1":  "beta",
		"1.0.0.0-b":      "beta",
		"1.0.0.0-alpha":  "alpha",
		"1.0.0.0-rc2":    "RC",
		"1.0.0.0-dev":    "dev",
		"dev-master":     "dev",
		"1.0.0.0-patch1": "stable",
	}
	for in, want := range cases {
		if got := parseStability(in); got != want {
			t.Errorf("parseStability(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConstraintStabilityModifier(t *testing.T) {
	// Must not panic on a non-numeric version with a stability flag.
	// (A lone "x@beta" is stripped by fromString; the per-part path needs a list.)
	NewConstrainGroupFromString("foo@beta,<2.0")
	if !NewConstrainGroupFromString(">=1.0@beta,<2.0").Match("1.0.0-beta1") {
		t.Errorf(">=1.0@beta,<2.0 should match 1.0.0-beta1")
	}
	if NewConstrainGroupFromString(">=1.0@beta,<2.0").Match("1.0.0-alpha1") {
		t.Errorf(">=1.0@beta,<2.0 should not match 1.0.0-alpha1")
	}
}

func TestComparePatch(t *testing.T) {
	cases := []struct {
		a, b, op string
	}{
		{"1.0-p1", "1.0", ">"},
		{"1.0-patch1", "1.0", ">"},
		{"1.0-pl1", "1.0", ">"},
		{"1.0-patch2", "1.0-patch1", ">"},
		{"1.0-patch1", "1.0-p1", "=="},
		{"1.0-patch1", "1.0.1", "<"},
		{"1.0-patch1", "1.0-rc1", ">"},
	}
	for _, c := range cases {
		if !Compare(c.a, c.b, c.op) {
			t.Errorf("Compare(%q, %q, %q) = false", c.a, c.b, c.op)
		}
	}
}
