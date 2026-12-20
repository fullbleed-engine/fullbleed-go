// SPDX-License-Identifier: MIT
package fullbleed_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	fb "github.com/fullbleed-engine/fullbleed-go"
)

type example struct {
	HTML, CSS, Font      string
	PreviewDPI, MaxPages int
	DefaultStyles        *bool
	AllowMissingGlyphs   bool
	Assets               map[string][]byte
	Layout               fb.Layout
	Records              []map[string]string
}

type want struct {
	PDF, Error     string
	Previews       []string
	Pages, Missing int
	Records        []fb.Record
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func compare(t *testing.T, name string, data []byte, expected string) {
	t.Helper()
	if got := digest(data); got != expected {
		t.Fatalf("%s digest %s, want %s", name, got, expected)
	}
	if dir := os.Getenv("FULLBLEED_TEST_OUTPUT"); dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		file, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, err = file.Write(data)
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// In a faulty amd64 float select lowering the glyph streams and extracted
// text can be right while the H, e and o are clipped. Compare the entire PDF.
func TestHello(t *testing.T) {
	result, err := fb.Render(context.Background(), fb.Document{HTML: "<h1>Hello</h1>"})
	if err != nil {
		t.Fatal(err)
	}
	if got := digest(result.PDF); got != "18a89c0712c51b2aabcc287e0279e07ec117932d76172fe9842f92f47c9c55b1" {
		t.Fatalf("check glyph bounds, PDF digest %s", got)
	}
}

func TestReference(t *testing.T) {
	var docs map[string]example
	var checks map[string]want
	if err := json.Unmarshal(read(t, "testdata/cases.json"), &docs); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(read(t, "testdata/expected.json"), &checks); err != nil {
		t.Fatal(err)
	}
	docs["invoice"] = example{HTML: strings.ReplaceAll(string(read(t, "examples/invoice/invoice.html")), "{{.Customer}}", "Maple &amp; Finch"), CSS: string(read(t, "examples/invoice/invoice.css")), PreviewDPI: 96}
	if len(docs) != 10 || len(checks) != len(docs) {
		t.Fatal("incomplete reference set")
	}
	for name, item := range docs {
		t.Run(name, func(t *testing.T) {
			w, ok := checks[name]
			if !ok {
				t.Fatal("missing expected output")
			}
			doc := fb.Document{HTML: item.HTML, CSS: item.CSS, Assets: item.Assets, PreviewDPI: item.PreviewDPI, MaxPages: item.MaxPages, AllowMissingGlyphs: item.AllowMissingGlyphs, DisableDefaultStyles: item.DefaultStyles != nil && !*item.DefaultStyles}
			if item.Font != "" {
				doc.Fonts = []fb.Font{{Name: item.Font, Data: read(t, "internal/engine/fonts/Inter-Variable.ttf")}}
			}
			var result fb.Result
			var err error
			if item.Layout == "" {
				result, err = fb.Render(t.Context(), doc)
			} else {
				result, err = fb.RenderBatch(t.Context(), doc, item.Records, item.Layout)
			}
			if w.Error != "" {
				sentinel := map[string]error{"INVALID_BINDINGS": fb.ErrInvalidBindings, "PAGE_LIMIT": fb.ErrPageLimit, "MISSING_GLYPHS": fb.ErrMissingGlyphs}[w.Error]
				if sentinel == nil || !errors.Is(err, sentinel) || !reflect.DeepEqual(result, fb.Result{}) {
					t.Fatalf("expected %s and no output, got %v", w.Error, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if result.Pages != w.Pages || result.MissingGlyphs != w.Missing || !reflect.DeepEqual(result.Records, w.Records) {
				t.Fatalf("unexpected report %d %d %+v", result.Pages, result.MissingGlyphs, result.Records)
			}
			compare(t, name+".pdf", result.PDF, w.PDF)
			if len(result.Previews) != len(w.Previews) {
				t.Fatal("preview count")
			}
			for i, p := range result.Previews {
				if _, err := png.Decode(bytes.NewReader(p)); err != nil {
					t.Fatal(err)
				}
				compare(t, fmt.Sprintf("%s-%d.png", name, i), p, w.Previews[i])
			}
		})
	}
}
