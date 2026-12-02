package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Window size limits (same as the Electron app).
const (
	MinWidth  = 1000
	MinHeight = 700
)

// WindowState is remembered between runs. A corrupt or odd file never crashes start-up.
type WindowState struct {
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
}

// DefaultWindowState is used on first run or when the saved file is unusable.
var DefaultWindowState = WindowState{Width: 1280, Height: 800}

// Valid reports whether the state is inside sane bounds.
func (s WindowState) Valid() bool {
	return s.Width >= MinWidth && s.Height >= MinHeight && s.Width <= 20000 && s.Height <= 20000
}

// LoadWindowState reads the file; any problem gives the default.
func LoadWindowState(file string) WindowState {
	b, err := os.ReadFile(file)
	if err != nil {
		return DefaultWindowState
	}
	var s WindowState
	if json.Unmarshal(b, &s) != nil || !s.Valid() {
		return DefaultWindowState
	}
	return s
}

// SaveWindowState writes the state; failure is ignored on purpose (not worth interrupting the user).
func SaveWindowState(file string, s WindowState) {
	if !s.Valid() {
		return
	}
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(file), 0o700) != nil {
		return
	}
	_ = os.WriteFile(file, b, 0o600)
}
