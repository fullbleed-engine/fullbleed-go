// SPDX-License-Identifier: MIT
package fullbleed

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/fullbleed-engine/fullbleed-go/internal/engine"
)

const maxText = 4_000_000
const maxAssetBytes = 64 << 20

func invalid(msg string) error { return fmt.Errorf("%w: %s", ErrInvalidInput, msg) }

func prepare(doc Document, rows []map[string]string, layout Layout) (engine.Job, error) {
	var empty engine.Job
	if len(doc.HTML) > maxText || len(doc.CSS) > maxText-len(doc.HTML) {
		return empty, invalid("HTML and CSS exceed 4,000,000 bytes")
	}
	if strings.TrimSpace(doc.HTML) == "" || !utf8.ValidString(doc.HTML) || !utf8.ValidString(doc.CSS) {
		return empty, invalid("provide nonempty HTML and valid UTF-8")
	}
	pages := doc.MaxPages
	if pages == 0 {
		pages = 1000
	}
	if pages < 1 || pages > 10000 {
		return empty, invalid("MaxPages must be 0 to 10000")
	}
	if doc.PreviewDPI != 0 && (doc.PreviewDPI < 36 || doc.PreviewDPI > 300) {
		return empty, invalid("PreviewDPI must be 0 or between 36 and 300")
	}
	css := doc.CSS
	if !doc.DisableDefaultStyles {
		css = "body { font-family: Inter; }\n" + css
	}
	inputs := map[string][]byte{"input.html": []byte(doc.HTML), "style.css": []byte(css)}
	if len(doc.Fonts) > 128 || len(doc.Assets) > 4096 {
		return empty, invalid("too many fonts or assets")
	}
	budget := maxAssetBytes
	names := make([]string, 0, len(doc.Fonts))
	seen := map[string]bool{}
	for _, font := range doc.Fonts {
		name := font.Name
		lower := strings.ToLower(name)
		if !validName(name) || len(name) > 120 || path.Base(name) != name ||
			(path.Ext(lower) != ".ttf" && path.Ext(lower) != ".otf") || seen[lower] {
			return empty, invalid("use unique .ttf or .otf filenames without directories")
		}
		if len(font.Data) == 0 || len(font.Data) > budget {
			return empty, invalid("provide nonempty fonts and assets within 64 MiB")
		}
		budget -= len(font.Data)
		seen[lower] = true
		file := "fonts/named/" + name
		names = append(names, file)
		inputs[file] = font.Data
	}
	for name, data := range doc.Assets {
		if !validName(name) {
			return empty, invalid("use slash-separated relative asset names")
		}
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if _, ok := doc.Assets[parent]; ok {
				return empty, invalid("an asset cannot also be a directory")
			}
		}
		if len(data) == 0 || len(data) > budget {
			return empty, invalid("provide nonempty fonts and assets within 64 MiB")
		}
		budget -= len(data)
		inputs["assets/"+name] = data
	}
	if layout != "" {
		data, err := recordsJSON(rows, maxText-len(doc.HTML)-len(doc.CSS))
		if err != nil {
			return empty, err
		}
		inputs["records.json"] = data
	}
	return engine.Job{Inputs: inputs, Fonts: names, MaxPages: pages, DPI: doc.PreviewDPI, MissingOK: doc.AllowMissingGlyphs, Batch: string(layout)}, nil
}

func validName(s string) bool {
	if len(s) > 1024 || s == "." || !fs.ValidPath(s) || strings.ContainsAny(s, "\\:") {
		return false
	}
	for _, c := range s {
		if c < 32 || c == 127 {
			return false
		}
	}
	return true
}
