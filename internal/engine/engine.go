// SPDX-License-Identifier: MIT

// Package engine runs the pinned Fullbleed WASI command in process.
package engine

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"strings"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/experimental/sysfs"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed engine.wasm
var wasm []byte

//go:embed fonts/*.ttf
var fonts embed.FS

var bundled = [...]string{
	"fonts/Inter-Variable.ttf",
	"fonts/DMSerifDisplay-Regular.ttf",
	"fonts/DMSerifDisplay-Italic.ttf",
	"fonts/BebasNeue-Regular.ttf",
}

type Engine struct {
	runtime wazero.Runtime
	code    wazero.CompiledModule
	files   map[string][]byte
}

func New(ctx context.Context) (*Engine, error) {
	files := make(map[string][]byte, len(bundled))
	for _, name := range bundled {
		data, err := fonts.ReadFile(name)
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	// wazero v1.12.0 can clip glyphs on amd64. Keep at least the
	// register-allocation fix in wazero/wazero#2535. TestHello locks the
	// PDF bytes including the glyph bounding boxes.
	cfg := wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(8192)
	rt := wazero.NewRuntimeWithConfig(ctx, cfg)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		rt.Close(context.Background())
		return nil, err
	}
	module, err := rt.CompileModule(ctx, wasm)
	if err != nil {
		rt.Close(context.Background())
		return nil, err
	}
	return &Engine{runtime: rt, code: module, files: files}, nil
}

func (e *Engine) Close() error { return e.runtime.Close(context.Background()) }

type Job struct {
	Inputs        map[string][]byte
	Fonts         []string
	MissingOK     bool
	MaxPages, DPI int
	Batch         string
}

type logBuffer struct{ strings.Builder }

func (b *logBuffer) Write(p []byte) (int, error) {
	n := min(len(p), 4096-b.Len())
	b.Builder.Write(p[:n])
	return len(p), nil
}

var ErrLimit = errors.New("engine output exceeds 128 MiB")

// Run owns the job's input map. Only immutable font data and compiled
// instructions are shared across instances.
func (e *Engine) Run(ctx context.Context, j Job) (map[string][]byte, error) {
	files := &volume{inputs: j.Inputs, outputs: make(map[string][]byte), remaining: 128 << 20}
	if j.DPI != 0 {
		files.maxPreviews = j.MaxPages
	}
	policy := "reject"
	if j.MissingOK {
		policy = "allow"
	}
	args := []string{"fullbleed", fmt.Sprint(j.MaxPages), fmt.Sprint(j.DPI), policy}
	for _, name := range bundled {
		files.inputs[name] = e.files[name]
		args = append(args, name)
	}
	args = append(args, j.Fonts...)
	if j.Batch != "" {
		args = append(args, "--batch-"+j.Batch)
	}
	var log logBuffer
	mount, ok := wazero.NewFSConfig().(sysfs.FSConfig)
	if !ok {
		return nil, errors.New("wazero does not support WASI file mounts")
	}
	config := wazero.NewModuleConfig().WithName("").WithArgs(args...).WithStderr(&log).
		WithFSConfig(mount.WithSysFSMount(files, "."))
	module, err := e.runtime.InstantiateModule(ctx, e.code, config)
	if module != nil {
		defer module.Close(context.Background())
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if files.full {
		return nil, ErrLimit
	}
	if err != nil {
		if msg := strings.TrimSpace(log.String()); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, err
	}
	return files.outputs, nil
}
