package memo

import "testing"

type fakeDriver struct{ Interface }

func (fakeDriver) Name() string    { return "fake" }
func (fakeDriver) Register() error { return nil }

// Bug 6: Register must not replace a default driver set before it.
func TestRegisterKeepsExistingDefault(t *testing.T) {
	defaultDriver, drivers = nil, map[string]Interface{}
	t.Cleanup(func() { defaultDriver, drivers = nil, map[string]Interface{} })

	SetDefaultDriver(fakeDriver{})
	_ = Register()
	if DriverName() != "fake" {
		t.Fatalf("default = %s, want fake", DriverName())
	}
	if _, ok := Driver("memory"); !ok {
		t.Fatal("memory driver should still be added")
	}
}

func TestRegisterInstallsMemoryWhenNoDefault(t *testing.T) {
	defaultDriver, drivers = nil, map[string]Interface{}
	t.Cleanup(func() { defaultDriver, drivers = nil, map[string]Interface{} })

	_ = Register()
	if DriverName() != "memory" {
		t.Fatalf("default = %s, want memory", DriverName())
	}
}
