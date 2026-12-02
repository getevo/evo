package settings

// ResetCallbacks removes all Track and OnReload callbacks.
// It exists only in tests, so examples do not leak callbacks into each other.
func ResetCallbacks() {
	mu.Lock()
	changeCallbacks = []callbackEntry{}
	reloadCallbacks = nil
	mu.Unlock()
}

// resetRegistry forgets every default added with Register.
func resetRegistry(t interface{ Helper() }) {
	t.Helper()
	mu.Lock()
	registry = map[string]registeredDomain{}
	registryFlat = map[string]any{}
	mu.Unlock()
}
