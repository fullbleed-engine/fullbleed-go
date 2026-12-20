// SPDX-License-Identifier: MIT

// Package fullbleed turns static HTML and print CSS into PDF bytes and optional
// PNG previews. It runs the embedded Fullbleed Rust engine with wazero. No
// browser, C toolchain, subprocess, system fonts or network service is needed.
//
// Use [Render] for one document and [RenderBatch] for many records in one
// PDF. Each render has a fresh WebAssembly instance and in-memory files.
// Calls may run concurrently. Budget memory per job and limit concurrency
// in servers. For user data, escape values with [html/template] or use
// plain-text batch fields. Only accept templates from trusted authors.
package fullbleed

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/fullbleed-engine/fullbleed-go/internal/engine"
)

// EngineVersion is the Rust library version embedded in this package.
const EngineVersion = "2.5.51"

// Document is an ordinary HTML document or the template for a batch.
// Keep input buffers and maps unchanged until the call returns.
type Document struct {
	HTML string
	CSS  string
	// PreviewDPI requests a PNG per page. Use 36 to 300, or zero for PDF only.
	PreviewDPI int
	// MaxPages rejects longer results after layout. Zero selects 1000.
	MaxPages int
	// Fonts supplements Inter, DM Serif Display and Bebas Neue.
	Fonts []Font
	// Assets maps relative names to image bytes. Refer to "mark.png"
	// as <img src="assets/mark.png"> in the HTML.
	Assets map[string][]byte
	// DisableDefaultStyles omits the default Inter body rule.
	DisableDefaultStyles bool
	// AllowMissingGlyphs returns output even when some characters are missing.
	AllowMissingGlyphs bool
}

// Font supplies a named TrueType or OpenType file for a CSS @font-face rule.
type Font struct {
	Name string
	Data []byte
}

// Result contains caller-owned bytes. Previews are in page order.
// A failed render always returns a zero Result.
type Result struct {
	PDF      []byte
	Pages    int
	Previews [][]byte
	// MissingGlyphs counts distinct unavailable Unicode code points.
	MissingGlyphs int
	// Records gives the page ranges and glyph reports of a batch.
	Records []Record
}

// Sentinel errors for [errors.Is]. Context cancellation and deadline errors
// are returned directly.
var (
	ErrInvalidInput    = errors.New("fullbleed: invalid input")
	ErrPageLimit       = errors.New("fullbleed: page limit")
	ErrMissingGlyphs   = errors.New("fullbleed: missing glyphs")
	ErrInvalidBindings = errors.New("fullbleed: invalid bindings")
	ErrPreview         = errors.New("fullbleed: preview failed")
	ErrOutputLimit     = errors.New("fullbleed: output exceeds 128 MiB")
	ErrRender          = errors.New("fullbleed: rendering failed")
)

var (
	start      sync.Once
	ready      = make(chan struct{})
	shared     *engine.Engine
	startupErr error
)

// Warmup compiles the embedded engine once for the life of the process.
// Render and RenderBatch call it automatically. A canceled context stops
// this caller's wait without canceling other callers' initialization.
func Warmup(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	start.Do(func() {
		go func() {
			shared, startupErr = engine.New(context.Background())
			close(ready)
		}()
	})
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-ready:
		if startupErr != nil {
			return fmt.Errorf("%w: initialize engine: %v", ErrRender, startupErr)
		}
		return ctx.Err()
	}
}

// Render prints one document. Cancellation interrupts the current instance.
func Render(ctx context.Context, doc Document) (Result, error) {
	return render(ctx, doc, nil, "")
}

func render(ctx context.Context, doc Document, rows []map[string]string, layout Layout) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	job, err := prepare(doc, rows, layout)
	if err != nil {
		return Result{}, err
	}
	if err := Warmup(ctx); err != nil {
		return Result{}, err
	}
	files, err := shared.Run(ctx, job)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if errors.Is(err, engine.ErrLimit) {
			return Result{}, ErrOutputLimit
		}
		return Result{}, renderError(err)
	}
	result, err := decode(files, job, len(rows))
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	return result, err
}

func renderError(err error) error {
	tag, detail, ok := strings.Cut(err.Error(), ":")
	kind := map[string]error{"PAGE_LIMIT": ErrPageLimit, "MISSING_GLYPHS": ErrMissingGlyphs, "INVALID_BINDINGS": ErrInvalidBindings, "PREVIEW_FAILED": ErrPreview}[tag]
	if !ok || kind == nil {
		return fmt.Errorf("%w: %v", ErrRender, err)
	}
	return fmt.Errorf("%w: %s", kind, strings.TrimSpace(detail))
}
