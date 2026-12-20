// SPDX-License-Identifier: MIT
package fullbleed_test

import (
	"encoding/json"
	"io/fs"
	"testing"

	fb "github.com/fullbleed-engine/fullbleed-go"
)

func TestSource(t *testing.T) {
	var lock struct {
		Engine string
		Files  map[string]struct{ SHA256 string }
	}
	if err := json.Unmarshal(read(t, "testdata/source.json"), &lock); err != nil {
		t.Fatal(err)
	}
	if lock.Engine != fb.EngineVersion || len(lock.Files) != 15 {
		t.Fatal("incomplete engine lock")
	}
	for name, v := range lock.Files {
		if !fs.ValidPath(name) || digest(read(t, name)) != v.SHA256 {
			t.Fatalf("changed engine file %q", name)
		}
	}
	var reference map[string]want
	if err := json.Unmarshal(read(t, "testdata/expected.json"), &reference); err != nil {
		t.Fatal(err)
	}
	if digest(read(t, "examples/invoice/preview.png")) != reference["invoice"].Previews[0] {
		t.Fatal("invoice preview is stale")
	}
}
