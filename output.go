// SPDX-License-Identifier: MIT
package fullbleed

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"

	"github.com/fullbleed-engine/fullbleed-go/internal/engine"
)

func decode(files map[string][]byte, job engine.Job, records int) (Result, error) {
	var report struct {
		Pages   int      `json:"pages"`
		Missing *int     `json:"missingGlyphs"`
		Records []Record `json:"records"`
	}
	if json.Unmarshal(files["result.json"], &report) != nil || report.Pages < 1 || report.Pages > job.MaxPages ||
		report.Missing == nil || *report.Missing < 0 || (!job.MissingOK && *report.Missing != 0) ||
		!validRecords(report.Records, records, report.Pages, *report.Missing) {
		return Result{}, fmt.Errorf("%w: invalid engine report", ErrRender)
	}
	pdf := files["document.pdf"]
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(pdf), []byte("%%EOF")) {
		return Result{}, fmt.Errorf("%w: incomplete PDF", ErrRender)
	}
	result := Result{PDF: pdf, Pages: report.Pages, MissingGlyphs: *report.Missing, Records: report.Records}
	if job.DPI > 0 {
		for i := 1; i <= report.Pages; i++ {
			b := files[fmt.Sprintf("preview-%d.png", i)]
			if _, err := png.DecodeConfig(bytes.NewReader(b)); err != nil {
				return Result{}, fmt.Errorf("%w: page %d: %v", ErrPreview, i, err)
			}
			result.Previews = append(result.Previews, b)
		}
	}
	if len(files) != len(result.Previews)+2 {
		return Result{}, fmt.Errorf("%w: unexpected output count", ErrRender)
	}
	return result, nil
}
