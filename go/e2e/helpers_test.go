package e2e

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/chromedp/cdproto/page"
)

func pageAddScript(ctx context.Context, src string) (any, error) {
	id, err := page.AddScriptToEvaluateOnNewDocument(src).Do(ctx)
	return id, err
}

type mapFS = fstest.MapFS

func mustRead(t *testing.T, fsys fs.FS, name string) []byte {
	t.Helper()
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
