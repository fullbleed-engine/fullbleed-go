// SPDX-License-Identifier: MIT
package engine

import (
	"bytes"
	"testing"

	wasi "github.com/tetratelabs/wazero/experimental/sys"
)

func TestVolume(t *testing.T) {
	v := &volume{inputs: map[string][]byte{"input.html": []byte("abc")}, outputs: map[string][]byte{}, remaining: 8, maxPreviews: 1}
	for _, name := range []string{"input.html", "document.pdf.tmp", "preview-01.png", "preview-0.png", "preview-2.png", "../document.pdf", "assets/logo.png"} {
		if _, e := v.OpenFile(name, wasi.O_WRONLY|wasi.O_CREAT, 0600); e != wasi.EROFS {
			t.Errorf("unexpected write %q: %d", name, e)
		}
	}
	for _, name := range []string{"../../go.mod", "go.mod", "/etc/hosts", "file:///input.html"} {
		if _, e := v.OpenFile(name, wasi.O_RDONLY, 0); e != wasi.ENOENT {
			t.Errorf("unexpected read %q: %d", name, e)
		}
	}
	a, _ := v.OpenFile("input.html", wasi.O_RDONLY, 0)
	b, _ := v.OpenFile("input.html", wasi.O_RDONLY, 0)
	buf := make([]byte, 4)
	for _, file := range []wasi.File{a, b} {
		if n, e := file.Read(buf); e != 0 || n != 3 || string(buf[:n]) != "abc" {
			t.Fatal("read cursor is shared")
		}
		if n, e := file.Read(buf); e != 0 || n != 0 {
			t.Fatal("end of file")
		}
	}
	for _, name := range []string{"document.pdf", "preview-1.png"} {
		dst, e := v.OpenFile(name, wasi.O_WRONLY|wasi.O_CREAT, 0600)
		if e != 0 {
			t.Fatal(e)
		}
		p := []byte("done")
		if n, e := dst.Write(p); n != 4 || e != 0 {
			t.Fatal(n, e)
		}
		p[0] = 'X'
		if !bytes.Equal(v.outputs[name], []byte("done")) {
			t.Fatal("output aliases guest memory")
		}
	}
	dst, e := v.OpenFile("result.json", wasi.O_WRONLY|wasi.O_CREAT, 0600)
	if e != 0 {
		t.Fatal(e)
	}
	if n, e := dst.Write([]byte("!")); n != 0 || e != wasi.EIO || !v.full {
		t.Fatal("expected output budget failure")
	}
}

func TestLogBudget(t *testing.T) {
	var log logBuffer
	p := bytes.Repeat([]byte("e"), 8192)
	for range 2 {
		n, err := log.Write(p)
		if err != nil || n != len(p) || log.Len() != 4096 {
			t.Fatal(n, err, log.Len())
		}
	}
}
