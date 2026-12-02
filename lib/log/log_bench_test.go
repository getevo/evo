package log

import "testing"

type stringerArg struct{ n int }

func (s stringerArg) String() string { return "stringer" }

func benchDisabled(b *testing.B, fn func()) {
	old := GetLevel()
	SetLevel(WarningLevel)
	defer SetLevel(old)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		fn()
	}
}

func BenchmarkDebugDisabled(b *testing.B) {
	benchDisabled(b, func() { Debug("message", "key", 1, "other", stringerArg{2}) })
}

func BenchmarkDebugfDisabled(b *testing.B) {
	benchDisabled(b, func() { Debugf("value %d %s", 42, stringerArg{2}) })
}

func BenchmarkLoggerDebugDisabled(b *testing.B) {
	l := WithField("svc", "api")
	benchDisabled(b, func() { l.Debug("message", "key", 1) })
}

// TestDisabledLevelSkipsFormatting checks a disabled level never formats its message.
func TestDisabledLevelSkipsFormatting(t *testing.T) {
	old := GetLevel()
	SetLevel(WarningLevel)
	defer SetLevel(old)
	calls := 0
	m := countingStringer{&calls}
	Debug(m)
	Debugf(m, 1)
	DebugContext(nil, m)
	WithField("a", 1).Debug(m)
	WithField("a", 1).Debugf(m)
	if calls != 0 {
		t.Fatalf("message formatted %d times for a disabled level", calls)
	}
}

type countingStringer struct{ n *int }

func (c countingStringer) String() string { *c.n++; return "x" }
