package core

import "testing"

func newH() *NavigationHistory[string] {
	return NewNavigationHistory(func(a, b string) bool { return a == b })
}

func TestHistoryStartsEmpty(t *testing.T) {
	h := newH()
	if _, ok := h.Current(); ok {
		t.Error("current")
	}
	if _, ok := h.Back(); ok {
		t.Error("back")
	}
	if _, ok := h.Forward(); ok {
		t.Error("forward")
	}
}

func TestHistoryBackForward(t *testing.T) {
	h := newH()
	for _, x := range []string{"a", "b", "c"} {
		h.Push(x)
	}
	if c, _ := h.Current(); c != "c" {
		t.Error(c)
	}
	if b, _ := h.Back(); b != "b" {
		t.Error(b)
	}
	if a, _ := h.Back(); a != "a" {
		t.Error(a)
	}
	if h.CanGoBack() {
		t.Error("at start")
	}
	if b, _ := h.Forward(); b != "b" || !h.CanGoForward() {
		t.Error("forward")
	}
}

func TestHistoryDropsForwardOnPush(t *testing.T) {
	h := newH()
	for _, x := range []string{"a", "b", "c"} {
		h.Push(x)
	}
	h.Back()
	h.Push("d")
	if h.CanGoForward() {
		t.Error("forward entries should be dropped")
	}
	if b, _ := h.Back(); b != "b" {
		t.Error(b)
	}
}

func TestHistoryIgnoresDuplicate(t *testing.T) {
	h := newH()
	h.Push("a")
	h.Push("a")
	if h.CanGoBack() {
		t.Error("duplicate push should be ignored")
	}
}
