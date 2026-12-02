package main

import (
	"context"
	"fmt"
	"os"
	"time"
)

// App holds the state shared between the Go side and the web view.
type App struct {
	ctx   context.Context
	start time.Time
}

// startup is called by Wails once the window exists.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// Mark is called by the page for each performance mark it sets; it prints a line when RS_METRICS=1 (used by the benchmarks).
func (a *App) Mark(name string, pageEpochMs float64) {
	if os.Getenv("RS_METRICS") == "1" {
		fmt.Printf("RS_MARK name=%s page_epoch_ms=%.0f go_epoch_ms=%d\n", name, pageEpochMs, time.Now().UnixMilli())
	}
}
