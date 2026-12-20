// SPDX-License-Identifier: MIT
package fullbleed

import (
	"context"
	"encoding/json"
	"unicode/utf8"
)

// Layout determines whether each record may change the template's pagination.
type Layout string

const (
	// Reflow lays out the document for each set of plain-text bindings.
	Reflow Layout = "reflow"
	// Fixed reuses geometry for records that fit the same layout.
	Fixed Layout = "fixed"
)

// Record describes one output range. Index and PageOffset are zero-based.
type Record struct {
	Index         int            `json:"recordIndex"`
	PageOffset    int            `json:"pageOffset"`
	PageCount     int            `json:"pageCount"`
	MissingGlyphs []MissingGlyph `json:"missingGlyphs"`
}

// MissingGlyph describes one unavailable character in a batch record.
type MissingGlyph struct {
	Codepoint  rune     `json:"codepoint"`
	Char       string   `json:"char"`
	Count      int      `json:"count"`
	FontsTried []string `json:"fontsTried"`
}

// RenderBatch combines 1 to 10,000 records into one PDF in input order.
// The HTML must contain plain-text slots such as {{name}}. Provide exactly
// those keys on every record. Format dates and numbers before calling.
func RenderBatch(ctx context.Context, doc Document, records []map[string]string, layout Layout) (Result, error) {
	if layout != Fixed && layout != Reflow {
		return Result{}, invalid("choose Fixed or Reflow for batch layout")
	}
	return render(ctx, doc, records, layout)
}

func recordsJSON(rows []map[string]string, budget int) ([]byte, error) {
	if len(rows) == 0 || len(rows) > 10000 {
		return nil, invalid("provide 1 to 10000 records")
	}
	for _, row := range rows {
		if len(row) == 0 || len(row) != len(rows[0]) {
			return nil, ErrInvalidBindings
		}
		for k, v := range row {
			if _, ok := rows[0][k]; !ok || k == "" {
				return nil, ErrInvalidBindings
			}
			if len(k) > budget || len(v) > budget-len(k) || !utf8.ValidString(k) || !utf8.ValidString(v) {
				return nil, invalid("provide valid UTF-8 within 4,000,000 bytes including template and bindings")
			}
			budget -= len(k) + len(v)
		}
	}
	data, err := json.Marshal(rows)
	if err != nil || len(data) > 32_000_000 {
		return nil, invalid("cannot encode batch within the engine limit")
	}
	return data, nil
}

func validRecords(data []Record, expected, pages, missing int) bool {
	if expected == 0 {
		return data == nil
	}
	if len(data) != expected {
		return false
	}
	all := map[rune]bool{}
	offset := 0
	for i, r := range data {
		if r.Index != i || r.PageOffset != offset || r.PageCount < 1 || r.PageCount > pages-offset || r.MissingGlyphs == nil {
			return false
		}
		offset += r.PageCount
		seen := map[rune]bool{}
		for _, g := range r.MissingGlyphs {
			if !utf8.ValidRune(g.Codepoint) || g.Char != string(g.Codepoint) || g.Count < 1 || len(g.FontsTried) == 0 || seen[g.Codepoint] {
				return false
			}
			for _, font := range g.FontsTried {
				if font == "" {
					return false
				}
			}
			all[g.Codepoint] = true
			seen[g.Codepoint] = true
		}
	}
	return pages == offset && len(all) == missing
}
