package settings

// ResetCallbacks removes all Track and OnReload callbacks.
// It exists only in tests, so examples do not leak callbacks into each other.
func ResetCallbacks() {
	mu.Lock()
	changeCallbacks = []callbackEntry{}
	reloadCallbacks = nil
	mu.Unlock()
}
