package core

// NavigationHistory is back/forward history, independent of any UI so it can be unit tested.
type NavigationHistory[T any] struct {
	entries  []T
	position int
	same     func(a, b T) bool
}

// NewNavigationHistory creates a history; same decides when a new entry equals the current one (ignored).
func NewNavigationHistory[T any](same func(a, b T) bool) *NavigationHistory[T] {
	return &NavigationHistory[T]{position: -1, same: same}
}

// Current returns the entry shown, or false before the first push.
func (h *NavigationHistory[T]) Current() (T, bool) {
	var zero T
	if h.position < 0 || h.position >= len(h.entries) {
		return zero, false
	}
	return h.entries[h.position], true
}

// CanGoBack reports whether there is an earlier entry.
func (h *NavigationHistory[T]) CanGoBack() bool { return h.position > 0 }

// CanGoForward reports whether there is a later entry.
func (h *NavigationHistory[T]) CanGoForward() bool { return h.position < len(h.entries)-1 }

// Push records a new entry; anything "forward" of the current position is dropped.
func (h *NavigationHistory[T]) Push(e T) {
	if cur, ok := h.Current(); ok && h.same(cur, e) {
		return
	}
	h.entries = append(append([]T(nil), h.entries[:h.position+1]...), e)
	h.position = len(h.entries) - 1
}

// Back moves back one entry and returns it (false if already at the start).
func (h *NavigationHistory[T]) Back() (T, bool) {
	if !h.CanGoBack() {
		var zero T
		return zero, false
	}
	h.position--
	return h.Current()
}

// Forward moves forward one entry and returns it (false if already at the end).
func (h *NavigationHistory[T]) Forward() (T, bool) {
	if !h.CanGoForward() {
		var zero T
		return zero, false
	}
	h.position++
	return h.Current()
}
