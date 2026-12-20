// SPDX-License-Identifier: MIT
package engine

import (
	"bytes"
	"context"
	"testing"
)

func TestInstance(t *testing.T) {
	ctx := context.Background()
	e, err := New(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	out, err := e.Run(ctx, Job{Inputs: map[string][]byte{"input.html": []byte("<h1>Hello</h1>"), "style.css": []byte("body { font-family: Inter; }\n")}, DPI: 96, MaxPages: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out["document.pdf"], []byte("%PDF-")) || len(out["preview-1.png"]) == 0 {
		t.Fatal("missing render output")
	}
	t.Logf("report %s", out["result.json"])
}
