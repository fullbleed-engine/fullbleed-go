// SPDX-License-Identifier: MIT
package fullbleed_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	fb "github.com/fullbleed-engine/fullbleed-go"
)

func TestInputValidation(t *testing.T) {
	tiny := []byte{1}
	for i, doc := range []fb.Document{
		{}, {HTML: " \n"}, {HTML: "\xff"}, {HTML: "a", CSS: "a\xff"},
		{HTML: "a", MaxPages: -1}, {HTML: "a", MaxPages: 10001}, {HTML: "a", PreviewDPI: 1}, {HTML: "a", PreviewDPI: 301},
		{HTML: "a", Fonts: []fb.Font{{Name: "a.ttf", Data: tiny}, {Name: "A.TTF", Data: tiny}}},
		{HTML: "a", Fonts: []fb.Font{{Name: "a.ttf"}}},
		{HTML: "a", Fonts: []fb.Font{{Name: "../a.ttf", Data: tiny}}},
		{HTML: "a", Fonts: []fb.Font{{Name: "a.gif", Data: tiny}}},
		{HTML: "a", Assets: map[string][]byte{"../escape": tiny}},
		{HTML: "a", Assets: map[string][]byte{"/absolute": tiny}},
		{HTML: "a", Assets: map[string][]byte{"b": tiny, "b/c": tiny}},
		{HTML: "a", Assets: map[string][]byte{"a\\b": tiny}},
		{HTML: "a", Assets: map[string][]byte{"a\000b": tiny}},
		{HTML: "a", Assets: map[string][]byte{"a": nil}},
	} {
		if r, err := fb.Render(t.Context(), doc); !errors.Is(err, fb.ErrInvalidInput) || !reflect.DeepEqual(r, fb.Result{}) {
			t.Errorf("case %d: %v", i, err)
		}
	}
}

func TestBatchValidation(t *testing.T) {
	doc := fb.Document{HTML: "<p>{{customer}}</p>"}
	for _, test := range []struct {
		rows   []map[string]string
		layout fb.Layout
		want   error
	}{
		{nil, fb.Fixed, fb.ErrInvalidInput},
		{[]map[string]string{{"customer": "X"}}, "", fb.ErrInvalidInput},
		{[]map[string]string{nil}, fb.Reflow, fb.ErrInvalidBindings},
		{[]map[string]string{{"a": "A"}, {"b": "B"}}, fb.Fixed, fb.ErrInvalidBindings},
		{[]map[string]string{{"customer": "\xff"}}, fb.Reflow, fb.ErrInvalidInput},
	} {
		r, err := fb.RenderBatch(t.Context(), doc, test.rows, test.layout)
		if !errors.Is(err, test.want) || !reflect.DeepEqual(r, fb.Result{}) {
			t.Errorf("got %v, want %v", err, test.want)
		}
	}
}

func TestCancellationAndRecovery(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := fb.Warmup(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("warmup: %v", err)
	}
	if err := fb.Warmup(t.Context()); err != nil {
		t.Fatal(err)
	}
	doc := fb.Document{HTML: "<h1>Hello</h1>", PreviewDPI: 96}
	short, stop := context.WithTimeout(t.Context(), 5*time.Millisecond)
	defer stop()
	got, err := fb.Render(short, doc)
	if !errors.Is(err, context.DeadlineExceeded) || !reflect.DeepEqual(got, fb.Result{}) {
		t.Fatalf("deadline: %v", err)
	}
	got, err = fb.Render(t.Context(), fb.Document{HTML: "<h1>Hello</h1>"})
	if err != nil || got.Pages != 1 {
		t.Fatalf("recovery: %v", err)
	}
}

func TestIndependentInstances(t *testing.T) {
	doc := func(i int) fb.Document { return fb.Document{HTML: fmt.Sprintf("<p>Invoice %d</p>", i)} }
	var wg sync.WaitGroup
	results := make([]fb.Result, 3)
	for i := range results {
		wg.Go(func() {
			r, err := fb.Render(t.Context(), doc(i))
			if err != nil {
				t.Error(err)
				return
			}
			results[i] = r
		})
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	seen := map[string]bool{}
	for i, r := range results {
		h := digest(r.PDF)
		if seen[h] {
			t.Fatal("two customers received the same PDF")
		}
		seen[h] = true
		r.PDF[0] = 0
		again, err := fb.Render(t.Context(), doc(i))
		if err != nil || digest(again.PDF) != h {
			t.Fatalf("output changed on call %d: %v", i, err)
		}
	}
}
