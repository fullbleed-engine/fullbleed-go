// SPDX-License-Identifier: MIT
package engine

import (
	"io/fs"
	"strconv"
	"strings"

	wasi "github.com/tetratelabs/wazero/experimental/sys"
	"github.com/tetratelabs/wazero/sys"
)

// volume implements only the sequential file operations used by the Rust
// adapter. Each instance gets its own volume. No path reaches the host OS.
type volume struct {
	wasi.UnimplementedFS
	inputs      map[string][]byte
	outputs     map[string][]byte
	remaining   int
	maxPreviews int
	full        bool
}

func (v *volume) output(name string) bool {
	if name == "document.pdf" || name == "result.json" {
		return true
	}
	if v.maxPreviews == 0 || !strings.HasPrefix(name, "preview-") || !strings.HasSuffix(name, ".png") {
		return false
	}
	s := strings.TrimSuffix(strings.TrimPrefix(name, "preview-"), ".png")
	i, err := strconv.Atoi(s)
	return err == nil && i > 0 && i <= v.maxPreviews && strconv.Itoa(i) == s
}

func (v *volume) OpenFile(name string, flags wasi.Oflag, _ fs.FileMode) (wasi.File, wasi.Errno) {
	if flags&(wasi.O_CREAT|wasi.O_TRUNC|wasi.O_WRONLY|wasi.O_RDWR) != 0 {
		if !v.output(name) {
			return nil, wasi.EROFS
		}
		if _, exists := v.outputs[name]; exists {
			return nil, wasi.EEXIST
		}
		v.outputs[name] = nil
		return &writer{vol: v, name: name}, 0
	}
	if name == "." {
		return rootDirectory{}, 0
	}
	data, ok := v.inputs[name]
	if !ok {
		data, ok = v.outputs[name]
	}
	if !ok {
		return nil, wasi.ENOENT
	}
	return &reader{data: data}, 0
}

func (v *volume) Stat(name string) (sys.Stat_t, wasi.Errno) {
	file, e := v.OpenFile(name, wasi.O_RDONLY, 0)
	if e != 0 {
		return sys.Stat_t{}, e
	}
	return file.Stat()
}
func (v *volume) Lstat(name string) (sys.Stat_t, wasi.Errno) { return v.Stat(name) }

// wazero resolves the preopened directory on the guest's first path lookup.
type rootDirectory struct{ wasi.UnimplementedFile }

func (rootDirectory) IsDir() (bool, wasi.Errno) { return true, 0 }
func (rootDirectory) Stat() (sys.Stat_t, wasi.Errno) {
	return sys.Stat_t{Mode: fs.ModeDir | 0500, Nlink: 1}, 0
}

type reader struct {
	wasi.UnimplementedFile
	data   []byte
	offset int
}

func (f *reader) Stat() (sys.Stat_t, wasi.Errno) {
	return sys.Stat_t{Mode: 0400, Size: int64(len(f.data)), Nlink: 1}, 0
}
func (f *reader) Read(p []byte) (int, wasi.Errno) {
	n := copy(p, f.data[f.offset:])
	f.offset += n
	return n, 0
}

type writer struct {
	wasi.UnimplementedFile
	vol  *volume
	name string
}

func (w *writer) Stat() (sys.Stat_t, wasi.Errno) {
	return sys.Stat_t{Mode: 0200, Size: int64(len(w.vol.outputs[w.name])), Nlink: 1}, 0
}
func (w *writer) Write(p []byte) (int, wasi.Errno) {
	v := w.vol
	if len(p) > v.remaining {
		v.full = true
		return 0, wasi.EIO
	}
	v.remaining -= len(p)
	v.outputs[w.name] = append(v.outputs[w.name], p...)
	return len(p), 0
}
